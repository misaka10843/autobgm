package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/misaka10843/autobgm/internal/config"
	"github.com/misaka10843/autobgm/internal/db"
	"github.com/misaka10843/autobgm/internal/model"
	"github.com/misaka10843/autobgm/internal/notifier"
	"github.com/misaka10843/autobgm/internal/renamer"
	"github.com/misaka10843/autobgm/internal/scheduler"
)

func newTestServer(t *testing.T) (*Server, *config.Store, *db.DB) {
	t.Helper()
	store, err := config.LoadStore(filepath.Join(t.TempDir(), "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	database, err := db.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })

	sched := scheduler.New(
		store,
		func(context.Context) error { return nil },
		func(context.Context) error { return nil },
	)
	srv := NewServer(store, database, nil, nil, nil, nil, notifier.NewWebhookNotifier(store), sched)
	return srv, store, database
}

func TestHealthEndpoint(t *testing.T) {
	srv, _, _ := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp["ok"] != true {
		t.Fatalf("expected ok=true, got %+v", resp)
	}
}

func TestHealthzEndpoint(t *testing.T) {
	srv, _, _ := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var resp map[string]bool
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if !resp["ok"] {
		t.Fatalf("expected ok=true, got %+v", resp)
	}
}

func TestSubscriptionCRUD(t *testing.T) {
	srv, _, _ := newTestServer(t)

	// Empty list must serialize as [] not null
	req := httptest.NewRequest(http.MethodGet, "/api/subscriptions", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || bytes.TrimSpace(rec.Body.Bytes()) == nil || string(bytes.TrimSpace(rec.Body.Bytes())) != "[]" {
		t.Fatalf("expected empty JSON array, got status=%d body=%q", rec.Code, rec.Body.String())
	}

	// Create
	payload := model.Subscription{
		Title:     "16bit的感动",
		Year:      "2023",
		Season:    1,
		BangumiID: 413741,
		RSSURL:    "https://mikanani.me/RSS/Bangumi?bangumiId=3141&subgroupId=583",
		Enabled:   true,
	}
	body, _ := json.Marshal(payload)
	req = httptest.NewRequest(http.MethodPost, "/api/subscriptions", bytes.NewReader(body))
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	var created model.Subscription
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.ID == 0 || created.BangumiID != 413741 {
		t.Fatalf("unexpected created subscription: %+v", created)
	}

	// Update
	created.Title = "16bit的感动 ANOTHER LAYER"
	body, _ = json.Marshal(created)
	req = httptest.NewRequest(http.MethodPut, fmt.Sprintf("/api/subscriptions/%d", created.ID), bytes.NewReader(body))
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("update expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var updated model.Subscription
	_ = json.Unmarshal(rec.Body.Bytes(), &updated)
	if updated.Title != "16bit的感动 ANOTHER LAYER" {
		t.Fatalf("unexpected updated title: %q", updated.Title)
	}

	// Delete
	req = httptest.NewRequest(http.MethodDelete, fmt.Sprintf("/api/subscriptions/%d", created.ID), nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete expected 200, got %d", rec.Code)
	}
}

func TestConfigAndLibraryDryRun(t *testing.T) {
	srv, store, _ := newTestServer(t)

	cfg := store.Get()
	cfg.QBittorrent.Category = "anime"
	body, _ := json.Marshal(cfg)
	req := httptest.NewRequest(http.MethodPut, "/api/config", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT config expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/config", nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	var got config.Config
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if got.QBittorrent.Category != "anime" {
		t.Fatalf("expected category=anime, got %q", got.QBittorrent.Category)
	}

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "[ANi] Test - 03 [1080P].mp4"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	dryReq, _ := json.Marshal(map[string]string{"folder_path": dir, "custom_regex": "auto"})
	req = httptest.NewRequest(http.MethodPost, "/api/library/dry-run", bytes.NewReader(dryReq))
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("dry-run expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var items []renamer.DryRunItem
	if err := json.Unmarshal(rec.Body.Bytes(), &items); err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].NewName != "S01E03.mp4" {
		t.Fatalf("unexpected dry-run items: %+v", items)
	}
}

func TestScanLocalEpisodesEndpoint(t *testing.T) {
	srv, store, _ := newTestServer(t)
	mediaRoot := t.TempDir()
	cfg := store.Get()
	cfg.QBittorrent.LocalMediaPath = mediaRoot
	if err := store.Update(cfg); err != nil {
		t.Fatal(err)
	}

	seasonDir := filepath.Join(mediaRoot, "Frieren (2023)", "Season 1")
	if err := os.MkdirAll(seasonDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"S01E01.mp4", "S01E03.mp4"} {
		if err := os.WriteFile(filepath.Join(seasonDir, f), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	body, _ := json.Marshal(map[string]any{
		"title":        "Frieren",
		"year":         "2023",
		"season":       1,
		"episode_type": "episode",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/subscriptions/scan-local", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp struct {
		Exists     bool  `json:"exists"`
		Episodes   []int `json:"episodes"`
		MaxEpisode int   `json:"max_episode"`
		Missing    []int `json:"missing"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.Exists || resp.MaxEpisode != 3 || len(resp.Episodes) != 2 || len(resp.Missing) != 1 || resp.Missing[0] != 2 {
		t.Fatalf("unexpected scan response: %+v", resp)
	}
}

func TestConfigPreviewEndpoint(t *testing.T) {
	srv, _, _ := newTestServer(t)

	body, _ := json.Marshal(map[string]string{
		"rename_template":       `{{.Title}} - S{{printf "%02d" .Season}}E{{printf "%02d" .Episode}}`,
		"rss_cron":              "*/15 * * * *",
		"rename_cron":           "bad cron",
		"webhook_body_template": `{"event":"{{.Event}}","ep":"{{.Episode}}"}`,
	})
	req := httptest.NewRequest(http.MethodPost, "/api/config/preview", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp struct {
		RenamePreview  string   `json:"rename_preview"`
		RenameError    string   `json:"rename_error"`
		RSSNextRuns    []string `json:"rss_next_runs"`
		RSSCronError   string   `json:"rss_cron_error"`
		RenameCronErr  string   `json:"rename_cron_error"`
		WebhookPreview string   `json:"webhook_preview"`
		WebhookError   string   `json:"webhook_error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.RenameError != "" || resp.RenamePreview != "葬送的芙莉莲 - S01E05.mkv" {
		t.Fatalf("unexpected rename preview: %+v", resp)
	}
	if resp.RSSCronError != "" || len(resp.RSSNextRuns) != 3 {
		t.Fatalf("unexpected rss cron preview: %+v", resp)
	}
	if resp.RenameCronErr == "" {
		t.Fatalf("expected rename_cron_error for invalid cron")
	}
	if resp.WebhookError != "" || resp.WebhookPreview != `{"event":"rename","ep":"05"}` {
		t.Fatalf("unexpected webhook preview: %+v", resp)
	}
}

func TestLibraryListAndDeleteEndpoints(t *testing.T) {
	srv, store, _ := newTestServer(t)
	root := t.TempDir()
	cfg := store.Get()
	cfg.QBittorrent.LocalMediaPath = root
	if err := store.Update(cfg); err != nil {
		t.Fatal(err)
	}

	compliantDir := filepath.Join(root, "Compliant (2024)")
	if err := os.MkdirAll(filepath.Join(compliantDir, "Season 1"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(compliantDir, "tvshow.nfo"), []byte("<tvshow/>"), 0o644); err != nil {
		t.Fatal(err)
	}

	looseDir := filepath.Join(root, "Loose (2024)")
	if err := os.MkdirAll(looseDir, 0o755); err != nil {
		t.Fatal(err)
	}
	looseFile := filepath.Join(looseDir, "[ANi] Loose - 01.mp4")
	if err := os.WriteFile(looseFile, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	emptyDir := filepath.Join(root, "Empty (2024)")
	if err := os.MkdirAll(emptyDir, 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.MkdirAll(filepath.Join(root, ".hidden"), 0o755); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/library/list", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var listResp struct {
		Path    string                  `json:"path"`
		Folders []renamer.LibraryFolder `json:"folders"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listResp); err != nil {
		t.Fatal(err)
	}
	if len(listResp.Folders) != 3 {
		t.Fatalf("expected 3 folders (hidden skipped), got %+v", listResp.Folders)
	}
	if listResp.Folders[0].Name != "Compliant (2024)" || !listResp.Folders[0].IsCompliant || listResp.Folders[0].NeedsRename {
		t.Fatalf("unexpected compliant folder: %+v", listResp.Folders[0])
	}
	if listResp.Folders[1].Name != "Empty (2024)" || listResp.Folders[1].IsCompliant || listResp.Folders[1].NeedsRename {
		t.Fatalf("unexpected empty folder: %+v", listResp.Folders[1])
	}
	if listResp.Folders[2].Name != "Loose (2024)" || listResp.Folders[2].IsCompliant || !listResp.Folders[2].NeedsRename {
		t.Fatalf("unexpected loose folder: %+v", listResp.Folders[2])
	}

	// Reject directory deletion
	req = httptest.NewRequest(http.MethodDelete, "/api/library/file?path="+url.QueryEscape(looseDir), nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 deleting directory, got %d: %s", rec.Code, rec.Body.String())
	}

	// Delete file succeeds
	req = httptest.NewRequest(http.MethodDelete, "/api/library/file?path="+url.QueryEscape(looseFile), nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 deleting file, got %d: %s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(looseFile); !os.IsNotExist(err) {
		t.Fatalf("expected file to be deleted, stat err=%v", err)
	}

	// Missing file returns 404
	req = httptest.NewRequest(http.MethodDelete, "/api/library/file?path="+url.QueryEscape(looseFile), nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 deleting missing file, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestNotificationsEndpoints(t *testing.T) {
	srv, _, database := newTestServer(t)
	ctx := context.Background()

	if err := database.AddNotification(ctx, "warning", "stale", "源疑似停更：A", "超过 21 天未更新", 1); err != nil {
		t.Fatal(err)
	}
	if err := database.AddNotification(ctx, "error", "error", "同步失败：B", "timeout", 2); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/notifications", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var listResp struct {
		Items       []model.Notification `json:"items"`
		UnreadCount int                  `json:"unread_count"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listResp); err != nil {
		t.Fatal(err)
	}
	if len(listResp.Items) != 2 || listResp.UnreadCount != 2 {
		t.Fatalf("unexpected notifications response: %+v", listResp)
	}

	// Mark first item read
	firstID := listResp.Items[0].ID
	req = httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/notifications/%d/read", firstID), nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 marking read, got %d", rec.Code)
	}

	// Filter unread only
	req = httptest.NewRequest(http.MethodGet, "/api/notifications?unread=1", nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if err := json.Unmarshal(rec.Body.Bytes(), &listResp); err != nil {
		t.Fatal(err)
	}
	if len(listResp.Items) != 1 || listResp.UnreadCount != 1 {
		t.Fatalf("expected 1 unread item, got %+v", listResp)
	}

	// Clear read deletes only the read item
	req = httptest.NewRequest(http.MethodDelete, "/api/notifications", nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 clearing read, got %d", rec.Code)
	}
	req = httptest.NewRequest(http.MethodGet, "/api/notifications", nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if err := json.Unmarshal(rec.Body.Bytes(), &listResp); err != nil {
		t.Fatal(err)
	}
	if len(listResp.Items) != 1 || listResp.UnreadCount != 1 {
		t.Fatalf("expected 1 remaining unread item after clear read, got %+v", listResp)
	}

	// Mark all read
	req = httptest.NewRequest(http.MethodPost, "/api/notifications/read-all", nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 mark all read, got %d", rec.Code)
	}

	// Delete remaining item
	remID := listResp.Items[0].ID
	req = httptest.NewRequest(http.MethodDelete, fmt.Sprintf("/api/notifications/%d", remID), nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 deleting notification, got %d", rec.Code)
	}
	req = httptest.NewRequest(http.MethodGet, "/api/notifications", nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if err := json.Unmarshal(rec.Body.Bytes(), &listResp); err != nil {
		t.Fatal(err)
	}
	if len(listResp.Items) != 0 || listResp.UnreadCount != 0 {
		t.Fatalf("expected empty notifications, got %+v", listResp)
	}
}
