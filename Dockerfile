# syntax=docker/dockerfile:1.7

FROM gcr.io/distroless/static-debian13:nonroot AS runtime-base

FROM golang:1.26.5-alpine3.24 AS build

ARG VERSION=dev
WORKDIR /src

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download

COPY cmd ./cmd
COPY internal ./internal
COPY certs ./certs
COPY --from=runtime-base /etc/ssl/certs/ca-certificates.crt /tmp/system-ca-certificates.crt

RUN --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux go build \
    -trimpath \
    -ldflags="-s -w -X main.version=${VERSION}" \
    -o /out/octopus \
    ./cmd/octopus && \
    mkdir -p /out/data && \
    cat /tmp/system-ca-certificates.crt certs/certum-dv-tls-g2-r39-ca.pem > /out/ca-certificates.crt

FROM runtime-base

COPY --from=build /out/octopus /octopus
COPY --from=build --chown=65532:65532 /out/data /data
COPY --from=build /out/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt

ENV DATABASE_PATH=/data/octopus.sqlite

EXPOSE 8080

ENTRYPOINT ["/octopus"]
CMD ["run"]

HEALTHCHECK --interval=30s --timeout=5s --start-period=15s --retries=3 \
    CMD ["/octopus", "health"]
