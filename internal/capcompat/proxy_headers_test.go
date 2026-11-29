package capcompat

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/mostlygeek/llama-swap/internal/config"
)

func TestCapcompat_ProxyHeadersRejectCredentialRedirect(t *testing.T) {
	leaked := false
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { leaked = true }))
	defer target.Close()
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Custom") != "backend" {
			t.Error("missing probe header")
		}
		http.Redirect(w, r, target.URL, http.StatusFound)
	}))
	defer origin.Close()
	u, _ := url.Parse(origin.URL)
	c := NewClient(u, config.TimeoutsConfig{}, nil)
	c.SetProxyHeaders(config.ProxyHeaders{"X-Custom": "backend"})
	if _, err := c.GetBody(context.Background(), "/v1/models"); err == nil {
		t.Fatal("followed discovery redirect")
	}
	if leaked {
		t.Fatal("sent upstream credentials to redirect target")
	}
}
