package logmetrics

import (
	"context"
	"encoding/json"
	"io"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mostlygeek/llama-swap/internal/store"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// Completed summaries supplied by the user. Throughput is deliberately different
// from per-request rates, and QEngine's MTP-only subset differs from its totals.
const ninferLine = "worker-1 | 2026-12-13 02:05:08.367 INFO req#1 done | anthropic | stop token | prompt 7,737 | output 228 | cache 0 (0.0%) | TTFT 24.0s | total 28.5s | prefill 324.0 tok/s | decode 50.6 tok/s | mtp accepted 139/226 (61.5%) | thinking 73/4,096\n"
const qengineLines = "[chat] slot 0 prompt 30452 (cached 24341, prefill 3927 tok/s) | gen 3574 @ 236.2 tok/s | stop\n" +
	"[stats] SpecDecoding metrics: Mean acceptance length: 2.88, Accepted throughput: 154.14 tokens/s, Drafted throughput: 267.30 tokens/s, Accepted: 2332 tokens, Drafted: 4044 tokens, Avg Draft acceptance rate: 57.7% (MTP 1119/2148, lookup 1213/1896, 1241 steps)\n" +
	"[stats] prompt eval time =    1556.00 ms /  6111 tokens (    0.25 ms per token,  3927.38 tokens per second)\n" +
	"[stats]        eval time =   15129.21 ms /  3574 tokens (    4.23 ms per token,   236.23 tokens per second)\n"

func unknown(input, output int) store.TokenMetrics {
	return store.TokenMetrics{InputTokens: input, OutputTokens: output, CachedTokens: -1, ReasoningTokens: -1, PromptPerSecond: -1, TokensPerSecond: -1, DraftTokens: -1, DraftAccTokens: -1, DraftRounds: -1}
}

// Test the editable YAML examples themselves so they cannot drift from the parser.
func exampleConfig(t *testing.T, name string) Config {
	t.Helper()
	data, err := os.ReadFile("../../docs/log-metrics.example.yaml")
	require.NoError(t, err)
	var examples struct {
		Models map[string]struct {
			LogMetrics Config `yaml:"logMetrics"`
		} `yaml:"models"`
	}
	require.NoError(t, yaml.Unmarshal(data, &examples))
	require.Contains(t, examples.Models, name)
	return examples.Models[name].LogMetrics
}

func tracking(t *testing.T, example string) (*Tracker, context.Context, *Request) {
	t.Helper()
	tracker, err := New(exampleConfig(t, example))
	require.NoError(t, err)
	ctx, request := WithRequest(context.Background())
	Attach(ctx, tracker)
	t.Cleanup(request.Close)
	return tracker, ctx, request
}

func TestLogMetrics_Ninfer(t *testing.T) {
	tracker, ctx, _ := tracking(t, "ninfer")
	w := tracker.Writer()
	// A pipe can split a line at any byte.
	for _, b := range []byte(ninferLine) {
		_, err := w.Write([]byte{b})
		require.NoError(t, err)
	}
	_, _ = io.WriteString(w, "INFO throughput | 5.0s | prefill 347.4 tok/s | decode 37.2 tok/s\n")
	tokens := unknown(7737, 228)
	require.True(t, Apply(ctx, &tokens))
	require.Equal(t, 324.0, tokens.PromptPerSecond)
	require.Equal(t, 50.6, tokens.TokensPerSecond)
	require.Equal(t, -1, tokens.CachedTokens, "cache counts identify the operation but are not enriched")
	require.Equal(t, 226, tokens.DraftTokens)
	require.Equal(t, 139, tokens.DraftAccTokens)
	require.Equal(t, 73, tokens.ReasoningTokens)
}

func TestLogMetrics_ReasoningFallback(t *testing.T) {
	for _, tc := range []struct {
		name, engine, line string
		input, output      int
		reported, want     int
	}{
		{"ninfer missing", "ninfer", ninferLine, 7737, 228, -1, 73},
		{"ninfer API zero wins", "ninfer", ninferLine, 7737, 228, 0, 0},
		{"ninfer API count wins", "ninfer", ninferLine, 7737, 228, 17, 17},
		{"ninfer logged zero", "ninfer", strings.Replace(ninferLine, "thinking 73/", "thinking 0/", 1), 7737, 228, -1, 0},
		{"ninfer invalid count", "ninfer", strings.Replace(ninferLine, "thinking 73/", "thinking 229/", 1), 7737, 228, -1, -1},
		{"QEngine messages", "qengine", "[messages] slot 0 prompt 100 (cached 40 from slot 1, prefill 240 tok/s) | gen 80 @ 40.0 tok/s | stop | think 45/4096 (request)\n", 100, 80, -1, 45},
		{"QEngine chat", "qengine", "[chat] slot 0 prompt 100 (cached 40, prefill 240 tok/s) | gen 80 @ 40.0 tok/s | stop | think 45/4096 (request)\n", 100, 80, -1, 45},
		{"QEngine no count", "qengine", "[messages] slot 0 prompt 100 (cached 40, prefill 240 tok/s) | gen 80 @ 40.0 tok/s | stop\n", 100, 80, -1, -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tracker, ctx, _ := tracking(t, tc.engine)
			_, err := io.WriteString(tracker.Writer(), tc.line)
			require.NoError(t, err)
			tokens := unknown(tc.input, tc.output)
			tokens.ReasoningTokens = tc.reported
			// Reasoning may be the only missing metric; native timings and
			// draft counters must not cause an early return before it is read.
			tokens.PromptPerSecond, tokens.TokensPerSecond = 123, 456
			tokens.DraftTokens, tokens.DraftAccTokens = 10, 5
			changed := Apply(ctx, &tokens)
			require.Equal(t, tc.want != tc.reported, changed)
			require.Equal(t, tc.want, tokens.ReasoningTokens)
			require.Equal(t, 123.0, tokens.PromptPerSecond)
		})
	}
}

