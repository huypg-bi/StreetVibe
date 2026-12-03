package models

import (
	"time"

	"github.com/google/uuid"
)

const (
	StatusPending   = "PENDING"
	StatusPaid      = "PAID"
	StatusCancelled = "CANCELLED"
)

// Payment là một lần thanh toán payOS cho đúng một đơn hàng.
type Payment struct {
	ID      uuid.UUID `gorm:"type:uuid;primary_key;default:gen_random_uuid()" json:"id"`
	OrderID uuid.UUID `gorm:"type:uuid;uniqueIndex;not null" json:"order_id"`
	UserID  uuid.UUID `gorm:"type:uuid;not null;index" json:"-"`
	// payOS chỉ nhận orderCode là số nguyên, nên không dùng được UUID của đơn
	OrderCode     int64  `gorm:"uniqueIndex;not null" json:"order_code"`
	Amount        int64  `gorm:"not null" json:"amount"`
	Description   string `gorm:"type:varchar(50)" json:"description"`
	Status        string `gorm:"type:varchar(20);not null;default:'PENDING';index" json:"status"`
	PaymentLinkID string `gorm:"type:varchar(100)" json:"-"`
	// Chuỗi VietQR để frontend tự vẽ mã QR, không dùng trang thanh toán của payOS
	QRCode        string `gorm:"type:text" json:"qr_code"`
	Bin           string `gorm:"type:varchar(20)" json:"bank_bin"`
	AccountNumber string `gorm:"type:varchar(40)" json:"account_number"`
	AccountName   string `gorm:"type:varchar(150)" json:"account_name"`
	CheckoutURL   string `gorm:"type:text" json:"-"`
	Reference     string `gorm:"type:varchar(100)" json:"reference,omitempty"`
	// Đã báo cho Customer Service biết đơn được trả tiền chưa; chưa báo được thì gửi lại
	Notified  bool       `gorm:"not null;default:false;index" json:"-"`
	ExpiresAt time.Time  `json:"expires_at"`
	PaidAt    *time.Time `json:"paid_at,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}
