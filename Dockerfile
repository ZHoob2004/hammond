# syntax=docker/dockerfile:1
ARG GO_VERSION=1.27.5
ARG NODE_VERSION=22
ARG ALPINE_VERSION=3.23

FROM golang:${GO_VERSION}-alpine AS builder
RUN apk add --no-cache build-base git
WORKDIR /api
COPY server/go.mod server/go.sum ./
RUN go mod download
COPY server/ ./
RUN CGO_ENABLED=1 go build -mod=readonly -trimpath -ldflags '-linkmode external -extldflags "-static"' -o /api/app .

# The generated static UI is architecture independent.
FROM --platform=$BUILDPLATFORM node:${NODE_VERSION}-bookworm AS ui-builder
WORKDIR /app
COPY ui/package.json ui/package-lock.json ui/.npmrc ./
RUN npm ci --no-audit --no-fund
COPY ui/ ./
RUN npm run build

FROM alpine:${ALPINE_VERSION}
LABEL org.opencontainers.image.source="https://github.com/ZHoob2004/hammond"
ENV CONFIG=/config DATA=/assets UID=998 PID=100 GIN_MODE=release
RUN apk add --no-cache ca-certificates tzdata && mkdir -p /config /assets /api && chmod 777 /config /assets
VOLUME ["/config", "/assets"]
WORKDIR /api
COPY --from=builder /api/app .
COPY --from=ui-builder /app/dist ./dist
EXPOSE 3000
ENTRYPOINT ["./app"]
