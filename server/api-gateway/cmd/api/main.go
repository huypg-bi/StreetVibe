package main

import (
	"log"
	"net/http"
	"os"
	"strings"

	"streetvibe/api-gateway/internal/config"
	"streetvibe/api-gateway/internal/middleware"
	"streetvibe/api-gateway/internal/proxy"
	"streetvibe/shared/response"
	"streetvibe/shared/secureconfig"

	"github.com/gin-gonic/gin"
)

func main() {
	cfg := config.LoadConfig()
	secureconfig.MustBeSafe(cfg.Environment, cfg.JWTSecret, "")

	// Initialize Proxies for Downstream Services
	authProxy, err := proxy.NewGatewayProxy(cfg.AuthServiceURL)
	if err != nil {
		log.Fatalf("Khởi tạo Auth proxy thất bại: %v", err)
	}

	productProxy, err := proxy.NewGatewayProxy(cfg.ProductServiceURL)
	if err != nil {
		log.Fatalf("Khởi tạo Product proxy thất bại: %v", err)
	}

	customerProxy, err := proxy.NewGatewayProxy(cfg.CustomerServiceURL)
	if err != nil {
		log.Fatalf("Khởi tạo Customer proxy thất bại: %v", err)
	}

	mediaProxy, err := proxy.NewGatewayProxy(cfg.MediaServiceURL)
	if err != nil {
		log.Fatalf("Khởi tạo Media proxy thất bại: %v", err)
	}

	aiProxy, err := proxy.NewGatewayProxy(cfg.AIServiceURL)
	if err != nil {
		log.Fatalf("Khởi tạo AI proxy thất bại: %v", err)
	}

	paymentProxy, err := proxy.NewGatewayProxy(cfg.PaymentServiceURL)
	if err != nil {
		log.Fatalf("Khởi tạo Payment proxy thất bại: %v", err)
	}

	r := gin.Default()

	// Endpoint /internal/ chỉ để các service gọi nhau trong mạng Docker, không bao giờ đi qua Gateway
	r.Use(func(c *gin.Context) {
		if strings.Contains(c.Request.URL.Path, "/internal/") {
			response.Forbidden(c, "Endpoint nội bộ không được truy cập qua API Gateway")
			c.Abort()
			return
		}
		c.Next()
	})

	// 1. CORS Middleware (Cho phép React Frontend gọi API)
	r.Use(middleware.CORSMiddleware(cfg.AllowedOrigins))

	// 2. Auth Forwarder Middleware (Tự động giải mã JWT và forward User-Id)
	r.Use(middleware.AuthForwarder(cfg))

	// 3. Health Check
	r.GET("/health", func(c *gin.Context) {
		response.Success(c, http.StatusOK, "API Gateway is running!", gin.H{
			"status": "ok",
			"services": gin.H{
				"auth_service":     cfg.AuthServiceURL,
				"product_service":  cfg.ProductServiceURL,
				"customer_service": cfg.CustomerServiceURL,
				"media_service":    cfg.MediaServiceURL,
				"ai_service":       cfg.AIServiceURL,
				"payment_service":  cfg.PaymentServiceURL,
			},
		})
	})

	// 4. Static Uploads Reverse Proxy
	r.Any("/uploads/*filepath", func(c *gin.Context) {
		mediaProxy.Handle(c)
	})

	// 5. API v1 Routing
	v1 := r.Group("/api/v1")
	{
		// Auth Service routes (/api/v1/auth/*)
		v1.Any("/auth/*any", func(c *gin.Context) {
			authProxy.Handle(c)
		})

		// Categories routes (/api/v1/categories/*)
		v1.Any("/categories", func(c *gin.Context) {
			productProxy.Handle(c)
		})
		v1.Any("/categories/*any", func(c *gin.Context) {
			productProxy.Handle(c)
		})

		// Outfit: ghép bộ cần dữ liệu sản phẩm; lượt và phản hồi thuộc AI Service
		v1.Any("/outfits/*any", func(c *gin.Context) {
			switch c.Param("any") {
			case "/quota", "/feedback":
				aiProxy.Handle(c)
			default:
				productProxy.Handle(c)
			}
		})

		// Trang Quản lý AI (/api/v1/ai/*)
		v1.Any("/ai/*any", func(c *gin.Context) {
			aiProxy.Handle(c)
		})

		// Products & Reviews routes
		// If request path has /reviews, forward to Customer Service! Otherwise Product Service
		v1.Any("/products/*any", func(c *gin.Context) {
			if strings.Contains(c.Request.URL.Path, "/reviews") {
				customerProxy.Handle(c)
				return
			}
			productProxy.Handle(c)
		})
		v1.Any("/products", func(c *gin.Context) {
			productProxy.Handle(c)
		})

		// Cart routes (/api/v1/cart/*)
		v1.Any("/cart", func(c *gin.Context) {
			customerProxy.Handle(c)
		})
		v1.Any("/cart/*any", func(c *gin.Context) {
			customerProxy.Handle(c)
		})

		// Wishlist routes (/api/v1/wishlist/*)
		v1.Any("/wishlist", func(c *gin.Context) {
			customerProxy.Handle(c)
		})
		v1.Any("/wishlist/*any", func(c *gin.Context) {
			customerProxy.Handle(c)
		})

		v1.Any("/orders", func(c *gin.Context) {
			customerProxy.Handle(c)
		})
		v1.Any("/orders/*any", func(c *gin.Context) {
			customerProxy.Handle(c)
		})

		// Payment routes (/api/v1/payments/*): QR/trạng thái của khách và webhook từ payOS
		v1.Any("/payments/*any", func(c *gin.Context) {
			paymentProxy.Handle(c)
		})

		// Media routes (/api/v1/media/*)
		v1.Any("/media/*any", func(c *gin.Context) {
			mediaProxy.Handle(c)
		})

		// Marketplace routes (Suppliers, variants, attributes, moderation, payouts)
		v1.Any("/marketplace", func(c *gin.Context) {
			productProxy.Handle(c)
		})
		v1.Any("/marketplace/*any", func(c *gin.Context) {
			if strings.Contains(c.Request.URL.Path, "/marketplace/internal/") {
				response.Forbidden(c, "Endpoint nội bộ không được truy cập qua API Gateway")
				return
			}
			productProxy.Handle(c)
		})
	}

	log.Printf("==================================================")
	log.Printf("🚀 API Gateway đang lắng nghe trên cổng: :%s", cfg.Port)
	log.Printf("👉 Frontend kết nối tại: http://localhost:%s/api/v1", cfg.Port)
	log.Printf("==================================================")

	if err := r.Run(os.Getenv("BIND_HOST") + ":" + cfg.Port); err != nil {
		log.Fatalf("API Gateway không thể khởi chạy: %v", err)
	}
}
