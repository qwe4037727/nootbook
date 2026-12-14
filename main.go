package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"time"

	"novelagent/internal/app"
	"novelagent/internal/project"
	"novelagent/internal/v2"
)

//go:embed web
var webFiles embed.FS

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "HTTP 监听地址")
	dataDir := flag.String("data", "data", "作品与设置保存目录")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(*addr, *dataDir, logger); err != nil {
		logger.Error("novel agent stopped", "err", err)
		os.Exit(1)
	}
}

func run(addr, dataDir string, logger *slog.Logger) error {
	staticFS, err := fs.Sub(webFiles, "web")
	if err != nil {
		return fmt.Errorf("load embedded web assets: %w", err)
	}
	projects, err := project.NewManager(dataDir, logger)
	if err != nil {
		return err
	}

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", addr, err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	if err := projects.Start(ctx); err != nil {
		return fmt.Errorf("start projects: %w", err)
	}
	defer projects.Stop()

	var v2Handler http.Handler
	if projects.V2Enabled() {
		v2Store, err := v2.Open(filepath.Join(dataDir, "v2"), logger)
		if err != nil {
			return fmt.Errorf("open v2 store: %w", err)
		}
		v2HTTP := v2.NewHTTP(v2Store, staticFS, logger)
		if provider := v2.NewLLMProviderFromEnv(logger); provider != nil {
			v2HTTP.SetProvider(provider)
			logger.Info("v2 model provider enabled")
		}
		v2Handler = v2HTTP
		logger.Info("v2 demo routes enabled", "prefix", "/api/v2/, /v2/")
	}

	httpServer := &http.Server{
		Handler:           app.NewRouter(projects, staticFS, logger, v2Handler),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	serveErr := make(chan error, 1)
	go func() {
		serveErr <- httpServer.Serve(listener)
	}()

	logger.Info("novel agent is ready", "url", "http://"+listener.Addr().String(), "data", dataDir)

	select {
	case err := <-serveErr:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	if err := <-serveErr; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve: %w", err)
	}
	logger.Info("novel agent stopped")
	return nil
}
