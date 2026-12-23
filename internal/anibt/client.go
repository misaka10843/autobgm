package anibt

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/misaka10843/autobgm/internal/config"
)

const userAgent = "misaka10843/autobgm (https://github.com/misaka10843/autobgm)"

type SearchItem struct {
	BGMID         int     `json:"bgm_id"`
	Name          string  `json:"name"`
	NameCN        string  `json:"name_cn"`
	Date          string  `json:"date"`
	Year          string  `json:"year"`
	Image         string  `json:"image"`
	Rating        float64 `json:"rating"`
	TotalEpisodes int     `json:"total_episodes"`
	SeasonYear    int     `json:"season_year"`
}

type SeriesNumberMap struct {
	SeriesFrom  int `json:"series_from"`
	SeriesTo    int `json:"series_to"`
	EpisodeFrom int `json:"episode_from"`
}

type GroupInfo struct {
	GroupID           string `json:"group_id"`
	Slug              string `json:"slug"`
	Name              string `json:"name"`
	Status            string `json:"status"`
	TotalReleases     int    `json:"total_releases"`
	PublishedEpisodes []int  `json:"published_episodes"`
	ProgressEpisodes  []int  `json:"progress_episodes"`
	RSSURL            string `json:"rss_url"`
}

type AnimeGroups struct {
	BGMID                  int               `json:"bgm_id"`
	Title                  string            `json:"title"`
	JapaneseTitle          string            `json:"japanese_title"`
	SeriesNumberMap        []SeriesNumberMap `json:"series_number_map"`
	SuggestedEpisodeOffset int               `json:"suggested_episode_offset"`
	Groups                 []GroupInfo       `json:"groups"`
}

type SeasonAnimeItem struct {
	BGMID           int     `json:"bgm_id"`
	Title           string  `json:"title"`
	JapaneseTitle   string  `json:"japanese_title"`
	Cover           string  `json:"cover"`
	Format          string  `json:"format"`
	Rating          float64 `json:"rating"`
	Episodes        int     `json:"episodes"`
	AiringAt        int64   `json:"airing_at"`
	ScheduleStatus  string  `json:"schedule_status"`
	Weekday         int     `json:"weekday"`
	WeekdayLabel    string  `json:"weekday_label"`
	RSSReleaseCount int     `json:"rss_release_count"`
	HasRelease      bool    `json:"has_release"`
	SeasonYear      int     `json:"season_year"`
	SeasonLabel     string  `json:"season_label"`
	PremiereDate    string  `json:"premiere_date"`
}

type SeasonWeekday struct {
	Weekday int               `json:"weekday"`
	Label   string            `json:"label"`
	Animes  []SeasonAnimeItem `json:"animes"`
}

type SeasonCatalog struct {
	CurrentSeason    string          `json:"current_season"`
	RequestedSeason  string          `json:"requested_season"`
	AvailableSeasons []string        `json:"available_seasons"`
	ByWeekday        []SeasonWeekday `json:"by_weekday"`
}

type Client struct {
	cfgFn           func() config.AniBTConfig
	fallbackProxyFn func() string
	httpClient      *http.Client
}

func NewClient(cfgFn func() config.AniBTConfig, fallbackProxyFn func() string) *Client {
	return &Client{
		cfgFn:           cfgFn,
		fallbackProxyFn: fallbackProxyFn,
		httpClient:      &http.Client{Timeout: 15 * time.Second},
	}
}

func (c *Client) baseURL() (string, error) {
	base := strings.TrimRight(strings.TrimSpace(c.cfgFn().BaseURL), "/")
	if base == "" {
		return "", fmt.Errorf("anibt base url is empty")
	}
	return base, nil
}

