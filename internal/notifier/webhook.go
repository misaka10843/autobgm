package notifier

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"text/template"
	"time"

	"github.com/misaka10843/autobgm/internal/config"
)

type Payload struct {
	Event     string
	Title     string
	Message   string
	Season    int
	Episode   string
	BangumiID int
	Timestamp string
}

type WebhookNotifier struct {
	store  *config.Store
	client *http.Client
}

func NewWebhookNotifier(store *config.Store) *WebhookNotifier {
	return &WebhookNotifier{
		store:  store,
		client: &http.Client{Timeout: 10 * time.Second},
	}
}

func (w *WebhookNotifier) Send(ctx context.Context, p Payload) error {
	cfg := w.store.Get().Notifier
	if !cfg.Enabled || cfg.URL == "" {
		return nil
	}
	if len(cfg.Events) > 0 && !slices.Contains(cfg.Events, p.Event) {
		return nil
	}
	return w.SendWithConfig(ctx, cfg, p)
}

func (w *WebhookNotifier) SendWithConfig(ctx context.Context, cfg config.NotifierConfig, p Payload) error {
	if p.Timestamp == "" {
		p.Timestamp = time.Now().Format(time.RFC3339)
	}

	renderedURL, err := renderTemplate("url", cfg.URL, p, true)
	if err != nil {
		return fmt.Errorf("render webhook url: %w", err)
	}

	method := strings.ToUpper(strings.TrimSpace(cfg.Method))
	if method == "" {
		method = http.MethodPost
	}
	if method != http.MethodPost && method != http.MethodGet {
		return fmt.Errorf("unsupported webhook method %q", method)
	}

	var body io.Reader
	if method == http.MethodPost && cfg.BodyTemplate != "" {
		renderedBody, err := renderTemplate("body", cfg.BodyTemplate, p, false)
		if err != nil {
			return fmt.Errorf("render webhook body: %w", err)
		}
		body = strings.NewReader(renderedBody)
	}

	req, err := http.NewRequestWithContext(ctx, method, renderedURL, body)
	if err != nil {
		return fmt.Errorf("create webhook request: %w", err)
	}
	for k, v := range cfg.Headers {
		renderedVal, err := renderTemplate("header", v, p, false)
		if err != nil {
			return fmt.Errorf("render webhook header %s: %w", k, err)
		}
		req.Header.Set(k, renderedVal)
	}

	resp, err := w.client.Do(req)
	if err != nil {
		return fmt.Errorf("send webhook: %w", err)
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)

	if resp.StatusCode >= 300 {
		return fmt.Errorf("webhook returned HTTP %d", resp.StatusCode)
	}
	return nil
}

func renderTemplate(name, raw string, p Payload, queryEscape bool) (string, error) {
	funcs := template.FuncMap{
		"urlquery": url.QueryEscape,
	}
	tmpl, err := template.New(name).Funcs(funcs).Option("missingkey=error").Parse(raw)
	if err != nil {
		return "", err
	}
	data := p
	if queryEscape && !strings.Contains(raw, "urlquery") {
		data.Event = url.QueryEscape(p.Event)
		data.Title = url.QueryEscape(p.Title)
		data.Message = url.QueryEscape(p.Message)
		data.Episode = url.QueryEscape(p.Episode)
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}
