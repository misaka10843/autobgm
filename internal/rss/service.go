package rss

import (
	"context"
	"fmt"
	"log/slog"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/mmcdole/gofeed"
	gofeedext "github.com/mmcdole/gofeed/extensions"

	"github.com/misaka10843/autobgm/internal/bangumi"
	"github.com/misaka10843/autobgm/internal/config"
	"github.com/misaka10843/autobgm/internal/db"
	"github.com/misaka10843/autobgm/internal/model"
	"github.com/misaka10843/autobgm/internal/notifier"
	"github.com/misaka10843/autobgm/internal/parser"
	"github.com/misaka10843/autobgm/internal/qbittorrent"
)

type PreviewItem struct {
	Title        string `json:"title"`
	GUID         string `json:"guid"`
	Season       int    `json:"season"`
	Episode      string `json:"episode"`
	EpisodeNum   int    `json:"episode_num"`
	Revision     int    `json:"revision"`
	IsCollection bool   `json:"is_collection"`
	PubDate      string `json:"pub_date"`
}

func episodeKey(season, epNum int, frac string) string {
	if epNum < 0 {
		return ""
	}
	return fmt.Sprintf("S%02dE%02d%s", season, epNum, frac)
}

func formatAnimeFolder(title, year string) string {
	clean := parser.SanitizePathSegment(title)
	year = strings.TrimSpace(year)
	if year != "" {
		return fmt.Sprintf("%s (%s)", clean, year)
	}
	return clean
}

func buildDirectSavePath(mediaPath string, sub model.Subscription, season int) string {
	useBackslash := strings.Contains(mediaPath, "\\") && !strings.Contains(mediaPath, "/")
	joined := strings.TrimRight(strings.ReplaceAll(mediaPath, "\\", "/"), "/")
	animeFolder := formatAnimeFolder(sub.Title, sub.Year)
	if animeFolder != "" {
		joined += "/" + animeFolder
	}
	if sub.EpisodeType != model.EpisodeTypeMovie {
		seasonDir := fmt.Sprintf("Season %d", season)
		if season == 0 {
			seasonDir = "Specials"
		}
		joined += "/" + seasonDir
	}
	if useBackslash {
		return strings.ReplaceAll(joined, "/", "\\")
	}
	return joined
}

type TorrentClient interface {
	CreateCategory(ctx context.Context, name, savePath string) error
	AddTorrent(ctx context.Context, opts qbittorrent.AddOptions) (string, error)
}

type Service struct {
	store    *config.Store
	db       *db.DB
	qb       TorrentClient
	bgm      *bangumi.Client
	notifier *notifier.WebhookNotifier
}

func NewService(store *config.Store, database *db.DB, qb TorrentClient, bgm *bangumi.Client, n *notifier.WebhookNotifier) *Service {
	return &Service{
		store:    store,
		db:       database,
		qb:       qb,
		bgm:      bgm,
		notifier: n,
	}
}

