package aiapi

// Đường dẫn nội bộ cho tính năng duyệt sản phẩm.
const (
	ModerationCheckPath    = "/internal/moderation/check"
	ModerationDecisionPath = "/internal/moderation/decision"
)

const MaxModerationImages = 5

// Kết quả của một lần kiểm tra
const (
	ModerationDone        = "done"         // AI đã trả lời
	ModerationRateLimited = "rate_limited" // chờ RetryAfterSeconds rồi gọi lại
	ModerationBlocked     = "blocked"      // hết ngân sách hoặc bị tắt: dừng cả đợt
	ModerationFailed      = "failed"       // lỗi tạm thời: giữ sản phẩm ở trạng thái chờ duyệt
)

type ModerationRequest struct {
	Caller      Caller   `json:"caller"` // Admin bấm nút
	Name        string   `json:"name" binding:"required,max=300"`
	Description string   `json:"description" binding:"max=20000"`
	Category    string   `json:"category" binding:"max=200"`
	Images      [][]byte `json:"images" binding:"required,min=1,max=5"`
}

type ModerationResponse struct {
	Status            string   `json:"status"`
	Message           string   `json:"message"`
	RetryAfterSeconds int      `json:"retry_after_seconds"`
	Approved          bool     `json:"approved"`
	Severe            bool     `json:"severe"` // nhạy cảm, chống phá, công kích
	Notes             []string `json:"notes"`  // lý do cần Admin rà soát
	TraceID           string   `json:"trace_id"`
}

// ModerationDecisionRequest báo quyết định cuối của Admin để đo độ chính xác của AI.
type ModerationDecisionRequest struct {
	ProductID string `json:"product_id" binding:"required,max=64"`
	Approved  bool   `json:"approved"`
}
