# Multi-stage build for payment-service
FROM golang:alpine AS builder
ENV GOWORK=off
WORKDIR /build

COPY shared/ ./shared/
COPY services/payment-service/ ./services/payment-service/

WORKDIR /build/services/payment-service
RUN go build -o /app/payment-service ./cmd/api

# Final minimal production image (~15MB)
FROM alpine:latest
RUN apk --no-cache add ca-certificates tzdata
WORKDIR /app
COPY --from=builder /app/payment-service .
EXPOSE 8086
CMD ["./payment-service"]