func TestLogMetrics_QEngineSummaryAndOverallDrafts(t *testing.T) {
	tracker, ctx, _ := tracking(t, "qengine")
	// The completion and acceptance lines are sufficient on their own.
	_, _ = io.WriteString(tracker.Writer(), strings.Join(strings.SplitAfter(qengineLines, "\n")[:2], ""))
	tokens := unknown(30452, 3574)
	require.True(t, Apply(ctx, &tokens))
	require.Equal(t, 3927.0, tokens.PromptPerSecond)
	require.Equal(t, 236.2, tokens.TokensPerSecond)
	require.Equal(t, -1, tokens.CachedTokens)
	require.Equal(t, 4044, tokens.DraftTokens)
	require.Equal(t, 2332, tokens.DraftAccTokens)
	require.Equal(t, -1, tokens.DraftRounds, "round details are not enriched")
}

func TestLogMetrics_HTTPPrecedenceAndZero(t *testing.T) {
	tracker, ctx, _ := tracking(t, "ninfer")
	_, _ = io.WriteString(tracker.Writer(), ninferLine)
	tokens := unknown(7737, 228)
	tokens.PromptPerSecond = 0
	tokens.DraftTokens, tokens.DraftAccTokens = 50, 0
	require.True(t, Apply(ctx, &tokens))
	require.Equal(t, 0.0, tokens.PromptPerSecond)
	require.Equal(t, 50, tokens.DraftTokens)
	require.Equal(t, 0, tokens.DraftAccTokens)
	require.Equal(t, 50.6, tokens.TokensPerSecond)
}

func TestLogMetrics_LateStats(t *testing.T) {
	tracker, ctx, _ := tracking(t, "qengine")
	w := tracker.Writer()
	lines := strings.SplitAfter(qengineLines, "\n")
	_, _ = io.WriteString(w, lines[0])
	done := make(chan bool, 1)
	tokens := unknown(30452, 3574)
	go func() { done <- Apply(ctx, &tokens) }()
	time.Sleep(5 * time.Millisecond)
	_, _ = io.WriteString(w, strings.Join(lines[1:], ""))
	require.True(t, <-done)
	require.Equal(t, 236.2, tokens.TokensPerSecond)
	require.Equal(t, 2332, tokens.DraftAccTokens)
}

