ARG GO_VERSION=1.27.5
ARG ALPINE_VERSION=3.23
FROM golang:${GO_VERSION}-alpine AS builder
RUN apk add --no-cache build-base git
WORKDIR /api
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=1 go build -mod=readonly -trimpath -ldflags '-linkmode external -extldflags "-static"' -o /api/app .

FROM alpine:${ALPINE_VERSION}
LABEL org.opencontainers.image.source="https://github.com/ZHoob2004/hammond"
ENV CONFIG=/config DATA=/assets UID=998 PID=100 GIN_MODE=release
RUN apk add --no-cache ca-certificates tzdata && mkdir -p /config /assets /api && chmod 777 /config /assets
VOLUME ["/config", "/assets"]
WORKDIR /api
COPY --from=builder /api/app .
COPY dist ./dist
EXPOSE 3000
ENTRYPOINT ["./app"]
