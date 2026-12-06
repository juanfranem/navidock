# syntax=docker/dockerfile:1
# Multi-arch without emulation: the UI and the Go binary are built on the
# build platform; Go cross-compiles for the target platform.

FROM --platform=$BUILDPLATFORM node:22-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json web/.npmrc ./
RUN npm ci --ignore-scripts
COPY web/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS go
ARG TARGETOS TARGETARCH VERSION=dev
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
COPY web/embed.go web/
COPY --from=web /src/web/build web/build
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/navidock ./cmd/navidock

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=go /out/navidock /navidock
USER nonroot:nonroot
ENV NAVIDOCK_ADDR=:8080
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=5s CMD ["/navidock", "-healthcheck"]
ENTRYPOINT ["/navidock"]
