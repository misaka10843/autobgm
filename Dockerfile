FROM --platform=$BUILDPLATFORM node:22-alpine AS web-builder
RUN corepack enable && corepack prepare pnpm@12.30.1 --activate
WORKDIR /src/web
COPY web/package.json web/pnpm-lock.yaml web/pnpm-workspace.yaml ./
RUN pnpm install --frozen-lockfile
COPY web/ .
RUN pnpm build

FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS go-builder
ARG TARGETOS TARGETARCH
RUN apk add --no-cache ca-certificates && mkdir -p /rootfs/tmp && chmod 1777 /rootfs/tmp
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY web/embed.go ./web/embed.go
COPY --from=web-builder /src/web/dist ./web/dist
RUN CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} go build -trimpath -ldflags="-s -w" -o /autobgm ./cmd/autobgm

FROM scratch
WORKDIR /
COPY --from=go-builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=go-builder /rootfs/tmp /tmp
COPY --from=go-builder /autobgm /autobgm
COPY configs/config.example.yaml /etc/autobgm/config.example.yaml
EXPOSE 8080
VOLUME ["/data", "/media"]
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD ["/autobgm", "-healthcheck", "-config", "/data/config.yaml"]
ENTRYPOINT ["/autobgm", "-config", "/data/config.yaml"]
