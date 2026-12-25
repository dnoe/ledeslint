FROM --platform=$BUILDPLATFORM golang:1.25-alpine AS builder
ARG TARGETOS=linux
ARG TARGETARCH
ARG VERSION=0.1.10
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/ledeslint ./cmd/ledeslint

FROM gcr.io/distroless/static-debian12:nonroot
LABEL org.opencontainers.image.source="https://github.com/dnoe/ledeslint"
LABEL org.opencontainers.image.description="Zero-float LEDES 1998B/98BI/XML e-billing linter, UTBMS lookup & PII redactor MCP server."
LABEL io.modelcontextprotocol.server.name="io.github.dnoe/ledeslint"
COPY --from=builder /out/ledeslint /usr/local/bin/ledeslint
USER nonroot:nonroot
ENTRYPOINT ["/usr/local/bin/ledeslint", "mcp"]
