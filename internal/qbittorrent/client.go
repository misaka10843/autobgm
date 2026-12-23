package qbittorrent

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/misaka10843/autobgm/internal/config"
)

var ErrDestinationExists = errors.New("qbittorrent: destination already exists")

type TorrentInfo struct {
	Hash        string  `json:"hash"`
	Name        string  `json:"name"`
	SavePath    string  `json:"save_path"`
	ContentPath string  `json:"content_path"`
	State       string  `json:"state"`
	Progress    float64 `json:"progress"`
	Category    string  `json:"category"`
	Tags        string  `json:"tags"`
	Size        int64   `json:"size"`
}

type TorrentFile struct {
	Index    int     `json:"index"`
	Name     string  `json:"name"`
	Size     int64   `json:"size"`
	Progress float64 `json:"progress"`
}

type AddOptions struct {
	TorrentURL   string
	TorrentBytes []byte
	SavePath     string
	Category     string
	Tags         []string
}

type Client struct {
	cfgFn      func() config.QBittorrentConfig
	httpClient *http.Client

	authMu      sync.Mutex
	authed      bool
	authGen     uint64
	lastAuthErr error
	authedHost  string
	authedUser  string
	authedPass  string
}

func NewClient(cfgFn func() config.QBittorrentConfig) *Client {
	jar, _ := cookiejar.New(nil)
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		MaxIdleConns:    10,
		IdleConnTimeout: 30 * time.Second,
	}
	return &Client{
		cfgFn: cfgFn,
		httpClient: &http.Client{
			Jar:       jar,
			Transport: transport,
			Timeout:   30 * time.Second,
		},
	}
}

func (c *Client) baseURL(cfg config.QBittorrentConfig) (string, error) {
	host := strings.TrimSpace(cfg.Host)
	if host == "" {
		return "", errors.New("qbittorrent: host is empty")
	}
	if !strings.Contains(host, "://") {
		host = "http://" + host
	}
	return strings.TrimRight(host, "/"), nil
}

func (c *Client) Login(ctx context.Context) error {
	c.authMu.Lock()
	defer c.authMu.Unlock()
	return c.loginLocked(ctx)
}

func (c *Client) ensureAuth(ctx context.Context) (uint64, error) {
	cfg := c.cfgFn()
	c.authMu.Lock()
	defer c.authMu.Unlock()

	if c.authed && c.authedHost == cfg.Host && c.authedUser == cfg.Username && c.authedPass == cfg.Password {
		return c.authGen, nil
	}
	if err := c.loginLocked(ctx); err != nil {
		return c.authGen, err
	}
	return c.authGen, nil
}

func (c *Client) reauth(ctx context.Context, failedGen uint64) error {
	c.authMu.Lock()
	defer c.authMu.Unlock()

	if c.authGen != failedGen {
		if c.authed {
			return nil
		}
		return c.lastAuthErr
	}
	c.authed = false
	return c.loginLocked(ctx)
}

func (c *Client) loginLocked(ctx context.Context) error {
	cfg := c.cfgFn()
	base, err := c.baseURL(cfg)
	if err != nil {
		c.authed = false
		c.lastAuthErr = err
		c.authGen++
		return err
	}

	form := url.Values{}
	form.Set("username", cfg.Username)
	form.Set("password", cfg.Password)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/api/v2/auth/login", strings.NewReader(form.Encode()))
	if err != nil {
		c.authed = false
		c.lastAuthErr = fmt.Errorf("qbittorrent: build login request: %w", err)
		c.authGen++
		return c.lastAuthErr
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		c.authed = false
		c.lastAuthErr = fmt.Errorf("qbittorrent: login request: %w", err)
		c.authGen++
		return c.lastAuthErr
	}
	bodyBytes, readErr := io.ReadAll(resp.Body)
	resp.Body.Close()
	if readErr != nil {
		c.authed = false
		c.lastAuthErr = fmt.Errorf("qbittorrent: read login response: %w", readErr)
		c.authGen++
		return c.lastAuthErr
	}
	body := strings.TrimSpace(string(bodyBytes))

	// qBittorrent < 5.2 returns 200 "Ok." / "Fails."; >= 5.2 returns 204 on success.
	// Never retry on invalid credentials or 403 to avoid triggering qB's WebUI IP ban.
	switch {
	case resp.StatusCode == http.StatusNoContent,
		resp.StatusCode == http.StatusOK && strings.HasPrefix(body, "Ok"):
		c.authed = true
		c.lastAuthErr = nil
		c.authedHost = cfg.Host
		c.authedUser = cfg.Username
		c.authedPass = cfg.Password
		c.authGen++
		return nil
	case resp.StatusCode == http.StatusUnauthorized,
		resp.StatusCode == http.StatusOK && strings.HasPrefix(body, "Fails"):
		c.authed = false
		c.lastAuthErr = errors.New("qbittorrent: invalid username or password")
		c.authGen++
		return c.lastAuthErr
	case resp.StatusCode == http.StatusForbidden:
		c.authed = false
		c.lastAuthErr = errors.New("qbittorrent: login refused (HTTP 403, IP may be banned)")
		c.authGen++
		return c.lastAuthErr
	default:
		c.authed = false
		c.lastAuthErr = fmt.Errorf("qbittorrent: unexpected login response (HTTP %d %q)", resp.StatusCode, body)
		c.authGen++
		return c.lastAuthErr
	}
}

