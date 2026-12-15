# syntax=docker/dockerfile:1.7
# ---------- frontend ----------
FROM node:22-alpine AS web
WORKDIR /web
COPY package.json package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY index.html vite.config.js ./
COPY src ./src
COPY public ./public
RUN npm run build

# ---------- backend ----------
FROM golang:1.25-alpine AS api
WORKDIR /src
RUN apk add --no-cache git
COPY backend-go/go.mod backend-go/go.sum ./
RUN go mod download
COPY backend-go ./
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/xxgkami ./cmd/server

# ---------- runtime ----------
FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata && adduser -D -u 10001 xxg
WORKDIR /app
COPY --from=api /out/xxgkami /app/xxgkami
COPY --from=web /web/dist /app/dist
COPY public /app/public
RUN mkdir -p /app/data /app/uploads /app/backups /app/logs /app/keys && chown -R xxg:xxg /app
USER xxg
ENV PORT=8080 CONTEXT_PATH=/api DB_DRIVER=mysql GIN_MODE=release
EXPOSE 8080
VOLUME ["/app/data", "/app/uploads", "/app/backups", "/app/keys"]
ENTRYPOINT ["/app/xxgkami"]
