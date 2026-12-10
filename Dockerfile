# syntax=docker/dockerfile:1
# Multi-arch without emulation: the UI and the Go binary are built on the
# build platform; Go cross-compiles for the target platform.

FROM --platform=$BUILDPLATFORM node:22-alpine@sha256:4e5e4d771c83a7427bf92fa7706b43a3bb0e0374ff2583319a4af2e46e05e694 AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json web/.npmrc ./
RUN npm ci --ignore-scripts
COPY web/ ./
# The picker bundles the card pictures of the documentation (ADR 0090).
COPY docs/images/cards/ /src/docs/images/cards/
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine@sha256:373193bcdbf03ded14f4fce730caddd5fd877bebf719d7829c50a75589e45c8d AS go
ARG TARGETOS TARGETARCH TARGETVARIANT VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
COPY web/embed.go web/
COPY --from=web /src/web/build web/build
# linux/arm/v7: TARGETVARIANT "v7" -> GOARM=7 (empty, ignored, elsewhere).
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH GOARM=${TARGETVARIANT#v} \
    go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/navidock ./cmd/navidock  && mkdir -p /out/data

FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab
# The release workflow adds version, revision, created and description (ADR 0053).
LABEL org.opencontainers.image.source="https://github.com/juanfranem/navidock" \
      org.opencontainers.image.licenses="MIT" \
      org.opencontainers.image.title="NaviDock"
COPY --from=go /out/navidock /navidock
# Distroless has no shell: copy an empty dir to get /data owned by nonroot (65532).
COPY --from=go --chown=65532:65532 /out/data /data
USER nonroot:nonroot
ENV NAVIDOCK_DATA_DIR=/data
VOLUME /data
# Change the port with NAVIDOCK_ADDR (not -addr): the HEALTHCHECK reads it too.
ENV NAVIDOCK_ADDR=:8080
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=5s CMD ["/navidock", "-healthcheck"]
ENTRYPOINT ["/navidock"]
