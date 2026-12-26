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
	"syscall"
	"time"

	"github.com/1112145/open-mdm/internal/api"
	"github.com/1112145/open-mdm/internal/model"
	"github.com/1112145/open-mdm/internal/store"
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
	loaded, err := model.Load(modelFS)
	if err != nil {
		return err
	}
	st, err := store.Open(ctx, url, loaded)
	if err != nil {
		return err
	}
	defer st.Close()

	token := os.Getenv("MDM_API_TOKEN")
	if token == "" {
		slog.Warn("MDM_API_TOKEN is not set: the API is open to anyone who can reach it")
	}
	dist, err := fs.Sub(web.Dist, "dist")
	if err != nil {
		return err
	}
	srv := &http.Server{
		Addr:              cmp.Or(os.Getenv("MDM_ADDR"), "127.0.0.1:8080"),
		Handler:           api.New(st, dist, token),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	failed := make(chan error, 1)
	go func() { failed <- srv.ListenAndServe() }()
	slog.Info("listening", "addr", srv.Addr)
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdown)
}
