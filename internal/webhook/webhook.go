// Package webhook delivers the change feed to other systems.
package webhook

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/1112145/open-mdm/internal/store"
)

var client = &http.Client{
	Timeout: 15 * time.Second,
	// Following a redirect could send records somewhere nobody approved.
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// Sign returns the value of the Mdm-Signature header. Receivers compute the
// same HMAC over "<time>.<body>" and refuse old times.
func Sign(secret string, at time.Time, body []byte) string {
	t := strconv.FormatInt(at.Unix(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(t + "."))
	_, _ = mac.Write(body)
	return "t=" + t + ",v1=" + hex.EncodeToString(mac.Sum(nil))
}

// Send posts events and returns nil only for a 2xx answer.
func Send(ctx context.Context, url, secret string, events []store.Event) error {
	body, err := json.Marshal(map[string]any{"items": events})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "open-mdm")
	req.Header.Set("Mdm-Signature", Sign(secret, time.Now(), body))
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
	if res.StatusCode/100 != 2 {
		return fmt.Errorf("the receiver answered %s", res.Status)
	}
	return nil
}

// Run delivers events until ctx ends.
func Run(ctx context.Context, s *store.Store) {
	for ctx.Err() == nil {
		sent, err := s.DeliverOnce(ctx, Send)
		if err != nil && ctx.Err() == nil {
			slog.Error("deliver webhooks", "error", err)
		}
		if sent && err == nil {
			continue
		}
		select {
		case <-ctx.Done():
		case <-time.After(time.Second):
		}
	}
}
