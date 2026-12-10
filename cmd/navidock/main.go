// Command navidock runs the NaviDock homelab dashboard.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"syscall"
	"time"

	"github.com/juanfranem/navidock/internal/auth"
	"github.com/juanfranem/navidock/internal/background"
	"github.com/juanfranem/navidock/internal/config"
	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/builtin"
	"github.com/juanfranem/navidock/internal/plugin"
	"github.com/juanfranem/navidock/internal/savedsecret"
	"github.com/juanfranem/navidock/internal/secrets"
	"github.com/juanfranem/navidock/internal/server"
	"github.com/juanfranem/navidock/web"
)

// version is set at build time with -ldflags "-X main.version=...":
// "X.Y.Z[-pre]" for a release, "dev-<sha>" or a commit SHA otherwise
// (ADR 0051).
var version = "dev"

// stdout receives -version's output; a variable so tests can capture it.
var stdout io.Writer = os.Stdout

// writeTimeout bounds writing one response. The slowest handler, a card
// action, must answer within it (see TestActionFitsWriteTimeout).
const writeTimeout = 60 * time.Second

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Getenv, os.Stderr)
	stop()
	os.Exit(code)
}

// flags holds the parsed command-line settings.
type flags struct {
	addr, dataDir, allowedHosts, authHeader, trustedProxies *string
	checkPlugin                                             *string
	healthcheck, resetAuth, secureCookies, noPlugins        *bool
	printVersion                                            *bool
	oidc                                                    oidcFlags
}

// newFlagSet declares every command-line flag, with defaults from the
// NAVIDOCK_* variables. docs/user/configuration.md must name each one
// (TestConfigurationDocsCoverFlagsAndVariables).
func newFlagSet(getenv func(string) string, stderr io.Writer) (*flag.FlagSet, flags) {
	defaultAddr := ":8080"
	if v := getenv("NAVIDOCK_ADDR"); v != "" {
		defaultAddr = v
	}
	fs := flag.NewFlagSet("navidock", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var f flags
	f.addr = fs.String("addr", defaultAddr, "listen address (env NAVIDOCK_ADDR)")
	defaultData := "./data"
	if v := getenv("NAVIDOCK_DATA_DIR"); v != "" {
		defaultData = v
	}
	f.dataDir = fs.String("data", defaultData, "data directory holding config.json (env NAVIDOCK_DATA_DIR)")
	f.allowedHosts = fs.String("allowed-hosts", getenv("NAVIDOCK_ALLOWED_HOSTS"),
		"comma-separated host names allowed besides localhost and IP addresses (env NAVIDOCK_ALLOWED_HOSTS)")
	f.healthcheck = fs.Bool("healthcheck", false, "check that the local server is healthy and exit")
	f.resetAuth = fs.Bool("reset-auth", false, "turn login off (users are kept, everyone is signed out) and exit; run it while the server is stopped")
	f.authHeader = fs.String("auth-header", getenv("NAVIDOCK_AUTH_HEADER"),
		"header a trusted reverse proxy uses to pass the signed-in user, e.g. Remote-User; needs -trusted-proxies (env NAVIDOCK_AUTH_HEADER)")
	f.trustedProxies = fs.String("trusted-proxies", getenv("NAVIDOCK_TRUSTED_PROXIES"),
		"comma-separated IPs/CIDRs of reverse proxies whose X-Forwarded-* and auth header are believed (env NAVIDOCK_TRUSTED_PROXIES)")
	f.secureCookies = fs.Bool("secure-cookies", getenv("NAVIDOCK_SECURE_COOKIES") == "true",
		"mark the session cookie Secure even over plain http, e.g. behind a TLS proxy (env NAVIDOCK_SECURE_COOKIES=true)")
	f.noPlugins = fs.Bool("no-plugins", getenv("NAVIDOCK_NO_PLUGINS") == "1",
		"start without loading installed plugins, to recover from a bad one (env NAVIDOCK_NO_PLUGINS=1)")
	f.checkPlugin = fs.String("check-plugin", "",
		"check a navidock-plugin.json file as an install would, offline, print its problems and exit")
	f.printVersion = fs.Bool("version", false, "print the version and exit")
	f.oidc = addOIDCFlags(fs, getenv)
	return fs, f
}

// run is main without process globals, so it can be tested.
func run(ctx context.Context, args []string, getenv func(string) string, stderr io.Writer) int {
	fs, f := newFlagSet(getenv, stderr)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *f.printVersion {
		if _, err := fmt.Fprintln(stdout, version); err != nil {
			return 1
		}
		return 0
	}
	// Check mode when the flag is given at all: an empty value (an unset
	// shell variable) is a read error, never a server start.
	checking := false
	fs.Visit(func(fl *flag.Flag) { checking = checking || fl.Name == "check-plugin" })
	if checking {
		return checkPlugin(*f.checkPlugin, *f.authHeader, stdout, stderr)
	}
	addr, dataDir, allowedHosts, authHeader := f.addr, f.dataDir, f.allowedHosts, f.authHeader
	healthcheck, resetAuth, secureCookies, noPlugins := f.healthcheck, f.resetAuth, f.secureCookies, f.noPlugins
	trustedProxies, oidcF := f.trustedProxies, f.oidc
	proxies, err := server.ParseTrustedProxies(*trustedProxies)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 2
	}
	if *authHeader != "" && len(proxies) == 0 {
		_, _ = fmt.Fprintln(stderr, "-auth-header needs -trusted-proxies: the header must only be believed from your reverse proxy")
		return 2
	}
	oidcCfg, err := oidcConfig(oidcF, getenv)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 2
	}

	if *healthcheck {
		if err := server.CheckHealth(ctx, server.HealthBaseURL(*addr)); err != nil {
			_, _ = fmt.Fprintln(stderr, "unhealthy:", err)
			return 1
		}
		return 0
	}

	if *resetAuth {
		existed, err := auth.ResetAuth(*dataDir)
		switch {
		case err != nil:
			_, _ = fmt.Fprintln(stderr, "reset-auth failed:", err)
			return 1
		case existed:
			_, _ = fmt.Fprintln(stderr, "login turned off; users kept, all sessions ended")
		default:
			_, _ = fmt.Fprintln(stderr, "login was not set up; nothing to reset")
		}
		return 0
	}

	log := slog.New(slog.NewTextHandler(stderr, nil))
	authSvc, err := auth.Load(*dataDir, auth.Options{})
	if err != nil {
		log.Error("cannot load auth state", "data", *dataDir, "err", err)
		return 1
	}
	integrations, plugins, err := loadIntegrations(*dataDir, *noPlugins, *authHeader, log)
	if err != nil {
		log.Error("bad built-in integration", "err", err)
		return 1
	}
	store, err := config.Load(*dataDir, config.WithIntegrations(integrations), config.WithBuiltinIDs(plugins.Expect.BuiltinIDs))
	if err != nil {
		log.Error("cannot load config", "data", *dataDir, "err", err)
		return 1
	}
	secretStore, err := openSecrets(*dataDir, store)
	if err != nil {
		log.Error("cannot load connection secrets", "data", *dataDir, "err", err)
		return 1
	}
	bgStore, err := background.Open(*dataDir)
	if err != nil {
		log.Error("cannot open background picture", "data", *dataDir, "err", err)
		return 1
	}
	opts := server.Options{
		Version:        version,
		Static:         web.FS(),
		Config:         store,
		AllowedHosts:   server.ParseAllowedHosts(*allowedHosts),
		Auth:           authSvc,
		SecureCookies:  *secureCookies,
		AuthHeader:     *authHeader,
		TrustedProxies: proxies,
		OIDC:           newOIDC(oidcCfg),
		Integrations:   integrations,
		Plugins:        &server.PluginOptions{Store: plugins, GitHub: plugin.GitHub{UserAgent: "NaviDock/" + version}},
		Values:         integration.NewFetcher(integrations, integration.FetcherOptions{UserAgent: "NaviDock/" + version, Secrets: savedsecret.Source{Store: secretStore}}),
		Secrets:        secretStore,
		Background:     bgStore,
	}
	if err := serve(ctx, *addr, server.New(opts), log); err != nil {
		log.Error("server stopped", "err", err)
		return 1
	}
	return 0
}

