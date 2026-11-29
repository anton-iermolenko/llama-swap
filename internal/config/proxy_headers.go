package config

import (
	"fmt"
	"net/http"
	"strings"
)

// ProxyHeaders are applied on the upstream hop, after client authentication.
// Empty values remove a header instead of forwarding the client's value.
type ProxyHeaders map[string]string

func (h ProxyHeaders) Validate() error {
	seen := make(map[string]bool, len(h))
	for name, value := range h {
		if name == "" || strings.IndexFunc(name, func(r rune) bool {
			return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("!#$%&'*+-.^_`|~", r))
		}) >= 0 {
			return fmt.Errorf("proxyHeaders: invalid header name %q", name)
		}
		key := strings.ToLower(name)
		if seen[key] {
			return fmt.Errorf("proxyHeaders: duplicate header %q (names are case-insensitive)", name)
		}
		seen[key] = true
		switch key {
		case "connection", "proxy-connection", "keep-alive", "proxy-authenticate", "proxy-authorization", "te", "trailer", "transfer-encoding", "upgrade", "content-length":
			return fmt.Errorf("proxyHeaders: transport header %q cannot be configured", name)
		}
		for _, b := range []byte(value) {
			if b == 127 || b < 32 && b != '\t' {
				return fmt.Errorf("proxyHeaders: invalid value for header %q", name)
			}
		}
	}
	return nil
}

func (h ProxyHeaders) Apply(r *http.Request) {
	for name, value := range h {
		if strings.EqualFold(name, "Host") {
			r.Host = value
			continue
		}
		r.Header.Del(name)
		if value != "" {
			r.Header.Set(name, value)
		}
	}
}

// UpstreamHeaders preserves peer apiKey authentication; explicit headers win.
func (p PeerConfig) UpstreamHeaders() ProxyHeaders {
	headers := make(ProxyHeaders, len(p.ProxyHeaders)+2)
	if p.ApiKey != "" {
		headers["Authorization"] = "Bearer " + p.ApiKey
		headers["X-Api-Key"] = p.ApiKey
	}
	for name, value := range p.ProxyHeaders {
		headers[http.CanonicalHeaderKey(name)] = value
	}
	return headers
}
