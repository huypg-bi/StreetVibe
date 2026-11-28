package models

import "time"

// DefaultUsdRate dùng khi Admin chưa đặt tỷ giá.
const DefaultUsdRate = 26000

// CurrencyRate là tỷ giá để hiển thị giá bằng USD, chỉ có một dòng (ID = 1).
// Giá sản phẩm và thanh toán vẫn lưu bằng VND.
type CurrencyRate struct {
	ID        uint      `gorm:"primaryKey" json:"-"`
	UsdRate   int64     `gorm:"not null" json:"usd_rate"` // số VND cho 1 USD
	UpdatedBy string    `gorm:"type:varchar(200)" json:"-"`
	UpdatedAt time.Time `json:"updated_at"`
}