func (c *Client) doRequest(ctx context.Context, method, endpoint string, query url.Values, contentType string, body []byte) (int, []byte, error) {
	gen, err := c.ensureAuth(ctx)
	if err != nil {
		return 0, nil, err
	}

	status, respBody, err := c.sendOnce(ctx, method, endpoint, query, contentType, body)
	if err != nil {
		return 0, nil, err
	}

	// qBittorrent returns 403 when a session cookie expires or the server restarts.
	if status == http.StatusForbidden {
		if err := c.reauth(ctx, gen); err != nil {
			return 0, nil, err
		}
		return c.sendOnce(ctx, method, endpoint, query, contentType, body)
	}
	return status, respBody, nil
}

func (c *Client) sendOnce(ctx context.Context, method, endpoint string, query url.Values, contentType string, body []byte) (int, []byte, error) {
	base, err := c.baseURL(c.cfgFn())
	if err != nil {
		return 0, nil, err
	}

	rawURL := base + "/api/v2/" + endpoint
	if len(query) > 0 {
		rawURL += "?" + query.Encode()
	}

	var bodyReader io.Reader
	if body != nil {
		bodyReader = bytes.NewReader(body)
	}

	req, err := http.NewRequestWithContext(ctx, method, rawURL, bodyReader)
	if err != nil {
		return 0, nil, fmt.Errorf("qbittorrent: build %s %s: %w", method, endpoint, err)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("qbittorrent: %s %s: %w", method, endpoint, err)
	}
	respBody, readErr := io.ReadAll(resp.Body)
	resp.Body.Close()
	if readErr != nil {
		return 0, nil, fmt.Errorf("qbittorrent: read %s %s response: %w", method, endpoint, readErr)
	}
	return resp.StatusCode, respBody, nil
}

func (c *Client) postForm(ctx context.Context, endpoint string, form url.Values) (int, []byte, error) {
	return c.doRequest(ctx, http.MethodPost, endpoint, nil, "application/x-www-form-urlencoded", []byte(form.Encode()))
}

func (c *Client) Ping(ctx context.Context) error {
	if err := c.Login(ctx); err != nil {
		return err
	}
	status, body, err := c.doRequest(ctx, http.MethodGet, "app/version", nil, "", nil)
	if err != nil {
		return err
	}
	if status >= 300 {
		return fmt.Errorf("qbittorrent: version check failed (HTTP %d %q)", status, strings.TrimSpace(string(body)))
	}
	return nil
}

func (c *Client) CreateCategory(ctx context.Context, name, savePath string) error {
	form := url.Values{}
	form.Set("category", name)
	form.Set("savePath", savePath)
	status, body, err := c.postForm(ctx, "torrents/createCategory", form)
	if err != nil {
		return err
	}
	if status == http.StatusConflict {
		if exists, checkErr := c.categoryExists(ctx, name); checkErr == nil && exists {
			return nil
		}
	}
	if status >= 300 {
		return fmt.Errorf("qbittorrent: create category %q failed (HTTP %d %q)", name, status, strings.TrimSpace(string(body)))
	}
	return nil
}

func (c *Client) categoryExists(ctx context.Context, name string) (bool, error) {
	status, body, err := c.doRequest(ctx, http.MethodGet, "torrents/categories", nil, "", nil)
	if err != nil {
		return false, err
	}
	if status >= 300 {
		return false, fmt.Errorf("qbittorrent: list categories failed (HTTP %d)", status)
	}
	var cats map[string]json.RawMessage
	if err := json.Unmarshal(body, &cats); err != nil {
		return false, err
	}
	_, ok := cats[name]
	return ok, nil
}

type addTorrentResponse struct {
	AddedTorrentIDs []string `json:"added_torrent_ids"`
	SuccessCount    int      `json:"success_count"`
	PendingCount    int      `json:"pending_count"`
	FailureCount    int      `json:"failure_count"`
}

