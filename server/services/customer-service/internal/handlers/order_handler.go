package handlers

import (
	"bytes"
	"encoding/json"
	"errors"
	"log"
	"math"
	"net/http"
	"strings"
	"time"

	"streetvibe/customer-service/internal/models"
	"streetvibe/shared/internalauth"
	"streetvibe/shared/response"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

var errPendingOrder = errors.New("khách đang có đơn chờ thanh toán")

type OrderHandler struct {
	db                *gorm.DB
	productServiceURL string
	paymentServiceURL string
	jwtSecret         string
	paymentWindow     time.Duration // thời gian giữ hàng và mã QR của đơn chưa thanh toán
	http              *http.Client
}

func NewOrderHandler(db *gorm.DB, productServiceURL, paymentServiceURL, jwtSecret string, paymentWindow time.Duration) *OrderHandler {
	return &OrderHandler{
		db: db, productServiceURL: productServiceURL, paymentServiceURL: paymentServiceURL,
		jwtSecret: jwtSecret, paymentWindow: paymentWindow,
		http: &http.Client{Timeout: 15 * time.Second},
	}
}

// checkoutItem chỉ gồm lựa chọn của khách. Giá, tên và nhà cung cấp do Product Service xác nhận.
type checkoutItem struct {
	VariantID string `json:"variant_id" binding:"required,uuid"`
	Quantity  int    `json:"quantity" binding:"required,min=1,max=1000"`
}

type reservedItem struct {
	ProductID   string  `json:"product_id"`
	SupplierID  string  `json:"supplier_id"`
	VariantID   string  `json:"variant_id"`
	ProductName string  `json:"product_name"`
	SKU         string  `json:"sku"`
	ColorName   string  `json:"color_name"`
	SizeName    string  `json:"size_name"`
	Quantity    int     `json:"quantity"`
	UnitPrice   float64 `json:"unit_price"`
}

// callResult là phản hồi của một service khác. status khác 0 và message khác rỗng khi gọi thất bại.
type callResult struct {
	status  int
	message string
	data    json.RawMessage
}

// call gửi JSON sang service khác và đọc khung {data, error.message} chung của hệ thống.
func (h *OrderHandler) call(method, url string, payload interface{}, sign func(*http.Request)) callResult {
	var body *bytes.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return callResult{status: http.StatusBadGateway, message: "Không gửi được yêu cầu"}
		}
		body = bytes.NewReader(raw)
	} else {
		body = bytes.NewReader(nil)
	}
	req, err := http.NewRequest(method, url, body)
	if err != nil {
		return callResult{status: http.StatusBadGateway, message: "Không gửi được yêu cầu"}
	}
	req.Header.Set("Content-Type", "application/json")
	sign(req)
	res, err := h.http.Do(req)
	if err != nil {
		return callResult{status: http.StatusBadGateway, message: "Không kết nối được dịch vụ liên quan"}
	}
	defer res.Body.Close()
	var envelope struct {
		Data  json.RawMessage `json:"data"`
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	decodeErr := json.NewDecoder(res.Body).Decode(&envelope)
	if res.StatusCode >= 400 {
		message := envelope.Error.Message
		if message == "" || decodeErr != nil {
			message = "Dịch vụ liên quan trả lỗi"
		}
		return callResult{status: res.StatusCode, message: message}
	}
	if decodeErr != nil {
		return callResult{status: http.StatusBadGateway, message: "Dịch vụ liên quan trả dữ liệu không đọc được"}
	}
	return callResult{data: envelope.Data}
}

func (h *OrderHandler) callProduct(path string, payload interface{}) callResult {
	return h.call(http.MethodPost, h.productServiceURL+"/api/v1/marketplace/internal/"+path, payload,
		func(r *http.Request) { internalauth.Set(r, h.jwtSecret) })
}

func (h *OrderHandler) callPayment(method, path string, payload interface{}) callResult {
	return h.call(method, h.paymentServiceURL+"/api/v1/payments/internal/"+path, payload,
		func(r *http.Request) { internalauth.Set(r, h.jwtSecret) })
}

// reserve giữ kho ở Product Service và nhận lại dòng hàng cùng tiền voucher.
func (h *OrderHandler) reserve(orderID uuid.UUID, voucherCode string, items []checkoutItem) (reserved []reservedItem, discount float64, appliedCode string, failure callResult) {
	result := h.callProduct("checkout", map[string]interface{}{
		"order_id": orderID.String(), "voucher_code": voucherCode, "items": items,
	})
	if result.status != 0 {
		return nil, 0, "", result
	}
	var data struct {
		Items          []reservedItem `json:"items"`
		DiscountAmount float64        `json:"discount_amount"`
		VoucherCode    string         `json:"voucher_code"`
	}
	if err := json.Unmarshal(result.data, &data); err != nil || len(data.Items) != len(items) {
		return nil, 0, "", callResult{status: http.StatusBadGateway, message: "Không thể đồng bộ tồn kho và SubOrder"}
	}
	return data.Items, data.DiscountAmount, data.VoucherCode, callResult{}
}

