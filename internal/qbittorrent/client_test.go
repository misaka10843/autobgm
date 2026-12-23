package qbittorrent

import (
	"context"
	"crypto/sha1"
	"encoding/base32"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/misaka10843/autobgm/internal/config"
)

func testClient(ts *httptest.Server) *Client {
	return NewClient(func() config.QBittorrentConfig {
		return config.QBittorrentConfig{
			Host:     ts.URL,
			Username: "admin",
			Password: "secret",
		}
	})
}

func makeSampleTorrent(infoDict string) ([]byte, string) {
	raw := []byte("d8:announce19:http://tracker.test4:infod" + infoDict + "ee")
	infoBytes := []byte("d" + infoDict + "e")
	sum := sha1.Sum(infoBytes)
	return raw, hex.EncodeToString(sum[:])
}

func TestTorrentInfoHash(t *testing.T) {
	simpleRaw, simpleHash := makeSampleTorrent("6:lengthi12345e4:name8:ep01.mkv12:piece lengthi16384e6:pieces0:")
	nestedRaw, nestedHash := makeSampleTorrent("5:filesld6:lengthi100e4:pathl4:sub18:ep01.mkveee4:name5:anime12:piece lengthi16384e6:pieces0:")

	tests := []struct {
		name    string
		data    []byte
		want    string
		wantErr bool
	}{
		{
			name: "single file torrent",
			data: simpleRaw,
			want: simpleHash,
		},
		{
			name: "multi file torrent with nested lists and dicts",
			data: nestedRaw,
			want: nestedHash,
		},
		{
			name:    "missing info dict",
			data:    []byte("d8:announce19:http://tracker.teste"),
			wantErr: true,
		},
		{
			name:    "info is not a dict",
			data:    []byte("d4:info5:helloe"),
			wantErr: true,
		},
		{
			name:    "not a dict",
			data:    []byte("l4:teste"),
			wantErr: true,
		},
		{
			name:    "truncated input",
			data:    []byte("d4:infod4:name9:ep"),
			wantErr: true,
		},
		{
			name:    "empty input",
			data:    nil,
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := TorrentInfoHash(tc.data)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got hash %q", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestMagnetInfoHash(t *testing.T) {
	rawHex := "0123456789abcdef0123456789abcdef01234567"
	rawBytes, _ := hex.DecodeString(rawHex)
	b32 := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(rawBytes)

	tests := []struct {
		name string
		url  string
		want string
	}{
		{
			name: "40-char lowercase hex",
			url:  "magnet:?xt=urn:btih:" + rawHex + "&dn=test",
			want: rawHex,
		},
		{
			name: "40-char uppercase hex",
			url:  "magnet:?dn=test&xt=urn:btih:" + strings.ToUpper(rawHex),
			want: rawHex,
		},
		{
			name: "32-char base32 uppercase",
			url:  "magnet:?xt=urn:btih:" + b32 + "&tr=http://tracker",
			want: rawHex,
		},
		{
			name: "32-char base32 lowercase",
			url:  "magnet:?xt=urn:btih:" + strings.ToLower(b32),
			want: rawHex,
		},
		{
			name: "non-magnet url",
			url:  "https://mikanani.me/Download/test.torrent",
			want: "",
		},
		{
			name: "empty url",
			url:  "",
			want: "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := MagnetInfoHash(tc.url); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestLoginVersionsAndFailures(t *testing.T) {
	tests := []struct {
		name       string
		status     int
		body       string
		wantErr    bool
		errContain string
	}{
		{
			name:   "qB 4.x 200 Ok.",
			status: http.StatusOK,
			body:   "Ok.",
		},
		{
			name:   "qB 5.2 204 No Content",
			status: http.StatusNoContent,
			body:   "",
		},
		{
			name:       "qB 4.x invalid credentials Fails.",
			status:     http.StatusOK,
			body:       "Fails.",
			wantErr:    true,
			errContain: "invalid username or password",
		},
		{
			name:       "qB 5.2 401 unauthorized",
			status:     http.StatusUnauthorized,
			body:       "",
			wantErr:    true,
			errContain: "invalid username or password",
		},
		{
			name:       "403 banned",
			status:     http.StatusForbidden,
			body:       "Your IP address has been banned",
			wantErr:    true,
			errContain: "403",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var loginCalls atomic.Int32
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/v2/auth/login" {
					t.Errorf("unexpected path %s", r.URL.Path)
					http.NotFound(w, r)
					return
				}
				loginCalls.Add(1)
				if err := r.ParseForm(); err != nil {
					t.Errorf("parse form: %v", err)
				}
				if r.Form.Get("username") != "admin" || r.Form.Get("password") != "secret" {
					t.Errorf("unexpected credentials: %v", r.Form)
				}
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			}))
			defer ts.Close()

			client := testClient(ts)
			err := client.Login(context.Background())
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil")
				}
				if tc.errContain != "" && !strings.Contains(err.Error(), tc.errContain) {
					t.Fatalf("error %q does not contain %q", err.Error(), tc.errContain)
				}
			} else if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got := loginCalls.Load(); got != 1 {
				t.Fatalf("expected exactly 1 login call, got %d", got)
			}
		})
	}
}

