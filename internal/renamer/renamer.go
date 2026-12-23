package renamer

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"text/template"
	"time"

	"github.com/misaka10843/autobgm/internal/config"
	"github.com/misaka10843/autobgm/internal/db"
	"github.com/misaka10843/autobgm/internal/model"
	"github.com/misaka10843/autobgm/internal/nfo"
	"github.com/misaka10843/autobgm/internal/notifier"
	"github.com/misaka10843/autobgm/internal/parser"
	"github.com/misaka10843/autobgm/internal/qbittorrent"
)

const RenamedTag = "autobgm:renamed"

type QBClient interface {
	ListTorrents(ctx context.Context, filter, category, tag string) ([]qbittorrent.TorrentInfo, error)
	ListFiles(ctx context.Context, hash string) ([]qbittorrent.TorrentFile, error)
	SetLocation(ctx context.Context, hash, location string) error
	RenameFile(ctx context.Context, hash, oldPath, newPath string) error
	AddTags(ctx context.Context, hash string, tags ...string) error
	DeleteTorrents(ctx context.Context, hashes []string, deleteFiles bool) error
}

type Service struct {
	store    *config.Store
	db       *db.DB
	qb       QBClient
	notifier *notifier.WebhookNotifier
}

func NewService(store *config.Store, database *db.DB, qb QBClient, n *notifier.WebhookNotifier) *Service {
	return &Service{
		store:    store,
		db:       database,
		qb:       qb,
		notifier: n,
	}
}

type TemplateData struct {
	Title   string
	Season  int
	Episode int
	EpStr   string
	Group   string
}

func (s *Service) ProcessCompleted(ctx context.Context) error {
	cfg := s.store.Get()
	torrents, err := s.qb.ListTorrents(ctx, "", cfg.QBittorrent.Category, "")
	if err != nil {
		return fmt.Errorf("list torrents: %w", err)
	}

	var firstErr error
	for _, t := range torrents {
		if t.State == "error" || t.State == "missingFiles" {
			rec, recErr := s.db.GetTorrentByHash(ctx, t.Hash)
			if recErr == nil && rec != nil && rec.Status != model.TorrentStatusFailed {
				msg := fmt.Sprintf("qBittorrent 下载异常 (%s)", t.State)
				_ = s.db.UpdateTorrentStatusByHash(ctx, t.Hash, model.TorrentStatusFailed, msg)
				_ = s.db.AddActivityLog(ctx, "error", t.Name, msg)
				_ = s.db.AddNotification(ctx, "error", "error", fmt.Sprintf("qBittorrent 下载异常：%s", t.Name), msg, rec.SubscriptionID)
				if s.notifier != nil {
					_ = s.notifier.Send(ctx, notifier.Payload{
						Event:   "error",
						Title:   t.Name,
						Message: msg,
					})
				}
			}
			continue
		}
		if t.Progress < 1.0 {
			if rec, recErr := s.db.GetTorrentByHash(ctx, t.Hash); recErr == nil && rec != nil && rec.Status == model.TorrentStatusFailed && strings.HasPrefix(rec.ErrorMsg, "qBittorrent 下载异常") {
				_ = s.db.UpdateTorrentStatusByHash(ctx, t.Hash, model.TorrentStatusDownloading, "")
			}
			continue
		}
		if hasTag(t.Tags, RenamedTag) || t.State == "moving" {
			continue
		}
		if err := s.processTorrent(ctx, cfg, t); err != nil {
			slog.Error("process torrent failed", "hash", t.Hash, "name", t.Name, "err", err)
			_ = s.db.UpdateTorrentStatusByHash(ctx, t.Hash, model.TorrentStatusFailed, err.Error())
			_ = s.db.AddActivityLog(ctx, "error", t.Name, fmt.Sprintf("重命名失败: %v", err))
			_ = s.db.AddNotification(ctx, "error", "error", fmt.Sprintf("完成整理失败：%s", t.Name), err.Error(), 0)
			if s.notifier != nil {
				_ = s.notifier.Send(ctx, notifier.Payload{
					Event:   "error",
					Title:   t.Name,
					Message: fmt.Sprintf("重命名失败: %v", err),
				})
			}
			if firstErr == nil {
				firstErr = err
			}
		}
	}
	return firstErr
}