func TestLogMetrics_RejectsStaleMismatchingAndAmbiguousReports(t *testing.T) {
	for _, scenario := range []string{"stale", "wrong_prompt", "wrong_output", "wrong_cache", "overlap", "duplicate", "restart", "partial"} {
		t.Run(scenario, func(t *testing.T) {
			tracker, err := New(exampleConfig(t, "ninfer"))
			require.NoError(t, err)
			w := tracker.Writer()
			if scenario == "stale" {
				_, _ = io.WriteString(w, ninferLine)
			}
			ctx, req := WithRequest(context.Background())
			defer req.Close()
			Attach(ctx, tracker)
			if scenario != "stale" {
				_, _ = io.WriteString(w, ninferLine)
			}
			tokens := unknown(7737, 228)
			switch scenario {
			case "wrong_prompt":
				tokens.InputTokens++
			case "wrong_output":
				tokens.OutputTokens++
			case "wrong_cache":
				tokens.CachedTokens = 10
			case "overlap":
				otherCtx, other := WithRequest(context.Background())
				defer other.Close()
				Attach(otherCtx, tracker)
			case "duplicate":
				_, _ = io.WriteString(w, ninferLine)
			case "restart":
				tracker.Reset()
			case "partial":
				tokens.DraftTokens = 10
			}
			if scenario == "partial" {
				require.True(t, Apply(ctx, &tokens))
				require.Equal(t, -1, tokens.DraftAccTokens, "never combine counters from different sources")
			} else {
				require.False(t, Apply(ctx, &tokens))
				require.Equal(t, -1.0, tokens.TokensPerSecond)
			}
		})
	}
}

func TestLogMetrics_CustomValidationAndBounds(t *testing.T) {
	for _, cfg := range []Config{{}, {Patterns: []string{}}, {Patterns: []string{"["}}, {Patterns: []string{`(?P<typo>\d+)`}}, {Patterns: []string{`(?P<request_id>\d+)`}}, {Patterns: []string{`(?P<output_tokens>\d+)(?P<output_tokens>\d+)`}}} {
		require.Error(t, cfg.Validate())
	}
	require.Error(t, (Config{Patterns: []string{`p=(?P<input_tokens>\d+) o=(?P<output_tokens>\d+)`, `speed=(?P<tokens_per_second>\d+)`}}).Validate(), "standalone detailed timing fragments are unsupported")
	tracker, err := New(Config{Patterns: []string{`done p=(?P<input_tokens>[\d,]+) o=(?P<output_tokens>\d+) speed=(?P<tokens_per_second>[\d.]+)`}})
	require.NoError(t, err)
	ctx, req := WithRequest(context.Background())
	defer req.Close()
	Attach(ctx, tracker)
	w := tracker.Writer()
	_, _ = io.WriteString(w, strings.Repeat("x", maxLine+1)+"done p=1 o=2 speed=999\n")
	for i := 0; i < 150; i++ {
		_, _ = io.WriteString(w, "done p=1 o=2 speed=1\n")
	}
	require.Len(t, tracker.reports, 128)
	tracker.Reset()
	// A fresh generation can still parse after an oversized line and reset.
	req.Close()
	Attach(ctx, tracker)
	_, _ = io.WriteString(w, "done p=7,737 o=228 speed=0\n")
	tokens := unknown(7737, 228)
	require.True(t, Apply(ctx, &tokens))
	require.Equal(t, 0.0, tokens.TokensPerSecond)
}

func TestLogMetrics_CustomPatternsAndIgnoredTimingDetails(t *testing.T) {
	cfg := exampleConfig(t, "ninfer")
	cfg.Patterns = append(cfg.Patterns,
		`req#(?P<request_id>\d+) done.*prompt (?P<input_tokens>[\d,]+).*output (?P<output_tokens>[\d,]+)`,
	)
	tracker, err := New(cfg)
	require.NoError(t, err)
	ctx, request := WithRequest(context.Background())
	defer request.Close()
	Attach(ctx, tracker)
	_, _ = io.WriteString(tracker.Writer(), ninferLine)
	require.Len(t, tracker.reports, 1, "patterns matching the same summary line extend one report")
	tokens := unknown(7737, 228)
	require.True(t, Apply(ctx, &tokens))

	qengine, qctx, _ := tracking(t, "qengine")
	_, _ = io.WriteString(qengine.Writer(), qengineLines+
		"[stats]        eval time = 1.00 ms / 999 tokens ( 1.00 ms per token, 999.00 tokens per second)\n")
	tokens = unknown(30452, 3574)
	require.True(t, Apply(qctx, &tokens))
	require.Equal(t, 236.2, tokens.TokensPerSecond, "detailed timing lines do not refine the completion summary")
	require.Error(t, (Config{Patterns: []string{`speed=(?P<tokens_per_second>\d+)`}}).Validate())
}

