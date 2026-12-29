package bangumi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"

	"github.com/misaka10843/autobgm/internal/config"
)

// Bangumi.tv API v0 requires a descriptive User-Agent header.
const userAgent = "misaka10843/autobgm (https://github.com/misaka10843/autobgm)"

var (
	bangumiIDRe = regexp.MustCompile(`(?:bgm\.tv|bangumi\.tv)/subject/(\d+)`)
	posterURLRe = regexp.MustCompile(`url\(\s*['"]?([^'")\s]+)['"]?\s*\)`)
)

type Subject struct {
	ID            int    `json:"id"`
	Name          string `json:"name"`
	NameCN        string `json:"name_cn"`
	Date          string `json:"date"`
	Year          string `json:"year"`
	TotalEpisodes int    `json:"total_episodes"`
	PosterURL     string `json:"poster_url"`
	AirWeekday    int    `json:"air_weekday"`
}

type CalendarDay struct {
	Weekday int       `json:"weekday"`
	Label   string    `json:"label"`
	Items   []Subject `json:"items"`
}

type MikanDetail struct {
	MikanID       string
	Title         string
	PosterURL     string
	BangumiID     int
	Year          string
	AirWeekday    int
	TotalEpisodes int
}

type Client struct {
	cfgFn      func() config.BangumiConfig
	mikanCfgFn func() config.MikanConfig
	httpClient *http.Client
}

func NewClient(cfgFn func() config.BangumiConfig, mikanCfgFn func() config.MikanConfig) *Client {
	return &Client{
		cfgFn:      cfgFn,
		mikanCfgFn: mikanCfgFn,
		httpClient: &http.Client{Timeout: 15 * time.Second},
	}
}

type apiImages struct {
	Large  string `json:"large"`
	Common string `json:"common"`
	Medium string `json:"medium"`
}

type apiSubject struct {
	ID            int       `json:"id"`
	Name          string    `json:"name"`
	NameCN        string    `json:"name_cn"`
	Date          string    `json:"date"`
	TotalEpisodes int       `json:"total_episodes"`
	Eps           int       `json:"eps"`
	Image         string    `json:"image"`
	Images        apiImages `json:"images"`
}

func (a apiSubject) toSubject() Subject {
	year := ""
	if len(a.Date) >= 4 {
		year = a.Date[:4]
	}
	poster := a.Images.Large
	if poster == "" {
		poster = a.Images.Common
	}
	if poster == "" {
		poster = a.Images.Medium
	}
	if poster == "" {
		poster = a.Image
	}
	totalEps := a.TotalEpisodes
	if totalEps <= 0 {
		totalEps = a.Eps
	}
	return Subject{
		ID:            a.ID,
		Name:          a.Name,
		NameCN:        a.NameCN,
		Date:          a.Date,
		Year:          year,
		TotalEpisodes: totalEps,
		PosterURL:     poster,
		AirWeekday:    weekdayFromDate(a.Date),
	}
}

func weekdayFromDate(dateStr string) int {
	t, err := time.Parse("2006-01-02", strings.TrimSpace(dateStr))
	if err != nil {
		return -1
	}
	// Convert Go time.Weekday (0=Sun..6=Sat) to 0=Mon..6=Sun.
	return (int(t.Weekday()) + 6) % 7
}

func (c *Client) GetSubject(ctx context.Context, id int) (*Subject, error) {
	cfg := c.cfgFn()
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if baseURL == "" {
		return nil, fmt.Errorf("bangumi base url is empty")
	}

	reqURL := fmt.Sprintf("%s/v0/subjects/%d", baseURL, id)
	httpClient, proxyEnabled, err := c.httpClientWithProxy()
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create bangumi subject request: %w", err)
	}
	setBangumiHeaders(req, cfg.AccessToken)

	resp, err := httpClient.Do(req)
	if err != nil {
		slog.Warn("bangumi subject request failed", "id", id, "url", reqURL, "proxy", proxyEnabled, "err", err)
		return nil, fmt.Errorf("fetch bangumi subject %d: %w", id, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		io.Copy(io.Discard, resp.Body)
		slog.Warn("bangumi subject bad status", "id", id, "url", reqURL, "proxy", proxyEnabled, "status", resp.StatusCode)
		return nil, fmt.Errorf("bangumi subject %d returned HTTP %d", id, resp.StatusCode)
	}

	var raw apiSubject
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, fmt.Errorf("decode bangumi subject %d: %w", id, err)
	}
	s := raw.toSubject()
	slog.Info("fetched bangumi subject", "id", s.ID, "year", s.Year, "weekday", s.AirWeekday, "proxy", proxyEnabled)
	return &s, nil
}

