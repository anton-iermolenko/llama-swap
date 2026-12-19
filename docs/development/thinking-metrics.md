# Thinking tokens and engine compatibility

Source review on December 19, 2026. The test responses in
`internal/server/usage/reasoning_test.go` are small source-derived examples,
not live captures or GPU benchmarks.

The reasoning share is reported reasoning tokens / reported output tokens.
Reasoning is already included in output: do not add it again. Missing counts
stay -1; a reported zero is meaningful. Streaming readers accept the final
cumulative usage event and preserve it across subsequent events without usage.

## Response formats

The shared reader accepts, in precedence order:

1. `usage.completion_tokens_details.reasoning_tokens` (OpenAI Chat).
2. `usage.output_tokens_details.reasoning_tokens` (Responses and local extensions).
3. `usage.output_tokens_details.thinking_tokens` (ninfer-all Messages).

The same fields work in `message.usage` and `response.usage` on their respective
protocols. Only nonnegative integers are accepted. A standard reported zero
has precedence over an alternative nonzero spelling. Text, thinking blocks,
reasoning deltas, and signatures are not token counters.

| Engine / endpoint | Reasoning tokens | Prefill / decode speeds |
| --- | --- | --- |
| ninfer-all Chat Completions | Standard OpenAI details | `timings` when supplied; existing log fallback |
| ninfer-all Messages | `output_tokens_details.thinking_tokens` | `timings` when supplied; existing log fallback |
| QEngine 2.0.0 / current OpenAI | Standard details when `st.think` exists | 2.0.0 gates timings to DeepSeek; existing derived image removes that gate; current source emits timings for all models |
| QEngine Messages | No separate API counter; optional completion-log `think N` fallback | Same timing limitation as OpenAI |
| Stock llama.cpp | No separate counter in inspected Chat/Responses serializers; compatible builds' explicit standard counters are supported | Existing `timings` reader |
| Seppia v0.8.0 Chat Completions | Standard OpenAI details | Native llama.cpp-style `timings`, in JSON and SSE |
| Seppia v0.8.0 Responses | Standard Responses details | Not serialized; left unknown |
| Seppia v0.8.0 Messages | Not serialized; left unknown | Not serialized; left unknown |

Seppia Chat timing rates are used as reported, including its decode-rate
denominator of generated tokens minus one. Its `spec_rounds` and accepted draft
count do not provide a total-drafted count; do not invent an acceptance ratio.
No Seppia log regex is introduced by this change. Such a fallback can be added
later for its Messages/Responses paths after checking actual completion logs.

## Prompt counting is a different operation

For preflight prompt counts, use the engine's model, tokenizer and inference
template, with the same tools, thinking flags, media, and generation prompt.
Anthropic-to-OpenAI conversion can change the rendered request. Do not assume
that counting an Anthropic rendering predicts an arbitrary OpenAI request.
Raw tokenization is equivalent only after the engine has rendered the exact
inference prompt; re-tokenizing thinking as a new chat prompt adds unrelated
template tokens and cannot recover its original generation count.

- ninfer-all's Messages count handler lowers the request and calls the leased
  generation service's `count_prompt_tokens`.
- QEngine 2.0.0's Messages count handler applies thinking/budget defaults and
  calls the same `gen.prompt` with converted messages and tools.
- Seppia v0.8.0's Messages count handler calls `anthropic_to_chat_body`, then
  `parse_request` with the leased model format, and returns `prompt_ids.size()`.
  It does not generate a response. Keep the counting and inference options the
  same, including server-side template defaults.
- Current llama.cpp registers `/v1/messages/count_tokens`; `/apply-template`
  and `/tokenize` remain native routes. llama-swap forwards these operations to
  the selected engine; it does not substitute its own tokenizer or template.

## Source references

- ninfer-all [Messages writer](https://github.com/iamwavecut/ninfer-all/blob/ed265aaf2b381bf2f5781cb95a59bc9d81e9ccd5/src/serve/anthropic_messages_response.cpp), [count handler](https://github.com/iamwavecut/ninfer-all/blob/ed265aaf2b381bf2f5781cb95a59bc9d81e9ccd5/src/serve/anthropic_messages_http.cpp).
- QEngine [2.0.0 API and count handlers](https://github.com/bpx03/QEngine/blob/v2.0.0/server/app.py), [current OpenAI](https://github.com/bpx03/QEngine/blob/2cfbac78990490e57f814dcc0fe72ca2f66ceec2/server/core/routes_openai.py), [current Messages](https://github.com/bpx03/QEngine/blob/2cfbac78990490e57f814dcc0fe72ca2f66ceec2/server/core/routes_anthropic.py).
- llama.cpp [response serializers](https://github.com/ggml-org/llama.cpp/blob/ca6e2e460e78f6f2ae2771ceb532136a3b4f1db2/tools/server/server-task.cpp).
- Seppia v0.8.0 [OpenAI](https://github.com/sfumato-ai/seppia/blob/v0.8.0/src/serve/openai.cpp), [Anthropic](https://github.com/sfumato-ai/seppia/blob/v0.8.0/src/serve/anthropic.cpp), [Responses](https://github.com/sfumato-ai/seppia/blob/v0.8.0/src/serve/responses.cpp), [prompt counting](https://github.com/sfumato-ai/seppia/blob/v0.8.0/src/serve/chat.cpp).
