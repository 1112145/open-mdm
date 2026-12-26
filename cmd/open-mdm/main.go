// Command open-mdm runs the API and web app as one process.
package main

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/1112145/open-mdm/internal/api"
	"github.com/1112145/open-mdm/internal/auth"
	"github.com/1112145/open-mdm/internal/model"
	"github.com/1112145/open-mdm/internal/store"
	"github.com/1112145/open-mdm/internal/webhook"
	"github.com/1112145/open-mdm/models"
	"github.com/1112145/open-mdm/web"
)

func main() {
	if err := run(); err != nil {
		slog.Error("open-mdm stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return errors.New("DATABASE_URL is not set")
	}
	var modelFS fs.FS = models.FS
	if dir := os.Getenv("MDM_MODELS_DIR"); dir != "" {
		modelFS = os.DirFS(dir)
	}
	seed, err := model.Load(modelFS)
	if err != nil {
		return err
	}
	cfg, err := authConfig()
	if err != nil {
		return err
	}
	st, err := store.Open(ctx, url, seed)
	if err != nil {
		return err
	}
	defer st.Close()
	signIn, err := auth.New(ctx, cfg, st)
	if err != nil {
		return err
	}
	if cfg.Insecure {
		slog.Warn("sign-in is off: anyone who can reach this address is an administrator")
	}

	dist, err := fs.Sub(web.Dist, "dist")
	if err != nil {
		return err
	}
	metrics := api.NewMetrics(st)
	server := &http.Server{
		Addr:              cmp.Or(os.Getenv("MDM_ADDR"), "127.0.0.1:8080"),
		Handler:           api.New(st, dist, signIn, metrics),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       5 * time.Minute, // room for large files on slow lines
		IdleTimeout:       2 * time.Minute,
	}
	// Metrics have their own address, so that they are never public by accident.
	watch := &http.Server{
		Addr:              cmp.Or(os.Getenv("MDM_METRICS_ADDR"), "127.0.0.1:9090"),
		Handler:           metrics.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	failed := make(chan error, 2)
	for _, s := range []*http.Server{server, watch} {
		go func() { failed <- s.ListenAndServe() }()
	}
	var background sync.WaitGroup
	background.Go(func() { st.Work(ctx) })
	background.Go(func() { webhook.Run(ctx, st) })
	slog.Info("listening", "addr", server.Addr, "metrics", watch.Addr)

	select {
	case err = <-failed:
		stop()
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		err = errors.Join(server.Shutdown(shutdown), watch.Shutdown(shutdown))
	}
	background.Wait()
	return err
}

func authConfig() (auth.Config, error) {
	c := auth.Config{
		PublicURL:    os.Getenv("MDM_PUBLIC_URL"),
		Issuer:       os.Getenv("MDM_OIDC_ISSUER"),
		AuthURL:      os.Getenv("MDM_OAUTH_AUTH_URL"),
		TokenURL:     os.Getenv("MDM_OAUTH_TOKEN_URL"),
		UserInfoURL:  os.Getenv("MDM_OAUTH_USERINFO_URL"),
		ClientID:     os.Getenv("MDM_OAUTH_CLIENT_ID"),
		ClientSecret: os.Getenv("MDM_OAUTH_CLIENT_SECRET"),
		Scopes:       strings.Fields(os.Getenv("MDM_OAUTH_SCOPES")),
		SubjectField: os.Getenv("MDM_OAUTH_SUBJECT_FIELD"),
		EmailField:   os.Getenv("MDM_OAUTH_EMAIL_FIELD"),
		NameField:    os.Getenv("MDM_OAUTH_NAME_FIELD"),
		AdminEmails:  strings.FieldsFunc(os.Getenv("MDM_ADMIN_EMAILS"), func(r rune) bool { return r == ',' || r == ' ' }),
		DefaultRole:  os.Getenv("MDM_DEFAULT_ROLE"),
		SessionLife:  12 * time.Hour,
	}
	var err error
	if v := os.Getenv("MDM_SESSION_LIFE"); v != "" {
		if c.SessionLife, err = time.ParseDuration(v); err != nil || c.SessionLife < time.Minute {
			return c, errors.New("MDM_SESSION_LIFE must be a time such as 12h")
		}
	}
	if v := os.Getenv("MDM_INSECURE_NO_AUTH"); v != "" {
		if c.Insecure, err = strconv.ParseBool(v); err != nil {
			return c, errors.New("MDM_INSECURE_NO_AUTH must be true or false")
		}
	}
	return c, nil
}
