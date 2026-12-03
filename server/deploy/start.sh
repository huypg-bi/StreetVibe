#!/bin/sh
# Chạy cả 7 service trong một container. API Gateway nghe ở $PORT; các service khác chỉ nghe trên 127.0.0.1.
set -u

missing=""
for name in JWT_SECRET DB_HOST DB_USER DB_PASSWORD; do
    eval "value=\${$name:-}"
    [ -n "$value" ] || missing="$missing $name"
done
if [ -n "$missing" ]; then
    echo "Thiếu biến môi trường:$missing" >&2
    exit 1
fi

GATEWAY_PORT="${PORT:-10000}"
export ENV="${ENV:-production}"
export DB_PORT="${DB_PORT:-5432}"
export DB_SSLMODE="${DB_SSLMODE:-require}"

# Render tự cấp RENDER_EXTERNAL_URL (https://<tên>.onrender.com)
public_url="${PUBLIC_BASE_URL:-${RENDER_EXTERNAL_URL:-}}"
public_url="${public_url%/}"
export PUBLIC_BASE_URL="${public_url:-http://localhost:$GATEWAY_PORT}"
if [ -z "${PAYOS_WEBHOOK_URL:-}" ] && [ -n "$public_url" ]; then
    export PAYOS_WEBHOOK_URL="$public_url/api/v1/payments/webhook"
fi
# Trên Render, Gateway đứng sau proxy nên IP khách nằm trong header
if [ -n "${RENDER:-}" ]; then
    export CLIENT_IP_HEADER="${CLIENT_IP_HEADER:-CF-Connecting-IP}"
fi

[ -n "${CLOUDINARY_URL:-}" ] || echo "CẢNH BÁO: chưa có CLOUDINARY_URL, ảnh upload sẽ mất khi container khởi động lại"
[ -n "${FRONTEND_URL:-}" ] || echo "CẢNH BÁO: chưa có FRONTEND_URL"

local_url() { echo "http://127.0.0.1:$1"; }
AUTH=$(local_url 8081)
PRODUCT=$(local_url 8082)
CUSTOMER=$(local_url 8083)
MEDIA=$(local_url 8084)
AI=$(local_url 8085)
PAYMENT=$(local_url 8086)

pids=""
start() {
    name=$1
    shift
    env "$@" "/app/bin/$name" &
    pids="$pids $!"
}
stop() {
    # shellcheck disable=SC2086
    kill $pids 2>/dev/null
}
trap 'stop; exit 0' TERM INT

internal="BIND_HOST=127.0.0.1"
start auth-service $internal PORT=8081 DB_NAME=auth_db
start product-service $internal PORT=8082 DB_NAME=product_db AI_SERVICE_URL="$AI" MEDIA_SERVICE_URL="$MEDIA"
start media-service $internal PORT=8084 UPLOAD_DIR=/app/uploads
start ai-service $internal PORT=8085 DB_NAME=ai_db
start payment-service $internal PORT=8086 DB_NAME=payment_db CUSTOMER_SERVICE_URL="$CUSTOMER"
start customer-service $internal PORT=8083 DB_NAME=customer_db PRODUCT_SERVICE_URL="$PRODUCT" PAYMENT_SERVICE_URL="$PAYMENT"
start api-gateway BIND_HOST= PORT="$GATEWAY_PORT" AUTH_SERVICE_URL="$AUTH" PRODUCT_SERVICE_URL="$PRODUCT" \
    CUSTOMER_SERVICE_URL="$CUSTOMER" MEDIA_SERVICE_URL="$MEDIA" AI_SERVICE_URL="$AI" PAYMENT_SERVICE_URL="$PAYMENT"

# Một service chết thì tắt cả container để nền tảng khởi động lại, không chạy thiếu chức năng
while true; do
    for pid in $pids; do
        if ! kill -0 "$pid" 2>/dev/null; then
            echo "Một service đã dừng, tắt container để khởi động lại" >&2
            stop
            exit 1
        fi
    done
    sleep 5 &
    wait $!
done
