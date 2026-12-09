package usage

import (
	"testing"

	"github.com/mostlygeek/llama-swap/internal/hint"
	"github.com/stretchr/testify/assert"
)

func TestUsage_QEngine_Timings(t *testing.T) {
	// Source-derived from QEngine v2.0.0 timings(st), not a live capture.
	const timings = `,"timings":{"cache_n":40,"prompt_n":60,"prompt_ms":250,"prompt_per_second":240,"predicted_n":80,"predicted_ms":2000,"predicted_per_second":40}`
	for _, tc := range []struct{ path, counts string }{
		{"/v1/chat/completions", `"prompt_tokens":100,"completion_tokens":80,"prompt_tokens_details":{"cached_tokens":40}`},
		{"/v1/messages", `"input_tokens":60,"cache_read_input_tokens":40,"output_tokens":80`},
	} {
		body := `{"usage":{` + tc.counts + `}` + timings + `}`
		for _, upstream := range []hint.Upstream{hint.QEngine, hint.Unknown, hint.LlamaSwap} {
			for _, u := range []Usage{parseUsageJSON(t, upstream, tc.path, body), parseUsageStream(t, upstream, tc.path, contentChunk, body)} {
				assert.True(t, u.Found)
				assert.Equal(t, 100, u.Tokens.InputTokens, "uncached prompt plus cache")
				assert.Equal(t, 40, u.Tokens.CachedTokens)
				assert.Equal(t, 80, u.Tokens.OutputTokens)
				assert.Equal(t, float64(240), u.Tokens.PromptPerSecond)
				assert.Equal(t, float64(40), u.Tokens.TokensPerSecond)
				assert.Equal(t, 2250, u.DurationMs)
			}
		}
	}
}

func TestUsage_QEngine_NoTimings(t *testing.T) {
	u := parseUsageJSON(t, hint.QEngine, "/v1/chat/completions", `{"usage":{"prompt_tokens":100,"completion_tokens":80}}`)
	assert.True(t, u.Found)
	assert.Equal(t, 100, u.Tokens.InputTokens)
	assert.Equal(t, 80, u.Tokens.OutputTokens)
	assert.Equal(t, float64(-1), u.Tokens.PromptPerSecond)
	assert.Equal(t, float64(-1), u.Tokens.TokensPerSecond)
}
