package router

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/mostlygeek/llama-swap/internal/config"
	"github.com/mostlygeek/llama-swap/internal/swaputil"
)

func TestPeer_ProxyHeadersOverrideLegacyAndAuthenticateCatalog(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Basic backend" || r.Header.Get("X-Api-Key") != "" || r.Header.Get("X-Custom") != "tenant" {
			t.Errorf("%s: wrong upstream headers", r.URL.Path)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"data":[{"id":"m"}]}`))
	}))
	defer upstream.Close()
	u, _ := url.Parse(upstream.URL)
	peer := config.PeerConfig{Proxy: upstream.URL, ProxyURL: u, ApiKey: "legacy", Models: []string{"m"},
		ProxyHeaders: config.ProxyHeaders{"authorization": "Basic backend", "x-api-key": "", "X-Custom": "tenant"},
		Catalog:      &config.PeerCatalogConfig{Path: "/v1/models", Refresh: 120},
	}
	r, err := NewPeer(config.Config{Peers: config.PeerDictionaryConfig{"p": peer}}, testLogger)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Shutdown(0) })
	if _, err := r.fetchCatalog(r.byID["p"], peer); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	req.Header.Set("Authorization", "Bearer client")
	req.Header.Set("X-Api-Key", "client")
	req.Header.Set("Connection", "Authorization, X-Custom")
	req = req.WithContext(swaputil.SetContext(context.Background(), swaputil.ReqContextData{Model: "m", ModelID: "m"}))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatal(w.Code)
	}
	if req.Header.Get("Authorization") != "Bearer client" {
		t.Fatal("mutated incoming credentials")
	}
}
