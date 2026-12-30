package api

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"text/template"
	"time"

	"github.com/robfig/cron/v3"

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

var epKeyNumRe = regexp.MustCompile(`E(\d+)`)

func buildEpisodeProgress(localMediaPath string, sub model.Subscription, states []db.TorrentEpisodeState) *model.EpisodeProgress {
	downloaded := make(map[int]bool)
	downloading := make(map[int]bool)
	maxEp := 0

	scan := rss.ScanLocalEpisodes(
		localMediaPath,
		sub.Title,
		sub.Year,
		sub.Season,
		sub.SeasonOffset,
		sub.EpisodeType,
		sub.RenameRegex,
	)
	for _, ep := range scan.Episodes {
		if ep > 0 {
			downloaded[ep] = true
			if ep > maxEp {
				maxEp = ep
			}
		}
	}

	for _, st := range states {
		m := epKeyNumRe.FindStringSubmatch(st.EpisodeKey)
		if len(m) < 2 {
			continue
		}
		ep, err := strconv.Atoi(m[1])
		if err != nil || ep <= 0 {
			continue
		}
		if st.Status == model.TorrentStatusRenamed {
			downloaded[ep] = true
			delete(downloading, ep)
		} else if !downloaded[ep] {
			downloading[ep] = true
		}
		if ep > maxEp {
			maxEp = ep
		}
	}

	dlList := make([]int, 0, len(downloaded))
	for ep := range downloaded {
		dlList = append(dlList, ep)
	}
	sort.Ints(dlList)

	ingList := make([]int, 0, len(downloading))
	for ep := range downloading {
		ingList = append(ingList, ep)
	}
	sort.Ints(ingList)

	remaining := 0
	if sub.TotalEpisodes > 0 && sub.TotalEpisodes > len(dlList) {
		remaining = sub.TotalEpisodes - len(dlList)
	}

	return &model.EpisodeProgress{
		TotalEpisodes:       sub.TotalEpisodes,
		DownloadedEpisodes:  dlList,
		DownloadingEpisodes: ingList,
		DownloadedCount:     len(dlList),
		MaxEpisode:          maxEp,
		RemainingCount:      remaining,
	}
}

func (s *Server) handleListSubscriptions(w http.ResponseWriter, r *http.Request) {
	showDeleted := r.URL.Query().Get("deleted") == "1" || r.URL.Query().Get("deleted") == "true"
	var (
		list []model.Subscription
		err  error
	)
	if showDeleted {
		list, err = s.db.ListDeletedSubscriptions(r.Context())
	} else {
		list, err = s.db.ListSubscriptions(r.Context(), false)
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if list == nil {
		list = []model.Subscription{}
	}
	if !showDeleted && len(list) > 0 {
		if s.bgm != nil {
			var missing []int
			for i := range list {
				if list[i].TotalEpisodes == 0 && list[i].BangumiID > 0 && list[i].EpisodeType != model.EpisodeTypeMovie {
					missing = append(missing, i)
					if len(missing) >= 8 {
						break
					}
				}
			}
			if len(missing) > 0 {
				bgCtx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
				var wg sync.WaitGroup
				for _, idx := range missing {
					wg.Add(1)
					go func(i int) {
						defer wg.Done()
						subj, err := s.bgm.GetSubject(bgCtx, list[i].BangumiID)
						if err != nil || subj.TotalEpisodes <= 0 {
							return
						}
						list[i].TotalEpisodes = subj.TotalEpisodes
						_ = s.db.UpdateSubscriptionTotalEpisodes(bgCtx, list[i].ID, subj.TotalEpisodes)
					}(idx)
				}
				wg.Wait()
				cancel()
			}
		}

		epStates, _ := s.db.ListSubscriptionTorrentEpisodes(r.Context())
		localMediaPath := s.store.Get().QBittorrent.LocalMediaPath
		for i := range list {
			list[i].Progress = buildEpisodeProgress(localMediaPath, list[i], epStates[list[i].ID])
		}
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

func (s *Server) handleRestoreSubscription(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid subscription id")
		return
	}
	if err := s.db.RestoreSubscription(r.Context(), id); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "subscription not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleEmptySubscriptionTrash(w http.ResponseWriter, r *http.Request) {
	count, err := s.db.EmptySubscriptionTrash(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]int64{"deleted": count})
}

func (s *Server) handleDeleteSubscription(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid subscription id")
		return
	}
	permanent := r.URL.Query().Get("permanent") == "1" || r.URL.Query().Get("permanent") == "true"
	if permanent {
		err = s.db.PurgeSubscription(r.Context(), id)
	} else {
		err = s.db.DeleteSubscription(r.Context(), id)
	}
	if err != nil {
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

func (s *Server) handleListNotifications(w http.ResponseWriter, r *http.Request) {
	unreadOnly := r.URL.Query().Get("unread") == "true" || r.URL.Query().Get("unread") == "1"
	list, unreadCount, err := s.db.ListNotifications(r.Context(), unreadOnly, 100)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items":        list,
		"unread_count": unreadCount,
	})
}

