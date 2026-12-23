package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/misaka10843/autobgm/internal/anibt"
	"github.com/misaka10843/autobgm/internal/bangumi"
	"github.com/misaka10843/autobgm/internal/config"
	"github.com/misaka10843/autobgm/internal/db"
	"github.com/misaka10843/autobgm/internal/model"
	"github.com/misaka10843/autobgm/internal/notifier"
	"github.com/misaka10843/autobgm/internal/renamer"
	"github.com/misaka10843/autobgm/internal/rss"
)

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	qbStatus := map[string]any{
		"connected": false,
		"error":     "",
	}
	if s.qb != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		if err := s.qb.Ping(ctx); err != nil {
			qbStatus["error"] = err.Error()
		} else {
			qbStatus["connected"] = true
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"qbittorrent": qbStatus,
	})
}

func (s *Server) handleListSubscriptions(w http.ResponseWriter, r *http.Request) {
	list, err := s.db.ListSubscriptions(r.Context(), false)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if list == nil {
		list = []model.Subscription{}
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleCreateSubscription(w http.ResponseWriter, r *http.Request) {
	sub := model.Subscription{AirWeekday: -1, SkipExisting: true}
	if err := decodeJSON(r, &sub); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	sub.RSSURL = strings.TrimSpace(sub.RSSURL)
	if sub.RSSURL == "" {
		writeError(w, http.StatusBadRequest, "rss_url is required")
		return
	}
	if s.rss != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		s.rss.ResolveSubscriptionMetadata(ctx, &sub)
		cancel()
	}
	if strings.TrimSpace(sub.Title) == "" {
		writeError(w, http.StatusBadRequest, "title is required")
		return
	}
	if err := s.db.CreateSubscription(r.Context(), &sub); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, sub)
}

func (s *Server) handleResolveSubscription(w http.ResponseWriter, r *http.Request) {
	sub := model.Subscription{AirWeekday: -1}
	if err := decodeJSON(r, &sub); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if s.rss != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		s.rss.ResolveSubscriptionMetadata(ctx, &sub)
		cancel()
	}
	writeJSON(w, http.StatusOK, sub)
}

func (s *Server) handleScanLocalEpisodes(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Title        string            `json:"title"`
		Year         string            `json:"year"`
		Season       int               `json:"season"`
		SeasonOffset int               `json:"season_offset"`
		EpisodeType  model.EpisodeType `json:"episode_type"`
		RenameRegex  string            `json:"rename_regex"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	scan := rss.ScanLocalEpisodes(
		s.store.Get().QBittorrent.LocalMediaPath,
		req.Title,
		req.Year,
		req.Season,
		req.SeasonOffset,
		req.EpisodeType,
		req.RenameRegex,
	)
	writeJSON(w, http.StatusOK, scan)
}

func (s *Server) handlePreviewRSS(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RSSURL      string `json:"rss_url"`
		RenameRegex string `json:"rename_regex"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(req.RSSURL) == "" {
		writeError(w, http.StatusBadRequest, "rss_url is required")
		return
	}
	items, err := s.rss.PreviewRSS(r.Context(), req.RSSURL, req.RenameRegex)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleUpdateSubscription(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid subscription id")
		return
	}
	var sub model.Subscription
	if err := decodeJSON(r, &sub); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	sub.ID = id
	if sub.EpisodeType == "" {
		sub.EpisodeType = model.EpisodeTypeSeries
	}
	if err := s.db.UpdateSubscription(r.Context(), &sub); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "subscription not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	updated, err := s.db.GetSubscription(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleDeleteSubscription(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid subscription id")
		return
	}
	if err := s.db.DeleteSubscription(r.Context(), id); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "subscription not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleSearchMikan(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		writeJSON(w, http.StatusOK, []rss.MikanSearchItem{})
		return
	}
	items, err := s.rss.SearchMikan(r.Context(), q)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	if items == nil {
		items = []rss.MikanSearchItem{}
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleSearchAniBT(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		writeJSON(w, http.StatusOK, []anibt.SearchItem{})
		return
	}
	limit := 10
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 25 {
			limit = n
		}
	}
	items, err := s.anibt.SearchBGM(r.Context(), q, limit)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleAniBTGroups(w http.ResponseWriter, r *http.Request) {
	rawID := strings.TrimSpace(r.URL.Query().Get("bgm_id"))
	bgmID, err := strconv.Atoi(rawID)
	if err != nil || bgmID <= 0 {
		writeError(w, http.StatusBadRequest, "valid bgm_id is required")
		return
	}
	groups, err := s.anibt.GetAnimeGroups(r.Context(), bgmID)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, groups)
}

func (s *Server) handleAniBTSeasons(w http.ResponseWriter, r *http.Request) {
	season := strings.TrimSpace(r.URL.Query().Get("season"))
	catalog, err := s.anibt.GetSeasonAnime(r.Context(), season)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, catalog)
}

func (s *Server) handleSearchBangumi(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		writeJSON(w, http.StatusOK, []bangumi.Subject{})
		return
	}
	items, err := s.bgm.SearchSubjects(r.Context(), q, 10)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	if items == nil {
		items = []bangumi.Subject{}
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleBangumiCalendar(w http.ResponseWriter, r *http.Request) {
	days, err := s.bgm.GetCalendar(r.Context())
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	if days == nil {
		days = []bangumi.CalendarDay{}
	}
	writeJSON(w, http.StatusOK, days)
}

func (s *Server) handleListTorrents(w http.ResponseWriter, r *http.Request) {
	list, err := s.db.ListTorrents(r.Context(), 200)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if list == nil {
		list = []model.TorrentRecord{}
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleListLogs(w http.ResponseWriter, r *http.Request) {
	list, err := s.db.ListActivityLogs(r.Context(), 200)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if list == nil {
		list = []model.ActivityLog{}
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleTasksStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.sched.Status())
}

func (s *Server) handleRunRSS(w http.ResponseWriter, r *http.Request) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		_ = s.sched.RunRSS(ctx)
	}()
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleRunRename(w http.ResponseWriter, r *http.Request) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		_ = s.sched.RunRename(ctx)
	}()
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleLibraryDryRun(w http.ResponseWriter, r *http.Request) {
	var req struct {
		FolderPath  string `json:"folder_path"`
		CustomRegex string `json:"custom_regex"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(req.FolderPath) == "" {
		writeError(w, http.StatusBadRequest, "folder_path is required")
		return
	}
	items, err := renamer.DryRunLocalLibrary(req.FolderPath, req.CustomRegex, s.store.Get().Rename.Template)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleLibraryRename(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Items []renamer.RenameMapping `json:"items"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	count, err := renamer.ApplyLocalRename(req.Items)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"renamed": count})
}

func (s *Server) handleGetConfig(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.store.Get())
}

func (s *Server) handleUpdateConfig(w http.ResponseWriter, r *http.Request) {
	var cfg config.Config
	if err := decodeJSON(r, &cfg); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	prev := s.store.Get()
	if err := s.store.Update(cfg); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if s.sched != nil {
		if err := s.sched.Reload(); err != nil {
			_ = s.store.Update(prev)
			_ = s.sched.Reload()
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	writeJSON(w, http.StatusOK, cfg)
}

func (s *Server) handleTestNotifier(w http.ResponseWriter, r *http.Request) {
	var cfg config.NotifierConfig
	if err := decodeJSON(r, &cfg); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	err := s.notifier.SendWithConfig(r.Context(), cfg, notifier.Payload{
		Event:     "test",
		Title:     "autobgm 测试通知",
		Message:   "Webhook 配置正常",
		Season:    1,
		Episode:   "01",
		BangumiID: 413741,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
