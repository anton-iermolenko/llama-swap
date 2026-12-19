---
title: Observability, storage and Activity
summary: Use logs, metrics, captures and the Activity view to diagnose requests and retain useful history.
category: guides
tags: [operations, logs, metrics, activity, captures, stdout, http, realtime, websocket]
config_keys: [logLevel, logToStdout, metricsMaxInMemory, captureBuffer, store.path, store.persistCaptures]
updated: 2026-12-19
---

# Observability, storage and Activity

Use the Activity view for recent request timing and model events, logs for
process and proxy failures, and metrics for trends. `metricsMaxInMemory` and
`captureBuffer` bound retained in-memory data; increase them only when the
memory cost is acceptable.

```yaml
logLevel: debug
logToStdout: "proxy,http"
metricsMaxInMemory: 1000
captureBuffer: 100
```

## Activity chart details

In **Activity > Table**, open the filter area to change **Hide zero-token
requests**. It is on by default and hides completed rows only when both Prompt
and Generated are exactly 0, such as ninfer token-count calls. Unknown counts
and rows with either count above zero remain visible. Turning it off shows the
rows again; the choice is saved in this browser. Filtering happens before
pagination, so row counts and page counts reflect the visible results. In-flight
requests are still shown. API clients can use
`GET /api/metrics/activity?hide_zero_tokens=true`; omitting it keeps all rows.

Open **Activity > Recent metrics** for the custom histogram and dot drill-down.
Upstream's **Graphs** and **Diagnostics** views remain available alongside it.
The prefill, decode and draft acceptance histograms use up to the newest 5,000
successful chat operations retained in the store. Use **Chart model** to select
a model found in that window, or **All models**. This filter applies to charts;
the table keeps its own filters and the total counters keep their existing scope.

Click a histogram bar to inspect its operations as dots on a single value axis.
The newest dots are opaque and older dots fade; vertical lanes just separate
similar values (within roughly ±6 tokens/second for speed charts). Hover a dot
for its exact value, model, operation ID and time. Focus the plot and use arrow
keys to inspect individual operations even when dense dots overlap. **Back**
returns to the histogram. No points are averaged or removed when packing dots.

The 5,000-operation chart window does not increase retention. For an in-memory
store, `metricsMaxInMemory` still limits available rows. Captures and request
bodies are not fetched for charts; `GET /api/metrics/stats?recent=true` returns
only compact point data alongside the existing total counters.

## Reasoning share of output

The Diagnostics chart uses an explicit reasoning-token count divided by output
tokens, which already include reasoning. OpenAI reasoning details and local
Messages `output_tokens_details.thinking_tokens` extensions are supported in
JSON and final stream usage events. No reasoning text is re-tokenized.

ninfer-all reports that Messages extension. QEngine OpenAI reports standard
reasoning details when available; its Messages endpoint can use the
[log fallback](log-metrics.md) when a `think N` completion summary is present.
Stock llama.cpp's inspected API does not report a separate count, so it remains
unknown unless a compatible build supplies one. A missing count is not zero.
Previously stored unknown values are not backfilled by upgrading.

Seppia v0.8.0 Chat Completions already provides reasoning details and native
prefill/decode timings. Its Responses endpoint provides reasoning details but
no timings; Messages provides neither separate reasoning counts nor timings.
Those missing values remain unknown pending a later log fallback.

## Hipfire request metrics

Hipfire is detected automatically from `owned_by: hipfire` in `/v1/models`.
No metrics configuration is needed: JSON and streaming responses use the API
usage counts and `timings.prefill_tok_s` / `timings.decode_tok_s` for the
Activity view's Prefill and Decode columns. Cached prompt tokens are included
in the input count, not added a second time.

If Hipfire reports no decode rate (for example on a multi-slot route), Decode
stays unknown. `hipfire.tok_s` includes prefill time and is not used as a decode
fallback. `tau` and `cycles` are not draft/accepted token counters, so those
columns stay unknown too. Hipfire's model listing does not report context
length or tool/vision capabilities; configure those manually when needed.

## Log streams

llama-swap keeps three log streams. Each has its own tab on the UI's Logs page
and its own endpoint, `GET /logs/stream/<stream>`:

- `proxy`: llama-swap's own messages, such as model swaps, loading and errors.
- `upstream`: a copy of the upstream processes' stdout and stderr.
- `http`: one access log line per HTTP request (client, method, path, status,
  size, duration).

`logToStdout` chooses which streams are also written to stdout. It takes a
comma separated list such as `"proxy,http"` or `"upstream,http"`, or one of
`"both"` (every stream) and `"none"`. The default is `"proxy"`.

What goes wrong:

- HTTP access lines used to be part of the proxy log. With the default
  `"proxy"` they no longer reach stdout. Use `"proxy,http"` to keep them.
- A value outside the list, like `true` or `"proxy,debug"`, fails config
  loading.
- `logToStdout` is read at startup only. Restart llama-swap after changing it.

## Keeping activity and captures across restarts

By default activity rows and request/response captures are kept in memory and
lost on restart. `store.path` keeps activity rows in a SQLite file.
`store.persistCaptures: true` also keeps captures, in a second SQLite file
next to it named with `_captures` added to the base name:

```yaml
store:
  path: /data/metrics.db # captures go in /data/metrics_captures.db
  persistCaptures: true
captureBuffer: 2048 # MB of compressed captures to keep
```

Captures live in their own file so large blobs do not slow down the activity
log. Each activity row records the ID of its capture, such as
`26103120-a7Kq`: the UTC hour (yymmddhh) and four random characters. A row
whose capture was pruned shows no capture.

`captureBuffer` limits both in-memory and on-disk captures by their
compressed size. When a new capture pushes the total over the limit, the
oldest captures are deleted in the background. `captureBuffer: 0` turns
captures off. Stored captures stay in the file but are hidden until captures
are turned back on. SQLite reuses the space of deleted captures, so the file
grows to about `captureBuffer` and then stays that size.

What goes wrong:

- `persistCaptures` without `store.path` fails config loading.
- Moving or renaming only one of the two files breaks the pair. Move both, or
  change `store.path` and rename `metrics_captures.db` to match.
- A single capture larger than `captureBuffer` is skipped and logged as a
  warning.
- At very high request rates two requests in the same hour can draw the
  same capture ID. The second capture is skipped with a warning; the first
  is never overwritten.

## Realtime sessions

A `/v1/realtime` websocket (the Playground's Realtime tab, or any OpenAI
Realtime client) is one Activity row, written when the socket closes. Its task
is `realtime`, its status `101` and its duration the whole session. llama-swap
reads the session's events as they pass through and fills in:

- Generated: the sum of every reply's `output_tokens`.
- Decode: those tokens over the time from each reply's first output to its
  end. Prompt and Prefill stay empty; llama-server reports neither.
- Meta: `session` id, `replies`, `interrupted` (replies cancelled by talking
  over them), `audio_in` and `audio_out` in seconds, `text_messages`, and
  `errors` with the `last_error` message.

What goes wrong:

- No row appears until the session ends. A session left open has no row yet;
  it shows on the Activity page's in-flight list instead.
- A refused upgrade, such as a model that fails to start, is recorded as an
  ordinary failed request with its error, not as a session.
- Sessions have no capture. Their traffic is mostly base64 audio.

Do not put secrets in captures or debug logs. Reduce retention after diagnosing
an issue.
