package handlers

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"streetvibe/product-service/internal/aiclient"
	"streetvibe/product-service/internal/models"
	"streetvibe/product-service/internal/moderation"
	"streetvibe/shared/aiapi"
	"streetvibe/shared/clientip"
	"streetvibe/shared/cloudinary"
	"streetvibe/shared/response"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	moderationBatch     = 10
	moderationMaxRun    = 30 * time.Minute
	maxRateWaits        = 8
	maxFailuresInARow   = 3
	maxImageBytes       = 10 << 20
	reviewerAI          = "ai"
	reviewerRule        = "rule"
	reviewerAdmin       = models.ReviewerAdmin
	resultApproved      = "approved"
	resultReview        = "review"
	resultSkipped       = "skipped"
	externalImageNotice = "Ảnh không đạt: có ảnh không nằm trên hệ thống StreetVibe"
)

type moderationItem struct {
	ProductID string   `json:"product_id"`
	Name      string   `json:"name"`
	Result    string   `json:"result"` // approved | review | skipped
	Notes     []string `json:"notes"`
	Severe    bool     `json:"severe"`
}

type moderationJob struct {
	ID       string           `json:"id"`
	Running  bool             `json:"running"`
	Total    int              `json:"total"`
	Done     int              `json:"done"`
	Approved int              `json:"approved"`
	Review   int              `json:"review"`
	Skipped  int              `json:"skipped"`
	Current  string           `json:"current"`
	Message  string           `json:"message"`
	Items    []moderationItem `json:"items"`
}

// ModerationHandler chạy đợt AI duyệt khi Admin bấm nút, và nhận quyết định thủ công của Admin.
// Mỗi lúc chỉ một đợt; tiến độ giữ trong bộ nhớ, khởi động lại thì sản phẩm chưa xong vẫn chờ duyệt.
type ModerationHandler struct {
	db          *gorm.DB
	ai          *aiclient.Client
	mediaURL    string
	publicHosts []string
	cloud       *cloudinary.Client
	secret      string

	mu     sync.Mutex
	job    *moderationJob
	cancel context.CancelFunc
}

func NewModerationHandler(db *gorm.DB, ai *aiclient.Client, mediaURL string, publicHosts []string, cloud *cloudinary.Client, secret string) *ModerationHandler {
	return &ModerationHandler{db: db, ai: ai, mediaURL: strings.TrimRight(mediaURL, "/"), publicHosts: publicHosts, cloud: cloud, secret: secret}
}

// snapshot trả bản sao để trả về trong khi đợt duyệt vẫn đang ghi.
func (h *ModerationHandler) snapshot() *moderationJob {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.job == nil {
		return nil
	}
	copied := *h.job
	copied.Items = slices.Clone(h.job.Items)
	return &copied
}

func (h *ModerationHandler) update(change func(job *moderationJob)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	change(h.job)
}

func (h *ModerationHandler) Job(c *gin.Context) {
	response.Success(c, http.StatusOK, "Tiến độ duyệt", gin.H{"job": h.snapshot()})
}

// Run bắt đầu một đợt duyệt tối đa 10 sản phẩm đang chờ, cũ nhất trước.
func (h *ModerationHandler) Run(c *gin.Context) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.job != nil && h.job.Running {
		response.Error(c, http.StatusConflict, "CONFLICT", "Đang có một đợt AI duyệt chạy")
		return
	}
	var products []models.Product
	if err := h.db.Preload("Category.Parent").Where("status = ?", models.StatusPending).
		Order("updated_at asc").Limit(moderationBatch).Find(&products).Error; err != nil {
		response.InternalError(c, "Không thể tải sản phẩm chờ duyệt")
		return
	}
	if len(products) == 0 {
		response.BadRequest(c, "Không có sản phẩm nào đang chờ duyệt", "")
		return
	}
	caller := aiapi.Caller{
		IP: clientip.From(c.Request, h.secret), UserID: c.GetHeader("X-User-Id"),
		UserEmail: c.GetHeader("X-User-Email"), UserRole: c.GetHeader("X-User-Role"),
	}
	ctx, cancel := context.WithTimeout(context.Background(), moderationMaxRun)
	h.cancel = cancel
	h.job = &moderationJob{ID: uuid.NewString(), Running: true, Total: len(products), Items: []moderationItem{}}
	started := *h.job
	go h.process(ctx, cancel, products, caller)
	response.Success(c, http.StatusAccepted, "Đã bắt đầu AI duyệt", gin.H{"job": started})
}

