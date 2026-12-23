package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata"

	"gopkg.in/yaml.v3"

	"github.com/misaka10843/autobgm/internal/anibt"
	"github.com/misaka10843/autobgm/internal/api"
	"github.com/misaka10843/autobgm/internal/bangumi"
	"github.com/misaka10843/autobgm/internal/config"
	"github.com/misaka10843/autobgm/internal/db"
	"github.com/misaka10843/autobgm/internal/notifier"
	"github.com/misaka10843/autobgm/internal/qbittorrent"
	"github.com/misaka10843/autobgm/internal/renamer"
	"github.com/misaka10843/autobgm/internal/rss"
	"github.com/misaka10843/autobgm/internal/scheduler"
)

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	})))

	defaultCfg := os.Getenv("AUTOBGM_CONFIG")
	if defaultCfg == "" {
		defaultCfg = "./config.yaml"
	}
	cfgPath := flag.String("config", defaultCfg, "path to config YAML file")
	healthcheck := flag.Bool("healthcheck", false, "run HTTP healthcheck against local server and exit")
	flag.Parse()

	if *healthcheck {
		if err := runHealthcheck(*cfgPath); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	if err := run(*cfgPath); err != nil {
		slog.Error("fatal error", "err", err)
		os.Exit(1)
	}
}

func runHealthcheck(cfgPath string) error {
	port := config.Default().Server.Port
	if data, err := os.ReadFile(cfgPath); err == nil {
		var partial struct {
			Server struct {
				Port int `yaml:"port"`
			} `yaml:"server"`
		}
		if err := yaml.Unmarshal(data, &partial); err == nil && partial.Server.Port > 0 {
			port = partial.Server.Port
		}
	}
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/healthz", port))
	if err != nil {
		return fmt.Errorf("healthcheck request failed: %w", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("healthcheck unexpected status: %d", resp.StatusCode)
	}
	return nil
}

func run(cfgPath string) error {
	store, err := config.LoadStore(cfgPath)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	cfg := store.Get()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	database, err := db.Open(ctx, cfg.Database.Path)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer database.Close()

	qb := qbittorrent.NewClient(func() config.QBittorrentConfig {
		return store.Get().QBittorrent
	})
	anibtClient := anibt.NewClient(
		func() config.AniBTConfig { return store.Get().AniBT },
		func() string { return store.Get().Mikan.Proxy },
	)
	bgm := bangumi.NewClient(
		func() config.BangumiConfig { return store.Get().Bangumi },
		func() config.MikanConfig { return store.Get().Mikan },
	)
	webhook := notifier.NewWebhookNotifier(store)
	rssSvc := rss.NewService(store, database, qb, bgm, webhook)
	renameSvc := renamer.NewService(store, database, qb, webhook)

	sched := scheduler.New(store, rssSvc.SyncAll, renameSvc.ProcessCompleted)
	if err := sched.Start(ctx); err != nil {
		return fmt.Errorf("start scheduler: %w", err)
	}
	defer sched.Stop()

	handler := api.NewServer(store, database, qb, anibtClient, bgm, rssSvc, webhook, sched)
	addr := fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port)
	srv := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		slog.Info("autobgm listening", "addr", addr, "config", cfgPath)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		slog.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
}
