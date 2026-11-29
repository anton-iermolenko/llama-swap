package capcompat

import (
	"context"
	"fmt"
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

func TestCapcompat_ProxyHeadersPreserveSameOriginRedirects(t *testing.T) {
	for _, headers := range []config.ProxyHeaders{nil, {"X-Custom": "backend"}} {
		t.Run(fmt.Sprint(len(headers)), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/v1/models" {
					http.Redirect(w, r, "/v1/models/", http.StatusTemporaryRedirect)
					return
				}
				if headers != nil && r.Header.Get("X-Custom") != "backend" {
					t.Error("lost upstream header on same-origin redirect")
				}
				w.Write([]byte("ok"))
			}))
			defer server.Close()
			u, _ := url.Parse(server.URL)
			c := NewClient(u, config.TimeoutsConfig{}, nil)
			c.SetProxyHeaders(headers)
			body, err := c.GetBody(context.Background(), "/v1/models")
			if err != nil || string(body) != "ok" {
				t.Fatal(string(body), err)
			}
		})
	}
}
