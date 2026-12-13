package process

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mostlygeek/llama-swap/internal/config"
	"github.com/mostlygeek/llama-swap/internal/logmetrics"
	"github.com/mostlygeek/llama-swap/internal/logmon"
	"github.com/mostlygeek/llama-swap/internal/store"
	"github.com/stretchr/testify/require"
)

// The child process is a disposable HTTP server that prints an inference summary.
// This exercises the real stdout pipe and proxy without loading an inference engine.
func TestProcessCommand_LogMetricsPipe(t *testing.T) {
	if os.Getenv("LLAMA_SWAP_LOGMETRICS_HELPER") == "1" {
		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if r.URL.Path == "/v1/messages" {
				fmt.Fprintln(os.Stdout, "req#1 done | anthropic | stop token | prompt 7,737 | output 228 | cache 0 | TTFT 24.0s | total 28.5s | prefill 324.0 tok/s | decode 50.6 tok/s | mtp accepted 139/226 (61.5%)")
			}
			fmt.Fprint(w, `{"usage":{"input_tokens":7737,"output_tokens":228}}`)
		})
		if err := http.ListenAndServe("127.0.0.1:"+os.Getenv("LLAMA_SWAP_LOGMETRICS_PORT"), handler); err != nil {
			os.Exit(1)
		}
		return
	}
	port := getFreePort(t)
	data, err := os.ReadFile("../../docs/log-metrics.example.yaml")
	require.NoError(t, err)
	examples, err := config.LoadConfigFromReader(strings.NewReader(string(data)))
	require.NoError(t, err)
	parent, cancel := context.WithCancel(context.Background())
	logger := logmon.NewWriter(io.Discard)
	p, err := New(parent, t.Name(), config.ModelConfig{
		Cmd:   fmt.Sprintf("%q -test.run=^TestProcessCommand_LogMetricsPipe$", filepath.ToSlash(os.Args[0])),
		Env:   []string{"LLAMA_SWAP_LOGMETRICS_HELPER=1", fmt.Sprintf("LLAMA_SWAP_LOGMETRICS_PORT=%d", port)},
		Proxy: fmt.Sprintf("http://127.0.0.1:%d", port), CheckEndpoint: "/health", HealthCheckTimeout: 10,
		LogMetrics: examples.Models["ninfer"].LogMetrics,
	}, logger, logger)
	require.NoError(t, err)
	t.Cleanup(func() { _ = p.Stop(2 * time.Second); cancel() })
	ctx, timeout := context.WithTimeout(context.Background(), 10*time.Second)
	defer timeout()
	require.NoError(t, p.EnsureReady(ctx, 10*time.Second))
	requestCtx, logRequest := logmetrics.WithRequest(ctx)
	defer logRequest.Close()
	response := httptest.NewRecorder()
	p.ServeHTTP(response, httptest.NewRequest("POST", "/v1/messages", nil).WithContext(requestCtx))
	require.Equal(t, http.StatusOK, response.Code)
	tokens := store.TokenMetrics{InputTokens: 7737, OutputTokens: 228, CachedTokens: -1, PromptPerSecond: -1, TokensPerSecond: -1, DraftTokens: -1, DraftAccTokens: -1, DraftRounds: -1}
	require.True(t, logmetrics.Apply(requestCtx, &tokens))
	require.Equal(t, 324.0, tokens.PromptPerSecond)
	require.Equal(t, 50.6, tokens.TokensPerSecond)
	require.Equal(t, 139, tokens.DraftAccTokens)
}
