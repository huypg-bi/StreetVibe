package handlers

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math/rand"
	"net/http"
	"sync"
	"time"

	"streetvibe/payment-service/internal/config"
	"streetvibe/payment-service/internal/models"
	"streetvibe/payment-service/internal/payos"
	"streetvibe/shared/internalauth"
	"streetvibe/shared/response"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type PaymentHandler struct {
	db     *gorm.DB
	cfg    *config.Config
	payos  *payos.Client
	http   *http.Client
	checks sync.Map // payment id -> lần tra cứu payOS gần nhất, để không gọi dồn dập
}

func NewPaymentHandler(db *gorm.DB, cfg *config.Config, client *payos.Client) *PaymentHandler {
	return &PaymentHandler{db: db, cfg: cfg, payos: client, http: &http.Client{Timeout: 10 * time.Second}}
}

func (h *PaymentHandler) requireInternal(c *gin.Context) bool {
	if internalauth.Valid(c.Request, h.cfg.JWTSecret) {
		return true
	}
	response.Forbidden(c, "Yêu cầu nội bộ không hợp lệ")
	return false
}

// view là thứ khách được thấy: đủ để vẽ QR và đối chiếu, không có khóa hay link của payOS.
func view(p models.Payment) gin.H {
	return gin.H{
		"order_id": p.OrderID, "status": p.Status, "amount": p.Amount, "description": p.Description,
		"qr_code": p.QRCode, "bank_bin": p.Bin, "account_number": p.AccountNumber, "account_name": p.AccountName,
		"expires_at": p.ExpiresAt, "paid_at": p.PaidAt, "expired": p.Status == models.StatusPending && time.Now().After(p.ExpiresAt),
	}
}

