# Sitniš production image: the server with the web UI, on Debian.
#
#   task build-image   (linux/amd64 and linux/arm64, tagged dusnm1/sitnis:latest)
#
# Settings come from the environment (see docker/prod/docker-compose.yml
# and .env.example); profile photos live in the /var/lib/sitnis volume.

# The web UI: a static single-page app.
FROM --platform=$BUILDPLATFORM node:22-trixie-slim AS ui

ARG VERSION=dev

WORKDIR /src/ui

COPY ui/package.json ui/package-lock.json ./
RUN npm ci

COPY ui/ ./
# The release, so open apps can tell they're out of date (/_app/version.json).
RUN SITNIS_VERSION=${VERSION} npm run build

# The server: a static binary.
FROM --platform=$BUILDPLATFORM golang:1.26-trixie AS build

ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev

WORKDIR /src

ENV CGO_ENABLED=0
ENV GOPROXY=direct
ENV GOOS=$TARGETOS
ENV GOARCH=$TARGETARCH

COPY go.mod go.sum ./
RUN go mod download && \
    go mod verify

COPY . .

RUN go build \
    -ldflags="-s -w -extldflags '-static' -X main.version=${VERSION}" \
    -o /bin/sitnis ./main.go

FROM debian:trixie AS runtime

RUN apt-get update && \
    apt-get install -y --no-install-recommends ca-certificates tzdata curl && \
    rm -rf /var/lib/apt/lists/* && \
    useradd --system --home-dir /var/lib/sitnis --shell /usr/sbin/nologin sitnis && \
    install -d -o sitnis -g sitnis /var/lib/sitnis /var/lib/sitnis/storage /var/log/sitnis

COPY --from=build /bin/sitnis /bin/sitnis
COPY --from=ui /src/ui/build /usr/share/sitnis/ui

ENV TZ=Europe/Belgrade \
    APP_NETWORK=tcp \
    APP_ADDR=0.0.0.0:8080 \
    APP_UI_DIR=/usr/share/sitnis/ui \
    APP_STORAGE_DIR=/var/lib/sitnis/storage \
    APP_LOG_DIR=/var/log/sitnis

USER sitnis
WORKDIR /var/lib/sitnis
VOLUME /var/lib/sitnis
# The application log's files (APP_LOG_DIR), which the admin page reads;
# a volume of their own, so they outlive the container but stay out of
# backups.
VOLUME /var/log/sitnis

EXPOSE 8080

# Behind a proxy (APP_TRUSTED_PROXIES) the app only takes requests that
# name the client; the check names itself, from 127.0.0.1, which compose
# trusts.
HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 \
    CMD curl -fsS -H 'X-Real-IP: 127.0.0.1' http://127.0.0.1:8080/healthz || exit 1

CMD ["/bin/sitnis", "serve"]