func (s *Service) ResolveSubscriptionMetadata(ctx context.Context, sub *model.Subscription) {
	if sub.BangumiID == 0 {
		if id := ExtractBangumiIDFromRSS(sub.RSSURL); id > 0 {
			sub.BangumiID = id
		}
	}
	if sub.MikanID == "" {
		sub.MikanID = ExtractMikanIDFromRSS(sub.RSSURL)
	}
	mikanCfg := s.store.Get().Mikan
	if sub.MikanID != "" && (sub.BangumiID == 0 || sub.Title == "" || sub.PosterURL == "" || sub.Year == "" || sub.TotalEpisodes == 0) {
		host := "https://mikanani.me"
		if len(mikanCfg.Hosts) > 0 {
			host = mikanCfg.Hosts[0]
		}
		if detail, err := s.bgm.ParseMikanBangumiPage(ctx, host, sub.MikanID); err != nil {
			slog.Warn("resolve mikan bangumi page failed", "mikan_id", sub.MikanID, "host", host, "err", err)
		} else {
			if sub.Title == "" && detail.Title != "" {
				sub.Title = detail.Title
			}
			if sub.PosterURL == "" && detail.PosterURL != "" {
				sub.PosterURL = detail.PosterURL
			}
			if sub.BangumiID == 0 && detail.BangumiID > 0 {
				sub.BangumiID = detail.BangumiID
			}
			if sub.Year == "" && detail.Year != "" {
				sub.Year = detail.Year
			}
			if sub.AirWeekday < 0 && detail.AirWeekday >= 0 {
				sub.AirWeekday = detail.AirWeekday
			}
			if sub.TotalEpisodes == 0 && detail.TotalEpisodes > 0 {
				sub.TotalEpisodes = detail.TotalEpisodes
			}
		}
	}

	if sub.BangumiID > 0 && (sub.Year == "" || sub.Title == "" || sub.PosterURL == "" || sub.AirWeekday < 0 || sub.TotalEpisodes == 0) {
		if subj, err := s.bgm.GetSubject(ctx, sub.BangumiID); err != nil {
			slog.Warn("resolve bangumi subject failed", "bangumi_id", sub.BangumiID, "err", err)
		} else {
			if sub.Title == "" {
				sub.Title = bangumi.DisplayTitle(*subj)
			}
			if sub.Year == "" && subj.Year != "" {
				sub.Year = subj.Year
			}
			if sub.PosterURL == "" && subj.PosterURL != "" {
				sub.PosterURL = subj.PosterURL
			}
			if sub.AirWeekday < 0 && subj.AirWeekday >= 0 {
				sub.AirWeekday = subj.AirWeekday
			}
			if sub.TotalEpisodes == 0 && subj.TotalEpisodes > 0 {
				sub.TotalEpisodes = subj.TotalEpisodes
			}
		}
	} else if sub.BangumiID == 0 && sub.Title != "" {
		if subjects, err := s.bgm.SearchSubjects(ctx, sub.Title, 3); err != nil {
			slog.Warn("resolve bangumi search failed", "title", sub.Title, "err", err)
		} else if len(subjects) > 0 {
			sub.BangumiID = subjects[0].ID
			if sub.Year == "" && subjects[0].Year != "" {
				sub.Year = subjects[0].Year
			}
			if sub.PosterURL == "" && subjects[0].PosterURL != "" {
				sub.PosterURL = subjects[0].PosterURL
			}
			if sub.AirWeekday < 0 && subjects[0].AirWeekday >= 0 {
				sub.AirWeekday = subjects[0].AirWeekday
			}
			if sub.TotalEpisodes == 0 && subjects[0].TotalEpisodes > 0 {
				sub.TotalEpisodes = subjects[0].TotalEpisodes
			}
		}
	}
	slog.Info("resolved subscription metadata",
		"title", sub.Title,
		"year", sub.Year,
		"mikan_id", sub.MikanID,
		"bangumi_id", sub.BangumiID,
		"air_weekday", sub.AirWeekday,
	)
}

func (s *Service) PreviewRSS(ctx context.Context, rssURL, renameRegex string) ([]PreviewItem, error) {
	cfg := s.store.Get()
	data, _, err := fetchMikan(ctx, cfg.Mikan, rssURL)
	if err != nil {
		slog.Warn("preview rss fetch failed", "url", rssURL, "err", err)
		return nil, err
	}
	feed, err := gofeed.NewParser().ParseString(string(data))
	if err != nil {
		slog.Warn("preview rss parse failed", "url", rssURL, "err", err)
		return nil, fmt.Errorf("parse rss %s: %w", rssURL, err)
	}
	items := make([]PreviewItem, 0, len(feed.Items))
	for _, item := range feed.Items {
		title := strings.TrimSpace(item.Title)
		guid := strings.TrimSpace(item.GUID)
		if guid == "" {
			guid = strings.TrimSpace(item.Link)
		}
		parsed := parseRSSItem(item, renameRegex)
		items = append(items, PreviewItem{
			Title:        title,
			GUID:         guid,
			Season:       parsed.Season,
			Episode:      parsed.Episode,
			EpisodeNum:   parsed.EpisodeNum,
			Revision:     parsed.Revision,
			IsCollection: parsed.IsCollection,
			PubDate:      strings.TrimSpace(item.Published),
		})
	}
	slog.Info("previewed rss feed", "url", rssURL, "items", len(items))
	return items, nil
}

