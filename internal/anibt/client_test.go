package anibt

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/misaka10843/autobgm/internal/config"
)

func TestSearchBGM(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/bgm/search" || r.URL.Query().Get("q") != "药屋" {
			t.Errorf("unexpected request: %s", r.URL.String())
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{
			"ok": true,
			"data": [
				{
					"bgmId": 568244,
					"name": "薬屋のひとりごと 第3期",
					"nameCn": "药屋少女的呢喃 第三季",
					"date": null,
					"image": "https://r2.anibt.net/cover.webp",
					"rating": 8.1,
					"totalEpisodes": 12,
					"seasonYear": 2026
				}
			]
		}`))
	}))
	defer srv.Close()

	client := NewClient(func() config.AniBTConfig { return config.AniBTConfig{BaseURL: srv.URL} }, nil)
	items, err := client.SearchBGM(context.Background(), "药屋", 5)
	if err != nil {
		t.Fatalf("SearchBGM error: %v", err)
	}
	if len(items) != 1 || items[0].BGMID != 568244 || items[0].Year != "2026" {
		t.Fatalf("unexpected items: %+v", items)
	}
}

func TestGetAnimeGroupsSeriesOffsetAndRSSURL(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/anime/groups" || r.URL.Query().Get("bgmId") != "568244" {
			t.Errorf("unexpected request: %s", r.URL.String())
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{
			"ok": true,
			"data": {
				"bgmId": 568244,
				"title": {
					"primary": "药屋少女的呢喃 第三季",
					"chinese": "药屋少女的呢喃 第三季",
					"japanese": "薬屋のひとりごと 第3期"
				},
				"seriesNumberMap": [
					{"seriesFrom": 49, "seriesTo": 60, "episodeFrom": 1}
				],
				"groups": [
					{
						"groupId": "org_1",
						"slug": "kirara-fantasia",
						"name": "Kirara Fantasia",
						"status": "ACTIVE",
						"totalReleases": 12,
						"publishedEpisodes": [49, 50],
						"progressEpisodes": [1, 2]
					}
				]
			}
		}`))
	}))
	defer srv.Close()

	client := NewClient(func() config.AniBTConfig { return config.AniBTConfig{BaseURL: srv.URL} }, nil)
	res, err := client.GetAnimeGroups(context.Background(), 568244)
	if err != nil {
		t.Fatalf("GetAnimeGroups error: %v", err)
	}
	if res.SuggestedEpisodeOffset != -48 {
		t.Fatalf("SuggestedEpisodeOffset = %d, want -48", res.SuggestedEpisodeOffset)
	}
	if len(res.Groups) != 1 {
		t.Fatalf("expected 1 group, got %d", len(res.Groups))
	}
	wantRSS := srv.URL + "/rss/anime.xml?bgmId=568244&groupSlug=kirara-fantasia"
	if res.Groups[0].RSSURL != wantRSS {
		t.Fatalf("RSSURL = %q, want %q", res.Groups[0].RSSURL, wantRSS)
	}
}

func TestGetSeasonAnimeAndProxyFallback(t *testing.T) {
	proxyHit := false
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxyHit = true
		if !strings.HasSuffix(r.URL.Path, "/api/seasons/anime") || r.URL.Query().Get("season") != "2026夏" {
			t.Errorf("unexpected proxied request: %s", r.URL.String())
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{
			"ok": true,
			"data": {
				"currentSeason": "2026夏",
				"requestedSeason": "2026夏",
				"availableSeasons": ["2026春", "2026夏"],
				"byWeekday": [
					{
						"weekday": 1,
						"weekdayLabel": "周一",
						"animes": [
							{
								"bgmId": 590786,
								"cover": "https://r2.anibt.net/a.jpg",
								"title": {"primary": "Test Anime", "chinese": "测试动画", "japanese": "テスト"},
								"format": "TV",
								"rating": 6.5,
								"episodes": 12,
								"airingAt": 1783339200,
								"scheduleStatus": "scheduled",
								"weekday": 1,
								"weekdayLabel": "周一",
								"rssReleaseCount": 12,
								"hasRelease": true,
								"seasonYear": 2026,
								"seasonLabel": "2026夏",
								"premiereDate": null
							}
						]
					}
				]
			}
		}`))
	}))
	defer proxySrv.Close()

	client := NewClient(
		func() config.AniBTConfig { return config.AniBTConfig{BaseURL: "http://anibt.invalid"} },
		func() string { return proxySrv.URL },
	)
	cat, err := client.GetSeasonAnime(context.Background(), "2026夏")
	if err != nil {
		t.Fatalf("GetSeasonAnime error: %v", err)
	}
	if !proxyHit {
		t.Fatal("expected request to use fallback proxy")
	}
	got := cat.ByWeekday[0].Animes[0]
	if len(cat.ByWeekday) != 1 || cat.ByWeekday[0].Weekday != 0 || got.BGMID != 590786 || got.AiringAt != 1783339200 || got.ScheduleStatus != "scheduled" {
		t.Fatalf("unexpected catalog: %+v", cat)
	}
}