type searchRequest struct {
	Keyword string       `json:"keyword"`
	Filter  searchFilter `json:"filter"`
}

type searchFilter struct {
	Type []int `json:"type"`
}

type searchResponse struct {
	Data []apiSubject `json:"data"`
}

func (c *Client) SearchSubjects(ctx context.Context, keyword string, limit int) ([]Subject, error) {
	cfg := c.cfgFn()
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if baseURL == "" {
		return nil, fmt.Errorf("bangumi base url is empty")
	}
	if limit <= 0 {
		limit = 10
	}

	payload, err := json.Marshal(searchRequest{
		Keyword: keyword,
		Filter:  searchFilter{Type: []int{2}},
	})
	if err != nil {
		return nil, fmt.Errorf("marshal bangumi search request: %w", err)
	}

	reqURL := fmt.Sprintf("%s/v0/search/subjects?limit=%d", baseURL, limit)
	httpClient, proxyEnabled, err := c.httpClientWithProxy()
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, reqURL, bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("create bangumi search request: %w", err)
	}
	setBangumiHeaders(req, cfg.AccessToken)
	req.Header.Set("Content-Type", "application/json")

	resp, err := httpClient.Do(req)
	if err != nil {
		slog.Warn("bangumi search failed", "keyword", keyword, "url", reqURL, "proxy", proxyEnabled, "err", err)
		return nil, fmt.Errorf("search bangumi subjects: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		io.Copy(io.Discard, resp.Body)
		slog.Warn("bangumi search bad status", "keyword", keyword, "url", reqURL, "proxy", proxyEnabled, "status", resp.StatusCode)
		return nil, fmt.Errorf("bangumi search returned HTTP %d", resp.StatusCode)
	}

	var raw searchResponse
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, fmt.Errorf("decode bangumi search response: %w", err)
	}

	subjects := make([]Subject, 0, len(raw.Data))
	for _, item := range raw.Data {
		subjects = append(subjects, item.toSubject())
	}
	slog.Info("searched bangumi subjects", "keyword", keyword, "count", len(subjects), "proxy", proxyEnabled)
	return subjects, nil
}

type apiCalendarDay struct {
	Weekday struct {
		ID int    `json:"id"`
		CN string `json:"cn"`
	} `json:"weekday"`
	Items []struct {
		ID      int       `json:"id"`
		Name    string    `json:"name"`
		NameCN  string    `json:"name_cn"`
		AirDate string    `json:"air_date"`
		Images  apiImages `json:"images"`
	} `json:"items"`
}

