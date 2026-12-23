package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Server      ServerConfig      `yaml:"server" json:"server"`
	Database    DatabaseConfig    `yaml:"database" json:"database"`
	QBittorrent QBittorrentConfig `yaml:"qbittorrent" json:"qbittorrent"`
	Rename      RenameConfig      `yaml:"rename" json:"rename"`
	Mikan       MikanConfig       `yaml:"mikan" json:"mikan"`
	AniBT       AniBTConfig       `yaml:"anibt" json:"anibt"`
	Bangumi     BangumiConfig     `yaml:"bangumi" json:"bangumi"`
	Scheduler   SchedulerConfig   `yaml:"scheduler" json:"scheduler"`
	Notifier    NotifierConfig    `yaml:"notifier" json:"notifier"`
}

type ServerConfig struct {
	Host string `yaml:"host" json:"host"`
	Port int    `yaml:"port" json:"port"`
}

type DatabaseConfig struct {
	Path string `yaml:"path" json:"path"`
}

type QBittorrentConfig struct {
	Host           string `yaml:"host" json:"host"`
	Username       string `yaml:"username" json:"username"`
	Password       string `yaml:"password" json:"password"`
	Category       string `yaml:"category" json:"category"`
	DownloadPath   string `yaml:"download_path" json:"download_path"`
	MediaPath      string `yaml:"media_path" json:"media_path"`
	LocalMediaPath string `yaml:"local_media_path" json:"local_media_path"`
}

type RenameConfig struct {
	Template         string `yaml:"template" json:"template"`
	IncludeSubtitles bool   `yaml:"include_subtitles" json:"include_subtitles"`
}

type MikanConfig struct {
	Hosts []string `yaml:"hosts" json:"hosts"`
	Proxy string   `yaml:"proxy" json:"proxy"`
}

type AniBTConfig struct {
	BaseURL string `yaml:"base_url" json:"base_url"`
	Proxy   string `yaml:"proxy" json:"proxy"`
}

type BangumiConfig struct {
	BaseURL     string `yaml:"base_url" json:"base_url"`
	AccessToken string `yaml:"access_token" json:"access_token"`
}

type SchedulerConfig struct {
	RSSCron    string `yaml:"rss_cron" json:"rss_cron"`
	RenameCron string `yaml:"rename_cron" json:"rename_cron"`
	StaleDays  int    `yaml:"stale_days" json:"stale_days"`
}

type NotifierConfig struct {
	Enabled      bool              `yaml:"enabled" json:"enabled"`
	Method       string            `yaml:"method" json:"method"`
	URL          string            `yaml:"url" json:"url"`
	Headers      map[string]string `yaml:"headers" json:"headers"`
	BodyTemplate string            `yaml:"body_template" json:"body_template"`
	Events       []string          `yaml:"events" json:"events"`
}

func Default() Config {
	return Config{
		Server: ServerConfig{
			Host: "0.0.0.0",
			Port: 8080,
		},
		Database: DatabaseConfig{
			Path: "./data/autobgm.db",
		},
		QBittorrent: QBittorrentConfig{
			Host:           "http://127.0.0.1:8081",
			Username:       "admin",
			Password:       "adminadmin",
			Category:       "autobgm",
			DownloadPath:   "",
			MediaPath:      "/media/Anime",
			LocalMediaPath: "./media/Anime",
		},
		Rename: RenameConfig{
			Template:         `S{{printf "%02d" .Season}}E{{printf "%02d" .Episode}}`,
			IncludeSubtitles: true,
		},
		Mikan: MikanConfig{
			Hosts: []string{"https://mikanani.me", "https://mikanime.tv"},
		},
		AniBT: AniBTConfig{
			BaseURL: "https://anibt.net",
		},
		Bangumi: BangumiConfig{
			BaseURL: "https://api.bgm.tv",
		},
		Scheduler: SchedulerConfig{
			RSSCron:    "*/15 * * * *",
			RenameCron: "*/1 * * * *",
			StaleDays:  21,
		},
		Notifier: NotifierConfig{
			Method:       "POST",
			Headers:      map[string]string{"Content-Type": "application/json"},
			BodyTemplate: `{"event":"{{.Event}}","title":"{{.Title}}","message":"{{.Message}}"}`,
			Events:       []string{"download", "rename", "stale", "error"},
		},
	}
}

type Store struct {
	mu   sync.RWMutex
	path string
	cfg  Config
}

func LoadStore(path string) (*Store, error) {
	cfg := Default()
	data, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("read config %s: %w", path, err)
		}
		if err := writeFile(path, cfg); err != nil {
			return nil, err
		}
	} else if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse config %s: %w", path, err)
	}
	return &Store{path: path, cfg: cfg}, nil
}

func (s *Store) Get() Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg
}

func (s *Store) Update(cfg Config) error {
	if err := writeFile(s.path, cfg); err != nil {
		return err
	}
	s.mu.Lock()
	s.cfg = cfg
	s.mu.Unlock()
	return nil
}

func writeFile(path string, cfg Config) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}
	data, err := yaml.Marshal(&cfg)
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	tmp, err := os.CreateTemp(dir, "config-*.yaml.tmp")
	if err != nil {
		return fmt.Errorf("create temp config: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("write temp config %s: %w", tmpPath, err)
	}
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return fmt.Errorf("chmod temp config %s: %w", tmpPath, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp config %s: %w", tmpPath, err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("replace config %s: %w", path, err)
	}
	cleanup = false
	return nil
}