func (s *Service) processTorrent(ctx context.Context, cfg config.Config, t qbittorrent.TorrentInfo) error {
	sub, err := s.resolveSubscription(ctx, t)
	if err != nil {
		return err
	}

	files, err := s.qb.ListFiles(ctx, t.Hash)
	if err != nil {
		return fmt.Errorf("list torrent files %s: %w", t.Hash, err)
	}
	if len(files) == 0 {
		return nil
	}

	animeFolder := formatAnimeFolder(sub.Title, sub.Year)
	localAnimeDir := filepath.Join(cfg.QBittorrent.LocalMediaPath, animeFolder)

	targetSeason := sub.Season + sub.SeasonOffset
	if targetSeason < 0 {
		targetSeason = 0
	}
	if sub.EpisodeType != model.EpisodeTypeMovie {
		for _, f := range files {
			if parser.IsVideoFile(f.Name) {
				p := parser.ParseRelease(filepath.Base(f.Name), sub.RenameRegex)
				if p.IsSpecial {
					targetSeason = 0
				}
				break
			}
		}
	}

	targetQBDir := joinRemotePath(cfg.QBittorrent.MediaPath, animeFolder)
	localSeasonDir := localAnimeDir
	if sub.EpisodeType != model.EpisodeTypeMovie {
		seasonDir := fmt.Sprintf("Season %d", targetSeason)
		if targetSeason == 0 {
			seasonDir = "Specials"
		}
		targetQBDir = joinRemotePath(targetQBDir, seasonDir)
		localSeasonDir = filepath.Join(localAnimeDir, seasonDir)
	}

	rec, _ := s.db.GetTorrentByHash(ctx, t.Hash)
	supersededChecked := false
	replaceSuperseded := func(epKey string, rev int) error {
		if supersededChecked || rev <= 1 || epKey == "" {
			return nil
		}
		supersededChecked = true
		lower, err := s.db.FindLowerRevisionTorrents(ctx, sub.ID, epKey, rev)
		if err != nil {
			return err
		}
		var oldHashes []string
		for _, old := range lower {
			if old.QBHash != "" && !strings.EqualFold(old.QBHash, t.Hash) {
				oldHashes = append(oldHashes, old.QBHash)
			}
		}
		if len(oldHashes) > 0 {
			if err := s.qb.DeleteTorrents(ctx, oldHashes, true); err != nil {
				return fmt.Errorf("delete superseded torrents %v: %w", oldHashes, err)
			}
			for _, old := range lower {
				if old.QBHash != "" && !strings.EqualFold(old.QBHash, t.Hash) {
					_ = s.db.UpdateTorrentStatusByHash(ctx, old.QBHash, model.TorrentStatusReplaced, fmt.Sprintf("replaced by v%d", rev))
				}
			}
			slog.Info("removed superseded revision torrent", "sub", sub.Title, "episode", epKey, "revision", rev, "deleted_hashes", oldHashes)
			_ = s.db.AddActivityLog(ctx, "upgrade", sub.Title, fmt.Sprintf("替换 %s 旧版本 (v%d)", epKey, rev))
		}
		return nil
	}

	// Remove lower-revision torrent/files before moving the upgrade torrent into the target folder.
	if rec != nil && rec.Revision > 1 && rec.EpisodeKey != "" {
		if err := replaceSuperseded(rec.EpisodeKey, rec.Revision); err != nil {
			return err
		}
	}

	if normalizePath(t.SavePath) != normalizePath(targetQBDir) {
		slog.Info("moving torrent", "hash", t.Hash, "from", t.SavePath, "to", targetQBDir)
		if err := s.qb.SetLocation(ctx, t.Hash, targetQBDir); err != nil {
			return fmt.Errorf("move torrent %s to %s: %w", t.Hash, targetQBDir, err)
		}
		s.waitMoveComplete(ctx, t.Hash, cfg.QBittorrent.Category)
	}

	if created, err := nfo.EnsureTVShowNFO(localAnimeDir, sub.BangumiID); err != nil {
		return fmt.Errorf("write tvshow.nfo: %w", err)
	} else if created {
		slog.Info("created tvshow.nfo", "title", sub.Title, "dir", localAnimeDir, "bangumi_id", sub.BangumiID)
		_ = s.db.AddActivityLog(ctx, "nfo", sub.Title, fmt.Sprintf("生成 tvshow.nfo (bangumiid=%d)", sub.BangumiID))
	}

	tmpl, err := compileTemplate(cfg.Rename.Template)
	if err != nil {
		return fmt.Errorf("compile rename template: %w", err)
	}

	allOK := true
	renamedCount := 0
	lastNewName := ""
	for _, f := range files {
		isVideo := parser.IsVideoFile(f.Name)
		isSub := cfg.Rename.IncludeSubtitles && parser.IsSubtitleFile(f.Name)
		if !isVideo && !isSub {
			continue
		}

		parsed := parser.ParseRelease(filepath.Base(f.Name), sub.RenameRegex)
		rev := parsed.Revision
		if rec != nil && rec.Revision > rev {
			rev = rec.Revision
		}
		epKey := ""
		if rec != nil && rec.EpisodeKey != "" {
			epKey = rec.EpisodeKey
		} else if parsed.EpisodeNum >= 0 {
			epKey = fmt.Sprintf("S%02dE%02d%s", targetSeason, parsed.EpisodeNum+sub.EpisodeOffset, parsed.EpisodeFrac)
		}
		if err := replaceSuperseded(epKey, rev); err != nil {
			return err
		}

		newName, err := buildTargetFilename(f.Name, sub, targetSeason, isSub, tmpl)
		if err != nil {
			allOK = false
			_ = s.db.AddActivityLog(ctx, "error", sub.Title, fmt.Sprintf("跳过 %s: %v", f.Name, err))
			continue
		}

		// Preserve torrent subfolder prefix if present; NoSubfolder puts files at root.
		oldDir := path.Dir(strings.ReplaceAll(f.Name, "\\", "/"))
		targetRel := newName
		if oldDir != "." && oldDir != "" {
			targetRel = oldDir + "/" + newName
		}

		if strings.ReplaceAll(f.Name, "\\", "/") == targetRel {
			renamedCount++
			lastNewName = newName
			continue
		}

		if err := s.qb.RenameFile(ctx, t.Hash, f.Name, targetRel); err != nil {
			if errors.Is(err, qbittorrent.ErrDestinationExists) && rev > 1 {
				_ = os.Remove(filepath.Join(localSeasonDir, newName))
				err = s.qb.RenameFile(ctx, t.Hash, f.Name, targetRel)
			}
			if errors.Is(err, qbittorrent.ErrDestinationExists) {
				slog.Warn("rename skipped, destination exists", "hash", t.Hash, "target", targetRel)
				_ = s.db.AddActivityLog(ctx, "skip", sub.Title, fmt.Sprintf("目标文件已存在: %s", targetRel))
				continue
			}
			if err != nil {
				return fmt.Errorf("rename %s -> %s: %w", f.Name, targetRel, err)
			}
		}
		renamedCount++
		lastNewName = newName
		slog.Info("renamed torrent file", "hash", t.Hash, "from", filepath.Base(f.Name), "to", newName)
		_ = s.db.AddActivityLog(ctx, "rename", sub.Title, fmt.Sprintf("%s -> %s", filepath.Base(f.Name), newName))
	}

	if allOK && renamedCount > 0 {
		if err := s.qb.AddTags(ctx, t.Hash, RenamedTag); err != nil {
			return fmt.Errorf("add renamed tag: %w", err)
		}
		_ = s.db.UpdateTorrentStatusByHash(ctx, t.Hash, model.TorrentStatusRenamed, "")
		if s.notifier != nil {
			_ = s.notifier.Send(ctx, notifier.Payload{
				Event:     "rename",
				Title:     sub.Title,
				Message:   fmt.Sprintf("已整理 %d 个文件 (%s)", renamedCount, lastNewName),
				Season:    targetSeason,
				Episode:   lastNewName,
				BangumiID: sub.BangumiID,
			})
		}
	}
	return nil
}

