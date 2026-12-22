package api

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"path"
	"strings"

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
	bgm *bangumi.Client,
	rssSvc *rss.Service,
	n *notifier.WebhookNotifier,
	sched *scheduler.Scheduler,
) *Server {
	s := &Server{
		store:    store,
		db:       database,
		qb:       qb,
		bgm:      bgm,
		rss:      rssSvc,
		notifier: n,
		sched:    sched,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.handleHealth)

	mux.HandleFunc("GET /api/subscriptions", s.handleListSubscriptions)
	mux.HandleFunc("POST /api/subscriptions", s.handleCreateSubscription)
	mux.HandleFunc("POST /api/subscriptions/resolve", s.handleResolveSubscription)
	mux.HandleFunc("POST /api/subscriptions/scan-local", s.handleScanLocalEpisodes)
	mux.HandleFunc("PUT /api/subscriptions/{id}", s.handleUpdateSubscription)
	mux.HandleFunc("DELETE /api/subscriptions/{id}", s.handleDeleteSubscription)

	mux.HandleFunc("POST /api/rss/preview", s.handlePreviewRSS)
	mux.HandleFunc("GET /api/mikan/search", s.handleSearchMikan)
	mux.HandleFunc("GET /api/bangumi/search", s.handleSearchBangumi)
	mux.HandleFunc("GET /api/bangumi/calendar", s.handleBangumiCalendar)

	mux.HandleFunc("GET /api/torrents", s.handleListTorrents)
	mux.HandleFunc("GET /api/logs", s.handleListLogs)

	mux.HandleFunc("GET /api/tasks/status", s.handleTasksStatus)
	mux.HandleFunc("POST /api/tasks/rss/run", s.handleRunRSS)
	mux.HandleFunc("POST /api/tasks/rename/run", s.handleRunRename)

	mux.HandleFunc("POST /api/library/dry-run", s.handleLibraryDryRun)
	mux.HandleFunc("POST /api/library/rename", s.handleLibraryRename)

	mux.HandleFunc("GET /api/config", s.handleGetConfig)
	mux.HandleFunc("PUT /api/config", s.handleUpdateConfig)
	mux.HandleFunc("POST /api/notifier/test", s.handleTestNotifier)

	if distFS, err := fs.Sub(web.DistFS, "dist"); err == nil {
		mux.Handle("/", spaHandler(distFS))
	}

	s.handler = mux
	return s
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
	writeJSON(w, status, map[string]string{"error": msg})
}

func decodeJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 4<<20))
	return dec.Decode(dst)
}