func (s *Server) handleMarkNotificationRead(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "invalid notification id")
		return
	}
	if err := s.db.MarkNotificationRead(r.Context(), id); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "notification not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleMarkAllNotificationsRead(w http.ResponseWriter, r *http.Request) {
	if err := s.db.MarkAllNotificationsRead(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleDeleteNotification(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "invalid notification id")
		return
	}
	if err := s.db.DeleteNotification(r.Context(), id); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "notification not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleClearNotifications(w http.ResponseWriter, r *http.Request) {
	clearAll := r.URL.Query().Get("all") == "true" || r.URL.Query().Get("all") == "1"
	if err := s.db.ClearNotifications(r.Context(), clearAll); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleLibraryList(w http.ResponseWriter, r *http.Request) {
	dirPath := strings.TrimSpace(r.URL.Query().Get("path"))
	if dirPath == "" {
		dirPath = strings.TrimSpace(s.store.Get().QBittorrent.LocalMediaPath)
	}
	if dirPath == "" {
		writeError(w, http.StatusBadRequest, "local media path is not configured")
		return
	}
	folders, err := renamer.ListLibraryFolders(dirPath)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"path":    dirPath,
		"folders": folders,
	})
}

func (s *Server) handleLibraryDeleteFile(w http.ResponseWriter, r *http.Request) {
	filePath := strings.TrimSpace(r.URL.Query().Get("path"))
	if filePath == "" {
		writeError(w, http.StatusBadRequest, "path is required")
		return
	}
	err := renamer.DeleteLocalFile(filePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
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

func (s *Server) handlePreviewConfig(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RenameTemplate      string `json:"rename_template"`
		RSSCron             string `json:"rss_cron"`
		RenameCron          string `json:"rename_cron"`
		WebhookBodyTemplate string `json:"webhook_body_template"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	resp := struct {
		RenamePreview  string   `json:"rename_preview"`
		RenameError    string   `json:"rename_error"`
		RSSNextRuns    []string `json:"rss_next_runs"`
		RSSCronError   string   `json:"rss_cron_error"`
		RenameNextRuns []string `json:"rename_next_runs"`
		RenameCronErr  string   `json:"rename_cron_error"`
		WebhookPreview string   `json:"webhook_preview"`
		WebhookError   string   `json:"webhook_error"`
	}{
		RSSNextRuns:    []string{},
		RenameNextRuns: []string{},
	}

	renameSrc := strings.TrimSpace(req.RenameTemplate)
	if renameSrc == "" {
		renameSrc = `S{{printf "%02d" .Season}}E{{printf "%02d" .Episode}}`
	}
	if tmpl, err := template.New("rename").Option("missingkey=error").Parse(renameSrc); err != nil {
		resp.RenameError = err.Error()
	} else {
		var buf bytes.Buffer
		sample := renamer.TemplateData{
			Title:   "葬送的芙莉莲",
			Season:  1,
			Episode: 5,
			EpStr:   "05",
			Group:   "LoliHouse",
		}
		if err := tmpl.Execute(&buf, sample); err != nil {
			resp.RenameError = err.Error()
		} else {
			resp.RenamePreview = strings.TrimSpace(buf.String()) + ".mkv"
		}
	}

	resp.RSSNextRuns, resp.RSSCronError = previewCron(req.RSSCron)
	resp.RenameNextRuns, resp.RenameCronErr = previewCron(req.RenameCron)

	if bodySrc := strings.TrimSpace(req.WebhookBodyTemplate); bodySrc != "" {
		if tmpl, err := template.New("webhook").Option("missingkey=error").Parse(bodySrc); err != nil {
			resp.WebhookError = err.Error()
		} else {
			var buf bytes.Buffer
			sample := notifier.Payload{
				Event:     "rename",
				Title:     "葬送的芙莉莲",
				Message:   "已整理 1 个文件 (S01E05.mkv)",
				Season:    1,
				Episode:   "05",
				BangumiID: 400602,
				Timestamp: time.Now().Format(time.RFC3339),
			}
			if err := tmpl.Execute(&buf, sample); err != nil {
				resp.WebhookError = err.Error()
			} else {
				resp.WebhookPreview = buf.String()
			}
		}
	}

	writeJSON(w, http.StatusOK, resp)
}

func previewCron(expr string) ([]string, string) {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return []string{}, ""
	}
	sched, err := cron.ParseStandard(expr)
	if err != nil {
		return []string{}, err.Error()
	}
	runs := make([]string, 0, 3)
	t := time.Now()
	for i := 0; i < 3; i++ {
		t = sched.Next(t)
		runs = append(runs, t.Format("2006-01-02 15:04"))
	}
	return runs, ""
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