func (c *Client) AddTorrent(ctx context.Context, opts AddOptions) (string, error) {
	if opts.TorrentURL == "" && len(opts.TorrentBytes) == 0 {
		return "", errors.New("qbittorrent: either TorrentURL or TorrentBytes is required")
	}

	var infoHash string
	if len(opts.TorrentBytes) > 0 {
		if h, err := TorrentInfoHash(opts.TorrentBytes); err == nil {
			infoHash = h
		}
	}
	if infoHash == "" && opts.TorrentURL != "" {
		infoHash = MagnetInfoHash(opts.TorrentURL)
	}

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)

	fields := map[string]string{
		"savepath":      opts.SavePath,
		"category":      opts.Category,
		"autoTMM":       "false",
		"contentLayout": "NoSubfolder",
		// qB 5.0 renamed paused to stopped; both versions ignore the unknown field.
		"paused":  "false",
		"stopped": "false",
	}
	if len(opts.Tags) > 0 {
		fields["tags"] = strings.Join(opts.Tags, ",")
	}
	if opts.TorrentURL != "" {
		fields["urls"] = opts.TorrentURL
	}
	for k, v := range fields {
		if err := mw.WriteField(k, v); err != nil {
			return "", fmt.Errorf("qbittorrent: write multipart field %s: %w", k, err)
		}
	}
	if len(opts.TorrentBytes) > 0 {
		part, err := mw.CreateFormFile("torrents", "torrent.torrent")
		if err != nil {
			return "", fmt.Errorf("qbittorrent: create torrent form file: %w", err)
		}
		if _, err := part.Write(opts.TorrentBytes); err != nil {
			return "", fmt.Errorf("qbittorrent: write torrent bytes: %w", err)
		}
	}
	if err := mw.Close(); err != nil {
		return "", fmt.Errorf("qbittorrent: close multipart body: %w", err)
	}

	status, bodyBytes, err := c.doRequest(ctx, http.MethodPost, "torrents/add", nil, mw.FormDataContentType(), buf.Bytes())
	if err != nil {
		return "", err
	}
	body := strings.TrimSpace(string(bodyBytes))

	if status == http.StatusOK && body == "Ok." {
		return infoHash, nil
	}

	// qBittorrent >= 5.2 returns JSON counts with 200 or 202 (async URL fetch).
	if status == http.StatusOK || status == http.StatusAccepted {
		var parsed addTorrentResponse
		if json.Unmarshal(bodyBytes, &parsed) == nil && (parsed.SuccessCount > 0 || parsed.PendingCount > 0) {
			if infoHash == "" && len(parsed.AddedTorrentIDs) > 0 {
				infoHash = strings.ToLower(parsed.AddedTorrentIDs[0])
			}
			return infoHash, nil
		}
		if infoHash != "" && c.torrentExists(ctx, infoHash) {
			return infoHash, nil
		}
		return "", fmt.Errorf("qbittorrent: add torrent rejected (HTTP %d %q)", status, body)
	}

	// qBittorrent >= 5.2 returns 409 Conflict when the torrent already exists.
	if status == http.StatusConflict {
		if len(opts.TorrentBytes) > 0 || (infoHash != "" && c.torrentExists(ctx, infoHash)) {
			return infoHash, nil
		}
		return "", fmt.Errorf("qbittorrent: add torrent conflict (HTTP 409 %q)", body)
	}

	return "", fmt.Errorf("qbittorrent: add torrent failed (HTTP %d %q)", status, body)
}

func (c *Client) torrentExists(ctx context.Context, hash string) bool {
	query := url.Values{}
	query.Set("hashes", hash)
	status, body, err := c.doRequest(ctx, http.MethodGet, "torrents/info", query, "", nil)
	if err != nil || status >= 300 {
		return false
	}
	var torrents []TorrentInfo
	if err := json.Unmarshal(body, &torrents); err != nil {
		return false
	}
	target := strings.ToLower(hash)
	for _, t := range torrents {
		if strings.ToLower(t.Hash) == target {
			return true
		}
	}
	return false
}

