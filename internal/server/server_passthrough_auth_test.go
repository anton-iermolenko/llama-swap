package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mostlygeek/llama-swap/internal/auth"
	"github.com/mostlygeek/llama-swap/internal/auth/grant"
	"github.com/stretchr/testify/require"
)

func TestServer_ServerPassthroughRouteGrants(t *testing.T) {
	for _, tc := range []struct {
		name   string
		grants []grant.Grant
		path   string
		want   int
	}{
		{"model alone cannot infer", []grant.Grant{grant.Model("small")}, "/vllm/v1/chat/completions", http.StatusForbidden},
		{"model alone cannot use native APIs", []grant.Grant{grant.Model("small")}, "/vllm/tokenize", http.StatusForbidden},
		{"inference can infer", []grant.Grant{grant.Inference, grant.Model("small")}, "/vllm/v1/chat/completions", http.StatusOK},
		{"inference cannot use native APIs", []grant.Grant{grant.Inference, grant.Model("small")}, "/vllm/tokenize", http.StatusForbidden},
		{"upstream can use native APIs", []grant.Grant{grant.Upstream, grant.Model("small")}, "/vllm/tokenize", http.StatusOK},
		{"upstream cannot infer", []grant.Grant{grant.Upstream, grant.Model("small")}, "/vllm/v1/chat/completions", http.StatusForbidden},
		{"operator cannot infer", []grant.Grant{grant.Operator, grant.Model("small")}, "/vllm/v1/chat/completions", http.StatusForbidden},
		{"operator cannot use native APIs", []grant.Grant{grant.Operator, grant.Model("small")}, "/vllm/tokenize", http.StatusForbidden},
		{"root can infer", []grant.Grant{grant.Root}, "/vllm/v1/chat/completions", http.StatusOK},
		{"root can use native APIs", []grant.Grant{grant.Root}, "/vllm/tokenize", http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, _ := newServerPassthroughTest(t)
			s.authHooks = []auth.Hook{&stubHook{decision: auth.Allow, grants: tc.grants}}
			s.routes()
			r := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(`{"model":"small","messages":[]}`))
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			s.ServeHTTP(w, r)
			require.Equal(t, tc.want, w.Code, w.Body.String())
		})
	}
}

func TestServer_ServerPassthroughUISession(t *testing.T) {
	s, local := newServerPassthroughTest(t)
	s.cfg.RequiredAPIKeys = []string{"test-browser-key"}
	s.authHooks = mustAuthHooks(s.cfg)
	s.routes()

	login := httptest.NewRequest(http.MethodPost, uiSessionPath, nil)
	login.Header.Set("Sec-Fetch-Site", "same-origin")
	login.Header.Set("Authorization", "Bearer test-browser-key")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, login)
	require.Equal(t, http.StatusNoContent, w.Code)
	cookies := w.Result().Cookies()
	require.Len(t, cookies, 1)

	local.serveHTTP = func(w http.ResponseWriter, r *http.Request) {
		require.Empty(t, r.Header.Get("Authorization"), "session key must not become an upstream credential")
		require.NotContains(t, r.Header.Get("Cookie"), uiSessionCookie)
		w.WriteHeader(http.StatusOK)
	}
	for _, path := range []string{"/vllm/v1/chat/completions", "/vllm/tokenize"} {
		for _, site := range []string{"same-origin", "cross-site"} {
			t.Run(path+"/"+site, func(t *testing.T) {
				r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"model":"small","messages":[]}`))
				r.Header.Set("Content-Type", "application/json")
				r.Header.Set("Sec-Fetch-Site", site)
				r.Header.Set("Sec-Fetch-Mode", "cors")
				r.AddCookie(cookies[0])
				w := httptest.NewRecorder()
				s.ServeHTTP(w, r)
				if site == "same-origin" {
					require.Equal(t, http.StatusOK, w.Code, w.Body.String())
				} else {
					require.Equal(t, http.StatusUnauthorized, w.Code)
					require.Equal(t, `Bearer realm="llama-swap"`, w.Header().Get("WWW-Authenticate"))
				}
			})
		}
	}
}