func (h *ModerationHandler) Cancel(c *gin.Context) {
	h.mu.Lock()
	if h.cancel != nil {
		h.cancel()
	}
	h.mu.Unlock()
	response.Success(c, http.StatusOK, "Đã yêu cầu dừng", nil)
}

// stopError dừng cả đợt (hết ngân sách, AI không phản hồi liên tục...).
type stopError struct{ message string }

func (e stopError) Error() string { return e.message }

func (h *ModerationHandler) process(ctx context.Context, cancel context.CancelFunc, products []models.Product, caller aiapi.Caller) {
	defer cancel()
	message := "Đã duyệt xong đợt này."
	defer func() {
		if r := recover(); r != nil {
			log.Printf("Moderation: lỗi ngoài dự kiến: %v", r)
			message = "Đợt duyệt bị lỗi, các sản phẩm còn lại vẫn chờ duyệt."
		}
		h.update(func(job *moderationJob) { job.Running, job.Current, job.Message = false, "", message })
	}()

	failures := 0
	for _, product := range products {
		if ctx.Err() != nil {
			message = "Đã dừng. Sản phẩm chưa kiểm tra vẫn chờ duyệt."
			return
		}
		h.update(func(job *moderationJob) { job.Current, job.Message = product.Name, "Đang kiểm tra" })
		item, aiFailed, err := h.check(ctx, product, caller)
		var stop stopError
		if errors.As(err, &stop) {
			message = stop.message + " Sản phẩm còn lại vẫn chờ duyệt."
			return
		}
		if ctx.Err() != nil {
			message = "Đã dừng. Sản phẩm chưa kiểm tra vẫn chờ duyệt."
			return
		}
		h.update(func(job *moderationJob) {
			job.Done++
			job.Items = append(job.Items, item)
			switch item.Result {
			case resultApproved:
				job.Approved++
			case resultReview:
				job.Review++
			default:
				job.Skipped++
			}
		})
		if aiFailed {
			failures++
		} else {
			failures = 0
		}
		if failures >= maxFailuresInARow {
			message = "AI lỗi nhiều lần liên tiếp nên đã dừng. Sản phẩm còn lại vẫn chờ duyệt."
			return
		}
	}
}