func (s *Service) SyncAll(ctx context.Context) error {
	subs, err := s.db.ListSubscriptions(ctx, true)
	if err != nil {
		return err
	}
	if len(subs) == 0 {
		return nil
	}

	qbCfg := s.store.Get().QBittorrent
	if qbCfg.Category != "" {
		catPath := strings.TrimSpace(qbCfg.DownloadPath)
		if catPath == "" {
			catPath = qbCfg.MediaPath
		}
		if err := s.qb.CreateCategory(ctx, qbCfg.Category, catPath); err != nil {
			return fmt.Errorf("ensure qb category %s: %w", qbCfg.Category, err)
		}
	}

	slog.Info("rss sync starting", "subscriptions", len(subs))
	var firstErr error
	for _, sub := range subs {
		if err := s.syncSubscription(ctx, sub); err != nil {
			slog.Error("rss sync failed", "sub_id", sub.ID, "title", sub.Title, "err", err)
			_ = s.db.AddActivityLog(ctx, "error", sub.Title, fmt.Sprintf("RSS 同步失败: %v", err))
			_ = s.db.AddNotification(ctx, "error", "error", fmt.Sprintf("RSS 同步失败：%s", sub.Title), err.Error(), sub.ID)
			if s.notifier != nil {
				_ = s.notifier.Send(ctx, notifier.Payload{
					Event:     "error",
					Title:     sub.Title,
					Message:   fmt.Sprintf("RSS 同步失败: %v", err),
					BangumiID: sub.BangumiID,
				})
			}
			if firstErr == nil {
				firstErr = err
			}
		}
	}
	slog.Info("rss sync finished", "has_error", firstErr != nil)
	return firstErr
}