type pastedFixture struct {
	Rows []struct {
		ID, Cached, Input, Output int
		Prefill, Decode           float64
	}
	Logs []string
}

func pastedFixtures(t *testing.T) map[string]pastedFixture {
	t.Helper()
	data, err := os.ReadFile("testdata/parallel-requests.json")
	require.NoError(t, err)
	var fixtures map[string]pastedFixture
	require.NoError(t, json.Unmarshal(data, &fixtures))
	return fixtures
}

func TestLogMetrics_PastedCompletionSummaries(t *testing.T) {
	// Replay the actual supplied summaries against every shown chat row.
	// Detailed timings are present but must not change rounded summary speeds.
	for engine, fixture := range pastedFixtures(t) {
		t.Run(engine, func(t *testing.T) {
			tracker, err := New(exampleConfig(t, engine))
			require.NoError(t, err)
			for _, row := range fixture.Rows {
				ctx, request := WithRequest(context.Background())
				Attach(ctx, tracker)
				_, err := io.WriteString(tracker.Writer(), strings.Join(fixture.Logs, "\n")+"\n")
				require.NoError(t, err)
				tokens := unknown(row.Input, row.Output)
				tokens.CachedTokens = row.Cached
				require.True(t, Apply(ctx, &tokens), "row %d", row.ID)
				if engine == "qengine" {
					require.Equal(t, math.Round(row.Prefill), tokens.PromptPerSecond, "row %d", row.ID)
					require.Equal(t, math.Round(row.Decode*10)/10, tokens.TokensPerSecond, "row %d", row.ID)
				} else {
					require.Greater(t, tokens.PromptPerSecond, 0.0)
					require.Greater(t, tokens.TokensPerSecond, 0.0)
				}
				require.Greater(t, tokens.DraftTokens, 0, "row %d", row.ID)
				require.GreaterOrEqual(t, tokens.DraftAccTokens, 0)
				require.Equal(t, row.Cached, tokens.CachedTokens)
				request.Close()
			}
		})
	}
}

func TestLogMetrics_PastedNinferParallelCompletions(t *testing.T) {
	fixture := pastedFixtures(t)["ninfer"]
	tracker, err := New(exampleConfig(t, "ninfer"))
	require.NoError(t, err)
	contexts := map[string]context.Context{}
	requests := map[string]*Request{}
	completed := map[string]store.TokenMetrics{}
	requestID := regexp.MustCompile(`req#(\d+) (started|done)`)
	counts := regexp.MustCompile(`prompt ([\d,]+) \| output ([\d,]+) \| cache ([\d,]+)`)
	parse := func(s string) int {
		n, err := strconv.Atoi(strings.ReplaceAll(s, ",", ""))
		require.NoError(t, err)
		return n
	}
	type result struct {
		id      string
		tokens  store.TokenMetrics
		changed bool
	}
	results := make(chan result, 17)
	pending := 0
	for _, line := range fixture.Logs {
		match := requestID.FindStringSubmatch(line)
		if match == nil {
			_, _ = io.WriteString(tracker.Writer(), line+"\n")
			continue
		}
		id := match[1]
		if match[2] == "started" {
			ctx, request := WithRequest(context.Background())
			Attach(ctx, tracker)
			contexts[id], requests[id] = ctx, request
			t.Cleanup(request.Close)
			continue
		}
		_, _ = io.WriteString(tracker.Writer(), line+"\n")
		c := counts.FindStringSubmatch(line)
		require.Len(t, c, 4)
		tokens := unknown(parse(c[1]), parse(c[2]))
		tokens.CachedTokens = parse(c[3])
		if Apply(contexts[id], &tokens) {
			completed[id] = tokens
		} else {
			retry := Pending(contexts[id])
			require.NotNil(t, retry, "overlapping request %s must remain matchable", id)
			pending++
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				tokens, changed := retry(ctx)
				results <- result{id, tokens, changed}
			}()
		}
		requests[id].Close()
	}
	for range pending {
		result := <-results
		require.True(t, result.changed, "request %s", result.id)
		completed[result.id] = result.tokens
	}
	require.Len(t, completed, 17)
	// Request 15 finishes before request 14; both keep their own metrics.
	require.Equal(t, 396.9, completed["15"].PromptPerSecond)
	require.Equal(t, 86.1, completed["15"].TokensPerSecond)
	require.Equal(t, 180, completed["15"].DraftAccTokens)
	require.Equal(t, 51.8, completed["14"].PromptPerSecond)
	require.Equal(t, 85.6, completed["14"].TokensPerSecond)
	require.Equal(t, 272, completed["14"].DraftAccTokens)
	require.Equal(t, 2400.0, completed["16"].PromptPerSecond)
	require.Equal(t, 117, completed["16"].DraftAccTokens)
}

