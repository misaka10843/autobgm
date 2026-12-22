FROM node:22-alpine AS web-builder
RUN corepack enable
WORKDIR /src/web
COPY web/package.json web/pnpm-lock.yaml ./
COPY web/vendor ./vendor
RUN pnpm install --frozen-lockfile
COPY web/ .
RUN pnpm build

FROM golang:1.27-alpine AS go-builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY web/embed.go ./web/embed.go
COPY --from=web-builder /src/web/dist ./web/dist
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /autobgm ./cmd/autobgm

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata
COPY --from=go-builder /autobgm /autobgm
COPY configs/config.example.yaml /etc/autobgm/config.example.yaml
EXPOSE 8080
VOLUME ["/data", "/media"]
ENTRYPOINT ["/autobgm", "-config", "/data/config.yaml"]