func (s *Service) syncSubscription(ctx context.Context, sub model.Subscription) error {
	cfg := s.store.Get()
	data, _, err := fetchMikan(ctx, cfg.Mikan, sub.RSSURL)
	if err != nil {
		return err
	}

	feed, err := gofeed.NewParser().ParseString(string(data))
	if err != nil {
		return fmt.Errorf("parse rss %s: %w", sub.RSSURL, err)
	}

	var includeRe, excludeRe *regexp.Regexp
	if strings.TrimSpace(sub.FilterRegex) != "" {
		includeRe, err = regexp.Compile("(?i)" + sub.FilterRegex)
		if err != nil {
			return fmt.Errorf("compile filter_regex %q: %w", sub.FilterRegex, err)
		}
	}
	if strings.TrimSpace(sub.ExcludeRegex) != "" {
		excludeRe, err = regexp.Compile("(?i)" + sub.ExcludeRegex)
		if err != nil {
			return fmt.Errorf("compile exclude_regex %q: %w", sub.ExcludeRegex, err)
		}
	}

	client, err := httpClientWithProxy(cfg.Mikan.Proxy, 20*time.Second)
	if err != nil {
		return err
	}

	var localEpSet map[int]bool
	if sub.SkipExisting && cfg.QBittorrent.LocalMediaPath != "" {
		scan := ScanLocalEpisodes(
			cfg.QBittorrent.LocalMediaPath,
			sub.Title,
			sub.Year,
			sub.Season,
			sub.SeasonOffset,
			sub.EpisodeType,
			sub.RenameRegex,
		)
		if len(scan.Episodes) > 0 {
			localEpSet = make(map[int]bool, len(scan.Episodes))
			for _, ep := range scan.Episodes {
				localEpSet[ep] = true
			}
		}
	}

	var latestPubAt time.Time
	for _, item := range feed.Items {
		var pub time.Time
		if item.PublishedParsed != nil {
			pub = *item.PublishedParsed
		} else if item.UpdatedParsed != nil {
			pub = *item.UpdatedParsed
		}
		if !pub.IsZero() && pub.After(latestPubAt) {
			latestPubAt = pub
		}
	}
	lastItemAt := sub.LastItemAt
	feedStatusChanged := false
	if !latestPubAt.IsZero() && (lastItemAt == nil || latestPubAt.After(*lastItemAt)) {
		t := latestPubAt.UTC()
		lastItemAt = &t
		feedStatusChanged = true
	}
	staleNotifiedAt := sub.StaleNotifiedAt
	if staleDays := cfg.Scheduler.StaleDays; staleDays > 0 && sub.Enabled {
		refTime := sub.CreatedAt
		if lastItemAt != nil {
			refTime = *lastItemAt
		}
		if !refTime.IsZero() {
			cutoff := time.Now().UTC().AddDate(0, 0, -staleDays)
			if refTime.Before(cutoff) {
				if staleNotifiedAt == nil {
					days := int(time.Since(refTime).Hours() / 24)
					msg := fmt.Sprintf("订阅源已超过 %d 天未更新（最近更新: %s），可能已完结或停更", days, refTime.Local().Format("2006-01-02"))
					_ = s.db.AddNotification(ctx, "warning", "stale", fmt.Sprintf("源疑似停更：%s", sub.Title), msg, sub.ID)
					_ = s.db.AddActivityLog(ctx, "stale", sub.Title, msg)
					if s.notifier != nil {
						_ = s.notifier.Send(ctx, notifier.Payload{
							Event:     "stale",
							Title:     sub.Title,
							Message:   msg,
							BangumiID: sub.BangumiID,
						})
					}
					now := time.Now().UTC()
					staleNotifiedAt = &now
					feedStatusChanged = true
				}
			} else if staleNotifiedAt != nil {
				staleNotifiedAt = nil
				feedStatusChanged = true
			}
		}
	}
	if feedStatusChanged {
		if err := s.db.UpdateSubscriptionFeedStatus(ctx, sub.ID, lastItemAt, staleNotifiedAt); err != nil {
			slog.Warn("update subscription feed status failed", "sub_id", sub.ID, "err", err)
		}
	}

	if sub.TotalEpisodes == 0 && sub.BangumiID > 0 && s.bgm != nil {
		if subj, err := s.bgm.GetSubject(ctx, sub.BangumiID); err == nil && subj.TotalEpisodes > 0 {
			sub.TotalEpisodes = subj.TotalEpisodes
			if err := s.db.UpdateSubscriptionTotalEpisodes(ctx, sub.ID, subj.TotalEpisodes); err != nil {
				slog.Warn("update subscription total episodes failed", "sub_id", sub.ID, "err", err)
			}
		}
	}

	subTag := "autobgm:sub:" + strconv.FormatInt(sub.ID, 10)
	for _, item := range feed.Items {
		guid := strings.TrimSpace(item.GUID)
		if guid == "" {
			guid = strings.TrimSpace(item.Link)
		}
		if guid == "" {
			continue
		}

		exists, err := s.db.TorrentExists(ctx, guid)
		if err != nil {
			return err
		}
		if exists {
			continue
		}

		title := strings.TrimSpace(item.Title)
		if includeRe != nil && !includeRe.MatchString(title) {
			continue
		}
		if excludeRe != nil && excludeRe.MatchString(title) {
			continue
		}

		parsed := parseRSSItem(item, sub.RenameRegex)
		if parsed.IsCollection {
			slog.Info("skipped collection release", "sub", sub.Title, "title", title)
			continue
		}

		effectiveSeason := sub.Season + sub.SeasonOffset
		if effectiveSeason < 0 {
			effectiveSeason = 0
		}
		if parsed.IsSpecial {
			effectiveSeason = 0
		}
		effectiveEp := parsed.EpisodeNum + sub.EpisodeOffset
		rev := parsed.Revision
		if rev <= 0 {
			rev = 1
		}
		epKey := ""
		isUpgrade := false
		if parsed.EpisodeNum >= 0 {
			epKey = episodeKey(effectiveSeason, effectiveEp, parsed.EpisodeFrac)
			maxRev, err := s.db.MaxTorrentRevision(ctx, sub.ID, epKey)
			if err != nil {
				return err
			}
			if maxRev >= rev {
				continue
			}
			isUpgrade = rev > 1 && maxRev > 0
			if !isUpgrade {
				if sub.StartEpisode > 0 && effectiveEp <= sub.StartEpisode {
					continue
				}
				if localEpSet != nil && localEpSet[effectiveEp] && rev <= 1 {
					continue
				}
			}
		}

		torrentURL := extractTorrentURL(item)
		if torrentURL == "" {
			continue
		}

		savePath := strings.TrimSpace(cfg.QBittorrent.DownloadPath)
		if savePath == "" {
			savePath = buildDirectSavePath(cfg.QBittorrent.MediaPath, sub, effectiveSeason)
		}

		opts := qbittorrent.AddOptions{
			SavePath: savePath,
			Category: cfg.QBittorrent.Category,
			Tags:     []string{subTag},
		}
		if strings.HasPrefix(torrentURL, "magnet:") {
			opts.TorrentURL = torrentURL
		} else {
			raw, err := doGet(ctx, client, torrentURL)
			if err != nil {
				_ = s.db.AddActivityLog(ctx, "error", sub.Title, fmt.Sprintf("下载种子失败 (%s): %v", title, err))
				continue
			}
			opts.TorrentBytes = raw
		}

		qbHash, err := s.qb.AddTorrent(ctx, opts)
		rec := &model.TorrentRecord{
			GUID:           guid,
			SubscriptionID: sub.ID,
			Title:          title,
			TorrentURL:     torrentURL,
			QBHash:         qbHash,
			EpisodeKey:     epKey,
			Revision:       rev,
			Status:         model.TorrentStatusDownloading,
		}
		if err != nil {
			rec.Status = model.TorrentStatusFailed
			rec.ErrorMsg = err.Error()
			slog.Error("push torrent to qbittorrent failed", "sub", sub.Title, "torrent", title, "err", err)
			_ = s.db.UpsertTorrent(ctx, rec)
			_ = s.db.AddActivityLog(ctx, "error", sub.Title, fmt.Sprintf("推送 qBittorrent 失败 (%s): %v", title, err))
			_ = s.db.AddNotification(ctx, "error", "error", fmt.Sprintf("推送 qBittorrent 失败：%s", sub.Title), fmt.Sprintf("%s: %v", title, err), sub.ID)
			continue
		}

		if err := s.db.UpsertTorrent(ctx, rec); err != nil {
			return err
		}
		if isUpgrade {
			slog.Info("pushing revision upgrade", "sub", sub.Title, "episode", epKey, "revision", rev, "hash", qbHash)
			_ = s.db.AddActivityLog(ctx, "upgrade", sub.Title, fmt.Sprintf("%s v%d: %s", epKey, rev, title))
		} else {
			slog.Info("pushed torrent to qbittorrent", "sub", sub.Title, "torrent", title, "hash", qbHash)
			_ = s.db.AddActivityLog(ctx, "push", sub.Title, title)
		}
		if s.notifier != nil {
			_ = s.notifier.Send(ctx, notifier.Payload{
				Event:     "download",
				Title:     sub.Title,
				Message:   title,
				Season:    sub.Season,
				BangumiID: sub.BangumiID,
			})
		}
	}
	return nil
}