// release hoàn kho, hủy SubOrder và trả lượt voucher của một đơn chưa thanh toán.
func (h *OrderHandler) release(order models.Order) {
	items := make([]checkoutItem, 0, len(order.OrderItems))
	for _, item := range order.OrderItems {
		items = append(items, checkoutItem{VariantID: item.VariantID.String(), Quantity: item.Quantity})
	}
	if len(items) == 0 {
		return
	}
	result := h.callProduct("release", map[string]interface{}{
		"order_id": order.ID.String(), "voucher_code": order.VoucherCode, "items": items,
	})
	if result.status != 0 {
		// Ghi lại để đối soát: đơn đã hủy nhưng kho chưa được hoàn
		log.Printf("CẦN ĐỐI SOÁT: đơn %s đã hủy nhưng hoàn kho thất bại: %s", order.ID, result.message)
	}
}

// closeUnpaid chuyển đơn chưa thanh toán sang trạng thái kết thúc rồi hoàn kho. Điều kiện nằm trong câu
// UPDATE nên mỗi đơn chỉ được hoàn kho đúng một lần, kể cả khi sweeper và khách cùng hủy.
func (h *OrderHandler) closeUnpaid(orderID uuid.UUID, paymentStatus string) {
	result := h.db.Model(&models.Order{}).Where("id = ? AND payment_status = ?", orderID, "UNPAID").
		Updates(map[string]interface{}{"payment_status": paymentStatus, "status": "CANCELLED"})
	if result.Error != nil || result.RowsAffected == 0 {
		return
	}
	var order models.Order
	if err := h.db.Preload("OrderItems").First(&order, "id = ?", orderID).Error; err != nil {
		log.Printf("CẦN ĐỐI SOÁT: không đọc lại được đơn %s để hoàn kho: %v", orderID, err)
		return
	}
	h.release(order)
}

// cancelUnpaid hủy thanh toán payOS rồi đóng đơn. Payment Service hỏi lại payOS trước khi hủy,
// nên khách trả tiền sát giờ vẫn được tính là đã trả. Trả về true nếu đơn thực ra đã được trả.
func (h *OrderHandler) cancelUnpaid(orderID uuid.UUID, paymentStatus string) (paid bool, err error) {
	result := h.callPayment(http.MethodPost, orderID.String()+"/cancel", map[string]string{})
	if result.status != 0 {
		return false, errors.New(result.message)
	}
	var data struct {
		Status string `json:"status"`
	}
	_ = json.Unmarshal(result.data, &data)
	if data.Status == "PAID" {
		return true, nil
	}
	h.closeUnpaid(orderID, paymentStatus)
	return false, nil
}

