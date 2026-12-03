package main

import (
	"log"
	"net/http"
	"net/url"
	"os"

	"streetvibe/product-service/internal/aiclient"
	"streetvibe/product-service/internal/config"
	"streetvibe/product-service/internal/database"
	"streetvibe/product-service/internal/handlers"
	"streetvibe/product-service/internal/middleware"
	"streetvibe/product-service/internal/repositories"
	"streetvibe/product-service/internal/services"
	"streetvibe/shared/cloudinary"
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
	var catHandler *handlers.CategoryHandler
	var prodHandler *handlers.ProductHandler
	var marketplaceHandler *handlers.MarketplaceHandler
	var outfitHandler *handlers.OutfitHandler
	var moderationHandler *handlers.ModerationHandler

	if db != nil {
		catRepo := repositories.NewCategoryRepository(db)
		prodRepo := repositories.NewProductRepository(db)

		catService := services.NewCategoryService(catRepo)
		prodService := services.NewProductService(prodRepo)

		catHandler = handlers.NewCategoryHandler(catService)
		prodHandler = handlers.NewProductHandler(prodService)
		marketplaceHandler = handlers.NewMarketplaceHandler(db, cfg.JWTSecret)
		aiService := aiclient.New(cfg.AIServiceURL, cfg.JWTSecret)
		outfitHandler = handlers.NewOutfitHandler(db, aiService, cfg.JWTSecret)
		publicHost := ""
		if parsed, err := url.Parse(cfg.PublicBaseURL); err == nil {
			publicHost = parsed.Host
		}
		cloud, err := cloudinary.Parse(cfg.CloudinaryURL, cfg.CloudinaryFolder)
		if err != nil {
			log.Fatalf("Cấu hình Cloudinary sai: %v", err)
		}
		moderationHandler = handlers.NewModerationHandler(db, aiService, cfg.MediaServiceURL, []string{publicHost, "localhost:8080"}, cloud, cfg.JWTSecret)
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
		response.Success(c, http.StatusOK, "Product Service Health Check", gin.H{
			"status":  status,
			"service": "product-service",
		})
	})

	// Routes
	v1 := r.Group("/api/v1")
	{
		// Categories
		catRoutes := v1.Group("/categories")
		{
			if catHandler != nil {
				catRoutes.GET("", catHandler.GetList)
				catRoutes.GET("/:id", catHandler.GetDetail)
				catRoutes.POST("", middleware.AdminMiddleware(cfg), catHandler.Create)
				catRoutes.PUT("/:id", middleware.AdminMiddleware(cfg), catHandler.Update)
				catRoutes.DELETE("/:id", middleware.AdminMiddleware(cfg), catHandler.Delete)
			}
		}

		// AI ghép outfit
		if outfitHandler != nil {
			v1.POST("/outfits/suggest", outfitHandler.Suggest)
		}

		// Products
		prodRoutes := v1.Group("/products")
		{
			if prodHandler != nil {
				prodRoutes.GET("", prodHandler.GetList)
				prodRoutes.GET("/brands", prodHandler.GetBrands)
				prodRoutes.GET("/featured", prodHandler.GetFeatured)
				prodRoutes.GET("/best-seller", prodHandler.GetBestSellers)
				prodRoutes.GET("/trending", marketplaceHandler.GetTrending)
				prodRoutes.GET("/:id", prodHandler.GetDetail)
			}

			// Marketplace / Supplier / Admin foundation
			marketplaceRoutes := v1.Group("/marketplace")
			if marketplaceHandler != nil {
				marketplaceRoutes.GET("/attributes", marketplaceHandler.ListAttributes)
				marketplaceRoutes.GET("/currency", marketplaceHandler.GetCurrency)
				marketplaceRoutes.PUT("/admin/currency", middleware.AdminMiddleware(cfg), marketplaceHandler.UpdateCurrency)
				marketplaceRoutes.POST("/sizes", middleware.AdminMiddleware(cfg), marketplaceHandler.CreateSize)
				marketplaceRoutes.PUT("/sizes/:id", middleware.AdminMiddleware(cfg), marketplaceHandler.UpdateSize)
				marketplaceRoutes.DELETE("/sizes/:id", middleware.AdminMiddleware(cfg), marketplaceHandler.DeleteSize)
				marketplaceRoutes.POST("/colors", middleware.AdminMiddleware(cfg), marketplaceHandler.CreateColor)
				marketplaceRoutes.PUT("/colors/:id", middleware.AdminMiddleware(cfg), marketplaceHandler.UpdateColor)
				marketplaceRoutes.DELETE("/colors/:id", middleware.AdminMiddleware(cfg), marketplaceHandler.DeleteColor)
				marketplaceRoutes.POST("/sports", middleware.AdminMiddleware(cfg), marketplaceHandler.CreateSport)
				marketplaceRoutes.DELETE("/sports/:id", middleware.AdminMiddleware(cfg), marketplaceHandler.DeleteSport)
				marketplaceRoutes.GET("/suppliers", middleware.AdminMiddleware(cfg), marketplaceHandler.AdminListSuppliers)
				marketplaceRoutes.PUT("/suppliers/:id", middleware.AdminMiddleware(cfg), marketplaceHandler.AdminUpdateSupplier)
				marketplaceRoutes.GET("/admin/products", middleware.AdminMiddleware(cfg), marketplaceHandler.AdminListProducts)
				marketplaceRoutes.GET("/admin/inventory", middleware.AdminMiddleware(cfg), marketplaceHandler.AdminInventory)
				marketplaceRoutes.POST("/admin/products/:id/moderate", middleware.AdminMiddleware(cfg), moderationHandler.Decide)
				marketplaceRoutes.DELETE("/admin/products/:id", middleware.AdminMiddleware(cfg), moderationHandler.Delete)
				marketplaceRoutes.POST("/admin/moderation/run", middleware.AdminMiddleware(cfg), moderationHandler.Run)
				marketplaceRoutes.GET("/admin/moderation/job", middleware.AdminMiddleware(cfg), moderationHandler.Job)
				marketplaceRoutes.POST("/admin/moderation/cancel", middleware.AdminMiddleware(cfg), moderationHandler.Cancel)
				marketplaceRoutes.GET("/admin/dashboard", middleware.AdminMiddleware(cfg), marketplaceHandler.AdminDashboard)
				marketplaceRoutes.POST("/admin/payouts", middleware.AdminMiddleware(cfg), marketplaceHandler.AdminCreatePayout)
				marketplaceRoutes.POST("/admin/payouts/:id/paid", middleware.AdminMiddleware(cfg), marketplaceHandler.AdminMarkPayoutPaid)
				marketplaceRoutes.POST("/internal/checkout", marketplaceHandler.InternalReserveCheckout)
				marketplaceRoutes.POST("/internal/release", marketplaceHandler.InternalReleaseCheckout)
				marketplaceRoutes.POST("/internal/paid", marketplaceHandler.InternalMarkPaid)
				marketplaceRoutes.POST("/internal/received", marketplaceHandler.InternalConfirmReceived)
				marketplaceRoutes.POST("/internal/order-fulfillment", marketplaceHandler.InternalOrderFulfillment)
				marketplaceRoutes.POST("/vouchers/quote", marketplaceHandler.QuoteVoucher)
				marketplaceRoutes.GET("/admin/payouts", middleware.AdminMiddleware(cfg), marketplaceHandler.AdminPayoutOverview)
				marketplaceRoutes.POST("/internal/cart-add", marketplaceHandler.RecordCartAdd)
				marketplaceRoutes.POST("/internal/cart-check", marketplaceHandler.CheckCartVariant)
				marketplaceRoutes.GET("/vouchers", marketplaceHandler.MemberListVouchers)
				marketplaceRoutes.GET("/admin/vouchers", middleware.AdminMiddleware(cfg), marketplaceHandler.AdminListVouchers)
				marketplaceRoutes.POST("/admin/vouchers", middleware.AdminMiddleware(cfg), marketplaceHandler.AdminCreateVoucher)
				marketplaceRoutes.DELETE("/admin/vouchers/:id", middleware.AdminMiddleware(cfg), marketplaceHandler.AdminDeleteVoucher)
				marketplaceRoutes.GET("/admin/banners", middleware.AdminMiddleware(cfg), marketplaceHandler.AdminListBanners)
				marketplaceRoutes.POST("/admin/banners", middleware.AdminMiddleware(cfg), marketplaceHandler.AdminCreateBanner)
				marketplaceRoutes.DELETE("/admin/banners/:id", middleware.AdminMiddleware(cfg), marketplaceHandler.AdminDeleteBanner)

				marketplaceRoutes.GET("/supplier/profile", marketplaceHandler.GetSupplierProfile)
				marketplaceRoutes.PUT("/supplier/profile", marketplaceHandler.UpdateSupplierProfile)
				marketplaceRoutes.GET("/supplier/dashboard", marketplaceHandler.SupplierDashboard)
				marketplaceRoutes.GET("/supplier/products", marketplaceHandler.SupplierListProducts)
				marketplaceRoutes.POST("/supplier/products", marketplaceHandler.CreateSupplierProduct)
				marketplaceRoutes.PUT("/supplier/products/:id", marketplaceHandler.UpdateSupplierProduct)
				marketplaceRoutes.DELETE("/supplier/products/:id", marketplaceHandler.DeleteSupplierProduct)
				marketplaceRoutes.PUT("/supplier/products/:id/discount", marketplaceHandler.UpdateSupplierDiscount)
				marketplaceRoutes.POST("/supplier/products/:id/variants", marketplaceHandler.CreateProductVariant)
				marketplaceRoutes.PUT("/supplier/products/:id/variants", marketplaceHandler.SyncSupplierProductVariants)
				marketplaceRoutes.GET("/supplier/inventory", marketplaceHandler.SupplierInventory)
				marketplaceRoutes.PUT("/supplier/inventory/:id", marketplaceHandler.UpdateSupplierProductStock)
				marketplaceRoutes.PUT("/supplier/variants/:variant_id/stock", marketplaceHandler.UpdateSupplierVariantStock)
				marketplaceRoutes.GET("/supplier/suborders", marketplaceHandler.SupplierListSubOrders)
				marketplaceRoutes.PUT("/supplier/suborders/:id", marketplaceHandler.UpdateSubOrder)
				marketplaceRoutes.GET("/supplier/finance", marketplaceHandler.SupplierFinance)
			}
		}
	}

	log.Printf("Product Service is running on port :%s\n", cfg.Port)
	if err := r.Run(os.Getenv("BIND_HOST") + ":" + cfg.Port); err != nil {
		log.Fatalf("Server failed to start: %v", err)
	}
}
