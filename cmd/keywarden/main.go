package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/rejisterjack/keywarden/internal/config"
	"github.com/rejisterjack/keywarden/internal/fixture"
	"github.com/rejisterjack/keywarden/internal/httpapi"
	"github.com/rejisterjack/keywarden/internal/limit"
	"github.com/rejisterjack/keywarden/internal/logging"
	"github.com/rejisterjack/keywarden/internal/proxy"
	"github.com/rejisterjack/keywarden/internal/redact"
	"github.com/rejisterjack/keywarden/internal/seed"
	"github.com/rejisterjack/keywarden/internal/store"
	"github.com/rejisterjack/keywarden/internal/upstream"
	"github.com/rejisterjack/keywarden/internal/vault"
	"github.com/rejisterjack/keywarden/internal/version"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "serve":
		err = serve()
	case "ready":
		err = checkReady()
	case "seed":
		err = runSeed()
	case "task":
		err = task(os.Args[2:])
	case "org":
		err = orgCmd(os.Args[2:])
	case "policy":
		err = policyCmd(os.Args[2:])
	case "audit":
		err = auditCmd(os.Args[2:])
	case "version", "-v", "--version":
		fmt.Println(version.Version)
		return
	case "-h", "--help", "help":
		usage()
		return
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, safeError(err))
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `Keywarden is a least-privilege proxy for agent tool calls.

Usage:
  keywarden serve
  keywarden ready
  keywarden seed (fictional single-tenant demo only)
  keywarden task create --agent <id> [--ttl 15m] [--tool <id>]
  keywarden task revoke <task-id>
  keywarden org create --slug <slug> --name <name> [--label admin]
  keywarden org token --org <id> [--label admin]
  keywarden policy apply <file|->
  keywarden audit verify
  keywarden version

serve and seed read KEYWARDEN_DATABASE_URL, KEYWARDEN_ADMIN_TOKEN, and KEYWARDEN_VAULT_KEY.
The other commands call KEYWARDEN_URL (default http://127.0.0.1:8080) with KEYWARDEN_ADMIN_TOKEN.
org create requires the process admin token. org token accepts that token or an org kwa_… token.
`)
}

func serve() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	log := logging.New(os.Stdout)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	st, err := openStore(ctx, cfg)
	if err != nil {
		return err
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		return err
	}
	if err := st.CheckStoredSecrets(ctx); err != nil {
		return err
	}
	if cfg.Seed {
		if err := seed.Run(ctx, st, seed.Options{OrdersDSN: cfg.OrdersDSN, FixtureURL: cfg.FixtureURL}); err != nil {
			return err
		}
	}
	n, err := st.InterruptInFlight(ctx)
	if err != nil {
		return err
	}
	if n > 0 {
		log.Info("expired in-flight calls from a previous process", "count", n)
	}
	api := &httpapi.Server{
		Store:   st,
		Proxy:   &proxy.Proxy{Store: st, Up: &upstream.Dispatcher{AllowStdio: cfg.AllowStdio && !cfg.Demo}},
		Cfg:     cfg,
		Log:     log,
		Limit:   limit.New(cfg.MCPRate, cfg.MCPBurst),
		Fixture: fixture.Handler(),
	}
	return listen(ctx, cfg, api, log)
}

func listen(ctx context.Context, cfg config.Config, api *httpapi.Server, log *slog.Logger) error {
	ln, err := net.Listen("tcp", cfg.HTTPAddr)
	if err != nil {
		return err
	}
	srv := &http.Server{
		Handler:           api.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      12 * time.Minute, // longest approval wait is 10 minutes, plus the upstream call
		IdleTimeout:       2 * time.Minute,
		BaseContext: func(net.Listener) context.Context {
			return ctx
		},
	}
	errCh := make(chan error, 1)
	go func() {
		err := srv.Serve(ln)
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}
		errCh <- nil
	}()
	log.Info("listening", "addr", cfg.HTTPAddr, "demo", cfg.Demo)
	select {
	case <-ctx.Done():
		shut, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := srv.Shutdown(shut); err != nil {
			_ = srv.Close()
			return err
		}
		return <-errCh
	case err := <-errCh:
		return err
	}
}

func runSeed() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if err := cfg.ValidateSeed(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	st, err := openStore(ctx, cfg)
	if err != nil {
		return err
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		return err
	}
	if err := st.CheckStoredSecrets(ctx); err != nil {
		return err
	}
	return seed.Run(ctx, st, seed.Options{OrdersDSN: cfg.OrdersDSN, FixtureURL: cfg.FixtureURL})
}

func openStore(ctx context.Context, cfg config.Config) (*store.Store, error) {
	v, err := vault.New(cfg.VaultKey)
	if err != nil {
		return nil, err
	}
	return store.Open(ctx, store.Options{
		DatabaseURL:  cfg.DatabaseURL,
		Vault:        v,
		Demo:         cfg.Demo,
		AllowStdio:   cfg.AllowStdio && !cfg.Demo,
		FixtureURL:   cfg.FixtureURL,
		OrdersDSN:    cfg.OrdersDSN,
		SingleTenant: cfg.SingleTenant,
	})
}

func safeError(err error) string {
	msg := err.Error()
	for _, key := range []string{"KEYWARDEN_DATABASE_URL", "KEYWARDEN_ORDERS_DSN", "KEYWARDEN_ADMIN_TOKEN", "KEYWARDEN_VAULT_KEY"} {
		if v := os.Getenv(key); v != "" {
			msg = strings.ReplaceAll(msg, v, "[redacted]")
		}
	}
	return redact.String(msg)
}

// checkReady lets the shell-free image run its own readiness probe.
func checkReady() error {
	addr := os.Getenv("KEYWARDEN_HTTP_ADDR")
	if addr == "" {
		port := os.Getenv("PORT")
		if port == "" {
			port = "8080"
		}
		addr = ":" + port
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	if host == "" || host == "0.0.0.0" {
		host = "127.0.0.1"
	}
	if host == "::" {
		host = "::1"
	}
	client := &http.Client{Timeout: 3 * time.Second, CheckRedirect: noRedirect}
	resp, err := client.Get("http://" + net.JoinHostPort(host, port) + "/readyz")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("proxy is not ready (%d)", resp.StatusCode)
	}
	return nil
}