func (h *OrderHandler) Checkout(c *gin.Context) {
	userID, err := uuid.Parse(c.GetString("user_id"))
	if err != nil {
		response.Unauthorized(c, "Thiếu định danh khách hàng")
		return
	}
	var req struct {
		ShippingAddress string         `json:"shipping_address" binding:"max=500"`
		VoucherCode     string         `json:"voucher_code" binding:"max=50"`
		Items           []checkoutItem `json:"items" binding:"required,min=1,max=100,dive"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Dữ liệu thanh toán không hợp lệ", err.Error())
		return
	}

	// Mỗi khách chỉ giữ một đơn chờ thanh toán: tránh giữ hàng của người khác bằng nhiều đơn bỏ dở
	// Khóa theo khách trong giao dịch: hai yêu cầu đặt hàng cùng lúc phải xếp hàng, không cùng lọt qua bước kiểm tra
	expiresAt := time.Now().Add(h.paymentWindow)
	order := models.Order{
		UserID: userID, PaymentStatus: "UNPAID", Status: "PENDING",
		ShippingAddress: req.ShippingAddress, PaymentExpiresAt: &expiresAt,
	}
	var open models.Order
	err = h.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", userID.String()).Error; err != nil {
			return err
		}
		found := tx.Where("user_id = ? AND payment_status = ? AND payment_expires_at > ?", userID, "UNPAID", time.Now()).
			Order("created_at desc").Limit(1).Find(&open)
		if found.Error != nil {
			return found.Error
		}
		if found.RowsAffected > 0 {
			return errPendingOrder
		}
		return tx.Create(&order).Error
	})
	if errors.Is(err, errPendingOrder) {
		c.JSON(http.StatusConflict, response.APIResponse{
			Success: false,
			Error: &response.ErrorPayload{Code: "PENDING_ORDER_EXISTS", Message: "Bạn đang có một đơn chờ thanh toán. Hãy thanh toán hoặc hủy đơn đó trước.",
				Details: gin.H{"order_id": open.ID}},
		})
		return
	}
	if err != nil {
		response.InternalError(c, "Không thể tạo đơn hàng")
		return
	}
	reserved, discount, voucherCode, failure := h.reserve(order.ID, strings.TrimSpace(req.VoucherCode), req.Items)
	if failure.status != 0 {
		h.db.Delete(&models.Order{}, "id = ?", order.ID)
		code := "BAD_REQUEST"
		if failure.status == http.StatusBadGateway {
			code = "SERVICE_UNAVAILABLE"
		}
		response.Error(c, failure.status, code, failure.message)
		return
	}
	err = h.db.Transaction(func(tx *gorm.DB) error {
		for _, item := range reserved {
			productID, _ := uuid.Parse(item.ProductID)
			supplierID, _ := uuid.Parse(item.SupplierID)
			variantID, _ := uuid.Parse(item.VariantID)
			subtotal := item.UnitPrice * float64(item.Quantity)
			order.TotalAmount += subtotal
			orderItem := models.OrderItem{
				OrderID: order.ID, ProductID: productID, SupplierID: supplierID, VariantID: variantID,
				ProductName: item.ProductName, SKU: item.SKU, ColorName: item.ColorName, SizeName: item.SizeName,
				Quantity: item.Quantity, UnitPrice: item.UnitPrice, Subtotal: subtotal,
			}
			if err := tx.Create(&orderItem).Error; err != nil {
				return err
			}
		}
		order.VoucherCode, order.DiscountAmount = voucherCode, discount
		order.PayableAmount = order.TotalAmount - discount
		return tx.Save(&order).Error
	})
	if err != nil {
		// Kho đã trừ ở Product Service: trả lại ngay để khách không mất hàng oan
		log.Printf("Đơn %s đã giữ kho nhưng không lưu được: %v", order.ID, err)
		h.db.Delete(&models.OrderItem{}, "order_id = ?", order.ID)
		h.db.Delete(&models.Order{}, "id = ?", order.ID)
		items := make([]checkoutItem, 0, len(reserved))
		for _, item := range reserved {
			items = append(items, checkoutItem{VariantID: item.VariantID, Quantity: item.Quantity})
		}
		h.callProduct("release", map[string]interface{}{"order_id": order.ID.String(), "voucher_code": voucherCode, "items": items})
		response.InternalError(c, "Không thể tạo đơn hàng")
		return
	}

	payment := h.callPayment(http.MethodPost, "create", map[string]interface{}{
		"order_id": order.ID.String(), "user_id": userID.String(),
		"amount": int64(math.Round(order.PayableAmount)), "expires_at": expiresAt.UTC().Format(time.RFC3339),
	})
	if payment.status != 0 {
		h.closeUnpaid(order.ID, "CANCELLED")
		code, status := "PAYMENT_UNAVAILABLE", http.StatusBadGateway
		if payment.status == http.StatusServiceUnavailable {
			status = http.StatusServiceUnavailable
		}
		response.Error(c, status, code, payment.message)
		return
	}
	h.db.Preload("OrderItems").First(&order, "id = ?", order.ID)
	var paymentView map[string]interface{}
	_ = json.Unmarshal(payment.data, &paymentView)
	response.Success(c, http.StatusCreated, "Tạo đơn hàng thành công, vui lòng quét mã QR để thanh toán",
		gin.H{"order": order, "payment": paymentView})
}

// ownedOrder đọc đơn của chính khách đang đăng nhập.
func (h *OrderHandler) ownedOrder(c *gin.Context) (models.Order, bool) {
	userID, err := uuid.Parse(c.GetString("user_id"))
	if err != nil {
		response.Unauthorized(c, "Thiếu định danh khách hàng")
		return models.Order{}, false
	}
	var order models.Order
	if err := h.db.Preload("OrderItems").First(&order, "id = ? AND user_id = ?", c.Param("id"), userID).Error; err != nil {
		response.NotFound(c, "Không tìm thấy đơn hàng")
		return models.Order{}, false
	}
	return order, true
}

// CancelOrder cho khách hủy đơn khi chưa trả tiền.
func (h *OrderHandler) CancelOrder(c *gin.Context) {
	order, ok := h.ownedOrder(c)
	if !ok {
		return
	}
	if order.PaymentStatus != "UNPAID" {
		response.BadRequest(c, "Chỉ hủy được đơn đang chờ thanh toán", "")
		return
	}
	paid, err := h.cancelUnpaid(order.ID, "CANCELLED")
	if err != nil {
		response.Error(c, http.StatusBadGateway, "PAYMENT_UNAVAILABLE", "Chưa xác nhận được trạng thái thanh toán, vui lòng thử lại")
		return
	}
	if paid {
		response.Error(c, http.StatusConflict, "ALREADY_PAID", "Đơn vừa được thanh toán nên không thể hủy")
		return
	}
	response.Success(c, http.StatusOK, "Đã hủy đơn hàng", nil)
}

// ConfirmReceived: khách bấm "Đã nhận hàng" để phần tiền của supplier đủ điều kiện được sàn chi trả.
func (h *OrderHandler) ConfirmReceived(c *gin.Context) {
	order, ok := h.ownedOrder(c)
	if !ok {
		return
	}
	if order.PaymentStatus != "PAID" {
		response.BadRequest(c, "Đơn chưa được thanh toán", "")
		return
	}
	result := h.callProduct("received", map[string]string{"order_id": order.ID.String()})
	if result.status != 0 {
		status := http.StatusBadGateway
		if result.status == http.StatusBadRequest {
			status = http.StatusBadRequest
		}
		response.Error(c, status, "CONFIRM_FAILED", result.message)
		return
	}
	var data struct {
		Remaining int64 `json:"remaining"`
	}
	_ = json.Unmarshal(result.data, &data)
	if data.Remaining == 0 {
		h.db.Model(&models.Order{}).Where("id = ?", order.ID).Update("status", "COMPLETED")
	}
	response.Success(c, http.StatusOK, "Cảm ơn bạn đã xác nhận nhận hàng", gin.H{"remaining": data.Remaining})
}

// InternalPaid nhận thông báo từ Payment Service rằng đơn đã được trả đủ tiền. Gọi lặp lại vẫn an toàn.
func (h *OrderHandler) InternalPaid(c *gin.Context) {
	if !internalauth.Valid(c.Request, h.jwtSecret) {
		response.Forbidden(c, "Yêu cầu nội bộ không hợp lệ")
		return
	}
	var req struct {
		Amount    int64     `json:"amount"`
		Reference string    `json:"reference"`
		PaidAt    time.Time `json:"paid_at"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Dữ liệu không hợp lệ", err.Error())
		return
	}
	var order models.Order
	if err := h.db.Preload("OrderItems").First(&order, "id = ?", c.Param("id")).Error; err != nil {
		response.NotFound(c, "Không tìm thấy đơn hàng")
		return
	}

	switch order.PaymentStatus {
	case "UNPAID":
		if req.Amount != int64(math.Round(order.PayableAmount)) {
			log.Printf("CẦN ĐỐI SOÁT: đơn %s nhận %d nhưng cần %.0f", order.ID, req.Amount, order.PayableAmount)
			h.db.Model(&models.Order{}).Where("id = ?", order.ID).Update("payment_status", "REFUND_REQUIRED")
			response.Success(c, http.StatusOK, "Số tiền không khớp, đã đánh dấu chờ hoàn tiền", nil)
			return
		}
		paidAt := req.PaidAt
		if paidAt.IsZero() {
			paidAt = time.Now()
		}
		updated := h.db.Model(&models.Order{}).Where("id = ? AND payment_status = ?", order.ID, "UNPAID").
			Updates(map[string]interface{}{"payment_status": "PAID", "status": "PROCESSING", "paid_at": paidAt, "payment_ref": req.Reference})
		if updated.Error != nil {
			response.InternalError(c, "Không thể ghi nhận thanh toán")
			return
		}
	case "PAID":
		// Thông báo đến lần hai: vẫn chạy tiếp các bước sau vì lần đầu có thể dừng giữa chừng
	default:
		// Tiền về nhưng đơn đã hủy/hết hạn: giữ nguyên để admin hoàn tiền cho khách
		log.Printf("CẦN HOÀN TIỀN: đơn %s (%s) nhận %d VND sau khi đã đóng", order.ID, order.PaymentStatus, req.Amount)
		h.db.Model(&models.Order{}).Where("id = ?", order.ID).Update("payment_status", "REFUND_REQUIRED")
		response.Success(c, http.StatusOK, "Đơn đã đóng, đánh dấu chờ hoàn tiền", nil)
		return
	}

	if result := h.callProduct("paid", map[string]string{"order_id": order.ID.String()}); result.status != 0 {
		// Trả lỗi để Payment Service gửi lại thông báo
		response.Error(c, http.StatusBadGateway, "SERVICE_UNAVAILABLE", result.message)
		return
	}
	variantIDs := make([]uuid.UUID, 0, len(order.OrderItems))
	for _, item := range order.OrderItems {
		variantIDs = append(variantIDs, item.VariantID)
	}
	if len(variantIDs) > 0 {
		h.db.Where("user_id = ? AND variant_id IN ?", order.UserID, variantIDs).Delete(&models.CartItem{})
	}
	response.Success(c, http.StatusOK, "Đã ghi nhận thanh toán", nil)
}