func (s *Service) waitMoveComplete(ctx context.Context, hash, category string) {
	for i := 0; i < 10; i++ {
		select {
		case <-ctx.Done():
			return
		case <-time.After(300 * time.Millisecond):
		}
		list, err := s.qb.ListTorrents(ctx, "", category, "")
		if err != nil {
			return
		}
		moving := false
		for _, item := range list {
			if strings.EqualFold(item.Hash, hash) && item.State == "moving" {
				moving = true
				break
			}
		}
		if !moving {
			return
		}
	}
}

func (s *Service) resolveSubscription(ctx context.Context, t qbittorrent.TorrentInfo) (*model.Subscription, error) {
	for _, tag := range strings.Split(t.Tags, ",") {
		tag = strings.TrimSpace(tag)
		if strings.HasPrefix(tag, "autobgm:sub:") {
			idStr := strings.TrimPrefix(tag, "autobgm:sub:")
			if id, err := strconv.ParseInt(idStr, 10, 64); err == nil {
				return s.db.GetSubscription(ctx, id)
			}
		}
	}
	rec, err := s.db.GetTorrentByHash(ctx, t.Hash)
	if err != nil {
		return nil, fmt.Errorf("no subscription linked to torrent %s: %w", t.Hash, err)
	}
	return s.db.GetSubscription(ctx, rec.SubscriptionID)
}