// CreateInternal tạo link payOS cho một đơn; chỉ Customer Service gọi, số tiền do server quyết định.
func (h *PaymentHandler) CreateInternal(c *gin.Context) {
	if !h.requireInternal(c) {
		return
	}
	var req struct {
		OrderID   string    `json:"order_id" binding:"required,uuid"`
		UserID    string    `json:"user_id" binding:"required,uuid"`
		Amount    int64     `json:"amount" binding:"required,min=1"`
		ExpiresAt time.Time `json:"expires_at" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Dữ liệu thanh toán không hợp lệ", err.Error())
		return
	}
	orderID, userID := uuid.MustParse(req.OrderID), uuid.MustParse(req.UserID)

	var existing models.Payment
	if err := h.db.First(&existing, "order_id = ?", orderID).Error; err == nil {
		response.Success(c, http.StatusOK, "Đơn đã có mã thanh toán", view(existing))
		return
	}
	if !h.payos.Configured() {
		response.Error(c, http.StatusServiceUnavailable, "PAYMENT_NOT_CONFIGURED", payos.ErrNotConfigured.Error())
		return
	}

	orderCode := time.Now().UnixMilli()*1000 + rand.Int63n(1000)
	description := fmt.Sprintf("SV%d", orderCode)
	link, err := h.payos.CreateLink(payos.CreateInput{
		OrderCode: orderCode, Amount: req.Amount, Description: description,
		Items:     []payos.Item{{Name: "Don hang StreetVibe", Quantity: 1, Price: req.Amount}},
		ReturnURL: h.cfg.ReturnURL, CancelURL: h.cfg.CancelURL, ExpiredAt: req.ExpiresAt.Unix(),
	})
	if err != nil {
		log.Printf("Tạo link payOS cho đơn %s thất bại: %v", orderID, err)
		response.Error(c, http.StatusBadGateway, "PAYOS_ERROR", "Không tạo được mã thanh toán, vui lòng thử lại")
		return
	}
	payment := models.Payment{
		OrderID: orderID, UserID: userID, OrderCode: orderCode, Amount: req.Amount, Description: link.Description,
		Status: models.StatusPending, PaymentLinkID: link.PaymentLinkID, QRCode: link.QRCode,
		Bin: link.Bin, AccountNumber: link.AccountNumber, AccountName: link.AccountName,
		CheckoutURL: link.CheckoutURL, ExpiresAt: req.ExpiresAt,
	}
	if payment.Description == "" {
		payment.Description = description
	}
	if err := h.db.Create(&payment).Error; err != nil {
		log.Printf("Lưu thanh toán đơn %s thất bại: %v", orderID, err)
		_ = h.payos.Cancel(orderCode, "Không lưu được thanh toán")
		response.InternalError(c, "Không lưu được thanh toán")
		return
	}
	response.Success(c, http.StatusCreated, "Đã tạo mã thanh toán", view(payment))
}

// GetByOrder cho khách xem mã QR và trạng thái; khi đang chờ thì đối chiếu thẳng với payOS,
// nên đơn vẫn được ghi nhận dù webhook đến muộn hoặc chưa cấu hình được.
func (h *PaymentHandler) GetByOrder(c *gin.Context) {
	userID, err := uuid.Parse(c.GetHeader("X-User-Id"))
	if err != nil {
		response.Unauthorized(c, "Vui lòng đăng nhập")
		return
	}
	var payment models.Payment
	if err := h.db.First(&payment, "order_id = ? AND user_id = ?", c.Param("orderId"), userID).Error; err != nil {
		response.NotFound(c, "Không tìm thấy thanh toán của đơn này")
		return
	}
	if payment.Status == models.StatusPending && h.payos.Configured() && h.shouldCheck(payment.ID) {
		if info, err := h.payos.GetInfo(payment.OrderCode); err == nil && info.Status == "PAID" {
			h.markPaid(&payment, info.Reference(), nil)
		} else if err != nil {
			log.Printf("Tra cứu payOS đơn %s: %v", payment.OrderID, err)
		}
	}
	response.Success(c, http.StatusOK, "Lấy thanh toán thành công", view(payment))
}

func (h *PaymentHandler) shouldCheck(id uuid.UUID) bool {
	now := time.Now()
	if last, ok := h.checks.Load(id); ok && now.Sub(last.(time.Time)) < 3*time.Second {
		return false
	}
	h.checks.Store(id, now)
	return true
}

// CancelInternal hủy link của đơn hết hạn hoặc bị khách hủy. Trước khi hủy luôn hỏi payOS:
// nếu khách đã trả sát giờ thì ghi nhận là đã trả thay vì hủy.
func (h *PaymentHandler) CancelInternal(c *gin.Context) {
	if !h.requireInternal(c) {
		return
	}
	var payment models.Payment
	if err := h.db.First(&payment, "order_id = ?", c.Param("orderId")).Error; err != nil {
		response.Success(c, http.StatusOK, "Đơn chưa có thanh toán", gin.H{"status": "NONE"})
		return
	}
	status, err := h.settle(&payment)
	if err != nil {
		log.Printf("Hủy thanh toán đơn %s: %v", payment.OrderID, err)
		response.Error(c, http.StatusBadGateway, "PAYOS_ERROR", "Chưa xác nhận được trạng thái với payOS")
		return
	}
	response.Success(c, http.StatusOK, "Đã xử lý thanh toán", gin.H{"status": status})
}

func (h *PaymentHandler) settle(p *models.Payment) (string, error) {
	switch p.Status {
	case models.StatusPaid:
		h.ensureNotified(p)
		return models.StatusPaid, nil
	case models.StatusCancelled:
		return models.StatusCancelled, nil
	}
	info, err := h.payos.GetInfo(p.OrderCode)
	if err != nil {
		return "", err
	}
	switch info.Status {
	case "PAID":
		h.markPaid(p, info.Reference(), nil)
		return models.StatusPaid, nil
	case "CANCELLED", "EXPIRED", "FAILED":
	default:
		if err := h.payos.Cancel(p.OrderCode, "Đơn hết hạn hoặc khách hủy"); err != nil {
			// Có thể khách vừa trả đúng lúc hủy: hỏi lại trước khi kết luận
			again, getErr := h.payos.GetInfo(p.OrderCode)
			if getErr == nil && again.Status == "PAID" {
				h.markPaid(p, again.Reference(), nil)
				return models.StatusPaid, nil
			}
			return "", err
		}
	}
	h.db.Model(p).Where("status = ?", models.StatusPending).Update("status", models.StatusCancelled)
	p.Status = models.StatusCancelled
	return models.StatusCancelled, nil
}

// Webhook nhận thông báo giao dịch từ payOS. Luôn trả 200 (payOS gọi thử khi đăng ký URL),
// nhưng chỉ xử lý khi chữ ký đúng và số tiền khớp đơn.
func (h *PaymentHandler) Webhook(c *gin.Context) {
	ack := func() { c.JSON(http.StatusOK, gin.H{"success": true}) }
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, 1<<20))
	if err != nil || !h.payos.Configured() {
		ack()
		return
	}
	data, err := h.payos.VerifyWebhook(body)
	if err != nil {
		log.Printf("Bỏ qua webhook payOS: %v", err)
		ack()
		return
	}
	var payment models.Payment
	if err := h.db.First(&payment, "order_code = ?", data.OrderCode).Error; err != nil {
		log.Printf("Webhook payOS cho orderCode %d không có trong hệ thống", data.OrderCode)
		ack()
		return
	}
	if data.Amount != payment.Amount {
		log.Printf("CẢNH BÁO: webhook đơn %s nhận %d nhưng cần %d, không ghi nhận", payment.OrderID, data.Amount, payment.Amount)
		ack()
		return
	}
	h.markPaid(&payment, data.Reference, nil)
	ack()
}

// markPaid ghi nhận đã trả tiền đúng một lần rồi báo cho Customer Service.
func (h *PaymentHandler) markPaid(p *models.Payment, reference string, at *time.Time) {
	paidAt := time.Now()
	if at != nil {
		paidAt = *at
	}
	result := h.db.Model(&models.Payment{}).Where("id = ? AND status <> ?", p.ID, models.StatusPaid).
		Updates(map[string]interface{}{"status": models.StatusPaid, "paid_at": paidAt, "reference": reference})
	if result.Error != nil {
		log.Printf("Không lưu được trạng thái đã trả của đơn %s: %v", p.OrderID, result.Error)
		return
	}
	if result.RowsAffected > 0 {
		log.Printf("Đơn %s đã thanh toán %d VND (ref %s)", p.OrderID, p.Amount, reference)
	}
	p.Status, p.PaidAt, p.Reference = models.StatusPaid, &paidAt, reference
	h.ensureNotified(p)
}

func (h *PaymentHandler) ensureNotified(p *models.Payment) {
	var current models.Payment
	if err := h.db.First(&current, "id = ?", p.ID).Error; err != nil || current.Notified {
		return
	}
	if err := h.notifyCustomer(current); err != nil {
		log.Printf("Chưa báo được đơn %s đã trả tiền, sẽ thử lại: %v", p.OrderID, err)
		return
	}
	h.db.Model(&models.Payment{}).Where("id = ?", p.ID).Update("notified", true)
}

func (h *PaymentHandler) notifyCustomer(p models.Payment) error {
	paidAt := time.Now()
	if p.PaidAt != nil {
		paidAt = *p.PaidAt
	}
	payload, _ := json.Marshal(map[string]interface{}{"amount": p.Amount, "reference": p.Reference, "paid_at": paidAt})
	req, err := http.NewRequest(http.MethodPost,
		fmt.Sprintf("%s/api/v1/orders/internal/%s/paid", h.cfg.CustomerServiceURL, p.OrderID), bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	internalauth.Set(req, h.cfg.JWTSecret)
	res, err := h.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	// Đơn không còn tồn tại thì có gửi lại cũng vô ích
	if res.StatusCode == http.StatusNotFound {
		return nil
	}
	if res.StatusCode >= 300 {
		return errors.New(res.Status)
	}
	return nil
}

// RetryNotifications gửi lại thông báo cho các đơn đã trả tiền mà Customer Service chưa nhận được.
func (h *PaymentHandler) RetryNotifications(interval time.Duration) {
	for range time.Tick(interval) {
		var pending []models.Payment
		h.db.Where("status = ? AND notified = ?", models.StatusPaid, false).Limit(50).Find(&pending)
		for i := range pending {
			h.ensureNotified(&pending[i])
		}
	}
}

// RegisterWebhook đăng ký URL webhook với payOS lúc khởi động (nếu đã đặt PAYOS_WEBHOOK_URL).
func (h *PaymentHandler) RegisterWebhook() {
	if h.cfg.PayOSWebhookURL == "" || !h.payos.Configured() {
		log.Println("Chưa đặt PAYOS_WEBHOOK_URL hoặc khóa payOS: bỏ qua đăng ký webhook (vẫn đối chiếu trạng thái khi khách xem QR)")
		return
	}
	var err error
	// Lúc mới deploy, địa chỉ public có thể chưa trỏ tới bản mới: thử lại đủ lâu (khoảng 4 phút)
	for attempt := 1; attempt <= 10; attempt++ {
		if err = h.payos.ConfirmWebhook(h.cfg.PayOSWebhookURL); err == nil {
			log.Printf("Đã đăng ký webhook payOS: %s", h.cfg.PayOSWebhookURL)
			return
		}
		time.Sleep(time.Duration(min(attempt*5, 30)) * time.Second)
	}
	log.Printf("Đăng ký webhook payOS thất bại (kiểm tra tunnel còn chạy và URL truy cập được): %v", err)
}