// RunExpirySweeper hủy các đơn quá hạn thanh toán để trả hàng về kho.
func (h *OrderHandler) RunExpirySweeper(interval time.Duration) {
	for range time.Tick(interval) {
		var expired []models.Order
		h.db.Where("payment_status = ? AND payment_expires_at IS NOT NULL AND payment_expires_at < ?", "UNPAID", time.Now()).
			Limit(50).Find(&expired)
		for _, order := range expired {
			if _, err := h.cancelUnpaid(order.ID, "EXPIRED"); err != nil {
				log.Printf("Chưa hủy được đơn hết hạn %s, sẽ thử lại: %v", order.ID, err)
			}
		}
	}
}

// attachFulfillment gắn tiến độ giao hàng theo supplier vào các đơn đã thanh toán.
func (h *OrderHandler) attachFulfillment(orders []models.Order) {
	ids := make([]string, 0, len(orders))
	for _, order := range orders {
		if order.PaymentStatus == "PAID" {
			ids = append(ids, order.ID.String())
		}
	}
	if len(ids) == 0 {
		return
	}
	result := h.callProduct("order-fulfillment", map[string]interface{}{"order_ids": ids})
	if result.status != 0 {
		return
	}
	var data struct {
		Orders map[string][]models.OrderSupplier `json:"orders"`
	}
	if err := json.Unmarshal(result.data, &data); err != nil {
		return
	}
	for i := range orders {
		orders[i].Suppliers = data.Orders[orders[i].ID.String()]
	}
}

