package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mostlygeek/llama-swap/internal/config"
	"github.com/mostlygeek/llama-swap/internal/logmetrics"
	"github.com/mostlygeek/llama-swap/internal/logmon"
	"github.com/mostlygeek/llama-swap/internal/store"
	"github.com/stretchr/testify/require"
)

func TestServer_ThinkingMetricsReachDiagnostics(t *testing.T) {
	data, err := os.ReadFile("../../docs/log-metrics.example.yaml")
	require.NoError(t, err)
	cfg, err := config.LoadConfigFromReader(strings.NewReader(string(data)))
	require.NoError(t, err)
	for _, tc := range []struct {
		name, detail string
		want         int
	}{
		{"log fallback", "", 73},
		{"API zero wins", `,"output_tokens_details":{"thinking_tokens":0}`, 0},
		{"API count wins", `,"output_tokens_details":{"thinking_tokens":17}`, 17},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mm := newTestMetricsMonitor(t, logmon.NewWriter(io.Discard), 10, 0)
			tracker, err := logmetrics.New(*cfg.Models["ninfer"].LogMetrics)
			require.NoError(t, err)
			logs := tracker.Writer()
			handler := CreateMetricsMiddleware(mm, config.Config{Models: map[string]config.ModelConfig{"m": {}}})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				logmetrics.Attach(r.Context(), tracker)
				_, _ = io.WriteString(logs, "INFO req#1 done | anthropic | stop token | prompt 7,737 | output 228 | cache 0 (0.0%) | prefill 324.0 tok/s | decode 50.6 tok/s | mtp accepted 139/226 (61.5%) | thinking 73/4,096\n")
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"usage":{"input_tokens":7737,"output_tokens":228`+tc.detail+`},"timings":{"prompt_per_second":324,"predicted_per_second":50.6,"draft_n":226,"draft_n_accepted":139}}`)
			}))
			r := httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(`{"model":"m"}`))
			r.Header.Set("Content-Type", "application/json")
			handler.ServeHTTP(httptest.NewRecorder(), r)
			rows := metricsEntries(t, mm)
			require.Len(t, rows, 1)
			require.Equal(t, tc.want, rows[0].Tokens.ReasoningTokens)
			diagnostics, err := mm.store.Activity().Diagnostics(r.Context(), store.ActivityFilter{
				Start: rows[0].Timestamp.Add(-time.Minute), End: rows[0].Timestamp.Add(time.Minute),
			}, time.Minute)
			require.NoError(t, err)
			require.Len(t, diagnostics.Models, 1)
			require.EqualValues(t, tc.want, diagnostics.Models[0].Reasoning.Numerator)
			require.EqualValues(t, 228, diagnostics.Models[0].Reasoning.Denominator)
		})
	}
}