func TestLogMetrics_ParallelQEngineKeepsSpeedsWithoutUnkeyedAcceptance(t *testing.T) {
	tracker, ctx1, _ := tracking(t, "qengine")
	ctx2, req2 := WithRequest(context.Background())
	defer req2.Close()
	Attach(ctx2, tracker)
	_, _ = io.WriteString(tracker.Writer(), qengineLines+strings.ReplaceAll(strings.ReplaceAll(qengineLines, "slot 0", "slot 1"), "30452", "30453"))
	tokens1, tokens2 := unknown(30452, 3574), unknown(30453, 3574)
	done := make(chan bool, 1)
	go func() { done <- Apply(ctx1, &tokens1) }()
	require.True(t, Apply(ctx2, &tokens2))
	require.True(t, <-done)
	for _, tokens := range []store.TokenMetrics{tokens1, tokens2} {
		require.Equal(t, 3927.0, tokens.PromptPerSecond)
		require.Equal(t, 236.2, tokens.TokensPerSecond)
		require.Equal(t, -1, tokens.DraftTokens)
		require.Equal(t, -1, tokens.DraftAccTokens)
	}
}

func TestLogMetrics_ParallelIdenticalCountsStayUnknown(t *testing.T) {
	tracker, ctx1, _ := tracking(t, "ninfer")
	ctx2, req2 := WithRequest(context.Background())
	defer req2.Close()
	Attach(ctx2, tracker)
	_, _ = io.WriteString(tracker.Writer(), ninferLine+strings.ReplaceAll(ninferLine, "req#1", "req#2"))
	tokens1, tokens2 := unknown(7737, 228), unknown(7737, 228)
	done := make(chan bool, 1)
	go func() { done <- Apply(ctx1, &tokens1) }()
	require.False(t, Apply(ctx2, &tokens2))
	require.False(t, <-done)
	require.Equal(t, -1.0, tokens1.TokensPerSecond)
	require.Equal(t, -1.0, tokens2.TokensPerSecond)
}

func TestLogMetrics_PendingAfterOtherResponseAlreadyFinished(t *testing.T) {
	tracker, ctx1, request1 := tracking(t, "ninfer")
	ctx2, request2 := WithRequest(context.Background())
	defer request2.Close()
	Attach(ctx2, tracker)
	_, _ = io.WriteString(tracker.Writer(), ninferLine)
	tokens1 := unknown(7737, 228)
	require.False(t, Apply(ctx1, &tokens1))
	// The other response becomes known between the foreground timeout and
	// registration of the first row's background match.
	tokens2 := unknown(7738, 228)
	tokens2.PromptPerSecond, tokens2.TokensPerSecond = 100, 50
	tokens2.DraftTokens, tokens2.DraftAccTokens = 20, 10
	require.False(t, Apply(ctx2, &tokens2))
	request2.Close()
	retry := Pending(ctx1)
	require.NotNil(t, retry)
	request1.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	tokens, changed := retry(ctx)
	require.True(t, changed)
	require.Equal(t, 50.6, tokens.TokensPerSecond)

	// A closed pending ticket must not survive a process restart and consume
	// a new server's summary, even when there are no active HTTP operations.
	ctx3, request3 := WithRequest(context.Background())
	Attach(ctx3, tracker)
	_, _ = io.WriteString(tracker.Writer(), ninferLine)
	ctx4, request4 := WithRequest(context.Background())
	Attach(ctx4, tracker)
	t.Cleanup(request4.Close)
	tokens3 := unknown(7737, 228)
	require.False(t, Apply(ctx3, &tokens3))
	retry = Pending(ctx3)
	require.NotNil(t, retry)
	request3.Close()
	require.False(t, Apply(ctx4, &tokens2))
	request4.Close()
	tracker.Reset()
	_, _ = io.WriteString(tracker.Writer(), ninferLine)
	_, changed = retry(ctx)
	require.False(t, changed)
}
