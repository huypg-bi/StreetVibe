package secureconfig

import (
	"strings"
	"testing"
)

func TestValidate(t *testing.T) {
	strong := strings.Repeat("k", 40)
	cases := []struct {
		name, env, jwt, db string
		wantErr            bool
	}{
		{"dev dùng khóa mặc định vẫn chạy", "development", devJWTSecret, devDBPassword, false},
		{"production khóa mặc định", "production", devJWTSecret, "x9!strong", true},
		{"production khóa quá ngắn", "Production", "short", "x9!strong", true},
		{"production mật khẩu DB mặc định", "production", strong, devDBPassword, true},
		{"production an toàn", "production", strong, "x9!strong", false},
		{"production không dùng DB", "production", strong, "", false},
	}
	for _, c := range cases {
		if err := Validate(c.env, c.jwt, c.db); (err != nil) != c.wantErr {
			t.Errorf("%s: err = %v", c.name, err)
		}
	}
}
