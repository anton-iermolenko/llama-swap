package server

import (
	"context"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mostlygeek/llama-swap/internal/config"
	"github.com/mostlygeek/llama-swap/internal/logmetrics"
	"github.com/mostlygeek/llama-swap/internal/logmon"
	"github.com/stretchr/testify/require"
)

func TestServer_CloseCancelsPendingLogMetrics(t *testing.T) {
	mm := newTestMetricsMonitor(t, logmon.NewWriter(io.Discard), 10, 0)
	started := make(chan struct{})
	mm.enrichFromLogs(1, func(ctx context.Context) (TokenMetrics, bool) {
		close(started)
		<-ctx.Done()
		return TokenMetrics{}, false
	})
	<-started
	done := make(chan struct{})
	go func() { _ = mm.Close(); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("metrics shutdown did not cancel pending log correlation")
	}
}

func TestServer_LogMetricsFallback(t *testing.T) {
	data, err := os.ReadFile("../../docs/log-metrics.example.yaml")
	require.NoError(t, err)
	examples, err := config.LoadConfigFromReader(strings.NewReader(string(data)))
	require.NoError(t, err)
	for _, tc := range []struct {
		name, path, extra string
		wantRate          float64
	}{
		{"messages", "/v1/messages", "", 50.6},
		{"response_wins", "/v1/messages", `,"timings":{"prompt_per_second":123,"predicted_per_second":0,"draft_n":100,"draft_n_accepted":0}`, 0},
		{"counter", "/v1/messages/count_tokens", "", -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mm := newTestMetricsMonitor(t, logmon.NewWriter(io.Discard), 10, 0)
			tracker, err := logmetrics.New(*examples.Models["ninfer"].LogMetrics)
			require.NoError(t, err)
			w := tracker.Writer()
			handler := CreateMetricsMiddleware(mm, config.Config{Models: map[string]config.ModelConfig{"m": {}}})(http.HandlerFunc(func(wr http.ResponseWriter, r *http.Request) {
				logmetrics.Attach(r.Context(), tracker)
				_, _ = io.WriteString(w, "INFO req#1 done | anthropic | stop token | prompt 7,737 | output 228 | cache 0 (0.0%) | TTFT 24.0s | total 28.5s | prefill 324.0 tok/s | decode 50.6 tok/s | mtp accepted 139/226 (61.5%)\n")
				wr.Header().Set("Content-Type", "application/json")
				if tc.name == "counter" {
					_, _ = io.WriteString(wr, `{"input_tokens":7737}`)
					return
				}
				_, _ = io.WriteString(wr, `{"usage":{"input_tokens":7737,"cache_read_input_tokens":0,"output_tokens":228}`+tc.extra+`}`)
			}))
			response := httptest.NewRecorder()
			request := httptest.NewRequest("POST", tc.path, strings.NewReader(`{"model":"m"}`))
			request.Header.Set("Content-Type", "application/json")
			handler.ServeHTTP(response, request)
			require.Equal(t, 200, response.Code)
			rows := metricsEntries(t, mm)
			require.Len(t, rows, 1)
			require.Equal(t, tc.wantRate, rows[0].Tokens.TokensPerSecond)
			if tc.name == "messages" {
				require.Equal(t, 226, rows[0].Tokens.DraftTokens)
				require.Equal(t, "logs", rows[0].Metadata["metrics_fallback"])
			}
			if tc.name == "response_wins" {
				require.Equal(t, 123.0, rows[0].Tokens.PromptPerSecond)
				require.Equal(t, 100, rows[0].Tokens.DraftTokens)
			}
		})
	}
}

