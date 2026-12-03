# Dockerfile để DEPLOY (Render): gói cả 7 service vào một container, chỉ API Gateway mở ra ngoài.
# Chạy local vẫn dùng docker-compose.yml với Dockerfile riêng của từng service.
FROM golang:1.25-alpine AS builder
ENV GOWORK=off CGO_ENABLED=0
WORKDIR /build

COPY shared/ ./shared/
COPY api-gateway/ ./api-gateway/
COPY services/ ./services/

RUN set -e; mkdir -p /out; \
    (cd api-gateway && go build -trimpath -ldflags="-s -w" -o /out/api-gateway ./cmd/api); \
    for s in auth product customer media ai payment; do \
        (cd services/$s-service && go build -trimpath -ldflags="-s -w" -o /out/$s-service ./cmd/api); \
    done

FROM alpine:3.22
RUN apk add --no-cache ca-certificates tzdata && adduser -D -H app && mkdir -p /app/uploads && chown app /app/uploads
WORKDIR /app
COPY --from=builder /out/ /app/bin/
COPY deploy/start.sh /app/start.sh
# File sửa trên Windows có thể mang CRLF, shell trong Linux không đọc được
RUN sed -i 's/\r$//' /app/start.sh
USER app
EXPOSE 10000
CMD ["sh", "/app/start.sh"]
