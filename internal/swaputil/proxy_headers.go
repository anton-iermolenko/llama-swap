package swaputil

import (
	"net/http"

	"github.com/mostlygeek/llama-swap/internal/config"
)

// ProxyHeadersTransport applies configured headers after ReverseProxy removes
// hop-by-hop headers. A client's Connection header cannot suppress upstream
// authentication, and the original client request is never modified.
type ProxyHeadersTransport struct {
	Base    http.RoundTripper
	Headers config.ProxyHeaders
}

func (t ProxyHeadersTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	out := r.Clone(r.Context())
	t.Headers.Apply(out)
	return t.Base.RoundTrip(out)
}
