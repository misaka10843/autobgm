package rss

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"golang.org/x/net/html"

	"github.com/misaka10843/autobgm/internal/bangumi"
	"github.com/misaka10843/autobgm/internal/config"
)

type MikanSearchItem struct {
	MikanID    string `json:"mikan_id"`
	Title      string `json:"title"`
	Cover      string `json:"cover"`
	Subgroup   string `json:"subgroup"`
	SubgroupID string `json:"subgroup_id"`
	RSSURL     string `json:"rss_url"`
	BangumiID  int    `json:"bangumi_id"`
}

var (
	reMikanBangumiID = regexp.MustCompile(`bangumiId=(\d+)`)
	reAniBTBgmID     = regexp.MustCompile(`(?i)(?:^|[?&])bgmid=(\d+)`)
	rePublishGroup   = regexp.MustCompile(`/Home/PublishGroup/`)
)

func ExtractMikanIDFromRSS(rssURL string) string {
	m := reMikanBangumiID.FindStringSubmatch(rssURL)
	if len(m) < 2 {
		return ""
	}
	return m[1]
}

func ExtractBangumiIDFromRSS(rssURL string) int {
	m := reAniBTBgmID.FindStringSubmatch(rssURL)
	if len(m) < 2 {
		return 0
	}
	id := 0
	for _, ch := range m[1] {
		id = id*10 + int(ch-'0')
	}
	return id
}

func httpClientWithProxy(proxyRaw string, timeout time.Duration) (*http.Client, error) {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if strings.TrimSpace(proxyRaw) != "" {
		proxyURL, err := url.Parse(strings.TrimSpace(proxyRaw))
		if err != nil {
			return nil, fmt.Errorf("parse proxy %q: %w", proxyRaw, err)
		}
		transport.Proxy = http.ProxyURL(proxyURL)
	}
	return &http.Client{Transport: transport, Timeout: timeout}, nil
}

func fetchMikan(ctx context.Context, cfg config.MikanConfig, rawPath string) ([]byte, string, error) {
	client, err := httpClientWithProxy(cfg.Proxy, 15*time.Second)
	if err != nil {
		return nil, "", err
	}

	if strings.HasPrefix(rawPath, "http://") || strings.HasPrefix(rawPath, "https://") {
		data, err := doGet(ctx, client, rawPath)
		if err != nil {
			return nil, "", err
		}
		u, err := url.Parse(rawPath)
		if err != nil {
			return nil, "", fmt.Errorf("parse url %q: %w", rawPath, err)
		}
		return data, u.Scheme + "://" + u.Host, nil
	}

	hosts := cfg.Hosts
	if len(hosts) == 0 {
		hosts = []string{"https://mikanani.me"}
	}
	var lastErr error
	for _, h := range hosts {
		base := strings.TrimRight(h, "/")
		fullURL := base + "/" + strings.TrimLeft(rawPath, "/")
		data, err := doGet(ctx, client, fullURL)
		if err == nil {
			return data, base, nil
		}
		lastErr = err
	}
	return nil, "", fmt.Errorf("mikan request %s failed: %w", rawPath, lastErr)
}

func doGet(ctx context.Context, client *http.Client, targetURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		io.Copy(io.Discard, resp.Body)
		return nil, fmt.Errorf("GET %s: HTTP %d", targetURL, resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}

func (s *Service) SearchMikan(ctx context.Context, keyword string) ([]MikanSearchItem, error) {
	cfg := s.store.Get().Mikan
	body, baseHost, err := fetchMikan(ctx, cfg, "/Home/Search?searchstr="+url.QueryEscape(keyword))
	if err != nil {
		return nil, err
	}

	doc, err := html.Parse(strings.NewReader(string(body)))
	if err != nil {
		return nil, fmt.Errorf("parse mikan search html: %w", err)
	}

	type overview struct {
		id    string
		title string
		cover string
	}
	var overviews []overview
	walkHTML(doc, func(n *html.Node) {
		if n.Type != html.ElementNode || n.Data != "li" {
			return
		}
		var href, title, cover string
		walkHTML(n, func(c *html.Node) {
			if c.Type != html.ElementNode {
				return
			}
			switch c.Data {
			case "a":
				if h := attr(c, "href"); strings.HasPrefix(h, "/Home/Bangumi/") {
					href = h
				}
				if hasClass(c, "an-text") {
					if t := attr(c, "title"); t != "" {
						title = strings.TrimSpace(t)
					} else {
						title = strings.TrimSpace(textContent(c))
					}
				}
			case "div", "p", "span":
				if hasClass(c, "an-text") {
					if t := attr(c, "title"); t != "" {
						title = strings.TrimSpace(t)
					} else {
						title = strings.TrimSpace(textContent(c))
					}
				}
				if hasClass(c, "b-lazy") {
					if src := attr(c, "data-src"); src != "" {
						cover = resolveURL(baseHost, src)
					}
				}
			}
		})
		if href != "" {
			id := strings.TrimPrefix(href, "/Home/Bangumi/")
			id = strings.Split(id, "/")[0]
			overviews = append(overviews, overview{id: id, title: title, cover: cover})
		}
	})

	if len(overviews) > 5 {
		overviews = overviews[:5]
	}

	results := make([]MikanSearchItem, 0)
	for _, ov := range overviews {
		detailBytes, host, err := fetchMikan(ctx, cfg, "/Home/Bangumi/"+ov.id)
		if err != nil {
			continue
		}
		detailHTML := string(detailBytes)
		bgmID := bangumi.ExtractBangumiIDFromHTML(detailHTML)
		detailDoc, err := html.Parse(strings.NewReader(detailHTML))
		if err != nil {
			continue
		}
		walkHTML(detailDoc, func(n *html.Node) {
			if n.Type != html.ElementNode || n.Data != "div" || !hasClass(n, "subgroup-text") {
				return
			}
			subID := attr(n, "id")
			subgroupName := "未知字幕组"
			rssHref := ""
			walkHTML(n, func(c *html.Node) {
				if c.Type != html.ElementNode || c.Data != "a" {
					return
				}
				href := attr(c, "href")
				if rePublishGroup.MatchString(href) {
					if t := strings.TrimSpace(textContent(c)); t != "" {
						subgroupName = t
					}
				}
				if hasClass(c, "mikan-rss") && href != "" {
					rssHref = resolveURL(host, href)
				}
			})
			if rssHref != "" {
				results = append(results, MikanSearchItem{
					MikanID:    ov.id,
					Title:      ov.title,
					Cover:      ov.cover,
					Subgroup:   subgroupName,
					SubgroupID: subID,
					RSSURL:     rssHref,
					BangumiID:  bgmID,
				})
			}
		})
	}
	return results, nil
}

func resolveURL(base, raw string) string {
	if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") {
		return raw
	}
	return strings.TrimRight(base, "/") + "/" + strings.TrimLeft(raw, "/")
}

func walkHTML(n *html.Node, fn func(*html.Node)) {
	fn(n)
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		walkHTML(c, fn)
	}
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func hasClass(n *html.Node, target string) bool {
	for _, cls := range strings.Fields(attr(n, "class")) {
		if cls == target {
			return true
		}
	}
	return false
}

func textContent(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.TextNode {
			b.WriteString(node.Data)
		}
		for c := node.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return b.String()
}
