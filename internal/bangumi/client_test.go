package bangumi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/misaka10843/autobgm/internal/config"
)

func TestGetSubject(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("expected GET, got %s", r.Method)
		}
		if r.URL.Path != "/v0/subjects/413741" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		if got := r.Header.Get("User-Agent"); got != userAgent {
			t.Errorf("unexpected User-Agent %q", got)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer secret-token" {
			t.Errorf("unexpected Authorization %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{
			"id": 413741,
			"name": "葬送のフリーレン",
			"name_cn": "葬送的芙莉莲",
			"date": "2023-09-29",
			"images": {
				"large": "https://lain.bgm.tv/pic/cover/l/13/c5/413741.jpg"
			}
		}`))
	}))
	defer srv.Close()

	client := NewClient(
		func() config.BangumiConfig {
			return config.BangumiConfig{
				BaseURL:     srv.URL,
				AccessToken: "secret-token",
			}
		},
		func() config.MikanConfig { return config.MikanConfig{} },
	)

	subj, err := client.GetSubject(context.Background(), 413741)
	if err != nil {
		t.Fatalf("GetSubject returned error: %v", err)
	}
	if subj.ID != 413741 {
		t.Errorf("ID = %d, want 413741", subj.ID)
	}
	if subj.Name != "葬送のフリーレン" {
		t.Errorf("Name = %q, want 葬送のフリーレン", subj.Name)
	}
	if subj.NameCN != "葬送的芙莉莲" {
		t.Errorf("NameCN = %q, want 葬送的芙莉莲", subj.NameCN)
	}
	if subj.Date != "2023-09-29" {
		t.Errorf("Date = %q, want 2023-09-29", subj.Date)
	}
	if subj.Year != "2023" {
		t.Errorf("Year = %q, want 2023", subj.Year)
	}
	if subj.PosterURL != "https://lain.bgm.tv/pic/cover/l/13/c5/413741.jpg" {
		t.Errorf("PosterURL = %q", subj.PosterURL)
	}
}

func TestGetSubjectHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "" {
			t.Errorf("expected empty Authorization when no token, got %q", got)
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	client := NewClient(
		func() config.BangumiConfig {
			return config.BangumiConfig{BaseURL: srv.URL}
		},
		func() config.MikanConfig { return config.MikanConfig{} },
	)

	if _, err := client.GetSubject(context.Background(), 999999); err == nil {
		t.Fatal("expected error for 404 response, got nil")
	}
}

func TestSearchSubjects(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if r.URL.Path != "/v0/search/subjects" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		if r.URL.Query().Get("limit") != "5" {
			t.Errorf("unexpected limit %q", r.URL.Query().Get("limit"))
		}
		if got := r.Header.Get("User-Agent"); got != userAgent {
			t.Errorf("unexpected User-Agent %q", got)
		}

		var reqBody struct {
			Keyword string `json:"keyword"`
			Filter  struct {
				Type []int `json:"type"`
			} `json:"filter"`
		}
		if err := json.NewDecoder(r.Body).Decode(&reqBody); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		if reqBody.Keyword != "芙莉莲" {
			t.Errorf("keyword = %q, want 芙莉莲", reqBody.Keyword)
		}
		if len(reqBody.Filter.Type) != 1 || reqBody.Filter.Type[0] != 2 {
			t.Errorf("filter.type = %v, want [2]", reqBody.Filter.Type)
		}

		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{
			"total": 2,
			"data": [
				{
					"id": 413741,
					"name": "葬送のフリーレン",
					"name_cn": "葬送的芙莉莲",
					"date": "2023-09-29",
					"images": {"common": "https://lain.bgm.tv/pic/cover/c/413741.jpg"}
				},
				{
					"id": 515759,
					"name": "葬送のフリーレン 第2期",
					"name_cn": "",
					"date": "2026-01-01",
					"image": "https://lain.bgm.tv/pic/cover/l/515759.jpg"
				}
			]
		}`))
	}))
	defer srv.Close()

	client := NewClient(
		func() config.BangumiConfig {
			return config.BangumiConfig{BaseURL: srv.URL}
		},
		func() config.MikanConfig { return config.MikanConfig{} },
	)

	subjects, err := client.SearchSubjects(context.Background(), "芙莉莲", 5)
	if err != nil {
		t.Fatalf("SearchSubjects returned error: %v", err)
	}
	if len(subjects) != 2 {
		t.Fatalf("len(subjects) = %d, want 2", len(subjects))
	}
	if subjects[0].ID != 413741 || subjects[0].Year != "2023" || subjects[0].PosterURL != "https://lain.bgm.tv/pic/cover/c/413741.jpg" {
		t.Errorf("unexpected subjects[0]: %+v", subjects[0])
	}
	if DisplayTitle(subjects[0]) != "葬送的芙莉莲" {
		t.Errorf("DisplayTitle(subjects[0]) = %q", DisplayTitle(subjects[0]))
	}
	if subjects[1].ID != 515759 || subjects[1].PosterURL != "https://lain.bgm.tv/pic/cover/l/515759.jpg" {
		t.Errorf("unexpected subjects[1]: %+v", subjects[1])
	}
	if DisplayTitle(subjects[1]) != "葬送のフリーレン 第2期" {
		t.Errorf("DisplayTitle(subjects[1]) = %q", DisplayTitle(subjects[1]))
	}
}

