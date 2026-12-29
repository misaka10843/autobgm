package rss

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/misaka10843/autobgm/internal/bangumi"
	"github.com/misaka10843/autobgm/internal/config"
	"github.com/misaka10843/autobgm/internal/db"
	"github.com/misaka10843/autobgm/internal/model"
	"github.com/misaka10843/autobgm/internal/qbittorrent"
)

type mockTorrentClient struct {
	categories []string
	added      []qbittorrent.AddOptions
}

func (m *mockTorrentClient) CreateCategory(_ context.Context, name, _ string) error {
	m.categories = append(m.categories, name)
	return nil
}

func (m *mockTorrentClient) AddTorrent(_ context.Context, opts qbittorrent.AddOptions) (string, error) {
	m.added = append(m.added, opts)
	return fmt.Sprintf("hash-%d", len(m.added)), nil
}

func newTestStore(t *testing.T, hosts []string) *config.Store {
	t.Helper()
	store, err := config.LoadStore(filepath.Join(t.TempDir(), "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	cfg := store.Get()
	cfg.Mikan.Hosts = hosts
	cfg.QBittorrent.Category = "autobgm"
	cfg.QBittorrent.DownloadPath = "/downloads/autobgm"
	cfg.QBittorrent.LocalMediaPath = t.TempDir()
	if err := store.Update(cfg); err != nil {
		t.Fatal(err)
	}
	return store
}

func TestSearchMikan(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/Home/Search", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<html><body><ul class="list-inline an-ul">
			<li>
				<a href="/Home/Bangumi/3141"><span class="b-lazy" data-src="/images/Bangumi/3141.jpg"></span></a>
				<div class="an-info"><a class="an-text" title="16bit的感动" href="/Home/Bangumi/3141">16bit的感动</a></div>
			</li>
		</ul></body></html>`)
	})
	mux.HandleFunc("/Home/Bangumi/3141", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<html><body>
			<a href="https://bgm.tv/subject/413741">Bangumi</a>
			<div class="subgroup-text" id="583">
				<a href="/Home/PublishGroup/100">ANi</a>
				<a class="mikan-rss" href="/RSS/Bangumi?bangumiId=3141&amp;subgroupId=583">RSS</a>
			</div>
		</body></html>`)
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	store := newTestStore(t, []string{srv.URL})
	svc := NewService(store, nil, nil, nil, nil)

	items, err := svc.SearchMikan(context.Background(), "16bit")
	if err != nil {
		t.Fatalf("SearchMikan error: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(items))
	}
	got := items[0]
	if got.MikanID != "3141" || got.Title != "16bit的感动" || got.Subgroup != "ANi" || got.BangumiID != 413741 {
		t.Fatalf("unexpected item: %+v", got)
	}
	if got.Cover != srv.URL+"/images/Bangumi/3141.jpg" {
		t.Fatalf("unexpected cover: %s", got.Cover)
	}
	if got.RSSURL != srv.URL+"/RSS/Bangumi?bangumiId=3141&subgroupId=583" {
		t.Fatalf("unexpected rss_url: %s", got.RSSURL)
	}
}

func TestSyncAllFilterAndDedup(t *testing.T) {
	mux := http.NewServeMux()
	var rssURL string
	mux.HandleFunc("/rss.xml", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0"><channel><title>Mikan</title>
	<item>
		<guid>ep1-1080</guid>
		<title>[ANi] 16bit - 01 [1080P][CHS]</title>
		<enclosure url="%s/t1.torrent" type="application/x-bittorrent" length="100"/>
	</item>
	<item>
		<guid>ep1-720</guid>
		<title>[ANi] 16bit - 01 [720P][CHS]</title>
		<enclosure url="%s/t2.torrent" type="application/x-bittorrent" length="100"/>
	</item>
	<item>
		<guid>ep2-1080</guid>
		<title>[ANi] 16bit - 02 [1080P][CHS]</title>
		<enclosure url="magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567" type="application/x-bittorrent" length="0"/>
	</item>
	<item>
		<guid>batch-01-12</guid>
		<title>[ANi] 16bit - 01-12 合集 [1080P]</title>
		<enclosure url="%s/batch.torrent" type="application/x-bittorrent" length="100"/>
	</item>
</channel></rss>`, rssURL, rssURL, rssURL)
	})
	mux.HandleFunc("/t1.torrent", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("fake-torrent-bytes"))
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()
	rssURL = srv.URL

	ctx := context.Background()
	database, err := db.Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	store := newTestStore(t, []string{srv.URL})
	mockQB := &mockTorrentClient{}
	bgm := bangumi.NewClient(func() config.BangumiConfig { return store.Get().Bangumi }, func() config.MikanConfig { return store.Get().Mikan })
	svc := NewService(store, database, mockQB, bgm, nil)

	sub := &model.Subscription{
		Title:        "16bit的感动",
		Year:         "2023",
		Season:       1,
		BangumiID:    413741,
		RSSURL:       srv.URL + "/rss.xml",
		FilterRegex:  "1080P",
		ExcludeRegex: "合集",
		Enabled:      true,
	}
	if err := database.CreateSubscription(ctx, sub); err != nil {
		t.Fatal(err)
	}

	if err := svc.SyncAll(ctx); err != nil {
		t.Fatalf("SyncAll error: %v", err)
	}
	if len(mockQB.added) != 2 {
		t.Fatalf("expected 2 torrents added, got %d", len(mockQB.added))
	}
	if string(mockQB.added[0].TorrentBytes) != "fake-torrent-bytes" {
		t.Fatalf("expected downloaded torrent bytes on first add")
	}
	if mockQB.added[1].TorrentURL == "" {
		t.Fatalf("expected magnet url on second add")
	}
	wantTag := fmt.Sprintf("autobgm:sub:%d", sub.ID)
	if len(mockQB.added[0].Tags) != 1 || mockQB.added[0].Tags[0] != wantTag {
		t.Fatalf("unexpected tags: %v", mockQB.added[0].Tags)
	}

	if err := svc.SyncAll(ctx); err != nil {
		t.Fatalf("second SyncAll error: %v", err)
	}
	if len(mockQB.added) != 2 {
		t.Fatalf("expected dedup to prevent re-adding, got %d total", len(mockQB.added))
	}
}

func TestScanLocalEpisodesAndPreviewRSS(t *testing.T) {
	mediaRoot := t.TempDir()
	seasonDir := filepath.Join(mediaRoot, "Sample (2025)", "Season 1")
	if err := os.MkdirAll(seasonDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"S01E01.mp4", "S01E02.mp4", "S01E03.mp4", "S01E05.mp4", "S01E01.zh-Hans.ass"} {
		if err := os.WriteFile(filepath.Join(seasonDir, f), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	scan := ScanLocalEpisodes(mediaRoot, "Sample", "2025", 1, 0, model.EpisodeTypeSeries, "")
	if !scan.Exists || scan.MaxEpisode != 5 {
		t.Fatalf("unexpected scan: %+v", scan)
	}
	if !reflect.DeepEqual(scan.Episodes, []int{1, 2, 3, 5}) {
		t.Fatalf("unexpected episodes: %v", scan.Episodes)
	}
	if !reflect.DeepEqual(scan.Missing, []int{4}) {
		t.Fatalf("unexpected missing: %v", scan.Missing)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		fmt.Fprint(w, `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0"><channel><title>Mikan</title>
	<item>
		<guid>g1</guid>
		<title>[ANi] Sample - 01 [1080P]</title>
		<enclosure url="magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567" type="application/x-bittorrent" length="0"/>
	</item>
	<item>
		<guid>g2</guid>
		<title>[ANi] Sample - 02 [1080P]</title>
		<enclosure url="magnet:?xt=urn:btih:1123456789abcdef0123456789abcdef01234567" type="application/x-bittorrent" length="0"/>
	</item>
	<item>
		<guid>g4</guid>
		<title>[ANi] Sample - 04 [1080P]</title>
		<enclosure url="magnet:?xt=urn:btih:2123456789abcdef0123456789abcdef01234567" type="application/x-bittorrent" length="0"/>
	</item>
	<item>
		<guid>g5</guid>
		<title>[ANi] Sample - 05 [1080P]</title>
		<enclosure url="magnet:?xt=urn:btih:3123456789abcdef0123456789abcdef01234567" type="application/x-bittorrent" length="0"/>
	</item>
	<item>
		<guid>g6</guid>
		<title>[ANi] Sample - 06 [1080P]</title>
		<enclosure url="magnet:?xt=urn:btih:4123456789abcdef0123456789abcdef01234567" type="application/x-bittorrent" length="0"/>
	</item>
</channel></rss>`)
	}))
	defer srv.Close()

	store := newTestStore(t, []string{srv.URL})
	cfg := store.Get()
	cfg.QBittorrent.LocalMediaPath = mediaRoot
	if err := store.Update(cfg); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	database, err := db.Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	mockQB := &mockTorrentClient{}
	svc := NewService(store, database, mockQB, nil, nil)

	preview, err := svc.PreviewRSS(ctx, srv.URL+"/rss.xml", "")
	if err != nil {
		t.Fatalf("PreviewRSS error: %v", err)
	}
	if len(preview) != 5 || preview[2].EpisodeNum != 4 {
		t.Fatalf("unexpected preview: %+v", preview)
	}

	// StartEpisode=1 skips E01; SkipExisting skips E02 & E05 while gap-filling E04 and downloading E06.
	sub := &model.Subscription{
		Title:        "Sample",
		Year:         "2025",
		Season:       1,
		RSSURL:       srv.URL + "/rss.xml",
		StartEpisode: 1,
		SkipExisting: true,
		AirWeekday:   -1,
		Enabled:      true,
	}
	if err := database.CreateSubscription(ctx, sub); err != nil {
		t.Fatal(err)
	}

	if err := svc.SyncAll(ctx); err != nil {
		t.Fatalf("SyncAll error: %v", err)
	}
	if len(mockQB.added) != 2 {
		t.Fatalf("expected 2 torrents (E04 gap + E06 new), got %d", len(mockQB.added))
	}
}

func TestSyncAllSkipsCollectionsAndUpgradesV2(t *testing.T) {
	mediaRoot := t.TempDir()
	seasonDir := filepath.Join(mediaRoot, "RevTest (2025)", "Season 1")
	if err := os.MkdirAll(seasonDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(seasonDir, "S01E01.mp4"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		fmt.Fprint(w, `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0"><channel><title>Mikan</title>
	<item>
		<guid>col-1</guid>
		<title>[ANi] RevTest 1-12 [1080P]</title>
		<enclosure url="magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567" type="application/x-bittorrent" length="0"/>
	</item>
	<item>
		<guid>col-2</guid>
		<title>[ANi] RevTest [01-12][1080P]</title>
		<enclosure url="magnet:?xt=urn:btih:1123456789abcdef0123456789abcdef01234567" type="application/x-bittorrent" length="0"/>
	</item>
	<item>
		<guid>col-3</guid>
		<title>[ANi] RevTest 合集 [1080P]</title>
		<enclosure url="magnet:?xt=urn:btih:2123456789abcdef0123456789abcdef01234567" type="application/x-bittorrent" length="0"/>
	</item>
	<item>
		<guid>ep1-v1-dup</guid>
		<title>[ANi] RevTest - 01 [1080P]</title>
		<enclosure url="magnet:?xt=urn:btih:3123456789abcdef0123456789abcdef01234567" type="application/x-bittorrent" length="0"/>
	</item>
	<item>
		<guid>ep1-v2</guid>
		<title>[ANi] RevTest - 01v2 [1080P]</title>
		<enclosure url="magnet:?xt=urn:btih:4123456789abcdef0123456789abcdef01234567" type="application/x-bittorrent" length="0"/>
	</item>
</channel></rss>`)
	}))
	defer srv.Close()

	store := newTestStore(t, []string{srv.URL})
	cfg := store.Get()
	cfg.QBittorrent.LocalMediaPath = mediaRoot
	if err := store.Update(cfg); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	database, err := db.Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	sub := &model.Subscription{
		Title:        "RevTest",
		Year:         "2025",
		Season:       1,
		RSSURL:       srv.URL + "/rss.xml",
		StartEpisode: 1,
		SkipExisting: true,
		AirWeekday:   -1,
		Enabled:      true,
	}
	if err := database.CreateSubscription(ctx, sub); err != nil {
		t.Fatal(err)
	}
	if err := database.UpsertTorrent(ctx, &model.TorrentRecord{
		GUID:           "ep1-v1-old",
		SubscriptionID: sub.ID,
		Title:          "[ANi] RevTest - 01 [1080P]",
		TorrentURL:     "magnet:?xt=urn:btih:9123456789abcdef0123456789abcdef01234567",
		QBHash:         "oldhash",
		EpisodeKey:     "S01E01",
		Revision:       1,
		Status:         model.TorrentStatusRenamed,
	}); err != nil {
		t.Fatal(err)
	}

	mockQB := &mockTorrentClient{}
	svc := NewService(store, database, mockQB, nil, nil)

	if err := svc.SyncAll(ctx); err != nil {
		t.Fatalf("SyncAll error: %v", err)
	}
	if len(mockQB.added) != 1 {
		t.Fatalf("expected only 01v2 upgrade to be added, got %d", len(mockQB.added))
	}
}

func TestAniBTRSSExtensions(t *testing.T) {
	if got := ExtractBangumiIDFromRSS("https://anibt.net/rss/anime.xml?bgmId=543360&groupSlug=ani"); got != 543360 {
		t.Fatalf("ExtractBangumiIDFromRSS = %d, want 543360", got)
	}
	if got := ExtractBangumiIDFromRSS("https://mikanani.me/RSS/Bangumi?bangumiId=3141&subgroupid=583"); got != 0 {
		t.Fatalf("ExtractBangumiIDFromRSS should ignore Mikan bangumiId, got %d", got)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		fmt.Fprint(w, `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0" xmlns:anibt="https://anibt.net/xmlns/rss/1.0/">
<channel><title>AniBT</title>
	<item>
		<guid>rel_1</guid>
		<title>[Group] Some Anime Release Title</title>
		<anibt:episode>7</anibt:episode>
		<anibt:episodeKey>07</anibt:episodeKey>
		<anibt:version>v2</anibt:version>
		<anibt:resolution>1080p</anibt:resolution>
		<anibt:torrentUrl>https://anibt.net/api/torrent/rel_1.torrent</anibt:torrentUrl>
	</item>
	<item>
		<guid>rel_2</guid>
		<title>[Group] Vol.2 BDRemux</title>
		<anibt:episode>3</anibt:episode>
		<anibt:episodeKey>3-4</anibt:episodeKey>
		<anibt:version>v1</anibt:version>
	</item>
</channel></rss>`)
	}))
	defer srv.Close()

	store := newTestStore(t, []string{srv.URL})
	svc := NewService(store, nil, nil, nil, nil)
	items, err := svc.PreviewRSS(context.Background(), srv.URL+"/anime.xml", "")
	if err != nil {
		t.Fatalf("PreviewRSS error: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(items))
	}
	if items[0].EpisodeNum != 7 || items[0].Revision != 2 || items[0].IsCollection {
		t.Fatalf("unexpected item[0]: %+v", items[0])
	}
	if !items[1].IsCollection {
		t.Fatalf("expected item[1] episodeKey=3-4 to be marked collection: %+v", items[1])
	}
}

func TestSyncAllDirectSavePathAndTempDownloadPath(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		fmt.Fprint(w, `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0"><channel><title>Mikan</title>
	<item>
		<guid>direct-ep-1</guid>
		<title>[ANi] 16bit的感动 - 01 [1080P]</title>
		<enclosure url="magnet:?xt=urn:btih:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" type="application/x-bittorrent" length="0"/>
	</item>
</channel></rss>`)
	}))
	defer srv.Close()

	// Case 1: DownloadPath empty -> direct to media_path/{Title} ({Year})/Season {N} + early tvshow.nfo
	mediaRoot := t.TempDir()
	store := newTestStore(t, []string{srv.URL})
	cfg := store.Get()
	cfg.QBittorrent.DownloadPath = ""
	cfg.QBittorrent.MediaPath = "/media/Anime"
	cfg.QBittorrent.LocalMediaPath = mediaRoot
	if err := store.Update(cfg); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	database, err := db.Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	sub := &model.Subscription{
		Title:      "16bit的感动",
		Year:       "2023",
		Season:     1,
		BangumiID:  413741,
		RSSURL:     srv.URL + "/rss.xml",
		AirWeekday: -1,
		Enabled:    true,
	}
	if err := database.CreateSubscription(ctx, sub); err != nil {
		t.Fatal(err)
	}

	qbDirect := &mockTorrentClient{}
	bgm := bangumi.NewClient(func() config.BangumiConfig { return config.BangumiConfig{} }, func() config.MikanConfig { return config.MikanConfig{} })
	svc := NewService(store, database, qbDirect, bgm, nil)
	if err := svc.SyncAll(ctx); err != nil {
		t.Fatalf("SyncAll direct error: %v", err)
	}
	if len(qbDirect.added) != 1 {
		t.Fatalf("expected 1 added torrent, got %d", len(qbDirect.added))
	}
	wantDirect := "/media/Anime/16bit的感动 (2023)/Season 1"
	if qbDirect.added[0].SavePath != wantDirect {
		t.Fatalf("expected SavePath %q, got %q", wantDirect, qbDirect.added[0].SavePath)
	}

	// Case 2: DownloadPath configured -> push to temp DownloadPath
	database2, err := db.Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer database2.Close()
	if err := database2.CreateSubscription(ctx, sub); err != nil {
		t.Fatal(err)
	}
	cfg.QBittorrent.DownloadPath = "/data/downloads/autobgm"
	if err := store.Update(cfg); err != nil {
		t.Fatal(err)
	}
	qbTemp := &mockTorrentClient{}
	svc2 := NewService(store, database2, qbTemp, bgm, nil)
	if err := svc2.SyncAll(ctx); err != nil {
		t.Fatalf("SyncAll temp error: %v", err)
	}
	if len(qbTemp.added) != 1 || qbTemp.added[0].SavePath != "/data/downloads/autobgm" {
		t.Fatalf("expected SavePath /data/downloads/autobgm, got %+v", qbTemp.added)
	}
}

func TestSyncAllDetectsStaleSourceOnceAndResetsOnUpdate(t *testing.T) {
	oldPub := time.Now().UTC().AddDate(0, 0, -25).Format(time.RFC1123Z)
	freshPub := time.Now().UTC().Add(-1 * time.Hour).Format(time.RFC1123Z)
	pubDate := oldPub

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0"><channel><title>Mikan</title>
	<item>
		<guid>stale-item-1</guid>
		<title>[ANi] OldAnime - 12 [1080P]</title>
		<pubDate>%s</pubDate>
		<enclosure url="magnet:?xt=urn:btih:cccccccccccccccccccccccccccccccccccccccc" type="application/x-bittorrent" length="0"/>
	</item>
</channel></rss>`, pubDate)
	}))
	defer srv.Close()

	store := newTestStore(t, []string{srv.URL})
	cfg := store.Get()
	cfg.Scheduler.StaleDays = 21
	if err := store.Update(cfg); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	database, err := db.Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	sub := &model.Subscription{
		Title:      "OldAnime",
		Year:       "2026",
		Season:     1,
		RSSURL:     srv.URL + "/rss.xml",
		AirWeekday: -1,
		Enabled:    true,
	}
	if err := database.CreateSubscription(ctx, sub); err != nil {
		t.Fatal(err)
	}

	qb := &mockTorrentClient{}
	bgm := bangumi.NewClient(func() config.BangumiConfig { return config.BangumiConfig{} }, func() config.MikanConfig { return config.MikanConfig{} })
	svc := NewService(store, database, qb, bgm, nil)

	// First sync: stale notification created
	if err := svc.SyncAll(ctx); err != nil {
		t.Fatalf("first SyncAll error: %v", err)
	}
	notes, unread, err := database.ListNotifications(ctx, false, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 1 || unread != 1 || notes[0].Category != "stale" || notes[0].SubscriptionID != sub.ID {
		t.Fatalf("expected 1 stale notification, got len=%d unread=%d notes=%+v", len(notes), unread, notes)
	}
	gotSub, err := database.GetSubscription(ctx, sub.ID)
	if err != nil || gotSub.StaleNotifiedAt == nil || gotSub.LastItemAt == nil {
		t.Fatalf("expected LastItemAt and StaleNotifiedAt set, got %+v err=%v", gotSub, err)
	}

	// Second sync: no duplicate notification
	if err := svc.SyncAll(ctx); err != nil {
		t.Fatalf("second SyncAll error: %v", err)
	}
	notes, _, err = database.ListNotifications(ctx, false, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 1 {
		t.Fatalf("expected no duplicate stale notification, got %d", len(notes))
	}

	// Third sync with fresh item: resets stale_notified_at
	pubDate = freshPub
	if err := svc.SyncAll(ctx); err != nil {
		t.Fatalf("third SyncAll error: %v", err)
	}
	gotSub, err = database.GetSubscription(ctx, sub.ID)
	if err != nil || gotSub.StaleNotifiedAt != nil {
		t.Fatalf("expected StaleNotifiedAt cleared on fresh item, got %+v err=%v", gotSub, err)
	}
}

func TestSearchMikanPublicAPIv1(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/search":
			fmt.Fprint(w, `{"items":[{"bangumiId":4056},{"bangumiId":4056}]}`)
		case "/api/v1/bangumi/4056":
			fmt.Fprint(w, `{
				"id": 4056,
				"title": "转生就是剑 第二季",
				"coverUrl": "/images/Bangumi/202610/sword2.jpg",
				"bangumiUrl": "https://bgm.tv/subject/413741",
				"totalEpisode": "12",
				"startDate": "2026-10-07T00:00:00",
				"dayOfWeek": "星期三",
				"subtitleGroups": [
					{"id": 583, "name": "ANi", "episodeCount": 12, "latestPublishedAt": "2026-12-23T18:00:00"}
				]
			}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	store := newTestStore(t, []string{srv.URL})
	svc := NewService(store, nil, nil, nil, nil)
	items, err := svc.SearchMikan(context.Background(), "转生就是剑")
	if err != nil {
		t.Fatalf("SearchMikan API v1 error: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(items))
	}
	it := items[0]
	if it.MikanID != "4056" || it.BangumiID != 413741 || it.Year != "2026" || it.AirWeekday != 2 || it.TotalEpisodes != 12 || it.EpisodeCount != 12 {
		t.Fatalf("unexpected MikanSearchItem: %+v", it)
	}
	wantRSS := srv.URL + "/RSS/Bangumi?bangumiId=4056&subgroupid=583"
	if it.RSSURL != wantRSS {
		t.Fatalf("expected RSS %q, got %q", wantRSS, it.RSSURL)
	}
}
