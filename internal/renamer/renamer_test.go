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
