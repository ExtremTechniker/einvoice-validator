# syntax=docker/dockerfile:1

# Multi-platform image (linux/amd64, linux/arm64). The build stage runs on the
# builder's own platform and cross-compiles: pure Go, no cgo, so no emulation.
FROM --platform=$BUILDPLATFORM golang:1.26 AS build
ARG TARGETOS TARGETARCH
ARG VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/einvoice-validator ./cmd/einvoice-validator

# Static binary, rules are embedded: no JVM, no shell, no files to mount.
# The binary is the entrypoint; the arguments choose the mode:
#   (none) / serve       HTTP service on $LISTEN (default :8080)
#   check [flags] FILE…  CLI validation, exit code 0/1/2
#   extract FILE         print the invoice XML embedded in a PDF
#   version              print the version
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/einvoice-validator /einvoice-validator
COPY LICENSE NOTICE THIRD_PARTY_LICENSES /licenses/
ENV LISTEN=:8080
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/einvoice-validator"]
CMD ["serve"]
