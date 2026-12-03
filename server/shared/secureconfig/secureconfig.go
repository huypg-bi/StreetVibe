// Package secureconfig chặn service khởi động ở production khi còn dùng khóa mặc định của môi trường dev.
package secureconfig

import (
	"errors"
	"log"
	"strings"
)

const (
	devJWTSecret  = "super-secret-streetvibe-jwt-key-2026"
	devDBPassword = "postgrespassword"
	minSecretLen  = 32
)

// Validate chỉ siết khi environment là "production"; môi trường dev chạy như cũ.
// Service không dùng database truyền dbPassword rỗng.
func Validate(environment, jwtSecret, dbPassword string) error {
	if !strings.EqualFold(strings.TrimSpace(environment), "production") {
		return nil
	}
	if jwtSecret == devJWTSecret || len(jwtSecret) < minSecretLen {
		return errors.New("JWT_SECRET phải là chuỗi ngẫu nhiên riêng, dài ít nhất 32 ký tự")
	}
	if dbPassword == devDBPassword {
		return errors.New("DB_PASSWORD không được dùng mật khẩu mặc định")
	}
	return nil
}

// MustBeSafe dừng service ngay lúc khởi động nếu cấu hình production không an toàn.
func MustBeSafe(environment, jwtSecret, dbPassword string) {
	if err := Validate(environment, jwtSecret, dbPassword); err != nil {
		log.Fatalf("Cấu hình production không an toàn: %v", err)
	}
}
