package renamer

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/misaka10843/autobgm/internal/config"
	"github.com/misaka10843/autobgm/internal/db"
	"github.com/misaka10843/autobgm/internal/model"
	"github.com/misaka10843/autobgm/internal/qbittorrent"
)

type mockQB struct {
	torrents []qbittorrent.TorrentInfo
	files    map[string][]qbittorrent.TorrentFile
	moved    map[string]string
	renamed  map[string][][2]string
	tags     map[string][]string
	deleted  []string
}

func (m *mockQB) ListTorrents(_ context.Context, filter, _, _ string) ([]qbittorrent.TorrentInfo, error) {
	return m.torrents, nil
}

func (m *mockQB) ListFiles(_ context.Context, hash string) ([]qbittorrent.TorrentFile, error) {
	return m.files[hash], nil
}

func (m *mockQB) SetLocation(_ context.Context, hash, location string) error {
	m.moved[hash] = location
	for i := range m.torrents {
		if m.torrents[i].Hash == hash {
			m.torrents[i].SavePath = location
			m.torrents[i].State = "stalledUP"
		}
	}
	return nil
}

func (m *mockQB) RenameFile(_ context.Context, hash, oldPath, newPath string) error {
	m.renamed[hash] = append(m.renamed[hash], [2]string{oldPath, newPath})
	return nil
}

func (m *mockQB) AddTags(_ context.Context, hash string, tags ...string) error {
	m.tags[hash] = append(m.tags[hash], tags...)
	for i := range m.torrents {
		if m.torrents[i].Hash == hash {
			existing := strings.TrimSpace(m.torrents[i].Tags)
			all := append([]string{existing}, tags...)
			m.torrents[i].Tags = strings.Join(all, ", ")
		}
	}
	return nil
}

func (m *mockQB) DeleteTorrents(_ context.Context, hashes []string, deleteFiles bool) error {
	if deleteFiles {
		m.deleted = append(m.deleted, hashes...)
	}
	return nil
}

