# syntax=docker/dockerfile:1
# Package the same checksummed custom release used by Homebrew, without an LLM.
# Build context: repository root. Override BOTH version and checksum for updates.
FROM debian:bookworm-slim AS base
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates \
    && rm -rf /var/lib/apt/lists/*

FROM base AS unpack
ARG TARGETARCH
ARG LLAMA_SWAP_VERSION=v277-local.4
# Default is the Linux amd64 checksum pinned in the personal Homebrew formula.
ARG LLAMA_SWAP_SHA256=50c8d73b7720401d537fb35d5c71fa00ac1e4874a3b43d00413b14f84ab9f802
ADD --checksum=sha256:${LLAMA_SWAP_SHA256} https://github.com/anton-iermolenko/llama-swap/releases/download/${LLAMA_SWAP_VERSION}/llama-swap_${LLAMA_SWAP_VERSION}_linux_${TARGETARCH}.tar.gz /tmp/release.tar.gz
RUN mkdir /release && tar -xzf /tmp/release.tar.gz -C /release \
    && /release/llama-swap -version

FROM base
ARG LLAMA_SWAP_VERSION=v277-local.4
LABEL org.opencontainers.image.title="llama-swap custom distribution" \
      org.opencontainers.image.source="https://github.com/anton-iermolenko/llama-swap" \
      org.opencontainers.image.version="${LLAMA_SWAP_VERSION}"
RUN mkdir -p /config /data && chown 10001:10001 /config /data
COPY --from=unpack /release/llama-swap /usr/local/bin/llama-swap
COPY --from=unpack /release/LICENSE.md /usr/share/doc/llama-swap/LICENSE.md
COPY --from=unpack /release/config.example.yaml /usr/share/doc/llama-swap/config.example.yaml
USER 10001:10001
WORKDIR /data
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/llama-swap"]
CMD ["-config", "/config/config.yaml", "-listen", "0.0.0.0:8080"]
