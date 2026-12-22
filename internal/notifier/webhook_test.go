package notifier

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/misaka10843/autobgm/internal/config"
)

func TestWebhookNotifierPostAndGet(t *testing.T) {
	var gotMethod, gotBody, gotQuery, gotHeader string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotQuery = r.URL.RawQuery
		gotHeader = r.Header.Get("X-Event")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	n := &WebhookNotifier{client: srv.Client()}

	err := n.SendWithConfig(context.Background(), config.NotifierConfig{
		Enabled:      true,
		Method:       "POST",
		URL:          srv.URL,
		Headers:      map[string]string{"Content-Type": "application/json", "X-Event": "{{.Event}}"},
		BodyTemplate: `{"title":"{{.Title}}","ep":"{{.Episode}}"}`,
	}, Payload{Event: "rename", Title: "Frieren", Episode: "01"})
	if err != nil {
		t.Fatalf("post error: %v", err)
	}
	if gotMethod != http.MethodPost || gotHeader != "rename" || gotBody != `{"title":"Frieren","ep":"01"}` {
		t.Fatalf("unexpected post: method=%s header=%s body=%s", gotMethod, gotHeader, gotBody)
	}

	err = n.SendWithConfig(context.Background(), config.NotifierConfig{
		Enabled: true,
		Method:  "GET",
		URL:     srv.URL + "/notify?title={{.Title}}&msg={{.Message}}",
	}, Payload{Event: "download", Title: "16bit的感动", Message: "EP 01"})
	if err != nil {
		t.Fatalf("get error: %v", err)
	}
	if gotMethod != http.MethodGet || gotQuery == "" {
		t.Fatalf("unexpected get: method=%s query=%s", gotMethod, gotQuery)
	}
}
