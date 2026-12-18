# syntax=docker/dockerfile:1

FROM golang:1.25-alpine AS build
ARG VERSION=1.1.0
ARG COMMIT=unknown
ARG BUILD_DATE=unknown
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w -X aster-ai-helpdesk/internal/platform/buildinfo.Version=${VERSION} -X aster-ai-helpdesk/internal/platform/buildinfo.Commit=${COMMIT} -X aster-ai-helpdesk/internal/platform/buildinfo.BuildDate=${BUILD_DATE}" -o /out/aster-server ./cmd/server \
    && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/aster-retention ./cmd/retention

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata wget \
    && addgroup -S app && adduser -S -G app -u 10001 app
COPY --from=build /out/aster-server /usr/local/bin/aster-server
COPY --from=build /out/aster-retention /usr/local/bin/aster-retention
USER app
EXPOSE 8080
HEALTHCHECK --interval=15s --timeout=3s --start-period=20s --retries=5 \
    CMD wget -q -O /dev/null http://127.0.0.1:8080/api/health || exit 1
ENTRYPOINT ["/usr/local/bin/aster-server"]
