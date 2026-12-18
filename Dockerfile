# Stage 1: Build Vue 3 SPA
FROM node:22-alpine AS web-builder
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# Stage 2: Build Go binary with embedded frontend
# Latest Go 1.x: standard library security fixes come with every rebuild.
FROM golang:1-alpine AS go-builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ ./cmd/
COPY internal/ ./internal/
COPY web/embed.go ./web/embed.go
COPY --from=web-builder /src/web/dist ./web/dist
# Build info for Settings › About (filled by the GitHub workflow; "dev" for local builds).
ARG VERSION=dev
ARG COMMIT=
ARG BUILD_DATE=
RUN CGO_ENABLED=0 go build -trimpath     -ldflags="-s -w -X yrm_docker/internal/version.Version=${VERSION} -X yrm_docker/internal/version.Commit=${COMMIT} -X yrm_docker/internal/version.Date=${BUILD_DATE}"     -o /out/yrm_docker ./cmd/server

# Stage 3: Minimal runtime with docker-cli & docker-compose plugin
# Latest Alpine 3.x. The upgrade brings fixes for the packages the base image already has.
FROM alpine:3
RUN apk upgrade --no-cache && apk add --no-cache ca-certificates tzdata docker-cli docker-cli-compose
WORKDIR /app
COPY --from=go-builder /out/yrm_docker /app/yrm_docker

ENV LISTEN_ADDR=":10443" \
    DATA_DIR="/app/data" \
    STACK_ROOTS="/docker"

EXPOSE 10443
# Healthy = the server answers and its database works.
HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 CMD ["/app/yrm_docker", "healthcheck"]
ENTRYPOINT ["/app/yrm_docker"]