func TestSingleFlightReauthOn403(t *testing.T) {
	var loginCalls atomic.Int32
	var sessionToken atomic.Value
	sessionToken.Store("v1")

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/auth/login":
			n := loginCalls.Add(1)
			if n == 2 {
				time.Sleep(40 * time.Millisecond)
			}
			tok := sessionToken.Load().(string)
			http.SetCookie(w, &http.Cookie{Name: "SID", Value: tok, Path: "/"})
			w.WriteHeader(http.StatusNoContent)
		case "/api/v2/torrents/info":
			c, err := r.Cookie("SID")
			want := sessionToken.Load().(string)
			if err != nil || c.Value != want {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `[{"hash":"abc","name":"ep01"}]`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()

	client := testClient(ts)
	if err := client.Login(context.Background()); err != nil {
		t.Fatalf("initial login failed: %v", err)
	}

	// Simulate qBittorrent restart invalidating the previous session cookie.
	sessionToken.Store("v2")

	const workers = 8
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			torrents, err := client.ListTorrents(context.Background(), "", "", "")
			if err != nil {
				errs <- err
				return
			}
			if len(torrents) != 1 || torrents[0].Hash != "abc" {
				errs <- errors.New("unexpected torrent list")
			}
		}()
	}
	wg.Wait()
	close(errs)

	for err := range errs {
		t.Fatalf("concurrent request failed: %v", err)
	}
	// 1 initial login + 1 single-flight re-login = 2 total.
	if got := loginCalls.Load(); got != 2 {
		t.Fatalf("expected 2 total login calls (1 initial + 1 single-flight re-auth), got %d", got)
	}
}

func TestAddTorrent(t *testing.T) {
	torrentBytes, expectedHash := makeSampleTorrent("6:lengthi1024e4:name8:ep01.mkv12:piece lengthi16384e6:pieces0:")
	magnetHash := "fedcba9876543210fedcba9876543210fedcba98"
	magnetURL := "magnet:?xt=urn:btih:" + magnetHash + "&dn=test"

	tests := []struct {
		name       string
		opts       AddOptions
		addStatus  int
		addBody    string
		infoHashes []string
		wantHash   string
		wantErr    bool
	}{
		{
			name: "qB 4.x 200 Ok. with torrent bytes",
			opts: AddOptions{
				TorrentBytes: torrentBytes,
				SavePath:     "/downloads/anime",
				Category:     "autobgm",
				Tags:         []string{"tag1", "tag2"},
			},
			addStatus: http.StatusOK,
			addBody:   "Ok.",
			wantHash:  expectedHash,
		},
		{
			name: "qB 5.2 202 pending JSON with magnet",
			opts: AddOptions{
				TorrentURL: magnetURL,
				SavePath:   "/downloads/anime",
				Category:   "autobgm",
			},
			addStatus: http.StatusAccepted,
			addBody:   `{"added_torrent_ids":[],"failure_count":0,"pending_count":1,"success_count":0}`,
			wantHash:  magnetHash,
		},
		{
			name: "qB 5.2 200 success JSON",
			opts: AddOptions{
				TorrentURL: "https://mikanani.me/test.torrent",
				SavePath:   "/downloads/anime",
			},
			addStatus: http.StatusOK,
			addBody:   `{"added_torrent_ids":["` + strings.ToUpper(magnetHash) + `"],"failure_count":0,"pending_count":0,"success_count":1}`,
			wantHash:  magnetHash,
		},
		{
			name: "qB 5.2 409 duplicate with torrent bytes",
			opts: AddOptions{
				TorrentBytes: torrentBytes,
				SavePath:     "/downloads/anime",
			},
			addStatus: http.StatusConflict,
			addBody:   "",
			wantHash:  expectedHash,
		},
		{
			name: "qB 4.x Fails. confirmed duplicate via torrents/info",
			opts: AddOptions{
				TorrentBytes: torrentBytes,
				SavePath:     "/downloads/anime",
			},
			addStatus:  http.StatusOK,
			addBody:    "Fails.",
			infoHashes: []string{expectedHash},
			wantHash:   expectedHash,
		},
		{
			name: "qB 4.x Fails. rejected when not present",
			opts: AddOptions{
				TorrentBytes: torrentBytes,
				SavePath:     "/downloads/anime",
			},
			addStatus: http.StatusOK,
			addBody:   "Fails.",
			wantErr:   true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/api/v2/auth/login":
					w.WriteHeader(http.StatusNoContent)
				case "/api/v2/torrents/add":
					if err := r.ParseMultipartForm(4 << 20); err != nil {
						t.Errorf("parse multipart: %v", err)
						w.WriteHeader(http.StatusBadRequest)
						return
					}
					if got := r.FormValue("autoTMM"); got != "false" {
						t.Errorf("autoTMM = %q, want false", got)
					}
					if got := r.FormValue("contentLayout"); got != "NoSubfolder" {
						t.Errorf("contentLayout = %q, want NoSubfolder", got)
					}
					if got := r.FormValue("paused"); got != "false" {
						t.Errorf("paused = %q, want false", got)
					}
					if got := r.FormValue("stopped"); got != "false" {
						t.Errorf("stopped = %q, want false", got)
					}
					if got := r.FormValue("savepath"); got != tc.opts.SavePath {
						t.Errorf("savepath = %q, want %q", got, tc.opts.SavePath)
					}
					if got := r.FormValue("category"); got != tc.opts.Category {
						t.Errorf("category = %q, want %q", got, tc.opts.Category)
					}
					if len(tc.opts.Tags) > 0 {
						wantTags := strings.Join(tc.opts.Tags, ",")
						if got := r.FormValue("tags"); got != wantTags {
							t.Errorf("tags = %q, want %q", got, wantTags)
						}
					}
					w.WriteHeader(tc.addStatus)
					_, _ = io.WriteString(w, tc.addBody)
				case "/api/v2/torrents/info":
					var items []TorrentInfo
					for _, h := range tc.infoHashes {
						items = append(items, TorrentInfo{Hash: h})
					}
					w.Header().Set("Content-Type", "application/json")
					_ = json.NewEncoder(w).Encode(items)
				default:
					http.NotFound(w, r)
				}
			}))
			defer ts.Close()

			client := testClient(ts)
			gotHash, err := client.AddTorrent(context.Background(), tc.opts)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got hash %q", gotHash)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if gotHash != tc.wantHash {
				t.Fatalf("got hash %q, want %q", gotHash, tc.wantHash)
			}
		})
	}
}

