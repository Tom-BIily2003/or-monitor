# 前端构建阶段：vite 的 outDir 为 ../internal/api/dist；WORKDIR=/web 时即 /internal/api/dist
FROM node:20-alpine AS web
WORKDIR /web
COPY web/package.json web/package-lock.json* ./
RUN npm install
COPY web/ ./
RUN npm run build

FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /internal/api/dist ./internal/api/dist
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /monitor ./cmd/monitor

FROM alpine:3.20
RUN adduser -D -u 10001 monitor && mkdir /data && chown monitor /data
COPY --from=build /monitor /usr/local/bin/monitor
USER monitor
ENV OR_MONITOR_DATA=/data
EXPOSE 5140/udp 8080
ENTRYPOINT ["/usr/local/bin/monitor"]
