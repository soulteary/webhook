FROM golang:1.27.5-bookworm@sha256:d545147393d9f53226bb60624f0f53a6173493c9d3eb456ec800e15b9152036e AS builder
ARG VERSION=dev
ARG COMMIT=unknown
ARG BUILD_DATE=unknown
ARG BRANCH=
ENV GOPROXY=https://goproxy.cn
ENV CGO_ENABLED=0
WORKDIR /app
# 先复制依赖文件以利用构建缓存
COPY go.mod go.sum ./
RUN go mod download -x
# 再复制源代码
COPY . .
RUN go build -ldflags "-w -s \
    -X github.com/soulteary/webhook/internal/version.Version=${VERSION} \
    -X github.com/soulteary/webhook/internal/version.Commit=${COMMIT} \
    -X github.com/soulteary/webhook/internal/version.BuildDate=${BUILD_DATE} \
    -X github.com/soulteary/webhook/internal/version.Branch=${BRANCH}" -o webhook .

FROM debian:trixie-slim@sha256:faa19aad47c2bab02ff384beff2e98af8a452d6a089015a639b502e123d48979
LABEL maintainer "soulteary <soulteary@gmail.com>"
# 安装 CA 证书（用于 HTTPS 请求）
RUN apt-get update && \
    apt-get install -y --no-install-recommends ca-certificates && \
    rm -rf /var/lib/apt/lists/*
# 创建非 root 用户
RUN groupadd -r webhook && \
    useradd -r -g webhook -d /var/lib/webhook webhook && \
    mkdir -p /var/lib/webhook/hooks && \
    chown -R webhook:webhook /var/lib/webhook
COPY --from=builder /app/webhook /usr/local/bin/webhook
RUN chmod +x /usr/local/bin/webhook
USER webhook
WORKDIR /var/lib/webhook
EXPOSE 9000/tcp
ENTRYPOINT ["webhook"]
