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

Use `/vllm/v1` as a vLLM client's API base. `/vllm/v1/models` deliberately returns
the native upstream catalog unchanged; unprefixed `/v1/models` still returns
llama-swap's synthesized catalog and configured capability overrides. Native
passthrough does not apply request-body filters or profile redirection, matching
`/upstream/<model>/...`. Configure client capabilities explicitly when its native
catalog does not advertise them.

Upstream contribution policy requires humans to create and describe issues and
pull requests. The feature branches are published for review; no upstream issue
or pull request has been opened by an agent.
