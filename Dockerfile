# syntax=docker/dockerfile:1

# Build stages run on the builder's native platform and cross-compile,
# so multi-arch images don't need emulation.
FROM --platform=$BUILDPLATFORM node:24-alpine AS web
WORKDIR /src/web
RUN corepack enable
COPY web/package.json web/pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile
COPY web/ ./
# vite.config.ts puts it in the sidebar; there is none before the first release.
COPY VERSION* /src/
RUN pnpm build

FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS api
ARG TARGETOS TARGETARCH VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
COPY web/embed.go web/dist.go web/
COPY --from=web /src/web/dist web/dist
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath \
    -ldflags="-s -w -X main.version=$VERSION" -o /out/kipitdocs ./cmd/kipitdocs

# The programs that read the documents, as the app runs them (internal/infrastructure/ocr).
FROM alpine:3.23 AS reader
RUN apk add --no-cache tesseract-ocr tesseract-ocr-data-eng tesseract-ocr-data-fra poppler-utils libheif-tools \
    && adduser -D -H -u 65532 nonroot && install -d -o nonroot -g nonroot /data

FROM reader
COPY --from=api /out/kipitdocs /kipitdocs
USER nonroot
ENV KIPITDOCS_DATA_DIR=/data
VOLUME /data
EXPOSE 8080
ENTRYPOINT ["/kipitdocs"]
