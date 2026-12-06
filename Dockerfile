# SPDX-FileCopyrightText: 2026 Kaio Cunha
# SPDX-License-Identifier: MIT-0
FROM golang:1.27.4-alpine@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280 AS build
WORKDIR /src
ENV GOTOOLCHAIN=local CGO_ENABLED=0 GOFLAGS=-mod=readonly
# The wildcard also supports the initial dependency-free state without go.sum.
COPY go.mod go.sum* ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download && go mod verify
COPY . .
ARG VERSION=dev
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go build -mod=readonly -buildvcs=false -trimpath -ldflags="-X main.version=${VERSION}" -o /out/service .

FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
COPY --from=build /out/service /service
ENV PORT=8080
EXPOSE 8080
USER 65532:65532
LABEL org.opencontainers.image.title="service" \
      org.opencontainers.image.description="Tifo Go HTTP service" \
      org.opencontainers.image.licenses="MIT-0"
ENTRYPOINT ["/service"]
