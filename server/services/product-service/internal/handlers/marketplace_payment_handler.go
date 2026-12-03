package handlers

import (
	"errors"
	"log"
	"net/http"
	"strings"

	"streetvibe/product-service/internal/models"
	"streetvibe/shared/response"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// restoreStock trả hàng về kho cho một biến thể.
func restoreStock(tx *gorm.DB, variantID uuid.UUID, quantity int) error {
	var variant models.ProductVariant
	if err := tx.First(&variant, "id = ?", variantID).Error; err != nil {
		return err
	}
	if err := tx.Model(&models.ProductVariant{}).Where("id = ?", variantID).
		Update("stock_quantity", gorm.Expr("stock_quantity + ?", quantity)).Error; err != nil {
		return err
	}
	return tx.Model(&models.Product{}).Where("id = ?", variant.ProductID).
		Updates(map[string]interface{}{
			"sold_count": gorm.Expr("GREATEST(sold_count - ?, 0)", quantity),
			"stock":      gorm.Expr("stock + ?", quantity),
		}).Error
}

// InternalReleaseCheckout hoàn kho, hủy SubOrder và trả lượt voucher của đơn chưa thanh toán (hết hạn hoặc khách hủy).
// Customer Service bảo đảm mỗi đơn chỉ gọi một lần.
func (h *MarketplaceHandler) InternalReleaseCheckout(c *gin.Context) {
	if !h.requireInternal(c) {
		return
	}
	var req struct {
		OrderID     string        `json:"order_id" binding:"required,uuid"`
		VoucherCode string        `json:"voucher_code" binding:"max=50"`
		Items       []reserveItem `json:"items" binding:"required,min=1,max=100,dive"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Dữ liệu hoàn kho không hợp lệ", err.Error())
		return
	}
	err := h.db.Transaction(func(tx *gorm.DB) error {
		for _, item := range req.Items {
			if err := restoreStock(tx, uuid.MustParse(item.VariantID), item.Quantity); err != nil {
				return err
			}
		}
		if err := tx.Model(&models.SubOrder{}).
			Where("order_id = ? AND fulfillment_status = ?", req.OrderID, StatusAwaitingPayment).
			Updates(map[string]interface{}{"fulfillment_status": StatusExpired, "payout_status": "VOID"}).Error; err != nil {
			return err
		}
		if code := strings.TrimSpace(req.VoucherCode); code != "" {
			return tx.Model(&models.Voucher{}).Where("UPPER(code) = UPPER(?)", code).
				Update("used_count", gorm.Expr("GREATEST(used_count - 1, 0)")).Error
		}
		return nil
	})
	if err != nil {
		log.Printf("Hoàn kho đơn %s thất bại: %v", req.OrderID, err)
		response.InternalError(c, "Không thể hoàn kho cho đơn")
		return
	}
	response.Success(c, http.StatusOK, "Đã hoàn kho và hủy SubOrder", nil)
}

// InternalMarkPaid mở đơn cho nhà cung cấp xử lý sau khi khách đã trả tiền.
func (h *MarketplaceHandler) InternalMarkPaid(c *gin.Context) {
	if !h.requireInternal(c) {
		return
	}
	var req struct {
		OrderID string `json:"order_id" binding:"required,uuid"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Thiếu mã đơn", err.Error())
		return
	}
	result := h.db.Model(&models.SubOrder{}).
		Where("order_id = ? AND fulfillment_status = ?", req.OrderID, StatusAwaitingPayment).
		Update("fulfillment_status", "PENDING")
	if result.Error != nil {
		response.InternalError(c, "Không thể mở đơn cho nhà cung cấp")
		return
	}
	response.Success(c, http.StatusOK, "Đã chuyển SubOrder sang chờ xử lý", gin.H{"opened": result.RowsAffected})
}

// InternalConfirmReceived ghi nhận khách đã nhận hàng: các SubOrder đã giao xong và đủ điều kiện để sàn chi trả.
func (h *MarketplaceHandler) InternalConfirmReceived(c *gin.Context) {
	if !h.requireInternal(c) {
		return
	}
	var req struct {
		OrderID string `json:"order_id" binding:"required,uuid"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Thiếu mã đơn", err.Error())
		return
	}
	// Đơn chỉ gồm hàng không gắn nhà cung cấp thì không có SubOrder: khách xác nhận là hoàn tất
	var total int64
	if err := h.db.Model(&models.SubOrder{}).Where("order_id = ?", req.OrderID).Count(&total).Error; err != nil {
		response.InternalError(c, "Không thể xác nhận đã nhận hàng")
		return
	}
	if total == 0 {
		response.Success(c, http.StatusOK, "Đã xác nhận nhận hàng", gin.H{"completed": 0, "remaining": 0})
		return
	}
	var completed int64
	var remaining int64
	err := h.db.Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&models.SubOrder{}).
			Where("order_id = ? AND fulfillment_status = ?", req.OrderID, "SHIPPED").
			Updates(map[string]interface{}{"fulfillment_status": "COMPLETED", "payout_status": "ELIGIBLE"})
		if result.Error != nil {
			return result.Error
		}
		completed = result.RowsAffected
		return tx.Model(&models.SubOrder{}).
			Where("order_id = ? AND fulfillment_status NOT IN ?", req.OrderID, []string{"COMPLETED", "CANCELLED"}).
			Count(&remaining).Error
	})
	if err != nil {
		response.InternalError(c, "Không thể xác nhận đã nhận hàng")
		return
	}
	if completed == 0 {
		response.BadRequest(c, "Chưa có kiện hàng nào được giao để xác nhận", "")
		return
	}
	response.Success(c, http.StatusOK, "Đã xác nhận nhận hàng", gin.H{"completed": completed, "remaining": remaining})
}

// InternalOrderFulfillment trả tiến độ giao hàng theo từng nhà cung cấp để khách theo dõi đơn của mình.
func (h *MarketplaceHandler) InternalOrderFulfillment(c *gin.Context) {
	if !h.requireInternal(c) {
		return
	}
	var req struct {
		OrderIDs []string `json:"order_ids" binding:"required,max=200"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Danh sách đơn không hợp lệ", err.Error())
		return
	}
	var suborders []models.SubOrder
	h.db.Where("order_id IN ?", req.OrderIDs).Find(&suborders)
	names := map[uuid.UUID]string{}
	var profiles []models.SupplierProfile
	h.db.Select("id", "brand_name").Find(&profiles)
	for _, profile := range profiles {
		names[profile.ID] = profile.BrandName
	}
	type row struct {
		SupplierID        uuid.UUID `json:"supplier_id"`
		BrandName         string    `json:"brand_name"`
		FulfillmentStatus string    `json:"fulfillment_status"`
	}
	grouped := map[string][]row{}
	for _, suborder := range suborders {
		key := suborder.OrderID.String()
		grouped[key] = append(grouped[key], row{suborder.SupplierID, names[suborder.SupplierID], suborder.FulfillmentStatus})
	}
	response.Success(c, http.StatusOK, "Lấy tiến độ giao hàng thành công", gin.H{"orders": grouped})
}

// QuoteVoucher cho khách xem trước tiền giảm khi nhập mã. Chưa dùng lượt nào của voucher.
func (h *MarketplaceHandler) QuoteVoucher(c *gin.Context) {
	var req struct {
		Code  string        `json:"code" binding:"required,max=50"`
		Items []reserveItem `json:"items" binding:"required,min=1,max=100,dive"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Vui lòng nhập mã voucher và chọn sản phẩm", err.Error())
		return
	}
	var voucher models.Voucher
	if err := h.db.Where("UPPER(code) = UPPER(?) AND is_active = ?", strings.TrimSpace(req.Code), true).First(&voucher).Error; err != nil {
		response.BadRequest(c, "Mã voucher không tồn tại hoặc đã tắt", "")
		return
	}
	if voucher.MaxUses > 0 && voucher.UsedCount >= voucher.MaxUses {
		response.BadRequest(c, "Voucher đã hết lượt sử dụng", "")
		return
	}
	var subtotal, commission float64
	for _, item := range req.Items {
		var variant models.ProductVariant
		if err := h.db.First(&variant, "id = ?", item.VariantID).Error; err != nil {
			response.BadRequest(c, "Có sản phẩm không còn tồn tại", "")
			return
		}
		var product models.Product
		if err := h.db.First(&product, "id = ? AND status = ?", variant.ProductID, "APPROVED").Error; err != nil {
			response.BadRequest(c, "Có sản phẩm không còn bán", "")
			return
		}
		line := product.SalePrice * float64(item.Quantity)
		subtotal += line
		var profile models.SupplierProfile
		if err := h.db.First(&profile, "id = ?", product.SupplierID).Error; err == nil {
			commission += line * profile.CommissionRate / 100
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			response.InternalError(c, "Không thể tính voucher")
			return
		}
	}
	amount, capped := voucherDiscount(voucher.DiscountPercent, subtotal, commission)
	response.Success(c, http.StatusOK, "Voucher hợp lệ", gin.H{
		"voucher_code": voucher.Code, "voucher_percent": voucher.DiscountPercent,
		"discount_amount": amount, "discount_capped": capped, "subtotal": subtotal,
	})
}
