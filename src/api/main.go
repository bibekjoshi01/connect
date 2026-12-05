package main

import (
	"context"
	"crypto/tls"
	"errors"
	"log"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"connect.local/api/src/accounts"
	accountspg "connect.local/api/src/accounts/postgres"
	"connect.local/api/src/config"
	"connect.local/api/src/database"
	"connect.local/api/src/httpserver"
	"connect.local/api/src/migrations"
	"connect.local/api/src/observability"
	"connect.local/api/src/push"
	"connect.local/api/src/signaling"
	"connect.local/api/src/transport"
	"path/filepath"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("api stopped", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	tlsConfig, err := apiTLSConfig(cfg, os.Getenv("API_TLS_CERT_FILE"), os.Getenv("API_TLS_KEY_FILE"))
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	db, err := database.Open(cfg)
	if err != nil {
		return err
	}
	defer db.Close()
	startup, cancel := context.WithTimeout(ctx, cfg.DBStartupTimeout)
	err = database.WaitAvailable(startup, db, cfg.DBConnectTimeout)
	cancel()
	if err != nil {
		return err
	}
	metrics := &observability.Metrics{}
	accountRepo := accountspg.New(db)
	accountService := accounts.New(accountRepo, accounts.WithObserver(observability.NewAuthMonitor(logger, metrics)))
	registerRoutes := accountService.RegisterRoutes
	if cfg.Environment == "development" {
		registerRoutes = accountService.RegisterDevelopmentRoutes
	}
	signals := signaling.New(accountService.Profile, cfg.Environment == "development")
	project, credentials := os.Getenv("FCM_PROJECT_ID"), os.Getenv("FCM_CREDENTIALS_FILE")
	if project != "" || credentials != "" {
		if project == "" || !filepath.IsAbs(credentials) {
			return errors.New("FCM requires project ID and absolute credentials-file path")
		}
		sender, err := push.New(ctx, project, credentials)
		if err != nil {
			return errors.New("FCM credentials configuration unavailable")
		}
		sender.Observe = metrics.ObservePush
		signals.SetWakeup(&push.Dispatcher{Store: accountRepo, Sender: sender})
	} else {
		logger.Warn("incoming push is not configured")
	}

	accountRoutes := registerRoutes
	registerRoutes = func(mux *http.ServeMux) {
		accountRoutes(mux)
		signals.RegisterRoutes(mux)
	}
	defer signals.Close()
	srv := httpserver.New(cfg.ListenAddr, httpserver.Options{
		Environment:    cfg.Environment,
		Metrics:        metrics,
		Ready:          func(ctx context.Context) error { return database.Ready(ctx, db, migrations.LatestVersion) },
		ReadyTimeout:   cfg.DBReadyTimeout,
		DatabaseStats:  db.Stats,
		RegisterRoutes: registerRoutes,
	})
	srv.RegisterOnShutdown(signals.Close)
	var listener net.Listener
	if cfg.SocketPath != "" {
		listener, err = transport.SystemdListener(cfg.SocketPath)
		if err != nil {
			return err
		}
		defer listener.Close()
		srv.ConnContext = transport.UnixConnContext(cfg.SocketPath)
		srv.Handler = transport.UnixProxy(srv.Handler)
	}
	// net/http TLS errors include peer addresses and may carry untrusted text.
	// Emit only a static transport event, without forwarding the raw message.
	srv.ErrorLog = log.New(transportLog{logger}, "", 0)
	done := make(chan error, 1)
	srv.TLSConfig = tlsConfig
	cleanupCtx, cleanupCancel := context.WithCancel(ctx)
	defer cleanupCancel()
	cleanupDone := make(chan struct{})
	go func() { defer close(cleanupDone); accountService.RunCleanup(cleanupCtx) }()
	signalsDone := make(chan struct{})
	go func() { defer close(signalsDone); signals.Run(cleanupCtx) }()
	defer func() { cleanupCancel(); <-cleanupDone; <-signalsDone }()
	go func() {
		if listener != nil {
			done <- srv.Serve(listener)
		} else if tlsConfig == nil {
			done <- srv.ListenAndServe()
		} else {
			done <- srv.ListenAndServeTLS("", "")
		}
	}()
	scheme := "https"
	if tlsConfig == nil {
		scheme = "http"
	}
	if cfg.SocketPath != "" {
		logger.Info("api starting", "address", cfg.ListenAddr, "transport", "nginx Unix socket")
	} else {
		logger.Info("api starting", "address", cfg.ListenAddr, "url", scheme+"://"+cfg.ListenAddr)
	}
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			_ = srv.Close()
			return err
		}
		err := <-done
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		logger.Info("api stopped")
		return nil
	}
}

func apiTLSConfig(cfg config.Config, certFile, keyFile string) (*tls.Config, error) {
	// Development uses loopback HTTP; the systemd Unix socket uses Nginx HTTPS.
	if cfg.Environment == "development" || cfg.SocketPath != "" {
		return nil, nil
	}
	if certFile == "" || keyFile == "" {
		return nil, errors.New("API_TLS_CERT_FILE and API_TLS_KEY_FILE are required outside development")
	}
	cert, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return nil, errors.New("API TLS certificate/key could not be loaded")
	}
	return &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{cert}}, nil
}

type transportLog struct{ logger *slog.Logger }

func (l transportLog) Write(message []byte) (int, error) {
	l.logger.Warn("http transport error")
	return len(message), nil
}
