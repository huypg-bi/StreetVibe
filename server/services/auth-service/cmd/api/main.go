package main

import (
	"log"
	"net/http"
	"os"

	"streetvibe/auth-service/internal/config"
	"streetvibe/auth-service/internal/database"
	"streetvibe/auth-service/internal/handlers"
	"streetvibe/auth-service/internal/middleware"
	"streetvibe/auth-service/internal/repositories"
	"streetvibe/auth-service/internal/services"
	"streetvibe/shared/identity"
	"streetvibe/shared/response"
	"streetvibe/shared/secureconfig"

	"github.com/gin-gonic/gin"
)

func main() {
	cfg := config.LoadConfig()
	secureconfig.MustBeSafe(cfg.Environment, cfg.JWTSecret, cfg.DBPassword)

	// Connect Database
	db, err := database.ConnectDB(cfg)
	if err != nil {
		if cfg.Environment == "production" {
			log.Fatalf("Không kết nối được database: %v", err)
		}
		log.Printf("Cảnh báo: Chưa kết nối được Database (hãy đảm bảo Docker Postgres đang chạy): %v\n", err)
	}

	// Initialize Layers
	var authHandler *handlers.AuthHandler
	if db != nil {
		userRepo := repositories.NewUserRepository(db)
		authService := services.NewAuthService(userRepo, cfg)
		authHandler = handlers.NewAuthHandler(authService, cfg.JWTSecret)
	}

	// Router
	r := gin.Default()
	// Phải đứng trước mọi route: không tin header danh tính do bên ngoài gửi
	r.Use(identity.Middleware(cfg.JWTSecret))

	// Health check
	r.GET("/health", func(c *gin.Context) {
		status := "ok"
		if db == nil {
			status = "db_disconnected"
		}
		response.Success(c, http.StatusOK, "Auth Service Health Check", gin.H{
			"status":  status,
			"service": "auth-service",
		})
	})

	// Routes
	v1 := r.Group("/api/v1/auth")
	{
		if authHandler != nil {
			v1.POST("/register", authHandler.Register)
			v1.POST("/login", authHandler.Login)
			v1.POST("/refresh", authHandler.Refresh)
			v1.GET("/me", middleware.AuthMiddleware(cfg), authHandler.GetMe)
			v1.PUT("/me", middleware.AuthMiddleware(cfg), authHandler.UpdateMe)
			v1.PUT("/me/password", middleware.AuthMiddleware(cfg), authHandler.UpdateMyPassword)
			v1.PUT("/me/supplier-request", middleware.AuthMiddleware(cfg), authHandler.RequestSupplier)

			// Admin User Management Routes
			usersAdmin := v1.Group("/users")
			usersAdmin.Use(middleware.AdminMiddleware(cfg))
			{
				usersAdmin.GET("", authHandler.GetUsers)
				usersAdmin.POST("", authHandler.CreateUser)
				usersAdmin.PUT("/:id/role", authHandler.UpdateUserRole)
				usersAdmin.PUT("/:id/approve-supplier", authHandler.ApproveSupplierRequest)
				usersAdmin.PUT("/:id/status", authHandler.UpdateCustomerStatus)
				usersAdmin.DELETE("/:id", authHandler.DeleteUser)
			}
		}
	}

	log.Printf("Auth Service is running on port :%s\n", cfg.Port)
	if err := r.Run(os.Getenv("BIND_HOST") + ":" + cfg.Port); err != nil {
		log.Fatalf("Server failed to start: %v", err)
	}
}