func parseRSSItem(item *gofeed.Item, renameRegex string) parser.ParsedRelease {
	parsed := parser.ParseRelease(strings.TrimSpace(item.Title), renameRegex)
	anibtExt, ok := item.Extensions["anibt"]
	if !ok {
		return parsed
	}
	epKey := firstExtValue(anibtExt, "episodeKey")
	if strings.EqualFold(epKey, "BATCH") || strings.ContainsAny(epKey, "-~～") {
		parsed.IsCollection = true
	}
	if !parsed.IsCollection {
		if epStr := firstExtValue(anibtExt, "episode"); epStr != "" {
			if n, err := strconv.Atoi(epStr); err == nil && n >= 0 {
				parsed.EpisodeNum = n
				parsed.Episode = parser.FormatEpisode(n, "", 0)
			}
		}
	}
	if verStr := strings.ToLower(strings.TrimPrefix(firstExtValue(anibtExt, "version"), "v")); verStr != "" {
		if v, err := strconv.Atoi(verStr); err == nil && v >= 2 {
			parsed.Revision = v
		}
	}
	if parsed.Resolution == "" {
		if resStr := firstExtValue(anibtExt, "resolution"); resStr != "" {
			parsed.Resolution = resStr
		}
	}
	return parsed
}

func firstExtValue(ns map[string][]gofeedext.Extension, key string) string {
	vals := ns[key]
	if len(vals) == 0 {
		return ""
	}
	return strings.TrimSpace(vals[0].Value)
}

func extractTorrentURL(item *gofeed.Item) string {
	for _, enc := range item.Enclosures {
		if enc.Type == "application/x-bittorrent" || strings.HasSuffix(strings.ToLower(enc.URL), ".torrent") || strings.HasPrefix(enc.URL, "magnet:") {
			return enc.URL
		}
	}
	if strings.HasPrefix(item.Link, "magnet:") || strings.HasSuffix(strings.ToLower(item.Link), ".torrent") {
		return item.Link
	}
	if anibtExt, ok := item.Extensions["anibt"]; ok {
		if u := firstExtValue(anibtExt, "torrentUrl"); u != "" {
			return u
		}
	}
	return ""
}