func (h *OrderHandler) GetMyOrders(c *gin.Context) {
	userID, err := uuid.Parse(c.GetString("user_id"))
	if err != nil {
		response.Unauthorized(c, "Thiếu định danh khách hàng")
		return
	}
	var orders []models.Order
	h.db.Preload("OrderItems").Where("user_id = ?", userID).Order("created_at desc").Find(&orders)
	h.attachFulfillment(orders)
	response.Success(c, http.StatusOK, "Lấy đơn hàng thành công", gin.H{"items": orders})
}

func (h *OrderHandler) AdminListOrders(c *gin.Context) {
	if c.GetHeader("X-User-Role") != "admin" && c.GetString("role") != "admin" {
		response.Forbidden(c, "Chỉ dành cho Admin")
		return
	}
	var orders []models.Order
	query := h.db.Preload("OrderItems").Order("created_at desc")
	if status := c.Query("payment_status"); status != "" {
		query = query.Where("payment_status = ?", status)
	}
	query.Find(&orders)
	response.Success(c, http.StatusOK, "Lấy danh sách đơn hàng thành công", gin.H{"items": orders})
}

func (h *OrderHandler) AdminUpdateOrder(c *gin.Context) {
	if c.GetHeader("X-User-Role") != "admin" && c.GetString("role") != "admin" {
		response.Forbidden(c, "Chỉ dành cho Admin")
		return
	}
	var order models.Order
	if err := h.db.First(&order, "id = ?", c.Param("id")).Error; err != nil {
		response.NotFound(c, "Không tìm thấy đơn hàng")
		return
	}
	var req struct {
		PaymentStatus string `json:"payment_status"`
		Status        string `json:"status"`
	}
	c.ShouldBindJSON(&req)
	// Trạng thái thanh toán chỉ đổi do payOS xác nhận; admin chỉ được ghi nhận đã hoàn tiền thủ công
	if req.PaymentStatus != "" {
		if req.PaymentStatus != "REFUNDED" || (order.PaymentStatus != "REFUND_REQUIRED" && order.PaymentStatus != "PAID") {
			response.BadRequest(c, "Chỉ được đánh dấu REFUNDED cho đơn đã trả tiền hoặc đang chờ hoàn tiền", "")
			return
		}
		order.PaymentStatus = req.PaymentStatus
	}
	if req.Status != "" {
		order.Status = req.Status
	}
	h.db.Save(&order)
	response.Success(c, http.StatusOK, "Cập nhật đơn hàng thành công", order)
}
