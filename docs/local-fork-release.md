# Custom llama-swap distribution

This build combines two independently based features from upstream main at
`d039e280b95a73cbbc3d8851bd7e9180c6170714` (after upstream v277):

- `codex/upstream-proxy-headers`: managed models and peers accept `proxyHeaders`.
  Headers apply to inference, native passthrough, readiness probes and discovery.
  Peer `apiKey` remains compatible; explicit custom headers take precedence.
- `codex/server-api-passthrough`: `serverPassthroughPrefix` exposes native HTTP
  API namespaces such as `/vllm/v1`, `/vllm/tokenize` and `/llamacpp/props`, using
  registered model identifiers or an explicit per-prefix default.

The `local-main` branch integrates both. Neither feature branch contains this
distribution workflow, and neither depends on the other feature.

## Install

```sh
brew install anton-iermolenko/repack/llama-swap-local
llama-swap -version
```

The tap is at https://github.com/anton-iermolenko/homebrew-repack. Release assets
cover Linux and macOS on AMD64 and ARM64 and include the embedded UI and source
reference. Each release contains `SHA256SUMS`.

## Configuration

See the [upstream authentication guide](kb/guides/api-integration/api-keys-and-auth.md)
and [native API guide](kb/guides/api-integration/server-passthrough.md)
for configuration examples.

Use `/vllm/v1` as a vLLM client's API base. Standard routes use llama-swap's
normal filters, model naming, and reporting. `/vllm/v1/models` returns
llama-swap's catalog and configured capability overrides for that namespace
without loading a model. Use `/upstream/<model>/v1/models` for that backend's
native catalog. Additional native routes such as `/vllm/tokenize` retain their
backend request and response schemas while honoring profile pins and selectors
for explicitly named models. Prefixed JSON and streamed inference responses
restore client-visible model identifiers in known fields.

Upstream contribution policy requires humans to create and describe issues and
pull requests. The feature branches are published for review; no upstream issue
or pull request has been opened by an agent.
