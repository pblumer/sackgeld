// Command sackgeld runs the Sackgeld HTTP server and its background workers.
//
//	sackgeld              start the server (default)
//	sackgeld serve        start the server
//	sackgeld healthcheck  exit 0 when the local server answers /healthz (container health checks)
//	sackgeld version      print the version
package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"
	_ "time/tzdata" // embedded time zone database (Europe/Zurich) for minimal images

	"github.com/pblumer/sackgeld/internal/app"
	"github.com/pblumer/sackgeld/internal/i18n"
	"github.com/pblumer/sackgeld/internal/platform/clock"
	"github.com/pblumer/sackgeld/internal/platform/config"
	"github.com/pblumer/sackgeld/internal/platform/db"
	"github.com/pblumer/sackgeld/internal/web"
	"github.com/pblumer/sackgeld/migrations"
	webassets "github.com/pblumer/sackgeld/web"
)

func main() {
	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	switch cmd {
	case "serve":
		if err := serve(); err != nil {
			fmt.Fprintln(os.Stderr, "sackgeld:", err)
			os.Exit(1)
		}
	case "healthcheck":
		os.Exit(healthcheck())
	case "version", "--version", "-v":
		fmt.Println("sackgeld", web.Version)
	default:
		fmt.Fprintln(os.Stderr, "usage: sackgeld [serve|healthcheck|version]")
		os.Exit(2)
	}
}

func newLogger(level string) *slog.Logger {
	var l slog.Level
	if err := l.UnmarshalText([]byte(level)); err != nil {
		l = slog.LevelInfo
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: l}))
}

func serve() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	log := newLogger(cfg.LogLevel)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := os.MkdirAll(cfg.DataDir+"/attachments", 0o700); err != nil {
		return fmt.Errorf("data dir: %w", err)
	}
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool, migrations.FS, log); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	all, err := db.LoadMigrations(migrations.FS)
	if err != nil {
		return err
	}
	want := all[len(all)-1].Version

	locales, err := fs.Sub(webassets.Locales, "locales")
	if err != nil {
		return err
	}
	texts, err := i18n.Load(locales)
	if err != nil {
		return err
	}
	svc, err := app.Services(cfg, pool, clock.System{}, log, texts)
	if err != nil {
		return err
	}
	srv, err := web.New(cfg, log, svc)
	if err != nil {
		return err
	}
	srv.Ready = func(ctx context.Context) error {
		v, err := db.SchemaVersion(ctx, pool)
		if err != nil {
			return err
		}
		if v != want {
			return fmt.Errorf("schema version %d, want %d", v, want)
		}
		return nil
	}

	httpSrv := &http.Server{
		Addr:              cfg.Listen,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    64 << 10,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}

	var wg sync.WaitGroup
	workerCtx, cancelWorkers := context.WithCancel(context.Background())
	wg.Add(1)
	go func() {
		defer wg.Done()
		app.Workers{S: svc, Limiter: srv.Limiter, Log: log, Interval: cfg.SchedulerInterval}.Run(workerCtx)
	}()

	errc := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", cfg.Listen, "base_url", cfg.Origin(), "version", web.Version, "env", cfg.Env, "demo", cfg.DemoMode)
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errc <- err
		}
		close(errc)
	}()

	select {
	case <-ctx.Done():
	case err := <-errc:
		if err != nil {
			cancelWorkers()
			wg.Wait()
			return err
		}
	}
	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	err = httpSrv.Shutdown(shutdownCtx)
	cancelWorkers()
	wg.Wait()
	log.Info("stopped")
	return err
}

// healthcheck queries the local /healthz endpoint (used by Docker HEALTHCHECK in
// a distroless image without curl).
func healthcheck() int {
	addr := os.Getenv("SACKGELD_LISTEN")
	if addr == "" {
		addr = ":8080"
	}
	if strings.HasPrefix(addr, ":") {
		addr = "127.0.0.1" + addr
	}
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://" + addr + "/healthz")
	if err != nil {
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}
