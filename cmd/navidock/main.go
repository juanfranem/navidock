// Command navidock runs the NaviDock homelab dashboard.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/juanfranem/navidock/internal/server"
	"github.com/juanfranem/navidock/web"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Getenv, os.Stderr)
	stop()
	os.Exit(code)
}

// run is main without process globals, so it can be tested.
func run(ctx context.Context, args []string, getenv func(string) string, stderr io.Writer) int {
	defaultAddr := ":8080"
	if v := getenv("NAVIDOCK_ADDR"); v != "" {
		defaultAddr = v
	}
	fs := flag.NewFlagSet("navidock", flag.ContinueOnError)
	fs.SetOutput(stderr)
	addr := fs.String("addr", defaultAddr, "listen address (env NAVIDOCK_ADDR)")
	healthcheck := fs.Bool("healthcheck", false, "check that the local server is healthy and exit")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	if *healthcheck {
		if err := server.CheckHealth(ctx, server.HealthBaseURL(*addr)); err != nil {
			_, _ = fmt.Fprintln(stderr, "unhealthy:", err)
			return 1
		}
		return 0
	}

	log := slog.New(slog.NewTextHandler(stderr, nil))
	if err := serve(ctx, *addr, log); err != nil {
		log.Error("server stopped", "err", err)
		return 1
	}
	return 0
}

func serve(ctx context.Context, addr string, log *slog.Logger) error {
	srv := &http.Server{
		Handler:           server.New(server.Options{Version: version, Static: web.FS()}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", addr)
	if err != nil {
		return err
	}
	log.Info("navidock listening", "addr", ln.Addr().String(), "version", version)

	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return err
	}
	if err := <-errc; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
