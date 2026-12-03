package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Order struct {
	ID          uuid.UUID `gorm:"type:uuid;primary_key;default:gen_random_uuid()" json:"id"`
	UserID      uuid.UUID `gorm:"type:uuid;not null;index" json:"user_id"`
	TotalAmount float64   `gorm:"type:decimal(12,2);not null" json:"total_amount"`
	// Voucher do sàn chịu: giảm tiền khách trả, không làm giảm phần supplier nhận
	VoucherCode    string  `gorm:"type:varchar(50)" json:"voucher_code,omitempty"`
	DiscountAmount float64 `gorm:"type:decimal(12,2);not null;default:0" json:"discount_amount"`
	// Số tiền khách thực trả qua payOS = TotalAmount - DiscountAmount
	PayableAmount float64 `gorm:"type:decimal(12,2);not null;default:0" json:"payable_amount"`
	// UNPAID, PAID, EXPIRED, CANCELLED, REFUND_REQUIRED (tiền về nhưng đơn không còn hiệu lực, admin hoàn tay)
	PaymentStatus string `gorm:"type:varchar(20);not null;default:'UNPAID';index" json:"payment_status"`
	// PENDING (chờ trả tiền), PROCESSING (đã trả, đang xử lý/giao), COMPLETED (khách đã nhận), CANCELLED
	Status           string      `gorm:"type:varchar(20);not null;default:'PENDING';index" json:"status"`
	PaymentExpiresAt *time.Time  `gorm:"index" json:"payment_expires_at,omitempty"`
	PaidAt           *time.Time  `json:"paid_at,omitempty"`
	PaymentRef       string      `gorm:"type:varchar(100)" json:"payment_ref,omitempty"`
	ShippingAddress  string      `gorm:"type:text" json:"shipping_address"`
	OrderItems       []OrderItem `gorm:"foreignKey:OrderID" json:"items,omitempty"`
	// Tiến độ giao hàng theo từng supplier, lấy từ Product Service khi xem đơn
	Suppliers []OrderSupplier `gorm:"-" json:"suppliers,omitempty"`
	CreatedAt time.Time       `json:"created_at"`
	UpdatedAt time.Time       `json:"updated_at"`
	DeletedAt gorm.DeletedAt  `gorm:"index" json:"-"`
}

type OrderItem struct {
	ID          uuid.UUID `gorm:"type:uuid;primary_key;default:gen_random_uuid()" json:"id"`
	OrderID     uuid.UUID `gorm:"type:uuid;not null;index" json:"order_id"`
	ProductID   uuid.UUID `gorm:"type:uuid;not null" json:"product_id"`
	SupplierID  uuid.UUID `gorm:"type:uuid;not null;index" json:"supplier_id"`
	VariantID   uuid.UUID `gorm:"type:uuid;index" json:"variant_id"`
	ProductName string    `gorm:"type:varchar(200);not null" json:"product_name"`
	SKU         string    `gorm:"type:varchar(100)" json:"sku"`
	ColorName   string    `gorm:"type:varchar(80)" json:"color_name"`
	SizeName    string    `gorm:"type:varchar(40)" json:"size_name"`
	Quantity    int       `gorm:"not null" json:"quantity"`
	UnitPrice   float64   `gorm:"type:decimal(12,2);not null" json:"unit_price"`
	Subtotal    float64   `gorm:"type:decimal(12,2);not null" json:"subtotal"`
	CreatedAt   time.Time `json:"created_at"`
}

// OrderSupplier là tiến độ giao hàng của phần hàng thuộc một supplier trong đơn.
type OrderSupplier struct {
	SupplierID        uuid.UUID `json:"supplier_id"`
	BrandName         string    `json:"brand_name"`
	FulfillmentStatus string    `json:"fulfillment_status"`
}
