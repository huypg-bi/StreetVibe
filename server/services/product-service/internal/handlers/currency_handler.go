package handlers

import (
	"net/http"

	"streetvibe/product-service/internal/models"
	"streetvibe/shared/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm/clause"
)

// GetCurrency (công khai) trả tỷ giá đang dùng; chưa đặt thì trả mức mặc định.
func (h *MarketplaceHandler) GetCurrency(c *gin.Context) {
	var rate models.CurrencyRate
	found := h.db.Limit(1).Find(&rate, "id = ?", 1)
	if found.Error != nil {
		response.InternalError(c, "Không thể đọc tỷ giá")
		return
	}
	data := gin.H{"usd_rate": models.DefaultUsdRate, "updated_at": nil}
	if found.RowsAffected > 0 {
		data = gin.H{"usd_rate": rate.UsdRate, "updated_at": rate.UpdatedAt}
	}
	response.Success(c, http.StatusOK, "Tỷ giá hiện tại", data)
}

// UpdateCurrency (Admin) đổi tỷ giá. Giới hạn khoảng để gõ nhầm "26" không làm sai giá USD cả nghìn lần.
func (h *MarketplaceHandler) UpdateCurrency(c *gin.Context) {
	if !requireRole(c, "admin") {
		return
	}
	var req struct {
		UsdRate int64 `json:"usd_rate" binding:"required,min=10000,max=100000"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Tỷ giá phải là số nguyên từ 10.000 đến 100.000₫ cho 1 USD", err.Error())
		return
	}
	rate := models.CurrencyRate{ID: 1, UsdRate: req.UsdRate, UpdatedBy: c.GetHeader("X-User-Email")}
	if err := h.db.Clauses(clause.OnConflict{UpdateAll: true}).Create(&rate).Error; err != nil {
		response.InternalError(c, "Không thể lưu tỷ giá")
		return
	}
	response.Success(c, http.StatusOK, "Đã cập nhật tỷ giá", gin.H{"usd_rate": rate.UsdRate, "updated_at": rate.UpdatedAt})
}
