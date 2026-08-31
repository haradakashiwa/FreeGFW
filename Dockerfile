# Build stage
FROM golang:1.25-alpine AS builder

# Install build dependencies for CGO
RUN apk add --no-cache gcc musl-dev

WORKDIR /build

# Copy and download modules
COPY go.mod go.sum ./
# 根模块将 github.com/xtls/reality 替换为本地模块。
# 在下载依赖前复制模块元数据，确保 Go 能够解析该替换模块。
COPY third_party/xtls-reality/go.mod third_party/xtls-reality/go.sum ./third_party/xtls-reality/
RUN go mod download

# Copy source code (this includes the embedded public frontend assets)
COPY ./ ./

# Build the binary
ARG TARGETARCH
RUN CGO_ENABLED=1 GOOS=linux GOARCH=${TARGETARCH:-amd64} CGO_CFLAGS="-D_LARGEFILE64_SOURCE" go build -tags with_utls,with_quic,with_clash_api,with_wireguard,with_gvisor -o /main .

# Final stage
FROM alpine:latest

RUN apk add --no-cache ca-certificates

WORKDIR /

COPY --from=builder /main /freegfw

EXPOSE 8080
EXPOSE 80
EXPOSE 443

CMD ["/freegfw"]
