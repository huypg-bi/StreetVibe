package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"strings"
	"time"

	"streetvibe/ai-service/internal/ai"
	"streetvibe/ai-service/internal/imagegrid"
	"streetvibe/ai-service/internal/llm"
	"streetvibe/ai-service/internal/models"
	"streetvibe/shared/aiapi"
	"streetvibe/shared/response"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// ModerationHandler phần AI của tính năng duyệt sản phẩm. Chỉ nhận lời gọi nội bộ.
type ModerationHandler struct {
	model *llm.Stylist
	ai    *ai.Service
}

func NewModerationHandler(model *llm.Stylist, service *ai.Service) *ModerationHandler {
	return &ModerationHandler{model: model, ai: service}
}

// Check kiểm tra tên, mô tả và ảnh của một sản phẩm.
func (h *ModerationHandler) Check(c *gin.Context) {
	started := time.Now()
	var req aiapi.ModerationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Yêu cầu nội bộ không hợp lệ", err.Error())
		return
	}
	reply := func(result aiapi.ModerationResponse) {
		response.Success(c, http.StatusOK, "Đã xử lý", result)
	}
	settings, err := h.ai.Settings()
	if err != nil {
		reply(aiapi.ModerationResponse{Status: aiapi.ModerationFailed, Message: "Không đọc được cấu hình AI"})
		return
	}

	entry := models.AILog{
		ID: uuid.New(), CreatedAt: started, Feature: ai.FeatureModeration,
		ClientIP: req.Caller.IP, UserID: req.Caller.UserID, UserEmail: req.Caller.UserEmail,
		UserRole: req.Caller.UserRole, ProductID: req.Caller.ProductID,
	}
	trace := &tracer{last: started}
	finish := func(result aiapi.ModerationResponse) {
		entry.Steps = trace.steps
		entry.TotalMs = float64(time.Since(started).Microseconds()) / 1000
		if err := h.ai.Create(&entry); err != nil {
			log.Printf("Moderation: không ghi được nhật ký: %v", err)
		}
		result.TraceID = entry.ID.String()
		reply(result)
	}
	block := func(code, message string) {
		entry.Status, entry.Source, entry.ErrorType, entry.ErrorMessage = models.AIStatusBlocked, "rule", code, message
		trace.add("Kiểm tra hạn mức", "warn", message)
		finish(aiapi.ModerationResponse{Status: aiapi.ModerationBlocked, Message: message})
	}

	spending, err := h.ai.Spending(ai.FeatureModeration)
	if err != nil {
		block("config", "Không đọc được chi phí đã dùng")
		return
	}
	if code, message := ai.BudgetBlock(settings, spending, ai.FeatureModeration); code != "" {
		block(code, message)
		return
	}
	if !h.model.Configured() {
		block("no_key", llm.ErrStylistDisabled.Error())
		return
	}

	grid, err := imagegrid.Compose(req.Images)
	var decodeError imagegrid.DecodeError
	if errors.As(err, &decodeError) {
		// Ảnh hỏng là vấn đề của sản phẩm: chuyển Admin xem, không tốn token
		note := fmt.Sprintf("Ảnh không đạt: không đọc được ảnh số %d", decodeError.Index)
		entry.Status, entry.Source, entry.Reason, entry.Flags = models.AIStatusSuccess, "rule", "Cần rà soát", []string{note}
		trace.add("Ghép ảnh", "warn", note)
		finish(aiapi.ModerationResponse{Status: aiapi.ModerationDone, Notes: []string{note}})
		return
	}
	if err != nil {
		entry.Status, entry.Source, entry.ErrorType, entry.ErrorMessage = models.AIStatusFailed, "rule", "error", err.Error()
		trace.add("Ghép ảnh", "warn", err.Error())
		finish(aiapi.ModerationResponse{Status: aiapi.ModerationFailed, Message: "Không ghép được ảnh"})
		return
	}
	trace.add("Ghép ảnh", "ok", fmt.Sprintf("%d ảnh thành lưới %dx%d, %d KB", len(req.Images), grid.Columns, grid.Rows, len(grid.JPEG)/1024))

	if !h.ai.AllowRequest(settings.RequestsPerMinute) {
		reply(aiapi.ModerationResponse{Status: aiapi.ModerationRateLimited, Message: "Chờ giới hạn số yêu cầu mỗi phút", RetryAfterSeconds: 15})
		return
	}
	prompt, err := h.ai.ActivePrompt(ai.FeatureModeration)
	if err != nil {
		block("config", "Không tải được prompt duyệt sản phẩm")
		return
	}
	question, err := json.Marshal(map[string]string{"name": req.Name, "category": req.Category, "description": req.Description})
	if err != nil {
		block("config", err.Error())
		return
	}
	entry.PromptVersion, entry.Question = prompt.Version, string(question)

	verdict, attempt, retryAfter, err := h.model.Moderate(c.Request.Context(), llm.ModerationInput{
		Model: settings.ModerationModel, SystemPrompt: prompt.Content, Question: string(question),
		Image: grid.JPEG, Columns: grid.Columns, Rows: grid.Rows, ImageCount: len(req.Images),
	})
	record(&entry, trace, settings, []llm.Attempt{attempt})
	if err != nil {
		entry.Status, entry.Source = models.AIStatusFailed, "rule"
		entry.ErrorType, entry.ErrorMessage = attempt.Outcome, err.Error()
		if attempt.Outcome == llm.OutcomeRateLimit {
			finish(aiapi.ModerationResponse{
				Status: aiapi.ModerationRateLimited, Message: "Groq báo quá hạn mức",
				RetryAfterSeconds: int(math.Ceil(retryAfter.Seconds())),
			})
			return
		}
		log.Printf("Moderation: model không trả kết quả: %v", err)
		finish(aiapi.ModerationResponse{Status: aiapi.ModerationFailed, Message: "AI không trả được kết quả"})
		return
	}

	approved, notes := llm.Decide(verdict)
	entry.Status, entry.Source, entry.Model = models.AIStatusSuccess, "ai", attempt.Model
	entry.Flags, entry.Reason = notes, "Đạt: tự duyệt"
	if approved {
		trace.add("Quyết định", "ok", "Mọi tiêu chí đạt")
	} else {
		entry.Reason = "Cần rà soát"
		trace.add("Quyết định", "warn", strings.Join(notes, "; "))
	}
	finish(aiapi.ModerationResponse{Status: aiapi.ModerationDone, Approved: approved, Severe: verdict.Severe, Notes: notes})
}

// Decision ghi nhận Admin đồng ý hay không với kết quả của AI.
func (h *ModerationHandler) Decision(c *gin.Context) {
	var req aiapi.ModerationDecisionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Yêu cầu nội bộ không hợp lệ", err.Error())
		return
	}
	if err := h.ai.RecordDecision(req.ProductID, req.Approved); err != nil {
		response.InternalError(c, "Không ghi nhận được quyết định")
		return
	}
	response.Success(c, http.StatusOK, "Đã ghi nhận", nil)
}
