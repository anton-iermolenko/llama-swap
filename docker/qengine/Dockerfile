# Add per-request timings without rebuilding the CUDA engines or vision stack.
ARG QENGINE_IMAGE=ghcr.io/bpx03/qengine:2.0.0-vision@sha256:e43559ddae6071903e4240da6861fdf080502980edb1d3ed5ed498ef385730b1
FROM ${QENGINE_IMAGE}
COPY patch_timings.py /tmp/llama-swap-patch-timings.py
RUN python3 /tmp/llama-swap-patch-timings.py /app/server/app.py \
    && rm /tmp/llama-swap-patch-timings.py
LABEL io.llama-swap.qengine.timings="all-models-v1"