func (c *Client) ListTorrents(ctx context.Context, filter, category, tag string) ([]TorrentInfo, error) {
	query := url.Values{}
	// qB 5.0 renamed filter=paused to stopped and silently ignores unknown filter values.
	pausedFilter := filter == "paused" || filter == "stopped"
	if filter != "" && !pausedFilter {
		query.Set("filter", filter)
	}
	if category != "" {
		query.Set("category", category)
	}
	if tag != "" {
		query.Set("tag", tag)
	}

	status, body, err := c.doRequest(ctx, http.MethodGet, "torrents/info", query, "", nil)
	if err != nil {
		return nil, err
	}
	if status >= 300 {
		return nil, fmt.Errorf("qbittorrent: list torrents failed (HTTP %d %q)", status, strings.TrimSpace(string(body)))
	}

	var torrents []TorrentInfo
	if err := json.Unmarshal(body, &torrents); err != nil {
		return nil, fmt.Errorf("qbittorrent: decode torrents list: %w", err)
	}
	if pausedFilter {
		filtered := torrents[:0]
		for _, t := range torrents {
			if strings.HasPrefix(t.State, "paused") || strings.HasPrefix(t.State, "stopped") {
				filtered = append(filtered, t)
			}
		}
		return filtered, nil
	}
	return torrents, nil
}

func (c *Client) ListFiles(ctx context.Context, hash string) ([]TorrentFile, error) {
	query := url.Values{}
	query.Set("hash", hash)
	status, body, err := c.doRequest(ctx, http.MethodGet, "torrents/files", query, "", nil)
	if err != nil {
		return nil, err
	}
	if status >= 300 {
		return nil, fmt.Errorf("qbittorrent: list files for %s failed (HTTP %d %q)", hash, status, strings.TrimSpace(string(body)))
	}

	var files []TorrentFile
	if err := json.Unmarshal(body, &files); err != nil {
		return nil, fmt.Errorf("qbittorrent: decode files for %s: %w", hash, err)
	}
	return files, nil
}

func (c *Client) SetLocation(ctx context.Context, hash, location string) error {
	form := url.Values{}
	form.Set("hashes", hash)
	form.Set("location", location)
	status, body, err := c.postForm(ctx, "torrents/setLocation", form)
	if err != nil {
		return err
	}
	if status >= 300 {
		return fmt.Errorf("qbittorrent: set location for %s failed (HTTP %d %q)", hash, status, strings.TrimSpace(string(body)))
	}
	return nil
}

func (c *Client) RenameFile(ctx context.Context, hash, oldPath, newPath string) error {
	form := url.Values{}
	form.Set("hash", hash)
	form.Set("oldPath", oldPath)
	form.Set("newPath", newPath)
	status, body, err := c.postForm(ctx, "torrents/renameFile", form)
	if err != nil {
		return err
	}
	if status == http.StatusConflict {
		return fmt.Errorf("%w: %s -> %s", ErrDestinationExists, oldPath, newPath)
	}
	if status >= 300 {
		return fmt.Errorf("qbittorrent: rename file %q -> %q failed (HTTP %d %q)", oldPath, newPath, status, strings.TrimSpace(string(body)))
	}

	// qBittorrent may return 200/204 before the rename is visible while seeding.
	backoffs := [...]time.Duration{100 * time.Millisecond, 200 * time.Millisecond, 400 * time.Millisecond}
	for _, d := range backoffs {
		timer := time.NewTimer(d)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
		files, err := c.ListFiles(ctx, hash)
		if err != nil {
			return fmt.Errorf("qbittorrent: verify rename %q -> %q: %w", oldPath, newPath, err)
		}
		for _, f := range files {
			if f.Name == newPath {
				return nil
			}
		}
	}
	return fmt.Errorf("qbittorrent: rename %q -> %q not reflected after verification", oldPath, newPath)
}

func (c *Client) AddTags(ctx context.Context, hash string, tags ...string) error {
	if len(tags) == 0 {
		return nil
	}
	form := url.Values{}
	form.Set("hashes", hash)
	form.Set("tags", strings.Join(tags, ","))
	status, body, err := c.postForm(ctx, "torrents/addTags", form)
	if err != nil {
		return err
	}
	if status >= 300 {
		return fmt.Errorf("qbittorrent: add tags for %s failed (HTTP %d %q)", hash, status, strings.TrimSpace(string(body)))
	}
	return nil
}

func (c *Client) DeleteTorrents(ctx context.Context, hashes []string, deleteFiles bool) error {
	if len(hashes) == 0 {
		return nil
	}
	form := url.Values{}
	form.Set("hashes", strings.Join(hashes, "|"))
	form.Set("deleteFiles", strconv.FormatBool(deleteFiles))
	status, body, err := c.postForm(ctx, "torrents/delete", form)
	if err != nil {
		return err
	}
	if status >= 300 {
		return fmt.Errorf("qbittorrent: delete torrents failed (HTTP %d %q)", status, strings.TrimSpace(string(body)))
	}
	return nil
}
