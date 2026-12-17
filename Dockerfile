# Multi-stage build for ultra-lightweight WAHA-Go binary (CGO_ENABLED=0)
FROM golang:1.26-alpine AS builder

WORKDIR /src
RUN apk add --no-cache ca-certificates tzdata

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/waha ./cmd/waha

FROM alpine:3.21

RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app

COPY --from=builder /out/waha /app/waha

ENV WHATSAPP_API_PORT=3000 \
    WHATSAPP_API_HOSTNAME=0.0.0.0 \
    WAHA_DATA_DIR=/app/.sessions \
    WAHA_DASHBOARD_ENABLED=true \
    WHATSAPP_SWAGGER_ENABLED=true \
    WAHA_PRINT_QR=true

VOLUME ["/app/.sessions"]
EXPOSE 3000

HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 \
  CMD wget -qO- http://127.0.0.1:3000/ping || exit 1

ENTRYPOINT ["/app/waha"]
