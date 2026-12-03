package config

import (
	"os"
	"strconv"
	"time"
)

type Config struct {
	Port                 string
	DBHost               string
	DBPort               string
	DBUser               string
	DBPassword           string
	DBName               string
	DBSSLMode            string
	JWTSecret            string
	Environment          string
	ProductServiceURL    string
	PaymentServiceURL    string
	InternalServiceToken string
	// Thời gian giữ hàng và mã QR của đơn chưa thanh toán (mặc định 5 phút)
	PaymentWindow time.Duration
}

func getEnv(key string, defaultVal string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return defaultVal
}

func paymentWindow() time.Duration {
	if seconds, err := strconv.Atoi(os.Getenv("PAYMENT_WINDOW_SECONDS")); err == nil && seconds >= 5 {
		return time.Duration(seconds) * time.Second
	}
	return 5 * time.Minute
}

func LoadConfig() *Config {
	return &Config{
		Port:                 getEnv("PORT", "8083"),
		DBHost:               getEnv("DB_HOST", "localhost"),
		DBPort:               getEnv("DB_PORT", "5432"),
		DBUser:               getEnv("DB_USER", "postgres"),
		DBPassword:           getEnv("DB_PASSWORD", "postgrespassword"),
		DBName:               getEnv("DB_NAME", "customer_db"),
		DBSSLMode:            getEnv("DB_SSLMODE", "disable"),
		JWTSecret:            getEnv("JWT_SECRET", "super-secret-streetvibe-jwt-key-2026"),
		Environment:          getEnv("ENV", "development"),
		ProductServiceURL:    getEnv("PRODUCT_SERVICE_URL", "http://product-service:8082"),
		PaymentServiceURL:    getEnv("PAYMENT_SERVICE_URL", "http://payment-service:8086"),
		InternalServiceToken: getEnv("JWT_SECRET", "super-secret-streetvibe-jwt-key-2026"),
		PaymentWindow:        paymentWindow(),
	}
}
