# Custom llama-swap distribution

This build combines custom features based on upstream main at
`866f043d94fb95db9a6cd5b83be531af38507229` (current upstream after v280):

- Upstream integration: v278–v280 plus current fixes, including improved
  eviction, Unix-socket listening, speculative metrics and the auth hook chain.
  Existing `apiKeys` configurations remain supported. Custom native routes
  use the same model permission check as standard inference routes.
- `codex/upstream-proxy-headers`: managed models and peers accept `proxyHeaders`.
  Headers apply to inference, native passthrough, readiness probes and discovery.
  Peer `apiKey` remains compatible; explicit custom headers take precedence.
- `codex/server-api-passthrough`: `serverPassthroughPrefix` exposes native HTTP
  API namespaces such as `/vllm/v1`, `/vllm/tokenize` and `/llamacpp/props`, using
  registered model identifiers or an explicit per-prefix default.
- QEngine compatibility: discovers enabled image input and context length from
  QEngine's model listing, with a `/props` fallback for older builds. Reads
  exact prefill/decode timings in both OpenAI and Anthropic responses. The
  [derived QEngine 2.0.0 vision image](../docker/qengine/README.md) exposes those
  existing timings for every model.
- Optional request metrics from server logs: editable `models.*.logMetrics`
  regexes fill missing prefill/decode speeds and overall draft acceptance while
  preserving native response metrics. Stock ninfer-all uses one completion line;
  QEngine uses its completion plus an acceptance line, leaving ambiguous
  concurrent acceptance unknown. See the [log metrics guide](kb/guides/operations/log-metrics.md)
  for editable configuration examples.
- Activity charts: retain histograms with an All/models quick filter and click
  a bar for a single-axis dot view. Exact values remain inspectable on hover;
  older operations fade. Charts use compact data for up to 5,000 recent chats.

The `local-main` branch integrates these changes. The two feature branches
remain independent and do not contain this distribution workflow.

## Install

```sh
brew install anton-iermolenko/repack/llama-swap-local
llama-swap -version
```

The tap is at https://github.com/anton-iermolenko/homebrew-repack. Release assets
cover Linux and macOS on AMD64 and ARM64 and include the embedded UI and source
reference. Each release contains `SHA256SUMS`.

## Run a fork release

Only the manual `local-release` workflow is active in this fork. Upstream CI,
scheduled container builds and other publishing workflows are retained under
`.github/upstream-workflows/`, where GitHub does not execute them. Branch and tag
pushes do not start builds.

After enabling Actions, open
[local-release](https://github.com/anton-iermolenko/llama-swap/actions/workflows/local-release.yml),
choose **Run workflow**, leave the workflow branch at `local-main`, and enter
the existing release tag. For the metrics and chart build, use `v280-local.2`
(the default input). The workflow validates that tag before starting its four
Linux/macOS builds and publishes their archives with `SHA256SUMS`.

The tag selects the source to package; the workflow branch selects the release
instructions. An older existing tag can therefore be built using the current
fork-only workflow without moving or recreating the tag. Homebrew is updated
separately after the release has been verified.

## Standalone Docker image

The [custom release Dockerfile](../docker/local.Dockerfile) packages the same
checksum-pinned release as the Homebrew formula. It includes the custom binary,
embedded UI/source reference and CA certificates, without an inference engine.
It runs as UID/GID 10001. Mount a readable configuration at `/config/config.yaml`;
use a writable `/data` volume if the configuration enables persistent storage.

From this repository's root:

```sh
docker build --platform linux/amd64 -f docker/local.Dockerfile \
  -t llama-swap-local:v277-local.4 .
docker run --rm -p 127.0.0.1:8082:8080 \
  -v "$PWD/config.yaml:/config/config.yaml:ro" llama-swap-local:v277-local.4
```

For Linux arm64, use `--platform linux/arm64` and
`--build-arg LLAMA_SWAP_SHA256=579b46ecd98f41b38c1c7a72599913b1034ee7a864d05d5085b0ae245a772cb9`.
When updating releases, override both `LLAMA_SWAP_VERSION` and
`LLAMA_SWAP_SHA256` using that release's checksum for the chosen architecture.
The build fails if the archive does not match. Images are built locally; this
Dockerfile does not publish them or manage the inference server's deployment.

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