// openSecrets loads the connection secrets and drops those of connections
// the stored document no longer has (ADR 0023 Decision 3).
func openSecrets(dataDir string, store *config.Store) (*secrets.Store, error) {
	s, err := secrets.Open(filepath.Join(dataDir, secrets.FileName))
	if err != nil {
		return nil, err
	}
	body, _ := store.Get()
	var doc config.Document
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, err
	}
	keep := make(map[string]bool, len(doc.Connections))
	for _, c := range doc.Connections {
		keep[c.ID] = true
	}
	return s, s.Retain(keep)
}

// loadIntegrations builds the catalog: the built-ins plus, unless
// noPlugins, the installed plugins (ADR 0021 Decision 3). A plugin that
// fails to load is logged and reported in the catalog (its cards show
// plugin_error), never fatal; nothing in the plugins dir is written. It
// also returns the plugin store, which installs and removes plugins later
// with the same built-ins and runtimes. The error is for a bad built-in.
// authHeader, the header this host trusts from its proxy, is one a plugin
// may not set.
func loadIntegrations(dataDir string, noPlugins bool, authHeader string, log *slog.Logger) (*integration.Catalog, *plugin.Store, error) {
	builtins := builtin.All()
	reg, err := integration.NewRegistry(builtins...)
	if err != nil {
		return nil, nil, err
	}
	ids := make([]string, 0, len(builtins))
	for _, m := range reg.Manifests() {
		ids = append(ids, m.ID)
	}
	store := &plugin.Store{
		DataDir: dataDir,
		Expect: plugin.Expect{
			HostVersion: version,
			BuiltinIDs:  ids,
			Runtimes:    map[string]plugin.Runtime{plugin.RuntimeDeclarative: plugin.Declarative{DeniedHeaders: nonEmpty(authHeader)}},
		},
		Builtins: builtins,
		NoLoad:   noPlugins,
	}
	cat := integration.NewCatalog(reg)
	if noPlugins {
		log.Info("installed plugins not loaded (-no-plugins)")
		return cat, store, nil
	}
	plugins, broken, err := plugin.LoadInstalled(dataDir, store.Expect)
	if err != nil {
		log.Error("cannot read the installed plugins; starting without them", "err", err)
		return cat, store, nil
	}
	for _, id := range slices.Sorted(maps.Keys(broken)) {
		log.Warn("plugin not loaded", "id", id, "code", broken[id])
	}
	withPlugins, err := integration.NewRegistryWithPlugins(builtins, plugins)
	if err != nil {
		log.Error("cannot add the installed plugins; starting without them", "err", err)
		return cat, store, nil
	}
	cat.SwapBroken(withPlugins, broken)
	return cat, store, nil
}

func serve(ctx context.Context, addr string, handler http.Handler, log *slog.Logger) error {
	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      writeTimeout,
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

// nonEmpty is s as a one-item list, or nil when it is empty.
func nonEmpty(s string) []string {
	if s == "" {
		return nil
	}
	return []string{s}
}