func TestSetLocationAndManagement(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/auth/login":
			w.WriteHeader(http.StatusNoContent)
		case "/api/v2/app/version":
			_, _ = io.WriteString(w, "v5.2.0")
		case "/api/v2/torrents/createCategory":
			_ = r.ParseForm()
			if r.Form.Get("category") != "autobgm" || r.Form.Get("savePath") != "/downloads" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		case "/api/v2/torrents/setLocation":
			_ = r.ParseForm()
			if r.Form.Get("hashes") != "hash1" || r.Form.Get("location") != "/media/Anime/Show/Season 1" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		case "/api/v2/torrents/addTags":
			_ = r.ParseForm()
			if r.Form.Get("hashes") != "hash1" || r.Form.Get("tags") != "renamed,s1" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		case "/api/v2/torrents/delete":
			_ = r.ParseForm()
			if r.Form.Get("hashes") != "hash1|hash2" || r.Form.Get("deleteFiles") != "true" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		case "/api/v2/torrents/info":
			if r.URL.Query().Get("filter") != "" {
				t.Errorf("expected no server-side filter for paused/stopped, got %q", r.URL.Query().Get("filter"))
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `[{"hash":"h1","state":"stoppedUP"},{"hash":"h2","state":"uploading"},{"hash":"h3","state":"pausedDL"}]`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()

	client := testClient(ts)
	ctx := context.Background()

	if err := client.Ping(ctx); err != nil {
		t.Fatalf("Ping: %v", err)
	}
	if err := client.CreateCategory(ctx, "autobgm", "/downloads"); err != nil {
		t.Fatalf("CreateCategory: %v", err)
	}
	if err := client.SetLocation(ctx, "hash1", "/media/Anime/Show/Season 1"); err != nil {
		t.Fatalf("SetLocation: %v", err)
	}
	if err := client.AddTags(ctx, "hash1", "renamed", "s1"); err != nil {
		t.Fatalf("AddTags: %v", err)
	}
	if err := client.DeleteTorrents(ctx, []string{"hash1", "hash2"}, true); err != nil {
		t.Fatalf("DeleteTorrents: %v", err)
	}
	paused, err := client.ListTorrents(ctx, "paused", "autobgm", "")
	if err != nil {
		t.Fatalf("ListTorrents: %v", err)
	}
	if len(paused) != 2 || paused[0].Hash != "h1" || paused[1].Hash != "h3" {
		t.Fatalf("unexpected paused torrents: %+v", paused)
	}
}

func TestRenameFile(t *testing.T) {
	t.Run("success on first verification", func(t *testing.T) {
		var listCalls atomic.Int32
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/api/v2/auth/login":
				w.WriteHeader(http.StatusNoContent)
			case "/api/v2/torrents/renameFile":
				_ = r.ParseForm()
				if r.Form.Get("hash") != "h1" || r.Form.Get("oldPath") != "old.mkv" || r.Form.Get("newPath") != "S01E01.mkv" {
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				w.WriteHeader(http.StatusNoContent)
			case "/api/v2/torrents/files":
				listCalls.Add(1)
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `[{"index":0,"name":"S01E01.mkv","size":100,"progress":1}]`)
			default:
				http.NotFound(w, r)
			}
		}))
		defer ts.Close()

		client := testClient(ts)
		if err := client.RenameFile(context.Background(), "h1", "old.mkv", "S01E01.mkv"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got := listCalls.Load(); got != 1 {
			t.Fatalf("expected 1 ListFiles call, got %d", got)
		}
	})

	t.Run("delayed verification retry succeeds on 3rd attempt", func(t *testing.T) {
		var listCalls atomic.Int32
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/api/v2/auth/login":
				w.WriteHeader(http.StatusNoContent)
			case "/api/v2/torrents/renameFile":
				w.WriteHeader(http.StatusOK)
			case "/api/v2/torrents/files":
				n := listCalls.Add(1)
				w.Header().Set("Content-Type", "application/json")
				if n < 3 {
					_, _ = io.WriteString(w, `[{"index":0,"name":"old.mkv","size":100,"progress":1}]`)
					return
				}
				_, _ = io.WriteString(w, `[{"index":0,"name":"S01E01.mkv","size":100,"progress":1}]`)
			default:
				http.NotFound(w, r)
			}
		}))
		defer ts.Close()

		client := testClient(ts)
		if err := client.RenameFile(context.Background(), "h1", "old.mkv", "S01E01.mkv"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got := listCalls.Load(); got != 3 {
			t.Fatalf("expected 3 ListFiles calls, got %d", got)
		}
	})

	t.Run("409 conflict returns ErrDestinationExists", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/api/v2/auth/login":
				w.WriteHeader(http.StatusNoContent)
			case "/api/v2/torrents/renameFile":
				w.WriteHeader(http.StatusConflict)
			default:
				http.NotFound(w, r)
			}
		}))
		defer ts.Close()

		client := testClient(ts)
		err := client.RenameFile(context.Background(), "h1", "old.mkv", "S01E01.mkv")
		if !errors.Is(err, ErrDestinationExists) {
			t.Fatalf("expected ErrDestinationExists, got %v", err)
		}
	})

	t.Run("verification never reflects rename", func(t *testing.T) {
		var listCalls atomic.Int32
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/api/v2/auth/login":
				w.WriteHeader(http.StatusNoContent)
			case "/api/v2/torrents/renameFile":
				w.WriteHeader(http.StatusNoContent)
			case "/api/v2/torrents/files":
				listCalls.Add(1)
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `[{"index":0,"name":"old.mkv","size":100,"progress":1}]`)
			default:
				http.NotFound(w, r)
			}
		}))
		defer ts.Close()

		client := testClient(ts)
		err := client.RenameFile(context.Background(), "h1", "old.mkv", "S01E01.mkv")
		if err == nil {
			t.Fatal("expected error when rename is never reflected")
		}
		if got := listCalls.Load(); got != 3 {
			t.Fatalf("expected 3 ListFiles attempts, got %d", got)
		}
	})
}