// check kiểm tra một sản phẩm và áp kết quả. aiFailed cho biết lỗi đến từ AI.
func (h *ModerationHandler) check(ctx context.Context, product models.Product, caller aiapi.Caller) (moderationItem, bool, error) {
	item := moderationItem{ProductID: product.ID.String(), Name: product.Name, Notes: []string{}}
	skip := func(reason string, aiFailed bool) (moderationItem, bool, error) {
		item.Result, item.Notes = resultSkipped, []string{reason}
		return item, aiFailed, nil
	}
	finish := func(approved, severe bool, notes []string, reviewer string) (moderationItem, bool, error) {
		applied, err := h.apply(product, approved, severe, notes, reviewer)
		if err != nil {
			log.Printf("Moderation: không lưu được kết quả %s: %v", product.ID, err)
			return skip("Không lưu được kết quả", false)
		}
		if !applied {
			return skip("Sản phẩm đã thay đổi trong lúc kiểm tra", false)
		}
		item.Result, item.Severe = resultReview, severe
		if approved {
			item.Result = resultApproved
		}
		if notes != nil {
			item.Notes = notes
		}
		return item, false, nil
	}

	if notes := moderation.Precheck(product); len(notes) > 0 {
		return finish(false, false, notes, reviewerRule)
	}
	var images [][]byte
	for _, url := range moderation.ImageURLs(product) {
		source, ok := h.imageSource(url)
		if !ok {
			return finish(false, false, []string{externalImageNotice}, reviewerRule)
		}
		data, status, err := h.download(ctx, source)
		if status == http.StatusNotFound {
			return finish(false, false, []string{"Ảnh không đạt: có ảnh bị mất trên hệ thống"}, reviewerRule)
		}
		if err != nil {
			log.Printf("Moderation: không tải được ảnh %s: %v", source, err)
			return skip("Không tải được ảnh từ Media Service", false)
		}
		images = append(images, data)
	}

	category := ""
	if product.Category != nil {
		category = product.Category.Name
		if product.Category.Parent != nil {
			category = product.Category.Parent.Name + " / " + category
		}
	}
	caller.ProductID = product.ID.String()
	request := aiapi.ModerationRequest{
		Caller: caller, Name: product.Name, Description: product.Description, Category: category, Images: images,
	}
	for waits := 0; ; waits++ {
		result, err := h.ai.Moderate(ctx, request)
		if err != nil {
			log.Printf("Moderation: không gọi được AI Service: %v", err)
			return skip("Không gọi được AI Service", true)
		}
		switch result.Status {
		case aiapi.ModerationDone:
			return finish(result.Approved, result.Severe, result.Notes, reviewerAI)
		case aiapi.ModerationBlocked:
			return item, false, stopError{result.Message + "."}
		case aiapi.ModerationRateLimited:
			if waits >= maxRateWaits {
				return item, false, stopError{"Groq vẫn báo quá hạn mức."}
			}
			pause := time.Duration(max(5, min(result.RetryAfterSeconds, 90))) * time.Second
			h.update(func(job *moderationJob) {
				job.Message = fmt.Sprintf("Chờ hạn mức Groq khoảng %d giây", int(pause.Seconds()))
			})
			select {
			case <-time.After(pause):
			case <-ctx.Done():
				return skip("Đã dừng", false)
			}
			h.update(func(job *moderationJob) { job.Message = "Đang kiểm tra" })
		default:
			return skip(result.Message, true)
		}
	}
}

// imageSource trả về địa chỉ server được phép tải: ảnh trên Cloudinary của dự án, hoặc file trong Media Service.
func (h *ModerationHandler) imageSource(raw string) (string, bool) {
	if h.cloud.Owns(raw) {
		return raw, true
	}
	if name, ok := moderation.UploadFileName(raw, h.publicHosts); ok {
		return h.mediaURL + "/uploads/" + name, true
	}
	return "", false
}

func (h *ModerationHandler) download(ctx context.Context, source string) ([]byte, int, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, source, nil)
	if err != nil {
		return nil, 0, err
	}
	res, err := http.DefaultClient.Do(request)
	if err != nil {
		return nil, 0, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, res.StatusCode, fmt.Errorf("Media Service trả mã %d", res.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxImageBytes+1))
	if err == nil && len(data) > maxImageBytes {
		err = errors.New("ảnh quá lớn")
	}
	return data, res.StatusCode, err
}

// apply chỉ đổi trạng thái nếu sản phẩm vẫn chờ duyệt và nội dung đúng như lúc đã kiểm tra.
func (h *ModerationHandler) apply(checked models.Product, approved, severe bool, notes []string, reviewer string) (bool, error) {
	applied := false
	err := h.db.Transaction(func(tx *gorm.DB) error {
		var current models.Product
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&current, "id = ?", checked.ID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			return err
		}
		if current.Status != models.StatusPending || moderation.ContentChanged(checked, current) {
			return nil
		}
		now := time.Now()
		current.Status = models.StatusNeedsReview
		current.ReviewNotes, current.ReviewSevere = notes, severe
		if approved {
			current.Status, current.ReviewNotes, current.ReviewSevere = models.StatusApproved, []string{}, false
		}
		current.ReviewedBy, current.ReviewedAt, current.RejectionReason = reviewer, &now, ""
		applied = true
		return saveReview(tx, &current)
	})
	return applied && err == nil, err
}

