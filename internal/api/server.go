package api

import (
	"encoding/json"
	"io/fs"
	"log/slog"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/misaka10843/autobgm/internal/anibt"
	"github.com/misaka10843/autobgm/internal/bangumi"
	"github.com/misaka10843/autobgm/internal/config"
	"github.com/misaka10843/autobgm/internal/db"
	"github.com/misaka10843/autobgm/internal/notifier"
	"github.com/misaka10843/autobgm/internal/qbittorrent"
	"github.com/misaka10843/autobgm/internal/rss"
	"github.com/misaka10843/autobgm/internal/scheduler"
	"github.com/misaka10843/autobgm/web"
)

type Server struct {
	store    *config.Store
	db       *db.DB
	qb       *qbittorrent.Client
	anibt    *anibt.Client
	bgm      *bangumi.Client
	rss      *rss.Service
	notifier *notifier.WebhookNotifier
	sched    *scheduler.Scheduler
	handler  http.Handler
}

func NewServer(
	store *config.Store,
	database *db.DB,
	qb *qbittorrent.Client,
	anibtClient *anibt.Client,
	bgm *bangumi.Client,
	rssSvc *rss.Service,
	n *notifier.WebhookNotifier,
	sched *scheduler.Scheduler,
) *Server {
	s := &Server{
		store:    store,
		db:       database,
		qb:       qb,
		anibt:    anibtClient,
		bgm:      bgm,
		rss:      rssSvc,
		notifier: n,
		sched:    sched,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})
	mux.HandleFunc("GET /api/health", s.handleHealth)

	mux.HandleFunc("GET /api/subscriptions", s.handleListSubscriptions)
	mux.HandleFunc("POST /api/subscriptions", s.handleCreateSubscription)
	mux.HandleFunc("POST /api/subscriptions/resolve", s.handleResolveSubscription)
	mux.HandleFunc("POST /api/subscriptions/scan-local", s.handleScanLocalEpisodes)
	mux.HandleFunc("PUT /api/subscriptions/{id}", s.handleUpdateSubscription)
	mux.HandleFunc("POST /api/subscriptions/{id}/restore", s.handleRestoreSubscription)
	mux.HandleFunc("DELETE /api/subscriptions/trash", s.handleEmptySubscriptionTrash)
	mux.HandleFunc("DELETE /api/subscriptions/{id}", s.handleDeleteSubscription)

	mux.HandleFunc("POST /api/rss/preview", s.handlePreviewRSS)
	mux.HandleFunc("GET /api/mikan/search", s.handleSearchMikan)
	mux.HandleFunc("GET /api/anibt/search", s.handleSearchAniBT)
	mux.HandleFunc("GET /api/anibt/groups", s.handleAniBTGroups)
	mux.HandleFunc("GET /api/anibt/seasons", s.handleAniBTSeasons)
	mux.HandleFunc("GET /api/bangumi/search", s.handleSearchBangumi)
	mux.HandleFunc("GET /api/bangumi/calendar", s.handleBangumiCalendar)

	mux.HandleFunc("GET /api/torrents", s.handleListTorrents)
	mux.HandleFunc("GET /api/logs", s.handleListLogs)

	mux.HandleFunc("GET /api/notifications", s.handleListNotifications)
	mux.HandleFunc("POST /api/notifications/{id}/read", s.handleMarkNotificationRead)
	mux.HandleFunc("POST /api/notifications/read-all", s.handleMarkAllNotificationsRead)
	mux.HandleFunc("DELETE /api/notifications/{id}", s.handleDeleteNotification)
	mux.HandleFunc("DELETE /api/notifications", s.handleClearNotifications)

	mux.HandleFunc("GET /api/tasks/status", s.handleTasksStatus)
	mux.HandleFunc("POST /api/tasks/rss/run", s.handleRunRSS)
	mux.HandleFunc("POST /api/tasks/rename/run", s.handleRunRename)

	mux.HandleFunc("GET /api/library/list", s.handleLibraryList)
	mux.HandleFunc("POST /api/library/dry-run", s.handleLibraryDryRun)
	mux.HandleFunc("POST /api/library/rename", s.handleLibraryRename)
	mux.HandleFunc("DELETE /api/library/file", s.handleLibraryDeleteFile)

	mux.HandleFunc("GET /api/config", s.handleGetConfig)
	mux.HandleFunc("PUT /api/config", s.handleUpdateConfig)
	mux.HandleFunc("POST /api/config/preview", s.handlePreviewConfig)
	mux.HandleFunc("POST /api/notifier/test", s.handleTestNotifier)

	if distFS, err := fs.Sub(web.DistFS, "dist"); err == nil {
		mux.Handle("/", spaHandler(distFS))
	}

	s.handler = logMiddleware(mux)
	return s
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func logMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		dur := time.Since(start).Round(time.Millisecond)
		args := []any{
			"method", r.Method,
			"path", r.URL.Path,
			"status", sw.status,
			"duration", dur,
		}
		if r.URL.RawQuery != "" {
			args = append(args, "query", r.URL.RawQuery)
		}
		switch {
		case sw.status >= 500:
			slog.Error("api request", args...)
		case sw.status >= 400:
			slog.Warn("api request", args...)
		default:
			slog.Info("api request", args...)
		}
	})
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.handler.ServeHTTP(w, r)
}

func spaHandler(distFS fs.FS) http.Handler {
	fileServer := http.FileServer(http.FS(distFS))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeError(w, http.StatusNotFound, "not found")
			return
		}
		cleanPath := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if cleanPath == "" || cleanPath == "." {
			fileServer.ServeHTTP(w, r)
			return
		}
		if _, err := fs.Stat(distFS, cleanPath); err == nil {
			fileServer.ServeHTTP(w, r)
			return
		}
		index, err := fs.ReadFile(distFS, "index.html")
		if err != nil {
			writeError(w, http.StatusNotFound, "frontend not found")
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(index)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	slog.Warn("api error", "status", status, "error", msg)
	writeJSON(w, status, map[string]string{"error": msg})
}

func decodeJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 4<<20))
	return dec.Decode(dst)
}