func TestCreateCategoryIdempotentOn409(t *testing.T) {
	t.Run("category already exists", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/api/v2/auth/login":
				w.WriteHeader(http.StatusNoContent)
			case "/api/v2/torrents/createCategory":
				w.WriteHeader(http.StatusConflict)
				_, _ = io.WriteString(w, "无法创建分类")
			case "/api/v2/torrents/categories":
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"autobgm":{"name":"autobgm","savePath":"/media"}}`)
			default:
				http.NotFound(w, r)
			}
		}))
		defer ts.Close()

		client := testClient(ts)
		if err := client.CreateCategory(context.Background(), "autobgm", "/media"); err != nil {
			t.Fatalf("expected nil when category already exists, got %v", err)
		}
	})

	t.Run("category missing on 409", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/api/v2/auth/login":
				w.WriteHeader(http.StatusNoContent)
			case "/api/v2/torrents/createCategory":
				w.WriteHeader(http.StatusConflict)
				_, _ = io.WriteString(w, "invalid category")
			case "/api/v2/torrents/categories":
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{}`)
			default:
				http.NotFound(w, r)
			}
		}))
		defer ts.Close()

		client := testClient(ts)
		if err := client.CreateCategory(context.Background(), "autobgm", "/media"); err == nil {
			t.Fatal("expected error when category does not exist on 409")
		}
	})
}
