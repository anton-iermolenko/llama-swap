# QEngine with exact response timings

QEngine 2.0.0 calculates `prefill_s` and `decode_s` for every model, but
`server/app.py` attaches its llama.cpp-compatible `timings` object only for
DeepSeek. This image removes those four checks for OpenAI chat completions
and Anthropic messages, streamed and non-streamed. The CUDA engines, vision
encoder, entrypoint, environment settings and model volumes come from the
official image.

Verified source: [QEngine v2.0.0, fb7e324](https://github.com/bpx03/QEngine/blob/fb7e324f81cf05516e7ebcd82aced3af8eb2c94b/server/app.py).
The build patches the server file inside the selected image and fails when
the expected four checks are absent. It does not copy a different release's
server over the installed version. Review the patch before changing versions.

Build from the llama-swap checkout on the Ubuntu inference host (or another
Linux amd64 Docker builder):

```sh
docker build -t qengine:2.0.0-vision-timings docker/qengine
```

Publish to the workspace's NAS registry:

```sh
docker tag qengine:2.0.0-vision-timings 10.0.0.173:5555/aichat/qengine:2.0.0-vision-timings
docker push 10.0.0.173:5555/aichat/qengine:2.0.0-vision-timings
```

On the Ubuntu host, use
`image: 10.0.0.173:5555/aichat/qengine:2.0.0-vision-timings` and pull it before
recreating the service. Docker must trust the NAS registry's CA and be signed
in, as for the workspace's other NAS images.

The default base is pinned to the verified 2.0.0-vision digest
`sha256:e43559ddae6071903e4240da6861fdf080502980edb1d3ed5ed498ef385730b1`.
To select a different upstream image after reviewing its source:

```sh
docker build --build-arg QENGINE_IMAGE=ghcr.io/bpx03/qengine:2.0.0-vision@sha256:YOUR_DIGEST \
  -t qengine:2.0.0-vision-timings docker/qengine
```

Build on the inference host, or push the derived image to your registry before
using it on another machine. Replace only the QEngine service's `image:` with
your derived image tag and recreate that service using your existing volumes,
GPU settings, arguments and ports. Keep `--vision 1` (or the equivalent
`QE_EXTRA_ARGS`) enabled; the vision image supplies the encoder dependencies
but does not enable image input by itself.

For an existing Compose service named `qengine`, update its `image:` and then:

```sh
docker compose up -d --no-deps --pull never qengine
```

Use your actual service name if different. For rollback, restore
`image: ghcr.io/bpx03/qengine:1.7.4-vision` and recreate the service again.

In llama-swap, QEngine is detected from `owned_by: qengine`. Image input is
read from its model listing (or `/props` on older builds). Reload the model
after upgrading llama-swap to refresh cached capabilities. Exact prefill and
decode rates are read from `timings`, including cached-token accounting. No
streaming estimates are used.

To inspect without loading weights or starting the server:

```sh
docker run --rm --entrypoint python3 qengine:2.0.0-vision-timings \
  -c "import ast; ast.parse(open('/app/server/app.py').read()); print('server syntax OK')"
```

After starting the model on your inference host, send a short request to
`/v1/chat/completions` and confirm that the response has
`timings.prompt_per_second` and `timings.predicted_per_second`. Check a streamed
request too: the final usage chunk should contain the same timing fields.
The rates exclude queue time; QEngine's prefill duration can include scheduling
gaps while other requests decode.
