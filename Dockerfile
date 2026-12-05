FROM node:22.22.2-alpine AS web-builder
WORKDIR /src/web
RUN npm install --global pnpm@10.30.3
COPY web/package.json web/pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile
COPY web/ ./
COPY shared/ /src/shared/
RUN pnpm build

FROM golang:1.26.0-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY cmd/ ./cmd/
COPY internal/ ./internal/
COPY docs/ ./docs/
COPY shared/ ./shared/
COPY config/ ./config/
COPY migrations/ ./migrations/
COPY scripts/docker-entrypoint.sh ./scripts/docker-entrypoint.sh

ARG VERSION=dev
ARG COMMIT=unknown
ARG BUILD_TIME=unknown
RUN set -eu; for command in server gateway migrate tool version; do \
      CGO_ENABLED=0 GOOS=linux go build \
        -trimpath -ldflags="-s -w \
          -X github.com/nekoimi/imagor-style/internal/buildinfo.Version=${VERSION} \
          -X github.com/nekoimi/imagor-style/internal/buildinfo.Commit=${COMMIT} \
          -X github.com/nekoimi/imagor-style/internal/buildinfo.BuildTime=${BUILD_TIME}" \
        -o "/app/bin/${command}" "./cmd/${command}"; \
    done

FROM alpine:3.20 AS app

RUN apk --no-cache add ca-certificates tzdata \
    && addgroup -S app \
    && adduser -S -G app app

WORKDIR /app

COPY --from=builder /app/bin /app/bin
COPY --from=web-builder /src/web/dist /app/web/dist
COPY --from=builder /app/config /app/config
COPY --from=builder /app/migrations /app/migrations
COPY --from=builder /app/scripts/docker-entrypoint.sh /app/docker-entrypoint.sh

RUN chmod +x /app/docker-entrypoint.sh

RUN mkdir -p /app/data && chown -R app:app /app

USER app

EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=3s --start-period=15s --retries=6 \
  CMD wget -q -O /dev/null http://127.0.0.1:8080/ready || exit 1

ENTRYPOINT ["/app/docker-entrypoint.sh"]
CMD ["server", "--config", "config/config.deploy.yaml"]