func TestServer_ParallelLogMetricsUpdateOneRowAndKeepCapture(t *testing.T) {
	data, err := os.ReadFile("../../docs/log-metrics.example.yaml")
	require.NoError(t, err)
	examples, err := config.LoadConfigFromReader(strings.NewReader(string(data)))
	require.NoError(t, err)
	tracker, err := logmetrics.New(*examples.Models["ninfer"].LogMetrics)
	require.NoError(t, err)
	mm := newTestMetricsMonitor(t, logmon.NewWriter(io.Discard), 10, 1)
	attached := make(chan struct{}, 2)
	ready, releaseSlow := make(chan struct{}), make(chan struct{})
	fastDone, slowDone := make(chan struct{}), make(chan struct{})
	t.Cleanup(func() {
		select {
		case <-releaseSlow:
		default:
			close(releaseSlow)
		}
	})
	logs := tracker.Writer()
	fastBody := `{"usage":{"input_tokens":115,"cache_read_input_tokens":7111,"output_tokens":316}}`
	slowBody := `{"usage":{"input_tokens":15,"cache_read_input_tokens":7724,"output_tokens":591}}`
	handler := CreateMetricsMiddleware(mm, config.Config{Models: map[string]config.ModelConfig{"m": {}}})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		logmetrics.Attach(r.Context(), tracker)
		attached <- struct{}{}
		<-ready
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("slow") != "" {
			<-releaseSlow
			_, _ = io.WriteString(logs, "INFO req#14 done | anthropic | stop token | prompt 7,739 | output 591 | cache 7,724 (99.8%, shared prefix) | TTFT 563 ms | total 7.5s | prefill 51.8 tok/s | decode 85.6 tok/s | mtp accepted 272/601 (45.3%)\n")
			_, _ = io.WriteString(w, slowBody)
		} else {
			_, _ = io.WriteString(logs, "INFO req#15 done | anthropic | tool calls 2 | prompt 7,226 | output 316 | cache 7,111 (98.4%, private endpoint) | TTFT 523 ms | total 4.2s | prefill 396.9 tok/s | decode 86.1 tok/s | mtp accepted 180/267 (67.4%)\n")
			_, _ = io.WriteString(w, fastBody)
		}
	}))
	serve := func(path string, done chan struct{}) {
		request := httptest.NewRequest("POST", path, strings.NewReader(`{"model":"m"}`))
		request.Header.Set("Content-Type", "application/json")
		handler.ServeHTTP(httptest.NewRecorder(), request)
		close(done)
	}
	go serve("/v1/messages", fastDone)
	go serve("/v1/messages?slow=1", slowDone)
	<-attached
	<-attached
	close(ready)
	select {
	case <-fastDone:
	case <-time.After(5 * time.Second):
		t.Fatal("first response did not complete")
	}
	initial := metricsEntries(t, mm)
	require.Len(t, initial, 1)
	require.Equal(t, -1.0, initial[0].Tokens.TokensPerSecond)
	firstID, captureID := initial[0].ID, initial[0].CaptureID
	close(releaseSlow)
	select {
	case <-slowDone:
	case <-time.After(5 * time.Second):
		t.Fatal("second response did not complete")
	}
	require.Eventually(t, func() bool {
		rows := metricsEntries(t, mm)
		return len(rows) == 2 && rows[1].Tokens.TokensPerSecond == 86.1
	}, 3*time.Second, 10*time.Millisecond)
	rows := metricsEntries(t, mm)
	require.Equal(t, firstID, rows[1].ID)
	require.Equal(t, captureID, rows[1].CaptureID)
	require.Equal(t, 396.9, rows[1].Tokens.PromptPerSecond)
	require.Equal(t, 180, rows[1].Tokens.DraftAccTokens)
	require.Equal(t, 267, rows[1].Tokens.DraftTokens)
	require.Equal(t, 85.6, rows[0].Tokens.TokensPerSecond)
	require.Equal(t, 272, rows[0].Tokens.DraftAccTokens)
	require.Equal(t, "logs", rows[1].Metadata["metrics_fallback"])
	capture := mm.getCaptureByID(captureID)
	require.NotNil(t, capture)
	require.Equal(t, firstID, capture.ID)
	require.Equal(t, fastBody, string(capture.RespBody))
}