func (c *Client) GetCalendar(ctx context.Context) ([]CalendarDay, error) {
	cfg := c.cfgFn()
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if baseURL == "" {
		return nil, fmt.Errorf("bangumi base url is empty")
	}

	reqURL := baseURL + "/calendar"
	httpClient, proxyEnabled, err := c.httpClientWithProxy()
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create bangumi calendar request: %w", err)
	}
	setBangumiHeaders(req, cfg.AccessToken)

	resp, err := httpClient.Do(req)
	if err != nil {
		slog.Warn("bangumi calendar request failed", "url", reqURL, "proxy", proxyEnabled, "err", err)
		return nil, fmt.Errorf("fetch bangumi calendar: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		io.Copy(io.Discard, resp.Body)
		slog.Warn("bangumi calendar bad status", "url", reqURL, "proxy", proxyEnabled, "status", resp.StatusCode)
		return nil, fmt.Errorf("bangumi calendar returned HTTP %d", resp.StatusCode)
	}

	var raw []apiCalendarDay
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, fmt.Errorf("decode bangumi calendar: %w", err)
	}

	days := make([]CalendarDay, 0, len(raw))
	for _, d := range raw {
		wd := d.Weekday.ID - 1
		if wd < 0 || wd > 6 {
			continue
		}
		items := make([]Subject, 0, len(d.Items))
		for _, it := range d.Items {
			s := apiSubject{
				ID:     it.ID,
				Name:   it.Name,
				NameCN: it.NameCN,
				Date:   it.AirDate,
				Images: it.Images,
			}.toSubject()
			s.AirWeekday = wd
			items = append(items, s)
		}
		days = append(days, CalendarDay{
			Weekday: wd,
			Label:   d.Weekday.CN,
			Items:   items,
		})
	}
	return days, nil
}

