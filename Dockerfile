FROM golang:1.26-alpine AS builder
WORKDIR /src

RUN apk add --no-cache ca-certificates

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/arcops-mcp ./cmd/server

FROM scratch
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=builder /out/arcops-mcp /arcops-mcp

EXPOSE 8084
HEALTHCHECK --interval=30s --timeout=3s --retries=3 CMD ["/arcops-mcp", "-healthcheck"]
ENTRYPOINT ["/arcops-mcp"]