func TestServer_QEngineStockResponsesMapLogBlocksToOneActivity(t *testing.T) {
	data, err := os.ReadFile("../../docs/log-metrics.example.yaml")
	require.NoError(t, err)
	examples, err := config.LoadConfigFromReader(strings.NewReader(string(data)))
	require.NoError(t, err)
	for _, stream := range []bool{false, true} {
		t.Run(fmt.Sprintf("stream=%t", stream), func(t *testing.T) {
			mm := newTestMetricsMonitor(t, logmon.NewWriter(io.Discard), 10, 1)
			tracker, err := logmetrics.New(*examples.Models["qengine"].LogMetrics)
			require.NoError(t, err)
			logs := tracker.Writer()
			// Two successive operations reuse slot 0. Only the completion and
			// acceptance lines are needed; each operation produces one row.
			for _, op := range []struct {
				prompt, cached, output, accepted, drafted, rounds int
				prefill, decode                                   float64
				breakdown                                         string
			}{
				{24039, 22202, 303, 200, 370, 102, 3317.86, 234.64, "MTP 87/170, lookup 113/200"},
				{30452, 24341, 3574, 2332, 4044, 1241, 3927.38, 236.23, "MTP 1119/2148, lookup 1213/1896"},
			} {
				usage := fmt.Sprintf(`{"input_tokens":%d,"cache_read_input_tokens":%d,"output_tokens":%d}`, op.prompt-op.cached, op.cached, op.output)
				body := `{"type":"message","usage":` + usage + `}`
				contentType := "application/json"
				if stream {
					contentType = "text/event-stream"
					body = "event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"usage\":" + usage + "}}\n\n" +
						"event: message_delta\ndata: {\"type\":\"message_delta\",\"usage\":{\"output_tokens\":" + fmt.Sprint(op.output) + "}}\n\n" +
						"event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n"
				}
				handler := CreateMetricsMiddleware(mm, config.Config{Models: map[string]config.ModelConfig{"m": {}}})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					logmetrics.Attach(r.Context(), tracker)
					fmt.Fprintf(logs, "[chat] slot 0 prompt %d (cached %d, prefill %.0f tok/s) | gen %d @ %.1f tok/s | stop\n", op.prompt, op.cached, op.prefill, op.output, op.decode)
					fmt.Fprintf(logs, "[stats] SpecDecoding metrics: Accepted: %d tokens, Drafted: %d tokens, Avg Draft acceptance rate: %.1f%% (%s, %d steps)\n", op.accepted, op.drafted, 100*float64(op.accepted)/float64(op.drafted), op.breakdown, op.rounds)
					fmt.Fprintf(logs, "[stats] prompt eval time = %.2f ms / %d tokens ( %.2f ms per token, %.2f tokens per second)\n", 1000*float64(op.prompt-op.cached)/op.prefill, op.prompt-op.cached, 1000/op.prefill, op.prefill)
					fmt.Fprintf(logs, "[stats]        eval time = %.2f ms / %d tokens ( %.2f ms per token, %.2f tokens per second)\n", 1000*float64(op.output)/op.decode, op.output, 1000/op.decode, op.decode)
					w.Header().Set("Content-Type", contentType)
					_, _ = io.WriteString(w, body)
				}))
				request := httptest.NewRequest("POST", "/v1/messages", strings.NewReader(`{"model":"m"}`))
				request.Header.Set("Content-Type", "application/json")
				response := httptest.NewRecorder()
				handler.ServeHTTP(response, request)
				require.Equal(t, 200, response.Code)
				require.Equal(t, body, response.Body.String())
				rows := metricsEntries(t, mm)
				row := rows[0]
				require.Equal(t, op.prompt, row.Tokens.InputTokens)
				require.Equal(t, math.Round(op.prefill), row.Tokens.PromptPerSecond)
				require.Equal(t, math.Round(op.decode*10)/10, row.Tokens.TokensPerSecond)
				require.Equal(t, op.drafted, row.Tokens.DraftTokens)
				require.Equal(t, op.accepted, row.Tokens.DraftAccTokens)
				require.Equal(t, "logs", row.Metadata["metrics_fallback"])
				require.True(t, row.HasCapture)
				capture := mm.getCaptureByID(row.CaptureID)
				require.NotNil(t, capture)
				require.Equal(t, row.ID, capture.ID)
				require.Equal(t, body, string(capture.RespBody))
			}
			require.Len(t, metricsEntries(t, mm), 2)
		})
	}
}