func TestParseMikanBangumiPage(t *testing.T) {
	pageHTML := `<!DOCTYPE html>
<html>
<body>
<div class="pull-left leftbar-container">
	<div class="bangumi-poster" style="background-image: url('/images/Bangumi/202309/f87a0692.jpg?width=400&height=560&format=webp');"></div>
	<p class="bangumi-title">葬送的芙莉莲 <a href="/RSS/Bangumi?bangumiId=3141" class="mikan-rss"><i class="fa fa-rss"></i></a></p>
	<p class="bangumi-info">Bangumi番组计划链接：<br /><a class="w-other-c" target="_blank" href="https://bgm.tv/subject/413741">https://bgm.tv/subject/413741</a></p>
</div>
</body>
</html>`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/bangumi/3141" {
			http.NotFound(w, r)
			return
		}
		if r.URL.Path != "/Home/Bangumi/3141" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(pageHTML))
	}))
	defer srv.Close()

	client := NewClient(
		func() config.BangumiConfig { return config.BangumiConfig{} },
		func() config.MikanConfig { return config.MikanConfig{} },
	)

	detail, err := client.ParseMikanBangumiPage(context.Background(), srv.URL, "3141")
	if err != nil {
		t.Fatalf("ParseMikanBangumiPage returned error: %v", err)
	}
	if detail.MikanID != "3141" {
		t.Errorf("MikanID = %q, want 3141", detail.MikanID)
	}
	if detail.Title != "葬送的芙莉莲" {
		t.Errorf("Title = %q, want 葬送的芙莉莲", detail.Title)
	}
	wantPoster := srv.URL + "/images/Bangumi/202309/f87a0692.jpg?width=400&height=560&format=webp"
	if detail.PosterURL != wantPoster {
		t.Errorf("PosterURL = %q, want %q", detail.PosterURL, wantPoster)
	}
	if detail.BangumiID != 413741 {
		t.Errorf("BangumiID = %d, want 413741", detail.BangumiID)
	}
}

func TestParseMikanBangumiPageWithProxy(t *testing.T) {
	proxyHit := false
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxyHit = true
		if strings.HasSuffix(r.URL.Path, "/api/v1/bangumi/1234") {
			http.NotFound(w, r)
			return
		}
		if !strings.HasSuffix(r.URL.Path, "/Home/Bangumi/1234") {
			t.Errorf("unexpected proxied path %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(`<div class="bangumi-poster" style="background-image: url(&quot;https://cdn.example.com/poster.jpg&quot;)"></div><p class="bangumi-title">Proxy Anime</p><a href="https://bangumi.tv/subject/55555">bgm</a>`))
	}))
	defer proxySrv.Close()

	client := NewClient(
		func() config.BangumiConfig { return config.BangumiConfig{} },
		func() config.MikanConfig { return config.MikanConfig{Proxy: proxySrv.URL} },
	)

	detail, err := client.ParseMikanBangumiPage(context.Background(), "http://mikan.invalid", "1234")
	if err != nil {
		t.Fatalf("ParseMikanBangumiPage with proxy returned error: %v", err)
	}
	if !proxyHit {
		t.Fatal("expected request to go through proxy")
	}
	if detail.Title != "Proxy Anime" || detail.BangumiID != 55555 || detail.PosterURL != "https://cdn.example.com/poster.jpg" {
		t.Errorf("unexpected detail: %+v", detail)
	}
}