func (c *Client) ParseMikanBangumiPage(ctx context.Context, mikanHost, mikanID string) (*MikanDetail, error) {
	host := strings.TrimRight(strings.TrimSpace(mikanHost), "/")
	if host == "" {
		return nil, fmt.Errorf("mikan host is empty")
	}
	if strings.TrimSpace(mikanID) == "" {
		return nil, fmt.Errorf("mikan id is empty")
	}

	httpClient, proxyEnabled, err := c.httpClientWithProxy()
	if err != nil {
		return nil, err
	}

	// Prefer Mikan Public API v1; fall back to HTML page for legacy mirrors.
	apiURL := fmt.Sprintf("%s/api/v1/bangumi/%s", host, url.PathEscape(mikanID))
	if apiReq, reqErr := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil); reqErr == nil {
		apiReq.Header.Set("User-Agent", userAgent)
		apiReq.Header.Set("Accept", "application/json")
		if apiResp, doErr := httpClient.Do(apiReq); doErr == nil {
			defer apiResp.Body.Close()
			if apiResp.StatusCode == http.StatusOK {
				var raw struct {
					Title        string `json:"title"`
					CoverURL     string `json:"coverUrl"`
					BangumiURL   string `json:"bangumiUrl"`
					TotalEpisode string `json:"totalEpisode"`
					StartDate    string `json:"startDate"`
					DayOfWeek    string `json:"dayOfWeek"`
				}
				if decErr := json.NewDecoder(apiResp.Body).Decode(&raw); decErr == nil {
					year := ""
					if len(raw.StartDate) >= 4 {
						year = raw.StartDate[:4]
					}
					totalEps, _ := strconv.Atoi(strings.TrimSpace(raw.TotalEpisode))
					detail := &MikanDetail{
						MikanID:       mikanID,
						Title:         strings.TrimSpace(raw.Title),
						PosterURL:     resolveURL(host, raw.CoverURL),
						BangumiID:     ExtractBangumiIDFromHTML(raw.BangumiURL),
						Year:          year,
						AirWeekday:    parseMikanWeekday(raw.DayOfWeek),
						TotalEpisodes: totalEps,
					}
					slog.Info("fetched mikan api v1 bangumi detail", "mikan_id", mikanID, "bangumi_id", detail.BangumiID, "total_episodes", detail.TotalEpisodes, "proxy", proxyEnabled)
					return detail, nil
				}
			} else {
				io.Copy(io.Discard, apiResp.Body)
			}
		}
	}

	pageURL := fmt.Sprintf("%s/Home/Bangumi/%s", host, url.PathEscape(mikanID))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, pageURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create mikan page request: %w", err)
	}
	req.Header.Set("User-Agent", userAgent)

	resp, err := httpClient.Do(req)
	if err != nil {
		slog.Warn("mikan bangumi page request failed", "mikan_id", mikanID, "url", pageURL, "proxy", proxyEnabled, "err", err)
		return nil, fmt.Errorf("fetch mikan page %s: %w", pageURL, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		io.Copy(io.Discard, resp.Body)
		slog.Warn("mikan bangumi page bad status", "mikan_id", mikanID, "url", pageURL, "proxy", proxyEnabled, "status", resp.StatusCode)
		return nil, fmt.Errorf("mikan page %s returned HTTP %d", pageURL, resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read mikan page %s: %w", pageURL, err)
	}

	htmlContent := string(body)
	doc, err := html.Parse(strings.NewReader(htmlContent))
	if err != nil {
		return nil, fmt.Errorf("parse mikan page html: %w", err)
	}

	title, rawPoster := extractMikanPageFields(doc)
	posterURL := resolveURL(host, rawPoster)

	detail := &MikanDetail{
		MikanID:    mikanID,
		Title:      title,
		PosterURL:  posterURL,
		BangumiID:  ExtractBangumiIDFromHTML(htmlContent),
		AirWeekday: -1,
	}
	slog.Info("parsed mikan bangumi page", "mikan_id", mikanID, "bangumi_id", detail.BangumiID, "title", detail.Title, "proxy", proxyEnabled)
	return detail, nil
}

func parseMikanWeekday(label string) int {
	switch strings.TrimSpace(label) {
	case "星期一":
		return 0
	case "星期二":
		return 1
	case "星期三":
		return 2
	case "星期四":
		return 3
	case "星期五":
		return 4
	case "星期六":
		return 5
	case "星期日", "星期天":
		return 6
	default:
		return -1
	}
}

func ExtractBangumiIDFromHTML(htmlContent string) int {
	match := bangumiIDRe.FindStringSubmatch(htmlContent)
	if len(match) < 2 {
		return 0
	}
	id, err := strconv.Atoi(match[1])
	if err != nil {
		return 0
	}
	return id
}

func DisplayTitle(s Subject) string {
	if s.NameCN != "" {
		return s.NameCN
	}
	return s.Name
}

func setBangumiHeaders(req *http.Request, token string) {
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
}

func (c *Client) httpClientWithProxy() (*http.Client, bool, error) {
	if c.mikanCfgFn == nil {
		return c.httpClient, false, nil
	}
	proxyStr := strings.TrimSpace(c.mikanCfgFn().Proxy)
	if proxyStr == "" {
		return c.httpClient, false, nil
	}
	proxyURL, err := url.Parse(proxyStr)
	if err != nil {
		return nil, false, fmt.Errorf("parse proxy url: %w", err)
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = http.ProxyURL(proxyURL)
	return &http.Client{
		Timeout:   15 * time.Second,
		Transport: tr,
	}, true, nil
}

func extractMikanPageFields(doc *html.Node) (title, posterURL string) {
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			if title == "" && n.Data == "p" && hasClass(n, "bangumi-title") {
				title = strings.TrimSpace(collectText(n))
			}
			if posterURL == "" && n.Data == "div" && hasClass(n, "bangumi-poster") {
				if style, ok := getAttr(n, "style"); ok {
					if m := posterURLRe.FindStringSubmatch(style); len(m) >= 2 {
						posterURL = m[1]
					}
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return title, posterURL
}

func hasClass(n *html.Node, target string) bool {
	val, ok := getAttr(n, "class")
	if !ok {
		return false
	}
	return slices.Contains(strings.Fields(val), target)
}

func getAttr(n *html.Node, key string) (string, bool) {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val, true
		}
	}
	return "", false
}

func collectText(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(cur *html.Node) {
		if cur.Type == html.TextNode {
			b.WriteString(cur.Data)
		}
		for c := cur.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return b.String()
}

func resolveURL(baseRaw, refRaw string) string {
	if refRaw == "" {
		return ""
	}
	base, err := url.Parse(baseRaw)
	if err != nil {
		return refRaw
	}
	ref, err := url.Parse(refRaw)
	if err != nil {
		return refRaw
	}
	return base.ResolveReference(ref).String()
}