func saveReview(tx *gorm.DB, product *models.Product) error {
	return tx.Model(product).
		Select("Status", "RejectionReason", "ReviewNotes", "ReviewSevere", "ReviewedBy", "ReviewedAt").
		Updates(product).Error
}

// reportDecision báo quyết định của Admin về bài AI đã xử lý, để đo độ chính xác.
// Lỗi ở đây không ảnh hưởng quyết định.
func (h *ModerationHandler) reportDecision(productID, previousReviewer string, approved bool) {
	if previousReviewer != reviewerAI {
		return
	}
	decision := aiapi.ModerationDecisionRequest{ProductID: productID, Approved: approved}
	go func() {
		if err := h.ai.ModerationDecision(context.Background(), decision); err != nil {
			log.Printf("Moderation: không ghi nhận được quyết định: %v", err)
		}
	}()
}

// Delete (Admin) xóa mềm một sản phẩm đã có quyết định kiểm duyệt.
func (h *ModerationHandler) Delete(c *gin.Context) {
	var product models.Product
	if err := h.db.First(&product, "id::text = ?", c.Param("id")).Error; err != nil {
		response.NotFound(c, "Không tìm thấy sản phẩm")
		return
	}
	if !moderation.CanDelete(product.Status) {
		response.Error(c, http.StatusConflict, "INVALID_STATUS", "Sản phẩm đang chờ duyệt, hãy duyệt hoặc từ chối trước khi xóa")
		return
	}
	if err := h.db.Delete(&product).Error; err != nil {
		response.InternalError(c, "Không thể xóa sản phẩm")
		return
	}
	h.reportDecision(product.ID.String(), product.ReviewedBy, false)
	response.Success(c, http.StatusOK, "Đã xóa sản phẩm", nil)
}

// Decide là quyết định thủ công của Admin: duyệt, từ chối hoặc ẩn.
func (h *ModerationHandler) Decide(c *gin.Context) {
	var product models.Product
	if err := h.db.First(&product, "id::text = ?", c.Param("id")).Error; err != nil {
		response.NotFound(c, "Không tìm thấy sản phẩm")
		return
	}
	var req struct {
		Status string `json:"status" binding:"required,oneof=APPROVED REJECTED HIDDEN"`
		Reason string `json:"reason" binding:"max=1000"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Trạng thái kiểm duyệt không hợp lệ", err.Error())
		return
	}
	req.Reason = strings.TrimSpace(req.Reason)
	if req.Status == models.StatusRejected && req.Reason == "" {
		response.BadRequest(c, "Vui lòng nhập lý do từ chối để Supplier biết cần sửa gì", "")
		return
	}
	if !moderation.CanDecide(product.Status, req.Status) {
		response.Error(c, http.StatusConflict, "INVALID_STATUS", "Không thể chuyển sản phẩm sang trạng thái này từ trạng thái hiện tại")
		return
	}
	previousReviewer := product.ReviewedBy
	now := time.Now()
	product.Status, product.RejectionReason = req.Status, req.Reason
	product.ReviewedBy, product.ReviewedAt = reviewerAdmin, &now
	if req.Status == models.StatusApproved {
		product.ReviewNotes, product.ReviewSevere = []string{}, false
	}
	if err := saveReview(h.db, &product); err != nil {
		response.InternalError(c, "Không thể cập nhật kiểm duyệt")
		return
	}
	h.reportDecision(product.ID.String(), previousReviewer, req.Status == models.StatusApproved)
	response.Success(c, http.StatusOK, "Cập nhật kiểm duyệt thành công", product)
}
