# syntax=docker/dockerfile:1
# SHADOW MUSIC. linux/amd64 only: the NTgCalls library below is an x86_64
# glibc build, so Alpine (musl) and ARM images will not work.
FROM golang:1.25-bookworm AS builder

RUN apt-get update && apt-get install -y --no-install-recommends \
    gcc g++ ca-certificates curl unzip zlib1g-dev \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .

# NTgCalls, the native voice-call library. The checksum stops the build if the
# downloaded file ever changes.
ARG NTGCALLS_VERSION=v2.2.5
ARG NTGCALLS_SHA256=f2bba4b33b1c4a721baac5cbe18cc39c4a32848587535fe7a9c24e1e30262925
RUN curl -fsSL "https://github.com/pytgcalls/ntgcalls/releases/download/${NTGCALLS_VERSION}/ntgcalls.linux-x86_64-static_libs.zip" -o /tmp/ntgcalls.zip \
    && echo "${NTGCALLS_SHA256}  /tmp/ntgcalls.zip" | sha256sum -c - \
    && unzip -o /tmp/ntgcalls.zip -d /tmp/ntgcalls \
    && mkdir -p internal/core/vc/ntgcalls/include internal/core/vc/ntgcalls/lib \
    && cp /tmp/ntgcalls/include/ntgcalls.h internal/core/vc/ntgcalls/include/ \
    && cp /tmp/ntgcalls/lib/libntgcalls.a internal/core/vc/ntgcalls/lib/ \
    && rm -rf /tmp/ntgcalls /tmp/ntgcalls.zip

RUN CGO_ENABLED=1 GOOS=linux go build -ldflags="-w -s" -o /app/bin/shadowmusic .

# Same Debian release as the builder, so the C libraries match.
FROM python:3.12-slim-bookworm AS runtime

RUN apt-get update && apt-get install -y --no-install-recommends \
    ffmpeg ca-certificates curl unzip \
    && rm -rf /var/lib/apt/lists/*

# yt-dlp needs a JavaScript runtime (Deno) for YouTube.
RUN curl -fsSL https://deno.land/install.sh | DENO_INSTALL=/usr/local sh \
    && pip install --no-cache-dir "yt-dlp[default]"

COPY --from=builder /app/bin/shadowmusic /usr/local/bin/shadowmusic

# Railway sets PORT itself; this is the default elsewhere.
ENV PORT=8000
EXPOSE 8000
ENTRYPOINT ["/usr/local/bin/shadowmusic"]