func buildTargetFilename(rawPath string, sub *model.Subscription, season int, isSub bool, tmpl *template.Template) (string, error) {
	base := filepath.Base(strings.ReplaceAll(rawPath, "\\", "/"))
	subLang, ext := parser.SubtitleSuffix(base)
	if ext == "" {
		ext = strings.ToLower(filepath.Ext(base))
	}
	suffix := ext
	if isSub && subLang != "" {
		suffix = "." + subLang + ext
	}

	if sub.EpisodeType == model.EpisodeTypeMovie {
		return formatAnimeFolder(sub.Title, sub.Year) + suffix, nil
	}

	parsed := parser.ParseRelease(base, sub.RenameRegex)
	if parsed.EpisodeNum < 0 {
		return "", fmt.Errorf("cannot parse episode from %q", base)
	}
	epNum := parsed.EpisodeNum + sub.EpisodeOffset
	if epNum < 0 {
		epNum = 0
	}
	epStr := parser.FormatEpisode(parsed.EpisodeNum, parsed.EpisodeFrac, sub.EpisodeOffset)

	var buf bytes.Buffer
	err := tmpl.Execute(&buf, TemplateData{
		Title:   parser.SanitizePathSegment(sub.Title),
		Season:  season,
		Episode: epNum,
		EpStr:   epStr,
		Group:   parsed.Group,
	})
	if err != nil {
		return "", fmt.Errorf("render filename template: %w", err)
	}
	stem := strings.TrimSpace(buf.String())
	if parsed.EpisodeFrac != "" && !strings.Contains(stem, parsed.EpisodeFrac) {
		stem += parsed.EpisodeFrac
	}
	stem = parser.SanitizePathSegment(stem)
	if stem == "" {
		return "", errors.New("rendered filename is empty")
	}
	return stem + suffix, nil
}

func compileTemplate(src string) (*template.Template, error) {
	if strings.TrimSpace(src) == "" {
		src = `S{{printf "%02d" .Season}}E{{printf "%02d" .Episode}}`
	}
	return template.New("rename").Option("missingkey=error").Parse(src)
}

func formatAnimeFolder(title, year string) string {
	clean := parser.SanitizePathSegment(title)
	year = strings.TrimSpace(year)
	if year != "" {
		return fmt.Sprintf("%s (%s)", clean, year)
	}
	return clean
}

func joinRemotePath(base string, parts ...string) string {
	useBackslash := strings.Contains(base, "\\") && !strings.Contains(base, "/")
	joined := strings.TrimRight(strings.ReplaceAll(base, "\\", "/"), "/")
	for _, p := range parts {
		p = strings.Trim(strings.ReplaceAll(p, "\\", "/"), "/")
		if p != "" {
			joined += "/" + p
		}
	}
	if useBackslash {
		return strings.ReplaceAll(joined, "/", "\\")
	}
	return joined
}

func normalizePath(p string) string {
	return strings.TrimRight(strings.ReplaceAll(strings.TrimSpace(p), "\\", "/"), "/")
}

func hasTag(tagsCSV, want string) bool {
	for _, t := range strings.Split(tagsCSV, ",") {
		if strings.TrimSpace(t) == want {
			return true
		}
	}
	return false
}
