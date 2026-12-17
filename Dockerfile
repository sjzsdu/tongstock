# syntax=docker/dockerfile:1

# WAN-418: the HTTP/Web transport is gone. This image ships the CLI only, for
# scheduled/batch jobs (sync, quality checks, research). The desktop app is
# distributed as a native installer by the release workflow, not in Docker.

ARG GOPROXY=https://goproxy.cn,direct

# ---- Stage 1: Go 构建（mattn/go-sqlite3 需要 CGO，不能用 CGO_ENABLED=0）----
FROM golang:1.27.3-bookworm AS go-builder
ARG GOPROXY
ENV GOPROXY=${GOPROXY} \
    CGO_ENABLED=1
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go build -trimpath -ldflags="-s -w" -o /out/tongstock ./cmd/cli

# ---- Stage 2: 运行时 ----
# debian (glibc) 而非 alpine (musl)：CGO 编译的 sqlite3 二进制不兼容 musl。
FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates tzdata \
 && rm -rf /var/lib/apt/lists/*
ENV TZ=Asia/Shanghai
COPY --from=go-builder /out/tongstock /usr/local/bin/tongstock
# 无监听端口、无令牌：容器只执行 CLI 子命令，由 compose/cron 指定。
ENTRYPOINT ["tongstock"]
CMD ["--help"]