func (c *Client) httpClientWithProxy() (*http.Client, bool, error) {
	proxyStr := strings.TrimSpace(c.cfgFn().Proxy)
	if proxyStr == "" && c.fallbackProxyFn != nil {
		proxyStr = strings.TrimSpace(c.fallbackProxyFn())
	}
	if proxyStr == "" {
		return c.httpClient, false, nil
	}
	proxyURL, err := url.Parse(proxyStr)
	if err != nil {
		return nil, false, fmt.Errorf("parse anibt proxy url: %w", err)
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = http.ProxyURL(proxyURL)
	return &http.Client{Timeout: 15 * time.Second, Transport: tr}, true, nil
}

func (c *Client) getJSON(ctx context.Context, reqURL string, dst any) (bool, error) {
	httpClient, proxyEnabled, err := c.httpClientWithProxy()
	if err != nil {
		return false, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return proxyEnabled, fmt.Errorf("create anibt request: %w", err)
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := httpClient.Do(req)
	if err != nil {
		slog.Warn("anibt request failed", "url", reqURL, "proxy", proxyEnabled, "err", err)
		return proxyEnabled, fmt.Errorf("fetch %s: %w", reqURL, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		io.Copy(io.Discard, resp.Body)
		slog.Warn("anibt bad status", "url", reqURL, "proxy", proxyEnabled, "status", resp.StatusCode)
		return proxyEnabled, fmt.Errorf("anibt %s returned HTTP %d", reqURL, resp.StatusCode)
	}

	if err := json.NewDecoder(resp.Body).Decode(dst); err != nil {
		return proxyEnabled, fmt.Errorf("decode anibt %s: %w", reqURL, err)
	}
	return proxyEnabled, nil
}

type apiSearchResponse struct {
	OK   bool `json:"ok"`
	Data []struct {
		BGMID         int     `json:"bgmId"`
		Name          string  `json:"name"`
		NameCN        string  `json:"nameCn"`
		Date          *string `json:"date"`
		Image         string  `json:"image"`
		Rating        float64 `json:"rating"`
		TotalEpisodes int     `json:"totalEpisodes"`
		SeasonYear    *int    `json:"seasonYear"`
	} `json:"data"`
}

func (c *Client) SearchBGM(ctx context.Context, query string, limit int) ([]SearchItem, error) {
	base, err := c.baseURL()
	if err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 25 {
		limit = 10
	}
	reqURL := fmt.Sprintf("%s/api/bgm/search?q=%s&limit=%d", base, url.QueryEscape(query), limit)

	var raw apiSearchResponse
	proxyEnabled, err := c.getJSON(ctx, reqURL, &raw)
	if err != nil {
		return nil, err
	}
	if !raw.OK {
		return nil, fmt.Errorf("anibt search returned ok=false")
	}

	items := make([]SearchItem, 0, len(raw.Data))
	for _, it := range raw.Data {
		date := ""
		if it.Date != nil {
			date = *it.Date
		}
		seasonYear := 0
		if it.SeasonYear != nil {
			seasonYear = *it.SeasonYear
		}
		year := ""
		if len(date) >= 4 {
			year = date[:4]
		} else if seasonYear > 0 {
			year = strconv.Itoa(seasonYear)
		}
		items = append(items, SearchItem{
			BGMID:         it.BGMID,
			Name:          it.Name,
			NameCN:        it.NameCN,
			Date:          date,
			Year:          year,
			Image:         it.Image,
			Rating:        it.Rating,
			TotalEpisodes: it.TotalEpisodes,
			SeasonYear:    seasonYear,
		})
	}
	slog.Info("searched anibt bgm", "query", query, "count", len(items), "proxy", proxyEnabled)
	return items, nil
}

type apiAnimeGroupsResponse struct {
	OK   bool `json:"ok"`
	Data struct {
		BGMID int `json:"bgmId"`
		Title struct {
			Primary  string `json:"primary"`
			Chinese  string `json:"chinese"`
			Japanese string `json:"japanese"`
		} `json:"title"`
		SeriesNumberMap []struct {
			SeriesFrom  int `json:"seriesFrom"`
			SeriesTo    int `json:"seriesTo"`
			EpisodeFrom int `json:"episodeFrom"`
		} `json:"seriesNumberMap"`
		Groups []struct {
			GroupID           string `json:"groupId"`
			Slug              string `json:"slug"`
			Name              string `json:"name"`
			Status            string `json:"status"`
			TotalReleases     int    `json:"totalReleases"`
			PublishedEpisodes []int  `json:"publishedEpisodes"`
			ProgressEpisodes  []int  `json:"progressEpisodes"`
		} `json:"groups"`
	} `json:"data"`
}

func (c *Client) GetAnimeGroups(ctx context.Context, bgmID int) (*AnimeGroups, error) {
	base, err := c.baseURL()
	if err != nil {
		return nil, err
	}
	reqURL := fmt.Sprintf("%s/api/anime/groups?bgmId=%d", base, bgmID)

	var raw apiAnimeGroupsResponse
	proxyEnabled, err := c.getJSON(ctx, reqURL, &raw)
	if err != nil {
		return nil, err
	}
	if !raw.OK {
		return nil, fmt.Errorf("anibt anime groups returned ok=false")
	}

	numMap := make([]SeriesNumberMap, 0, len(raw.Data.SeriesNumberMap))
	suggestedOffset := 0
	for i, m := range raw.Data.SeriesNumberMap {
		numMap = append(numMap, SeriesNumberMap{
			SeriesFrom:  m.SeriesFrom,
			SeriesTo:    m.SeriesTo,
			EpisodeFrom: m.EpisodeFrom,
		})
		if i == 0 && m.SeriesFrom > m.EpisodeFrom {
			suggestedOffset = m.EpisodeFrom - m.SeriesFrom
		}
	}

	title := raw.Data.Title.Chinese
	if title == "" {
		title = raw.Data.Title.Primary
	}
	if title == "" {
		title = raw.Data.Title.Japanese
	}

	groups := make([]GroupInfo, 0, len(raw.Data.Groups))
	for _, g := range raw.Data.Groups {
		pubEps := g.PublishedEpisodes
		if pubEps == nil {
			pubEps = []int{}
		}
		progEps := g.ProgressEpisodes
		if progEps == nil {
			progEps = []int{}
		}
		rssURL := fmt.Sprintf("%s/rss/anime.xml?bgmId=%d&groupSlug=%s", base, bgmID, url.QueryEscape(g.Slug))
		groups = append(groups, GroupInfo{
			GroupID:           g.GroupID,
			Slug:              g.Slug,
			Name:              g.Name,
			Status:            g.Status,
			TotalReleases:     g.TotalReleases,
			PublishedEpisodes: pubEps,
			ProgressEpisodes:  progEps,
			RSSURL:            rssURL,
		})
	}

	slog.Info("fetched anibt anime groups", "bgm_id", bgmID, "groups", len(groups), "suggested_offset", suggestedOffset, "proxy", proxyEnabled)
	return &AnimeGroups{
		BGMID:                  raw.Data.BGMID,
		Title:                  title,
		JapaneseTitle:          raw.Data.Title.Japanese,
		SeriesNumberMap:        numMap,
		SuggestedEpisodeOffset: suggestedOffset,
		Groups:                 groups,
	}, nil
}

type apiSeasonCatalogResponse struct {
	OK   bool `json:"ok"`
	Data struct {
		CurrentSeason    string   `json:"currentSeason"`
		RequestedSeason  string   `json:"requestedSeason"`
		AvailableSeasons []string `json:"availableSeasons"`
		ByWeekday        []struct {
			Weekday      int    `json:"weekday"`
			WeekdayLabel string `json:"weekdayLabel"`
			Animes       []struct {
				BGMID int    `json:"bgmId"`
				Cover string `json:"cover"`
				Title struct {
					Primary  string `json:"primary"`
					Chinese  string `json:"chinese"`
					Japanese string `json:"japanese"`
				} `json:"title"`
				Format          string  `json:"format"`
				Rating          float64 `json:"rating"`
				Episodes        int     `json:"episodes"`
				AiringAt        *int64  `json:"airingAt"`
				ScheduleStatus  string  `json:"scheduleStatus"`
				Weekday         int     `json:"weekday"`
				WeekdayLabel    string  `json:"weekdayLabel"`
				RSSReleaseCount int     `json:"rssReleaseCount"`
				HasRelease      bool    `json:"hasRelease"`
				SeasonYear      int     `json:"seasonYear"`
				SeasonLabel     string  `json:"seasonLabel"`
				PremiereDate    *string `json:"premiereDate"`
			} `json:"animes"`
		} `json:"byWeekday"`
	} `json:"data"`
}

func (c *Client) GetSeasonAnime(ctx context.Context, season string) (*SeasonCatalog, error) {
	base, err := c.baseURL()
	if err != nil {
		return nil, err
	}
	reqURL := base + "/api/seasons/anime"
	if s := strings.TrimSpace(season); s != "" {
		reqURL += "?season=" + url.QueryEscape(s)
	}

	var raw apiSeasonCatalogResponse
	proxyEnabled, err := c.getJSON(ctx, reqURL, &raw)
	if err != nil {
		return nil, err
	}
	if !raw.OK {
		return nil, fmt.Errorf("anibt seasons anime returned ok=false")
	}

	avail := raw.Data.AvailableSeasons
	if avail == nil {
		avail = []string{}
	}
	days := make([]SeasonWeekday, 0, len(raw.Data.ByWeekday))
	for _, d := range raw.Data.ByWeekday {
		wd := d.Weekday - 1
		if wd < 0 || wd > 6 {
			continue
		}
		animes := make([]SeasonAnimeItem, 0, len(d.Animes))
		for _, a := range d.Animes {
			title := a.Title.Chinese
			if title == "" {
				title = a.Title.Primary
			}
			if title == "" {
				title = a.Title.Japanese
			}
			premiere := ""
			if a.PremiereDate != nil {
				premiere = *a.PremiereDate
			}
			var airingAt int64
			if a.AiringAt != nil {
				airingAt = *a.AiringAt
			}
			animes = append(animes, SeasonAnimeItem{
				BGMID:           a.BGMID,
				Title:           title,
				JapaneseTitle:   a.Title.Japanese,
				Cover:           a.Cover,
				Format:          a.Format,
				Rating:          a.Rating,
				Episodes:        a.Episodes,
				AiringAt:        airingAt,
				ScheduleStatus:  a.ScheduleStatus,
				Weekday:         wd,
				WeekdayLabel:    a.WeekdayLabel,
				RSSReleaseCount: a.RSSReleaseCount,
				HasRelease:      a.HasRelease,
				SeasonYear:      a.SeasonYear,
				SeasonLabel:     a.SeasonLabel,
				PremiereDate:    premiere,
			})
		}
		days = append(days, SeasonWeekday{
			Weekday: wd,
			Label:   d.WeekdayLabel,
			Animes:  animes,
		})
	}

	slog.Info("fetched anibt season catalog", "season", raw.Data.RequestedSeason, "days", len(days), "proxy", proxyEnabled)
	return &SeasonCatalog{
		CurrentSeason:    raw.Data.CurrentSeason,
		RequestedSeason:  raw.Data.RequestedSeason,
		AvailableSeasons: avail,
		ByWeekday:        days,
	}, nil
}
