package config

import (
	"strings"
	"testing"
)

func TestConfig_ProxyHeaders(t *testing.T) {
	t.Setenv("UPSTREAM_TEST_KEY", "backend-secret")
	cfg, err := LoadConfigFromReader(strings.NewReader(`
models:
  m:
    cmd: echo test
    proxy: http://localhost:9998
    proxyHeaders:
      Authorization: "Bearer ${env.UPSTREAM_TEST_KEY}"
      X-Custom: opaque-value
peers:
  p:
    proxy: http://localhost:9999
    apiKey: legacy
    proxyHeaders:
      authorization: Basic custom
      x-api-key: ""
    models: [remote]
`))
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.Models["m"].ProxyHeaders["Authorization"]; got != "Bearer backend-secret" {
		t.Fatal(got)
	}
	h := cfg.Peers["p"].UpstreamHeaders()
	if h["Authorization"] != "Basic custom" || h["X-Api-Key"] != "" {
		t.Fatal("explicit headers must override apiKey")
	}
	for _, path := range []string{"", "models.m.proxyHeaders", "models.m.proxyHeaders.X-Custom"} {
		out, found, err := cfg.RedactedYAML(path)
		if err != nil || !found {
			t.Fatalf("%s: %v", path, err)
		}
		for _, secret := range []string{"backend-secret", "opaque-value", "Basic custom"} {
			if strings.Contains(out, secret) {
				t.Fatalf("%s exposes a header value", path)
			}
		}
	}
}

func TestConfig_ProxyHeadersValidation(t *testing.T) {
	for _, headers := range []ProxyHeaders{
		{"Bad Name": "x"}, {"Authorization": "unsafe\r\nX-Other: value"},
		{"X-Custom": "a", "x-custom": "b"}, {"Connection": "close"},
		{"Content-Length": "10"}, {"Upgrade": "websocket"},
	} {
		if err := headers.Validate(); err == nil {
			t.Fatalf("accepted invalid header configuration")
		}
	}
	if err := (ProxyHeaders{"Authorization": "", "X-Custom": "hello\tworld"}).Validate(); err != nil {
		t.Fatal(err)
	}
}
