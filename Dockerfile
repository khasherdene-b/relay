# syntax=docker/dockerfile:1
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
ARG VERSION=dev
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    for cmd in relay-api:api relay-worker:worker relayctl:relayctl receiver:receiver; do \
      CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o "/out/${cmd%%:*}" "./cmd/${cmd##*:}" || exit 1; \
    done

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/ /
USER nonroot:nonroot
EXPOSE 8080 8081 9090
