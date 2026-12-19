# Custom llama-swap distribution

This v284 update candidate combines the custom features with upstream's stable
v284 release at `d2439962c0be43213592e2645692cf770bff4864`.
It is prepared locally on `codex/llama-swap-v284`; publishing and production
rollout are separate steps.

- Upstream integration: v281–v284 adds API-key form sign-in, encrypted browser
  sessions, live-reloaded `authFile` keys, per-route grants, reasoning metadata,
  Activity graphs/diagnostics and peer credential isolation. Existing `apiKeys`
  configurations remain supported. Custom standard routes require `inference`;
  remaining native routes require `upstream`. Both check model permissions.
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
- Activity charts: **Activity > Recent metrics** retains histograms with an All/models quick filter and click
  a bar for a single-axis dot view. Exact values remain inspectable on hover;
  older operations fade. Charts use compact data for up to 5,000 recent chats.
- UI build tooling: Vite is pinned to patched 8.3.7, addressing
  [GHSA-p4f5-76q4-ffq7](https://github.com/advisories/GHSA-p4f5-76q4-ffq7).
- Activity filtering: **Table > Filters > Hide zero-token requests** is on by
  default. It hides rows with both Prompt = 0 and Generated = 0 before pagination.
  Toggle it off to show those rows; the preference persists in this browser.

The candidate branch integrates these changes while `local-main` remains on
the previous release. The two feature branches remain independent and do not
contain this distribution workflow.

## Local validation

Validated December 19, 2026 with Go 1.27.3 and Node 22 in Docker:

- Embedded Linux amd64 candidate build passed.
- Full Go race suite passed with `GOFLAGS=-p=1 make test-all`.
  An initial concurrent run timed out in the existing config-query memory-guard
  test; that test passed in isolation and in the serialized full suite, with
  its guard and timeout unchanged.
- `make test-dev` Go tests passed, including knowledge-base validation.
  Optional `staticcheck` was unavailable in the toolchain image.
- The 500,000-row SQLite load test passed: 712 concurrent inserts averaged
  6.943 ms, with the slowest taking 30.661 ms alongside 375 reads.
- UI type checks passed without errors or warnings; all 561 unit tests and
  the production UI build passed.
- The dependency audit reports no moderate, high or critical findings after
  the Vite patch. Four low findings remain in the existing KaTeX dependency
  chain; its coordinated dependency upgrade is outside this update.

The candidate is a local working-tree build, not a published release. Actual
LastPass extension autofill and the production HTTPS proxy remain rollout
checks. Build and test output is retained under `build/v284-*` locally.

## Browser sign-in and LastPass

After rollout, open `https://10.0.0.144:18081/ui/`. The UI serves its sign-in
form before authentication. Enter the existing llama-swap API key: this is the
password used by the old Basic-auth prompt; its username was not checked.
No new auth configuration is needed when `apiKeys` is already set.

Save a LastPass entry for that HTTPS origin with username `llama-swap` and the
API key as its password. The upstream form supplies `autocomplete="username"`
and `autocomplete="current-password"`. Autofill with the actual LastPass
extension still needs verification after deployment.

The browser uses a session cookie, which survives config reloads and becomes
invalid when the key is revoked or llama-swap restarts. The browser controls
whether session cookies survive closing and reopening it. The UI does not keep
the key in localStorage.
If a browser prompt still appears before the form, check whether the HTTPS
reverse proxy imposes its own Basic auth; that must be changed at the proxy.
An `authFile` UI key needs `operator`, and Playground use also needs `inference`
and matching `model` grants. API clients keep using Bearer or `x-api-key`.

Neither v284 nor the upstream main snapshot inspected on December 19 provides
an API-key administration page or a registered-key counter. Named keys, roles
and hashed keys can be managed in `authFile`, which reloads changes without a
restart. No UI key-management feature is added by this candidate.

For rollout, retain the existing configuration, environment, writable data
directory, TLS/proxy settings and service arguments. Back up the persistent
SQLite store with the service stopped before upgrading: v284 adds database
migrations. To roll back, restore that backup together with the old binary.
The current Homebrew formula and checksum-pinned Docker recipe continue to
select previously published releases until a new release is published and its
real checksums are available.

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

For this candidate, first review and merge `codex/llama-swap-v284` into
`local-main`, then publish a `v284-local.1` tag on the reviewed merge and select
that tag in the manual workflow. Verify all four archives and checksums before
updating Homebrew or the Docker release pin. No candidate tag or release is
published by the local preparation work.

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

The feature branches are published for review; no upstream issue or pull request
has been opened for this update.