func TestProcessCompletedMovesRenamesWritesNFOAndTags(t *testing.T) {
	ctx := context.Background()
	localMedia := t.TempDir()

	store, err := config.LoadStore(filepath.Join(t.TempDir(), "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	cfg := store.Get()
	cfg.QBittorrent.Category = "autobgm"
	cfg.QBittorrent.MediaPath = "/media/Anime"
	cfg.QBittorrent.LocalMediaPath = localMedia
	if err := store.Update(cfg); err != nil {
		t.Fatal(err)
	}

	database, err := db.Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	sub := &model.Subscription{
		Title:     "16bit的感动",
		Year:      "2023",
		Season:    1,
		BangumiID: 413741,
		RSSURL:    "https://example.com/rss",
		Enabled:   true,
	}
	if err := database.CreateSubscription(ctx, sub); err != nil {
		t.Fatal(err)
	}
	if err := database.UpsertTorrent(ctx, &model.TorrentRecord{
		GUID:           "guid-1",
		SubscriptionID: sub.ID,
		Title:          "ep1",
		TorrentURL:     "https://example.com/1.torrent",
		QBHash:         "abc123",
		Status:         model.TorrentStatusDownloading,
	}); err != nil {
		t.Fatal(err)
	}

	qb := &mockQB{
		torrents: []qbittorrent.TorrentInfo{
			{
				Hash:     "abc123",
				Name:     "[ANi] 16bit - 01 [1080P].mp4",
				SavePath: "/downloads/autobgm",
				State:    "stalledUP",
				Progress: 1.0,
				Category: "autobgm",
				Tags:     fmt.Sprintf("autobgm:sub:%d", sub.ID),
			},
		},
		files: map[string][]qbittorrent.TorrentFile{
			"abc123": {
				{Index: 0, Name: "[ANi] 16bit - 01 [1080P].mp4", Progress: 1.0},
				{Index: 1, Name: "[ANi] 16bit - 01 [1080P].sc.ass", Progress: 1.0},
			},
		},
		moved:   map[string]string{},
		renamed: map[string][][2]string{},
		tags:    map[string][]string{},
	}

	svc := NewService(store, database, qb, nil)
	if err := svc.ProcessCompleted(ctx); err != nil {
		t.Fatalf("ProcessCompleted error: %v", err)
	}

	wantLoc := "/media/Anime/16bit的感动 (2023)/Season 1"
	if qb.moved["abc123"] != wantLoc {
		t.Fatalf("expected move to %q, got %q", wantLoc, qb.moved["abc123"])
	}

	renames := qb.renamed["abc123"]
	if len(renames) != 2 {
		t.Fatalf("expected 2 renames, got %v", renames)
	}
	if renames[0][1] != "S01E01.mp4" || renames[1][1] != "S01E01.zh-Hans.ass" {
		t.Fatalf("unexpected renames: %v", renames)
	}

	nfoPath := filepath.Join(localMedia, "16bit的感动 (2023)", "tvshow.nfo")
	raw, err := os.ReadFile(nfoPath)
	if err != nil {
		t.Fatalf("expected tvshow.nfo created: %v", err)
	}
	if !strings.Contains(string(raw), "<bangumiid>413741</bangumiid>") {
		t.Fatalf("tvshow.nfo missing bangumiid: %s", string(raw))
	}

	if len(qb.tags["abc123"]) != 1 || qb.tags["abc123"][0] != RenamedTag {
		t.Fatalf("expected tag %s, got %v", RenamedTag, qb.tags["abc123"])
	}

	rec, err := database.GetTorrentByHash(ctx, "abc123")
	if err != nil || rec.Status != model.TorrentStatusRenamed {
		t.Fatalf("expected torrent status renamed, got %+v err=%v", rec, err)
	}

	// Second pass must skip because autobgm:renamed tag is present.
	if err := svc.ProcessCompleted(ctx); err != nil {
		t.Fatalf("second ProcessCompleted error: %v", err)
	}
	if len(qb.renamed["abc123"]) != 2 {
		t.Fatalf("expected idempotent skip on second pass")
	}
}

func TestDryRunAndApplyLocalLibrary(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Sample (2024)")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f1 := filepath.Join(dir, "[ANi] Sample - 01 [1080P].mp4")
	f2 := filepath.Join(dir, "[ANi] Sample - 01 [1080P].sc.ass")
	nfoFile := filepath.Join(dir, "tvshow.nfo")
	for _, f := range []string{f1, f2, nfoFile} {
		if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	items, err := DryRunLocalLibrary(dir, "auto", "")
	if err != nil {
		t.Fatalf("DryRunLocalLibrary error: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("expected 2 items, got %d: %+v", len(items), items)
	}

	mappings := make([]RenameMapping, 0, len(items))
	for _, it := range items {
		mappings = append(mappings, RenameMapping{FullPath: it.FullPath, TargetPath: it.TargetPath})
	}
	n, err := ApplyLocalRename(mappings)
	if err != nil {
		t.Fatalf("ApplyLocalRename error: %v", err)
	}
	if n != 2 {
		t.Fatalf("expected 2 renamed, got %d", n)
	}
	if _, err := os.Stat(filepath.Join(dir, "Season 1", "S01E01.mp4")); err != nil {
		t.Fatalf("expected moved video: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "Season 1", "S01E01.zh-Hans.ass")); err != nil {
		t.Fatalf("expected moved subtitle: %v", err)
	}
}

func TestProcessCompletedRevisionUpgrade(t *testing.T) {
	ctx := context.Background()
	localMedia := t.TempDir()

	store, err := config.LoadStore(filepath.Join(t.TempDir(), "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	cfg := store.Get()
	cfg.QBittorrent.Category = "autobgm"
	cfg.QBittorrent.MediaPath = "/media/Anime"
	cfg.QBittorrent.LocalMediaPath = localMedia
	if err := store.Update(cfg); err != nil {
		t.Fatal(err)
	}

	database, err := db.Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	sub := &model.Subscription{
		Title:     "UpgradeTest",
		Year:      "2025",
		Season:    1,
		BangumiID: 12345,
		RSSURL:    "https://example.com/rss",
		Enabled:   true,
	}
	if err := database.CreateSubscription(ctx, sub); err != nil {
		t.Fatal(err)
	}
	if err := database.UpsertTorrent(ctx, &model.TorrentRecord{
		GUID:           "ep1-v1",
		SubscriptionID: sub.ID,
		Title:          "[ANi] UpgradeTest - 01 [1080P].mp4",
		TorrentURL:     "https://example.com/1.torrent",
		QBHash:         "oldhash",
		EpisodeKey:     "S01E01",
		Revision:       1,
		Status:         model.TorrentStatusRenamed,
	}); err != nil {
		t.Fatal(err)
	}
	if err := database.UpsertTorrent(ctx, &model.TorrentRecord{
		GUID:           "ep1-v2",
		SubscriptionID: sub.ID,
		Title:          "[ANi] UpgradeTest - 01v2 [1080P].mp4",
		TorrentURL:     "https://example.com/1v2.torrent",
		QBHash:         "newhash",
		EpisodeKey:     "S01E01",
		Revision:       2,
		Status:         model.TorrentStatusDownloading,
	}); err != nil {
		t.Fatal(err)
	}

	qb := &mockQB{
		torrents: []qbittorrent.TorrentInfo{
			{
				Hash:     "newhash",
				Name:     "[ANi] UpgradeTest - 01v2 [1080P].mp4",
				SavePath: "/downloads/autobgm",
				State:    "stalledUP",
				Progress: 1.0,
				Category: "autobgm",
				Tags:     fmt.Sprintf("autobgm:sub:%d", sub.ID),
			},
		},
		files: map[string][]qbittorrent.TorrentFile{
			"newhash": {
				{Index: 0, Name: "[ANi] UpgradeTest - 01v2 [1080P].mp4", Progress: 1.0},
			},
		},
		moved:   map[string]string{},
		renamed: map[string][][2]string{},
		tags:    map[string][]string{},
	}

	svc := NewService(store, database, qb, nil)
	if err := svc.ProcessCompleted(ctx); err != nil {
		t.Fatalf("ProcessCompleted error: %v", err)
	}

	if len(qb.deleted) != 1 || qb.deleted[0] != "oldhash" {
		t.Fatalf("expected oldhash deleted with files, got %v", qb.deleted)
	}
	oldRec, err := database.GetTorrentByHash(ctx, "oldhash")
	if err != nil || oldRec.Status != model.TorrentStatusReplaced {
		t.Fatalf("expected old record status replaced, got %+v err=%v", oldRec, err)
	}
	newRec, err := database.GetTorrentByHash(ctx, "newhash")
	if err != nil || newRec.Status != model.TorrentStatusRenamed {
		t.Fatalf("expected new record status renamed, got %+v err=%v", newRec, err)
	}
	if renames := qb.renamed["newhash"]; len(renames) != 1 || renames[0][1] != "S01E01.mp4" {
		t.Fatalf("unexpected renames: %v", renames)
	}
}

func TestProcessCompletedSyncsQBErrorAndRecovery(t *testing.T) {
	ctx := context.Background()
	store, err := config.LoadStore(filepath.Join(t.TempDir(), "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	database, err := db.Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	sub := &model.Subscription{
		Title:   "ErrTest",
		Year:    "2026",
		Season:  1,
		RSSURL:  "https://example.com/rss",
		Enabled: true,
	}
	if err := database.CreateSubscription(ctx, sub); err != nil {
		t.Fatal(err)
	}
	if err := database.UpsertTorrent(ctx, &model.TorrentRecord{
		GUID:           "err-guid",
		SubscriptionID: sub.ID,
		Title:          "ErrTest - 10",
		TorrentURL:     "magnet:?xt=urn:btih:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
		QBHash:         "errhash",
		Status:         model.TorrentStatusDownloading,
	}); err != nil {
		t.Fatal(err)
	}

	qb := &mockQB{
		torrents: []qbittorrent.TorrentInfo{
			{
				Hash:     "errhash",
				Name:     "[ANi] ErrTest - 10.mp4",
				State:    "error",
				Progress: 0.2,
				Category: "autobgm",
			},
		},
		moved:   map[string]string{},
		renamed: map[string][][2]string{},
		tags:    map[string][]string{},
	}

	svc := NewService(store, database, qb, nil)
	if err := svc.ProcessCompleted(ctx); err != nil {
		t.Fatalf("ProcessCompleted error: %v", err)
	}
	rec, err := database.GetTorrentByHash(ctx, "errhash")
	if err != nil {
		t.Fatal(err)
	}
	if rec.Status != model.TorrentStatusFailed || rec.ErrorMsg != "qBittorrent 下载异常 (error)" {
		t.Fatalf("expected failed status with qB error msg, got %+v", rec)
	}

	qb.torrents[0].State = "downloading"
	qb.torrents[0].Progress = 0.5
	if err := svc.ProcessCompleted(ctx); err != nil {
		t.Fatalf("ProcessCompleted recovery error: %v", err)
	}
	rec, err = database.GetTorrentByHash(ctx, "errhash")
	if err != nil {
		t.Fatal(err)
	}
	if rec.Status != model.TorrentStatusDownloading || rec.ErrorMsg != "" {
		t.Fatalf("expected status recovered to downloading, got %+v", rec)
	}
}
