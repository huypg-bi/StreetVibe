package handlers

import (
	"errors"
	"net/http"
	"time"

	"streetvibe/product-service/internal/models"
	"streetvibe/shared/response"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (h *MarketplaceHandler) AdminListProducts(c *gin.Context) {
	if !requireRole(c, "admin") {
		return
	}
	var products []models.Product
	query := h.db.
		Preload("Category").
		Preload("Sport").
		Preload("Supplier").
		Preload("Colors").
		Preload("Variants.Color").
		Preload("Variants.Size").
		Order("created_at desc")
	if status := c.Query("status"); status != "" {
		query = query.Where("status = ?", status)
	}
	if supplierID := c.Query("supplier_id"); supplierID != "" {
		query = query.Where("supplier_id = ?", supplierID)
	}
	query.Find(&products)
	response.Success(c, http.StatusOK, "Lấy danh sách kiểm duyệt thành công", gin.H{"items": products})
}

func (h *MarketplaceHandler) AdminInventory(c *gin.Context) {
	if !requireRole(c, "admin") {
		return
	}
	var products []models.Product
	query := h.db.
		Preload("Category").
		Preload("Sport").
		Preload("Supplier").
		Preload("Variants.Color").
		Preload("Variants.Size").
		Order("created_at desc")
	if supplierID := c.Query("supplier_id"); supplierID != "" {
		query = query.Where("supplier_id = ?", supplierID)
	}
	if search := c.Query("search"); search != "" {
		query = query.Where("name ILIKE ? OR brand ILIKE ?", "%"+search+"%", "%"+search+"%")
	}
	query.Find(&products)

	var totalStock, totalSold int
	for _, p := range products {
		totalStock += p.Stock
		totalSold += p.SoldCount
	}

	response.Success(c, http.StatusOK, "Lấy dữ liệu kho hàng thành công", gin.H{
		"items": products,
		"summary": gin.H{
			"total_products": len(products),
			"total_stock":    totalStock,
			"total_sold":     totalSold,
		},
	})
}

// AdminPayoutOverview cho admin thấy mỗi supplier đang chờ chi bao nhiêu, kèm thông tin ngân hàng để chuyển khoản.
func (h *MarketplaceHandler) AdminPayoutOverview(c *gin.Context) {
	if !requireRole(c, "admin") {
		return
	}
	type supplierRow struct {
		SupplierID       uuid.UUID `json:"supplier_id"`
		BrandName        string    `json:"brand_name"`
		BankAccountInfo  string    `json:"bank_account_info"`
		EligibleCount    int64     `json:"eligible_count"`
		EligibleSubtotal float64   `json:"eligible_subtotal"`
		CommissionAmount float64   `json:"commission_amount"`
		PayoutAmount     float64   `json:"payout_amount"`
	}
	var rows []supplierRow
	h.db.Model(&models.SubOrder{}).
		Select(`supplier_id, COUNT(*) AS eligible_count, COALESCE(SUM(subtotal), 0) AS eligible_subtotal,
			COALESCE(SUM(commission_amount), 0) AS commission_amount, COALESCE(SUM(net_payout), 0) AS payout_amount`).
		Where("payout_status = ?", "ELIGIBLE").Group("supplier_id").Scan(&rows)
	if rows == nil {
		// Danh sách rỗng phải là [] chứ không phải null, nếu không giao diện sẽ lỗi trang trắng
		rows = []supplierRow{}
	}
	var profiles []models.SupplierProfile
	h.db.Find(&profiles)
	byID := map[uuid.UUID]models.SupplierProfile{}
	for _, profile := range profiles {
		byID[profile.ID] = profile
	}
	var totalPayout, totalCommission float64
	for i := range rows {
		rows[i].BrandName = byID[rows[i].SupplierID].BrandName
		rows[i].BankAccountInfo = byID[rows[i].SupplierID].BankAccountInfo
		totalPayout += rows[i].PayoutAmount
		totalCommission += rows[i].CommissionAmount
	}
	var payouts []models.Payout
	h.db.Order("created_at desc").Limit(100).Find(&payouts)
	type payoutRow struct {
		models.Payout
		BrandName       string `json:"brand_name"`
		BankAccountInfo string `json:"bank_account_info"`
	}
	history := make([]payoutRow, 0, len(payouts))
	for _, payout := range payouts {
		history = append(history, payoutRow{payout, byID[payout.SupplierID].BrandName, byID[payout.SupplierID].BankAccountInfo})
	}
	var pendingAmount float64
	h.db.Model(&models.Payout{}).Where("status = ?", "PENDING").Select("COALESCE(SUM(amount), 0)").Scan(&pendingAmount)
	response.Success(c, http.StatusOK, "Lấy dữ liệu chi trả thành công", gin.H{
		"suppliers": rows, "payouts": history,
		"summary": gin.H{
			"awaiting_payout":     totalPayout,
			"commission_to_keep":  totalCommission,
			"payouts_in_progress": pendingAmount,
		},
	})
}

// AdminCreatePayout gom các SubOrder đã được khách xác nhận nhận hàng của một supplier thành một đợt chi trả.
// Phần chi cho supplier là net_payout, phí sàn được giữ lại.
func (h *MarketplaceHandler) AdminCreatePayout(c *gin.Context) {
	if !requireRole(c, "admin") {
		return
	}
	var req struct {
		SupplierID      string `json:"supplier_id" binding:"required"`
		Status          string `json:"status"`
		TransactionNote string `json:"transaction_note"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Dữ liệu đối soát không hợp lệ", err.Error())
		return
	}
	supplierID, err := uuid.Parse(req.SupplierID)
	if err != nil {
		response.BadRequest(c, "Supplier ID không hợp lệ", "")
		return
	}
	var payout models.Payout
	err = h.db.Transaction(func(tx *gorm.DB) error {
		var suborders []models.SubOrder
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("supplier_id = ? AND payout_status = ?", supplierID, "ELIGIBLE").Find(&suborders).Error; err != nil {
			return err
		}
		if len(suborders) == 0 {
			return errNothingToPay
		}
		var amount float64
		ids := make([]uuid.UUID, 0, len(suborders))
		for _, suborder := range suborders {
			amount += suborder.NetPayout
			ids = append(ids, suborder.ID)
		}
		payout = models.Payout{SupplierID: supplierID, Amount: amount, Status: "PENDING", TransactionNote: req.TransactionNote}
		subStatus := "IN_PAYOUT"
		if req.Status == "PAID" {
			payout.Status = "PAID"
			now := time.Now()
			payout.PaidAt = &now
			subStatus = "PAID"
		}
		if err := tx.Create(&payout).Error; err != nil {
			return err
		}
		return tx.Model(&models.SubOrder{}).Where("id IN ?", ids).
			Updates(map[string]interface{}{"payout_status": subStatus, "payout_id": payout.ID}).Error
	})
	if errors.Is(err, errNothingToPay) {
		response.BadRequest(c, "Supplier này chưa có đơn nào đủ điều kiện chi trả", "")
		return
	}
	if err != nil {
		response.InternalError(c, "Không thể tạo đợt đối soát")
		return
	}
	response.Success(c, http.StatusCreated, "Tạo đợt đối soát thành công", payout)
}

var errNothingToPay = errors.New("không có SubOrder đủ điều kiện chi trả")

// AdminMarkPayoutPaid xác nhận admin đã chuyển khoản cho supplier.
func (h *MarketplaceHandler) AdminMarkPayoutPaid(c *gin.Context) {
	if !requireRole(c, "admin") {
		return
	}
	var payout models.Payout
	if err := h.db.First(&payout, "id = ?", c.Param("id")).Error; err != nil {
		response.NotFound(c, "Không tìm thấy đợt đối soát")
		return
	}
	if payout.Status == "PAID" {
		response.BadRequest(c, "Đợt đối soát này đã được thanh toán", "")
		return
	}
	var req struct {
		TransactionNote string `json:"transaction_note"`
	}
	c.ShouldBindJSON(&req)
	err := h.db.Transaction(func(tx *gorm.DB) error {
		payout.Status = "PAID"
		if req.TransactionNote != "" {
			payout.TransactionNote = req.TransactionNote
		}
		now := time.Now()
		payout.PaidAt = &now
		if err := tx.Save(&payout).Error; err != nil {
			return err
		}
		return tx.Model(&models.SubOrder{}).Where("payout_id = ?", payout.ID).Update("payout_status", "PAID").Error
	})
	if err != nil {
		response.InternalError(c, "Không thể cập nhật đợt đối soát")
		return
	}
	response.Success(c, http.StatusOK, "Đánh dấu đã thanh toán đối soát", payout)
}

func (h *MarketplaceHandler) AdminDashboard(c *gin.Context) {
	if !requireRole(c, "admin") {
		return
	}
	var pendingSuppliers, pendingProducts, reviewProducts, suborders int64
	h.db.Model(&models.SupplierProfile{}).Where("status = 'PENDING'").Count(&pendingSuppliers)
	h.db.Model(&models.Product{}).Where("status = 'PENDING'").Count(&pendingProducts)
	h.db.Model(&models.Product{}).Where("status = ?", models.StatusNeedsReview).Count(&reviewProducts)
	h.db.Model(&models.SubOrder{}).Where("fulfillment_status = 'PENDING'").Count(&suborders)
	response.Success(c, http.StatusOK, "Lấy tổng quan admin thành công", gin.H{
		"pending_suppliers": pendingSuppliers,
		"pending_products":  pendingProducts,
		"review_products":   reviewProducts,
		"pending_suborders": suborders,
	})
}
