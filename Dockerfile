# syntax=docker/dockerfile:1
# Multi-stage build: static Go binaries on a distroless, non-root base image.
ARG GO_VERSION=1.27
FROM golang:${GO_VERSION}-alpine AS build
WORKDIR /src
ENV CGO_ENABLED=0 GOFLAGS=-trimpath
COPY go.mod go.sum ./
RUN go mod download && go mod verify
COPY . .
ARG VERSION=0.1.0-beta.1
RUN go build -ldflags="-s -w -X github.com/pblumer/sackgeld/internal/web.Version=${VERSION}" -o /out/sackgeld ./cmd/sackgeld \
 && go build -ldflags="-s -w" -o /out/sackgeld-admin ./cmd/sackgeld-admin \
 && mkdir -p /out/data

FROM gcr.io/distroless/static-debian12:nonroot
LABEL org.opencontainers.image.title="Sackgeld" \
      org.opencontainers.image.description="Family pocket money and personal finance app for children" \
      org.opencontainers.image.source="https://github.com/pblumer/sackgeld" \
      org.opencontainers.image.licenses="MIT"
COPY --from=build /out/sackgeld /out/sackgeld-admin /usr/local/bin/
COPY --from=build --chown=65532:65532 /out/data /data
ENV SACKGELD_LISTEN=:8080 SACKGELD_DATA_DIR=/data
USER 65532:65532
EXPOSE 8080
VOLUME ["/data"]
HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 CMD ["/usr/local/bin/sackgeld", "healthcheck"]
ENTRYPOINT ["/usr/local/bin/sackgeld"]
CMD ["serve"]