func TestExtractBangumiIDFromHTML(t *testing.T) {
	tests := []struct {
		name string
		html string
		want int
	}{
		{
			name: "bgm.tv https link",
			html: `<a href="https://bgm.tv/subject/413741">link</a>`,
			want: 413741,
		},
		{
			name: "bangumi.tv http link",
			html: `<a href="http://bangumi.tv/subject/12345">link</a>`,
			want: 12345,
		},
		{
			name: "no bangumi link",
			html: `<a href="https://example.com/subject/999">other</a>`,
			want: 0,
		},
		{
			name: "empty html",
			html: "",
			want: 0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := ExtractBangumiIDFromHTML(tc.html); got != tc.want {
				t.Errorf("ExtractBangumiIDFromHTML() = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestWeekdayFromDateAndCalendar(t *testing.T) {
	// 2023-09-29 is Friday (4 in 0=Mon..6=Sun).
	if got := weekdayFromDate("2023-09-29"); got != 4 {
		t.Fatalf("weekdayFromDate(2023-09-29) = %d, want 4", got)
	}
	// 2023-10-01 is Sunday (6 in 0=Mon..6=Sun).
	if got := weekdayFromDate("2023-10-01"); got != 6 {
		t.Fatalf("weekdayFromDate(2023-10-01) = %d, want 6", got)
	}
	if got := weekdayFromDate("invalid"); got != -1 {
		t.Fatalf("weekdayFromDate(invalid) = %d, want -1", got)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/calendar" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`[
			{
				"weekday": {"id": 5, "cn": "星期五"},
				"items": [
					{
						"id": 400602,
						"name": "葬送のフリーレン",
						"name_cn": "葬送的芙莉莲",
						"air_date": "2023-09-29",
						"images": {"common": "https://lain.bgm.tv/pic/cover/c/400602.jpg"}
					}
				]
			}
		]`))
	}))
	defer srv.Close()

	client := NewClient(
		func() config.BangumiConfig { return config.BangumiConfig{BaseURL: srv.URL} },
		func() config.MikanConfig { return config.MikanConfig{} },
	)

	days, err := client.GetCalendar(context.Background())
	if err != nil {
		t.Fatalf("GetCalendar returned error: %v", err)
	}
	if len(days) != 1 || days[0].Weekday != 4 || days[0].Label != "星期五" {
		t.Fatalf("unexpected days: %+v", days)
	}
	if len(days[0].Items) != 1 || days[0].Items[0].ID != 400602 || days[0].Items[0].Year != "2023" || days[0].Items[0].AirWeekday != 4 {
		t.Fatalf("unexpected calendar item: %+v", days[0].Items)
	}
}

func TestGetSubjectWithProxy(t *testing.T) {
	proxyHit := false
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxyHit = true
		if r.URL.Path != "/v0/subjects/413741" {
			t.Errorf("unexpected proxied path %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"id":413741,"name":"16bitセンセーション","name_cn":"16bit的感动","date":"2023-10-04"}`))
	}))
	defer proxySrv.Close()

	client := NewClient(
		func() config.BangumiConfig { return config.BangumiConfig{BaseURL: "http://api.bgm.invalid"} },
		func() config.MikanConfig { return config.MikanConfig{Proxy: proxySrv.URL} },
	)

	subj, err := client.GetSubject(context.Background(), 413741)
	if err != nil {
		t.Fatalf("GetSubject with proxy error: %v", err)
	}
	if !proxyHit {
		t.Fatal("expected Bangumi GetSubject to go through configured proxy")
	}
	if subj.Year != "2023" || subj.AirWeekday != 2 {
		t.Fatalf("unexpected subject: %+v", subj)
	}
}
