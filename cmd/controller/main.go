// Command controller runs the en-micro control plane: admin API, agent
// protocol, dataset imports, S3 exports and the DigitalOcean fleet manager.
//
// Configuration is by environment variables; see docs/deploy.md.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/fahrelop/en-micro/internal/api"
	"github.com/fahrelop/en-micro/internal/blob"
	"github.com/fahrelop/en-micro/internal/dataset"
	"github.com/fahrelop/en-micro/internal/export"
	"github.com/fahrelop/en-micro/internal/fleet"
	"github.com/fahrelop/en-micro/internal/store"
)

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("controller stopped", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	dbURL := os.Getenv("EM_DATABASE_URL")
	if dbURL == "" {
		return errors.New("EM_DATABASE_URL is required")
	}
	st, err := store.Open(ctx, dbURL)
	if err != nil {
		return err
	}
	defer st.Close()
	if u, p := os.Getenv("EM_ADMIN_USER"), os.Getenv("EM_ADMIN_PASSWORD"); u != "" && p != "" {
		if len(p) < 12 {
			return errors.New("EM_ADMIN_PASSWORD must be at least 12 characters")
		}
		if err := st.EnsureAdmin(ctx, u, p); err != nil {
			return err
		}
	}
	bs, err := blob.FromEnv(ctx)
	if err != nil {
		return err
	}
	dataDir := env("EM_DATA_DIR", "./data")
	agentBin := env("EM_AGENT_BINARY", "./bin/em-agent")
	agentSHA := fleet.AgentBinarySHA(agentBin)
	fl := fleet.New(fleet.Config{Store: st, PublicURL: os.Getenv("EM_PUBLIC_URL"), SecretKey: os.Getenv("EM_SECRET_KEY"),
		EnvToken: os.Getenv("EM_DO_TOKEN"), AgentSHA256: agentSHA, Log: log})
	srv := &api.Server{
		Store: st, Blob: bs, Fleet: fl, Log: log, BG: ctx,
		Importer:     dataset.NewImporter(st, bs, filepath.Join(dataDir, "tmp"), 2),
		Exporter:     &export.Exporter{Store: st, Blob: bs, TempDir: filepath.Join(dataDir, "tmp")},
		AdminAPIKey:  os.Getenv("EM_ADMIN_API_KEY"),
		AgentBinary:  agentBin,
		AgentSHA:     agentSHA,
		TrustProxy:   os.Getenv("EM_TRUST_PROXY") == "1",
		SecureCookie: os.Getenv("EM_SECURE_COOKIE") != "0",
		LensURL:      os.Getenv("EM_LENS_URL"),
		OAuth:        oauthFromEnv(),
	}
	if srv.AdminAllow, err = api.ParseCIDRs(os.Getenv("EM_ADMIN_ALLOW_CIDRS")); err != nil {
		return fmt.Errorf("EM_ADMIN_ALLOW_CIDRS: %w", err)
	}
	// Imports interrupted by a restart cannot resume: mark them failed.
	st.Pool.Exec(ctx, `UPDATE datasets SET status='failed', error='interrupted by controller restart' WHERE status='importing'`)
	st.Pool.Exec(ctx, `UPDATE exports SET status='failed', error='interrupted by controller restart' WHERE status='running'`)

	go func() {
		t := time.NewTicker(15 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if n, err := st.ExpireLeases(ctx); err != nil {
					log.Warn("expire leases", "err", err)
				} else if n > 0 {
					log.Info("expired leases returned to queue", "blocks", n)
				}
			}
		}
	}()
	go fl.Autoscale(ctx, time.Minute)

	// Public accounts: expired sessions and old usage rows.
	go func() {
		t := time.NewTicker(time.Hour)
		defer t.Stop()
		for {
			if err := st.PruneLens(ctx); err != nil && ctx.Err() == nil {
				log.Warn("prune lens sessions", "err", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()

	// Results retention: raw per-host results are the bulk of the database
	// (~12 M rows per full campaign). Counters and wp_inventory are kept.
	if days, _ := strconv.Atoi(env("EM_RESULTS_RETENTION_DAYS", "30")); days > 0 {
		go func() {
			t := time.NewTicker(time.Hour)
			defer t.Stop()
			for {
				n, err := st.PruneResults(ctx, time.Duration(days)*24*time.Hour)
				if err != nil && ctx.Err() == nil {
					log.Warn("prune results", "err", err)
				} else if n > 0 {
					log.Info("pruned old results", "rows", n, "retention_days", days)
				}
				select {
				case <-ctx.Done():
					return
				case <-t.C:
				}
			}
		}()
	}

	hs := &http.Server{Addr: env("EM_LISTEN", "127.0.0.1:8080"), Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 120 * time.Second}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		hs.Shutdown(sctx)
	}()
	log.Info("controller listening", "addr", hs.Addr, "version", api.Version)
	if err := hs.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// oauthFromEnv enables Google and GitHub sign-in on the public site when both
// the client id and secret are set (EM_GOOGLE_CLIENT_ID/SECRET,
// EM_GITHUB_CLIENT_ID/SECRET). They also need EM_LENS_URL for the callbacks.
func oauthFromEnv() map[string]*api.OAuthProvider {
	m := map[string]*api.OAuthProvider{}
	if id, sec := os.Getenv("EM_GOOGLE_CLIENT_ID"), os.Getenv("EM_GOOGLE_CLIENT_SECRET"); id != "" && sec != "" {
		m["google"] = api.GoogleProvider(id, sec)
	}
	if id, sec := os.Getenv("EM_GITHUB_CLIENT_ID"), os.Getenv("EM_GITHUB_CLIENT_SECRET"); id != "" && sec != "" {
		m["github"] = api.GitHubProvider(id, sec)
	}
	return m
}
