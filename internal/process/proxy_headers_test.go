package process

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/mostlygeek/llama-swap/internal/config"
)

func TestProcessCommand_ProxyHeadersHealthDiscoveryAndInference(t *testing.T) {
	skipIfNoSimpleResponder(t)
	var mu sync.Mutex
	seen := map[string]int{}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Basic backend" || r.Header.Get("X-Upstream") != "custom" {
			t.Errorf("%s: missing configured upstream headers", r.URL.Path)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		mu.Lock()
		seen[r.URL.Path]++
		mu.Unlock()
		if r.URL.Path == "/v1/models" {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"data":[{"id":"model","owned_by":"vllm","max_model_len":4096}]}`)
			return
		}
		fmt.Fprint(w, "ok")
	}))
	defer upstream.Close()
	cmd, _ := simpleResponderCmd(t, "-silent")
	p := newProcessCommand(t, config.ModelConfig{
		Cmd: cmd, Proxy: upstream.URL, CheckEndpoint: "/health",
		ProxyHeaders: config.ProxyHeaders{"Authorization": "Basic backend", "X-Upstream": "custom"},
	})
	t.Cleanup(func() { p.Stop(testStopTimeout) })
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := p.EnsureReady(ctx, testStartTimeout); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/v1/chat/completions", "/tokenize", "/props"} {
		r := httptest.NewRequest(http.MethodPost, path, nil)
		r.Header.Set("Authorization", "Bearer client")
		r.Header.Set("Connection", "Authorization, X-Upstream")
		w := httptest.NewRecorder()
		p.ServeHTTP(w, r)
		if w.Code != http.StatusOK {
			t.Fatalf("%s: %d", path, w.Code)
		}
		if r.Header.Get("Authorization") != "Bearer client" {
			t.Fatal("mutated incoming client authentication")
		}
	}
	mu.Lock()
	defer mu.Unlock()
	for _, path := range []string{"/health", "/v1/models", "/tokenize", "/props", "/v1/chat/completions"} {
		if seen[path] == 0 {
			t.Errorf("did not authenticate %s", path)
		}
	}
}
