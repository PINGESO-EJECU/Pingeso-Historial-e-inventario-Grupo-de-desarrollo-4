# syntax=docker/dockerfile:1.7
# Contexto de build: la raíz del repo (docker build -f apps/api/Dockerfile .)
FROM --platform=$BUILDPLATFORM golang:1.26.12-alpine3.25@sha256:4d2cf55d41880773be5cf6ad35fbdd53d3555d44e476a7892594482eac973bbe AS build
ENV GOTOOLCHAIN=local
WORKDIR /src
COPY apps/api/go.mod apps/api/go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY apps/api/ ./
ARG TARGETOS TARGETARCH VERSION=dev
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -buildvcs=false -trimpath \
    -ldflags="-s -w -X main.version=$VERSION" \
    -o /out/historial ./cmd/api

FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
WORKDIR /app
COPY --from=build --chown=nonroot:nonroot /out/historial /app/historial
USER nonroot:nonroot
EXPOSE 8080
# Sin shell ni curl en distroless: el propio binario consulta /healthz (API_PORT, 8080 por defecto).
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
    CMD ["/app/historial", "healthcheck"]
ENTRYPOINT ["/app/historial"]
