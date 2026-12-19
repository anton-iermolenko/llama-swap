package usage

import (
	"testing"

	"github.com/mostlygeek/llama-swap/internal/hint"
	"github.com/stretchr/testify/assert"
)

func TestUsage_ReasoningUsageFields(t *testing.T) {
	for _, tc := range []struct {
		name, details string
		want          int
	}{
		{"thinking extension", `"output_tokens_details":{"thinking_tokens":73}`, 73},
		{"standard Responses", `"output_tokens_details":{"reasoning_tokens":17}`, 17},
		{"standard Chat", `"completion_tokens_details":{"reasoning_tokens":23}`, 23},
		{"reported zero", `"output_tokens_details":{"thinking_tokens":0}`, 0},
		{"standard zero wins", `"output_tokens_details":{"reasoning_tokens":0,"thinking_tokens":73}`, 0},
		{"standard wins", `"output_tokens_details":{"reasoning_tokens":17,"thinking_tokens":73}`, 17},
		{"null falls back", `"output_tokens_details":{"reasoning_tokens":null,"thinking_tokens":73}`, 73},
		{"negative falls back", `"output_tokens_details":{"reasoning_tokens":-1,"thinking_tokens":73}`, 73},
		{"missing", `"other":0`, -1},
		{"null", `"output_tokens_details":{"thinking_tokens":null}`, -1},
		{"string", `"output_tokens_details":{"thinking_tokens":"73"}`, -1},
		{"negative", `"output_tokens_details":{"thinking_tokens":-3}`, -1},
		{"fractional", `"output_tokens_details":{"thinking_tokens":1.5}`, -1},
		{"overflow", `"output_tokens_details":{"thinking_tokens":1e40}`, -1},
	} {
		for _, path := range []string{"/v1/messages", "/v1/chat/completions", "/v1/responses"} {
			t.Run(tc.name+path, func(t *testing.T) {
				body := `{"usage":{"input_tokens":10,"output_tokens":100,` + tc.details + `}}`
				for _, u := range []Usage{
					parseUsageJSON(t, hint.Unknown, path, body),
					parseUsageStream(t, hint.Unknown, path, body, `{"usage":{"output_tokens":100}}`),
				} {
					assert.Equal(t, tc.want, u.Tokens.ReasoningTokens)
					assert.Equal(t, 100, u.Tokens.OutputTokens, "reasoning is already part of output")
				}
			})
		}
	}
}

func TestUsage_AnthropicThinkingAcrossStreamEvents(t *testing.T) {
	u := parseUsageStream(t, hint.Unknown, "/v1/messages",
		`{"type":"message_start","message":{"usage":{"input_tokens":60,"cache_read_input_tokens":40,"output_tokens":0}}}`,
		`{"type":"content_block_delta","delta":{"type":"thinking_delta","thinking":"visible thinking text"}}`,
		`{"type":"message_delta","usage":{"output_tokens":80,"output_tokens_details":{"thinking_tokens":45}}}`,
		`{"type":"message_stop"}`)
	assert.Equal(t, 100, u.Tokens.InputTokens)
	assert.Equal(t, 80, u.Tokens.OutputTokens)
	assert.Equal(t, 45, u.Tokens.ReasoningTokens)
}

func TestUsage_EngineReasoningSourceShapes(t *testing.T) {
	// Source-derived shapes, not live captures. Versioned upstream source links
	// and the endpoint limitations are recorded in docs/development/thinking-metrics.md.
	const timing = `,"timings":{"cache_n":40,"prompt_n":60,"prompt_ms":250,"prompt_per_second":240,"predicted_n":80,"predicted_ms":2000,"predicted_per_second":39.5}`
	for _, tc := range []struct {
		name, path, body string
		upstream         hint.Upstream
		reasoning        int
		prefill, decode  float64
	}{
		{"ninfer-all Messages", "/v1/messages", `{"usage":{"input_tokens":60,"cache_read_input_tokens":40,"output_tokens":80,"output_tokens_details":{"thinking_tokens":45}}` + timing + `}`, hint.Unknown, 45, 240, 39.5},
		{"ninfer-all Chat", "/v1/chat/completions", `{"usage":{"prompt_tokens":100,"completion_tokens":80,"completion_tokens_details":{"reasoning_tokens":45}}` + timing + `}`, hint.Unknown, 45, 240, 39.5},
		{"QEngine Chat", "/v1/chat/completions", `{"usage":{"prompt_tokens":100,"completion_tokens":80,"completion_tokens_details":{"reasoning_tokens":45}}` + timing + `}`, hint.QEngine, 45, 240, 39.5},
		{"QEngine Messages omits reasoning", "/v1/messages", `{"content":[{"type":"thinking","thinking":"actual token count is not inferred"}],"usage":{"input_tokens":60,"cache_read_input_tokens":40,"output_tokens":80}` + timing + `}`, hint.QEngine, -1, 240, 39.5},
		{"llama.cpp native omits reasoning", "/v1/chat/completions", `{"choices":[{"message":{"reasoning_content":"actual token count is not inferred"}}],"usage":{"prompt_tokens":100,"completion_tokens":80}` + timing + `}`, hint.LlamaServer, -1, 240, 39.5},
		{"llama.cpp-compatible reported count", "/v1/chat/completions", `{"usage":{"prompt_tokens":100,"completion_tokens":80,"completion_tokens_details":{"reasoning_tokens":45}}` + timing + `}`, hint.LlamaServer, 45, 240, 39.5},
		{"Seppia Chat", "/v1/chat/completions", `{"usage":{"prompt_tokens":100,"completion_tokens":80,"completion_tokens_details":{"reasoning_tokens":45}}` + timing + `}`, hint.Unknown, 45, 240, 39.5},
		{"Seppia Responses omits timings", "/v1/responses", `{"type":"response.completed","response":{"usage":{"input_tokens":100,"output_tokens":80,"output_tokens_details":{"reasoning_tokens":45}}}}`, hint.Unknown, 45, -1, -1},
		{"Seppia Messages omits reasoning and timings", "/v1/messages", `{"usage":{"input_tokens":60,"cache_read_input_tokens":40,"output_tokens":80}}`, hint.Unknown, -1, -1, -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, upstream := range []hint.Upstream{tc.upstream, hint.Unknown, hint.LlamaSwap} {
				for _, u := range []Usage{
					parseUsageJSON(t, upstream, tc.path, tc.body),
					parseUsageStream(t, upstream, tc.path, contentChunk, tc.body),
				} {
					assert.Equal(t, tc.reasoning, u.Tokens.ReasoningTokens)
					assert.Equal(t, tc.prefill, u.Tokens.PromptPerSecond)
					assert.Equal(t, tc.decode, u.Tokens.TokensPerSecond)
					assert.Equal(t, 80, u.Tokens.OutputTokens)
				}
			}
		})
	}
}
