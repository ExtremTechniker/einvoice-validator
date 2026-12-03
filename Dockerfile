# syntax=docker/dockerfile:1

FROM golang:1.26 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go test ./... && \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/einvoice-validator ./cmd/einvoice-validator

# Static binary, rules are embedded: no JVM, no shell, no files to mount.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/einvoice-validator /einvoice-validator
COPY LICENSE NOTICE THIRD_PARTY_LICENSES /licenses/
ENV LISTEN=:8080
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/einvoice-validator"]
CMD ["serve"]
