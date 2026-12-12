# syntax=docker/dockerfile:1@sha256:572cebbc2b15e6f84c077742952674889cb63cd5e9b80abdffcbe587b6f19183

FROM docker.io/library/node:22-alpine@sha256:4e5e4d771c83a7427bf92fa7706b43a3bb0e0374ff2583319a4af2e46e05e694 AS web
WORKDIR /web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build -- --outDir dist

FROM docker.io/library/golang:1.27.5-alpine@sha256:373193bcdbf03ded14f4fce730caddd5fd877bebf719d7829c50a75589e45c8d AS build
RUN apk add --no-cache git ca-certificates
WORKDIR /src
COPY go.mod ./
RUN expected=$(awk '$1 == "toolchain" { print $2 }' go.mod | tr -d '\r'); \
    actual=$(GOTOOLCHAIN=local go env GOVERSION); \
    if [ "$actual" != "$expected" ]; then printf 'Expected Go toolchain %s, got %s\n' "$expected" "$actual" >&2; exit 1; fi
COPY . .
COPY --from=web /web/dist ./internal/server/dist
ARG SYSML_CHANNEL=published
# Change SYSML_REFRESH to request fresh remote discovery when Docker would reuse this layer.
ARG SYSML_REFRESH=0
RUN go run ./cmd/skyview standards-update -channel "$SYSML_CHANNEL" -cache /tmp/sysml-downloads
ARG SKYVIEW_REVISION=""
ARG SKYVIEW_SOURCE_STATE=unknown
ARG SKYVIEW_SOURCE_TIME=""
ARG SKYVIEW_RELEASE_TAG=""
ARG SKYVIEW_BUILD_TIME=""
ARG SKYVIEW_VALIDATION_LOCK_SHA256=""
RUN package=github.com/Rexus/SkyView; \
    CGO_ENABLED=0 GOOS=linux go build -tags skyview_container -trimpath -buildvcs=false \
    -ldflags="-s -w -X $package.stampedRevision=$SKYVIEW_REVISION -X $package.stampedSourceState=$SKYVIEW_SOURCE_STATE -X $package.stampedSourceTime=$SKYVIEW_SOURCE_TIME -X $package.stampedReleaseTag=$SKYVIEW_RELEASE_TAG -X $package.stampedBuildTime=$SKYVIEW_BUILD_TIME -X $package.stampedValidationLockSHA256=$SKYVIEW_VALIDATION_LOCK_SHA256" \
    -o /out/skyview ./cmd/skyview

RUN mkdir -p /out/workspace

FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab AS minimal
WORKDIR /app
COPY --from=build /out/skyview /app/skyview
COPY --from=build --chown=65532:65532 /out/workspace/ /data/
COPY LICENSE CREDITS.md THIRD_PARTY_NOTICES.md /app/licenses/
ENV SKYVIEW_ADDR=0.0.0.0:8080 \
    SKYVIEW_WORKSPACE=/data
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/app/skyview"]

# Default image includes the pinned native checker. The minimal target keeps the Go-only runtime.
FROM docker.io/library/eclipse-temurin:21-jdk-jammy@sha256:d8f38a1b0dd10ea48bfdd161614157d29ef6154ca86371446dcd54cadcda8faf AS native-tools
COPY --from=build /out/skyview /usr/local/bin/skyview
RUN --mount=type=cache,target=/tmp/sysml-downloads \
    skyview standards-setup -toolchain /opt/sysml -cache /tmp/sysml-downloads

FROM docker.io/library/eclipse-temurin:21-jdk-jammy@sha256:d8f38a1b0dd10ea48bfdd161614157d29ef6154ca86371446dcd54cadcda8faf
WORKDIR /app
# Refresh the glibc packages already installed in the pinned Jammy base.
RUN apt-get update \
    && apt-get install -y --no-install-recommends --only-upgrade libc-bin libc6 locales \
    && apt-get install -y --no-install-recommends git openssh-client \
    && rm -rf /var/lib/apt/lists/*
COPY --from=build /out/skyview /app/skyview
COPY --from=build /src/internal/standards/release.json /app/standards-release.json
COPY --from=native-tools /opt/sysml /opt/sysml
COPY --from=build --chown=65532:65532 /out/workspace/ /data/
COPY LICENSE CREDITS.md THIRD_PARTY_NOTICES.md /app/licenses/
ENV SKYVIEW_ADDR=0.0.0.0:8080 \
    SKYVIEW_WORKSPACE=/data \
    SKYVIEW_SYSML_HOME=/opt/sysml
EXPOSE 8080
USER 65532:65532
ENTRYPOINT ["/app/skyview"]
