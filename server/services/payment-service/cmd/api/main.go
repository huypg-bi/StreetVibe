package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"streetvibe/payment-service/internal/config"
	"streetvibe/payment-service/internal/database"
	"streetvibe/payment-service/internal/handlers"
	"streetvibe/payment-service/internal/payos"
	"streetvibe/shared/identity"
	"streetvibe/shared/response"
	"streetvibe/shared/secureconfig"

	"github.com/gin-gonic/gin"
)

func main() {
	cfg := config.LoadConfig()
	secureconfig.MustBeSafe(cfg.Environment, cfg.JWTSecret, cfg.DBPassword)

	db, err := database.ConnectDB(cfg)
	if err != nil {
		log.Fatalf("Payment Service không kết nối được database: %v", err)
	}

	client := payos.New(cfg.PayOSClientID, cfg.PayOSAPIKey, cfg.PayOSChecksumKey, cfg.PayOSBaseURL)
	if !client.Configured() {
		log.Println("Cảnh báo: chưa có PAYOS_CLIENT_ID / PAYOS_API_KEY / PAYOS_CHECKSUM_KEY trong server/.env, chưa tạo được thanh toán")
	}
	handler := handlers.NewPaymentHandler(db, cfg, client)

	go handler.RegisterWebhook()
	go handler.RetryNotifications(30 * time.Second)

	r := gin.Default()
	// Phải đứng trước mọi route: không tin header danh tính do bên ngoài gửi
	r.Use(identity.Middleware(cfg.JWTSecret))

	r.GET("/health", func(c *gin.Context) {
		response.Success(c, http.StatusOK, "Payment Service Health Check", gin.H{
			"status": "ok", "service": "payment-service", "payos_configured": client.Configured(),
		})
	})

	v1 := r.Group("/api/v1/payments")
	{
		// payOS gọi vào đây, không có JWT; handler tự kiểm chữ ký
		v1.POST("/webhook", handler.Webhook)
		// Khách xem QR và trạng thái đơn của chính mình
		v1.GET("/order/:orderId", handler.GetByOrder)
		// Chỉ service nội bộ (Gateway chặn mọi đường dẫn /internal/)
		v1.POST("/internal/create", handler.CreateInternal)
		v1.POST("/internal/:orderId/cancel", handler.CancelInternal)
	}

	log.Printf("Payment Service is running on port :%s\n", cfg.Port)
	if err := r.Run(os.Getenv("BIND_HOST") + ":" + cfg.Port); err != nil {
		log.Fatalf("Server failed to start: %v", err)
	}
}
