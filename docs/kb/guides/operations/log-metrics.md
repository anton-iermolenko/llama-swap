---
title: Fill missing request metrics from server logs
summary: Fill missing speeds, speculative counters and reasoning-token counts from managed request completion logs.
category: guides
tags: [metrics, logs, ninfer, qengine, mtp, speculative, reasoning, thinking]
config_keys: [models.*.logMetrics, models.*.logMetrics.patterns]
updated: 2026-12-19
---

# Fill missing request metrics from server logs

Enable `logMetrics` on a managed model to fill missing prefill and decode speeds
and draft acceptance or reasoning-token counters for each request. Response values, including zero, take
precedence. Activity rows enriched from logs carry `metrics_fallback=logs` in
metadata. The Draft/MTP acceptance column and histogram use accepted / drafted
tokens, including lookup drafts when the server includes them.

```yaml
models:
  ninfer:
    cmd: docker compose -f /config/ninfer/compose.yaml up --no-color worker
    cmdStop: docker compose -f /config/ninfer/compose.yaml stop worker
    proxy: http://127.0.0.1:8081
    logMetrics:
      patterns:
        - 'req#(?P<request_id>\d+) done \|.*?\| prompt (?P<input_tokens>[\d,]+) \| output (?P<output_tokens>[\d,]+) \| cache (?P<cache_tokens>[\d,]+).*?\| prefill (?P<prompt_per_second>[\d.]+k?) tok/s \| decode (?P<tokens_per_second>[\d.]+k?) tok/s(?: \| mtp accepted (?P<draft_acc_tokens>[\d,]+)/(?P<draft_tokens>[\d,]+))?(?:.*?\| thinking (?P<reasoning_tokens>[\d,]+))?'
```

Every expression is supplied in `config.yaml` and can be edited there. Copy the
`logMetrics` blocks from [the complete example](../../../log-metrics.example.yaml)
for ninfer-all and QEngine. Those expressions ignore aggregate `throughput`
lines. Ninfer-all needs only its `req#... done` line. QEngine uses its `[chat]` or `[messages]`
completion for speeds and the following `SpecDecoding metrics` line for overall
accepted/drafted counters. Detailed prompt-eval and eval timing lines are ignored;
the rounded summary speeds are sufficient. Use stock engine images.

The examples also capture optional `thinking N/budget` (ninfer-all) and
`think N/budget` (QEngine) counts as `reasoning_tokens`. Update your existing
`logMetrics.patterns` to use those captures; upgrading does not rewrite your
configuration. QEngine suppresses its `think` log note when no budget or forced
close is involved, so a missing note stays unknown. API reasoning details take
precedence, including a reported zero. Reasoning counts must not exceed the
matched request's output tokens. The count is already part of output, not extra.

The command must stream the actual server's stdout/stderr to llama-swap, for
example foreground `docker run` or `docker compose up`. Detached containers,
external servers and peer routing do not provide a managed log stream.

For another format, use Go RE2 patterns with named captures. Capture whole-prompt
`input_tokens` and `output_tokens` together to start a summary. Commas in numbers
are accepted. Speed captures may include a lowercase `k` suffix: `2.40k` is
normalized to 2400 tokens/second. An optional acceptance-only line identifies
the summary by `request_id`, or follows the latest completion while requests
are serial. It contributes only the accepted/drafted pair.

```yaml
logMetrics:
  patterns:
    - 'done prompt=(?P<input_tokens>[\d,]+) output=(?P<output_tokens>[\d,]+) prefill=(?P<prompt_per_second>[\d.]+) decode=(?P<tokens_per_second>[\d.]+)'
    - 'draft accepted=(?P<draft_acc_tokens>[\d,]+) proposed=(?P<draft_tokens>[\d,]+)'
```

`input_tokens`, `output_tokens`, and optional `cache_tokens` identify the operation;
they do not replace API usage. Both draft counters must come from the same source.
Reasoning captures belong to the completion summary containing both input and
output counts; acceptance-only lines cannot carry them. Negative, nonnumeric
and invalid paired counters are ignored. Patterns run in their
configured order. Each HTTP request keeps one Activity row and its existing capture;
charts aggregate those rows.

## What goes wrong

- Missing logs or changed server formatting leave metrics unknown. Compare the
  configured expressions with the server's completed-request output and edit
  `logMetrics.patterns` in `config.yaml`.
- Whole-prompt and output counts must match the API response, with cache counts
  also checked when both sources report them. Token-counting requests never
  consume log summaries. Rows from before this feature was enabled are not changed.
- Concurrent operations can match by unique whole-prompt/output counts and cache
  counts when reported. The earlier operation's existing Activity row can be
  enriched after the other responses finish; its ID and capture stay the same.
  Matching waits for every overlapping response's identity. Identical count
  combinations, or an overlapping response without usable usage, remain unknown.
- Counter-only lines without an ID, such as QEngine's speculative stats, are
  skipped during overlap. Its per-slot `[chat]` speeds remain available, and
  acceptance stays unknown unless the normal response reports the counters.
  Do not combine unrelated workers in one model's log stream.
- Matching waits up to 250 ms on the request path, including a 20 ms quiet
  period to collect an acceptance line. When overlapping responses finish
  apart, matching can continue in the background for up to five minutes, with
  at most 128 pending operations per monitor. Only the matched row is updated
  by ID; historical Activity rows are not fetched for matching. The Activity
  page refreshes after enrichment. Incomplete logs leave
  missing metrics unknown. HTTP metrics continue to work normally.
- Logs are parsed as complete lines, bounded to 64 KiB per line and 128 recent
  summaries per process. Process restarts clear pending summaries.
