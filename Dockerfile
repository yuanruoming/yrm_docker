# Stage 1: Build Vue 3 SPA
FROM node:22-alpine AS web-builder
WORKDIR /src/web
COPY web/package.json ./
RUN npm install
COPY web/ ./
RUN npm run build

# Stage 2: Build Go binary with embedded frontend
FROM golang:1.24-alpine AS go-builder
WORKDIR /src
COPY go.mod ./
COPY cmd/ ./cmd/
COPY internal/ ./internal/
COPY web/embed.go ./web/embed.go
COPY --from=web-builder /src/web/dist ./web/dist
RUN go mod tidy && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/yrm_home ./cmd/server

# Stage 3: Minimal runtime with docker-cli & docker-compose plugin
FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata docker-cli docker-cli-compose
WORKDIR /app
COPY --from=go-builder /out/yrm_home /app/yrm_home

ENV LISTEN_ADDR=":8080" \
    DATA_DIR="/app/data" \
    STACK_ROOTS="/docker"

EXPOSE 8080
ENTRYPOINT ["/app/yrm_home"]
