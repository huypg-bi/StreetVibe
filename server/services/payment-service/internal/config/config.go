package config

import "os"

type Config struct {
	Port        string
	DBHost      string
	DBPort      string
	DBUser      string
	DBPassword  string
	DBName      string
	DBSSLMode   string
	JWTSecret   string
	Environment string

	// payOS: khóa lấy ở my.payos.vn > Kênh thanh toán. Chỉ đặt trong server/.env, không commit.
	PayOSClientID    string
	PayOSAPIKey      string
	PayOSChecksumKey string
	PayOSBaseURL     string
	// URL public mà payOS gọi khi có giao dịch, vd https://xxxx.ngrok-free.app/api/v1/payments/webhook
	PayOSWebhookURL string

	// payOS bắt buộc có returnUrl/cancelUrl dù QR hiển thị ngay trên web của mình
	ReturnURL string
	CancelURL string

	CustomerServiceURL string
}

func getEnv(key, defaultVal string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return defaultVal
}

func LoadConfig() *Config {
	frontend := getEnv("FRONTEND_URL", "http://localhost:5173")
	return &Config{
		Port:        getEnv("PORT", "8086"),
		DBHost:      getEnv("DB_HOST", "localhost"),
		DBPort:      getEnv("DB_PORT", "5432"),
		DBUser:      getEnv("DB_USER", "postgres"),
		DBPassword:  getEnv("DB_PASSWORD", "postgrespassword"),
		DBName:      getEnv("DB_NAME", "payment_db"),
		DBSSLMode:   getEnv("DB_SSLMODE", "disable"),
		JWTSecret:   getEnv("JWT_SECRET", "super-secret-streetvibe-jwt-key-2026"),
		Environment: getEnv("ENV", "development"),

		PayOSClientID:    os.Getenv("PAYOS_CLIENT_ID"),
		PayOSAPIKey:      os.Getenv("PAYOS_API_KEY"),
		PayOSChecksumKey: os.Getenv("PAYOS_CHECKSUM_KEY"),
		PayOSBaseURL:     getEnv("PAYOS_BASE_URL", "https://api-merchant.payos.vn"),
		PayOSWebhookURL:  os.Getenv("PAYOS_WEBHOOK_URL"),

		ReturnURL: getEnv("PAYMENT_RETURN_URL", frontend+"/cart"),
		CancelURL: getEnv("PAYMENT_CANCEL_URL", frontend+"/cart"),

		CustomerServiceURL: getEnv("CUSTOMER_SERVICE_URL", "http://customer-service:8083"),
	}
}
