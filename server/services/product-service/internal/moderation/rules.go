// Package moderation chứa các quy tắc duyệt sản phẩm chạy bằng code, trước và sau khi gọi AI.
package moderation

import (
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"

	"streetvibe/product-service/internal/models"
)

const MaxImages = 5

var (
	phonePattern = regexp.MustCompile(`(?:\+84|\b0)(?:[ .\-]?\d){8,10}\b`)
	linkPattern  = regexp.MustCompile(`(?i)https?://|\bwww\.|\b[a-z0-9-]+\.(?:com|vn|net|shop|store|io|me|xyz)\b`)
	fileName     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
)

// Precheck bắt các lỗi chắc chắn mà không tốn token: thiếu nội dung, số điện thoại, đường link.
func Precheck(product models.Product) []string {
	var notes []string
	if strings.TrimSpace(product.Name) == "" {
		notes = append(notes, "Tên không đạt: đang để trống")
	}
	if strings.TrimSpace(product.Description) == "" {
		notes = append(notes, "Mô tả không đạt: đang để trống")
	}
	for label, text := range map[string]string{"Tên": product.Name, "Mô tả": product.Description} {
		if phonePattern.MatchString(text) {
			notes = append(notes, label+" không đạt: có số điện thoại")
		}
		if linkPattern.MatchString(text) {
			notes = append(notes, label+" không đạt: có đường link hoặc tên miền")
		}
	}
	if len(ImageURLs(product)) == 0 {
		notes = append(notes, "Ảnh không đạt: sản phẩm chưa có ảnh")
	}
	slices.Sort(notes)
	return notes
}

// ImageURLs là ảnh của sản phẩm, bỏ trùng, tối đa MaxImages, ảnh đại diện đứng đầu.
func ImageURLs(product models.Product) []string {
	var urls []string
	for _, candidate := range append([]string{product.Image}, product.Images...) {
		candidate = strings.TrimSpace(candidate)
		if candidate != "" && !slices.Contains(urls, candidate) {
			urls = append(urls, candidate)
		}
	}
	return urls[:min(len(urls), MaxImages)]
}

// UploadFileName lấy tên file nếu ảnh nằm trong thư mục uploads của hệ thống.
// Chỉ dùng tên file để tải từ Media Service, nên supplier không điều khiển được địa chỉ server gọi tới.
func UploadFileName(raw string, publicHosts []string) (string, bool) {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.RawQuery != "" {
		return "", false
	}
	if parsed.Host != "" && !slices.Contains(publicHosts, parsed.Host) {
		return "", false
	}
	dir, name := path.Split(parsed.Path)
	if dir != "/uploads/" || !fileName.MatchString(name) {
		return "", false
	}
	return name, true
}

func normalize(text string) string {
	return strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
}

// ContentChanged cho biết phần phải duyệt lại có đổi không: tên, mô tả, ảnh, danh mục.
// Giá, tồn kho, màu, size, giảm giá, môn, form dáng, giới tính đổi thì giữ nguyên trạng thái.
func ContentChanged(before, after models.Product) bool {
	return normalize(before.Name) != normalize(after.Name) ||
		normalize(before.Description) != normalize(after.Description) ||
		before.CategoryID != after.CategoryID ||
		!slices.Equal(ImageURLs(before), ImageURLs(after))
}

// detailsChanged: các thông tin còn lại mà Admin có thể dựa vào để từ chối.
func detailsChanged(before, after models.Product) bool {
	sport := func(product models.Product) string {
		if product.SportID == nil {
			return ""
		}
		return product.SportID.String()
	}
	return before.Fit != after.Fit || before.Gender != after.Gender || sport(before) != sport(after) ||
		before.Price != after.Price || before.OriginalPrice != after.OriginalPrice || before.Stock != after.Stock
}

// Resubmit đưa sản phẩm Admin đã từ chối hoặc ẩn về mục "Cần rà soát". Admin là người quyết định lại,
// nên AI không được tự duyệt đè lên quyết định đó.
func Resubmit(product *models.Product) {
	note := "Supplier đã sửa sau khi bị Admin ẩn"
	if product.Status == models.StatusRejected {
		note = "Gửi lại sau khi bị từ chối"
	}
	if product.RejectionReason != "" {
		note += ": " + product.RejectionReason
	}
	product.Status = models.StatusNeedsReview
	product.ReviewNotes, product.ReviewSevere = []string{note}, false
	product.RejectionReason = ""
}

// AfterSupplierEdit cập nhật trạng thái duyệt sau khi Supplier sửa sản phẩm; trả true nếu phải chờ duyệt.
//   - Bị từ chối: sửa bất kỳ thông tin nào là gửi lại cho Admin.
//   - Bị ẩn: chỉ đổi nội dung mới gửi lại cho Admin.
//   - Đang chờ Admin xem lại: giữ nguyên.
//   - Còn lại: đổi tên, mô tả, ảnh, danh mục thì quay về chờ duyệt.
func AfterSupplierEdit(before models.Product, after *models.Product) bool {
	content := ContentChanged(before, *after)
	switch {
	case before.Status == models.StatusRejected:
		if !content && !detailsChanged(before, *after) {
			return false
		}
		Resubmit(after)
	case before.Status == models.StatusHidden:
		if !content {
			return false
		}
		Resubmit(after)
	case before.Status == models.StatusNeedsReview && before.ReviewedBy == models.ReviewerAdmin:
		return true
	case content:
		after.Status = models.StatusPending
		after.RejectionReason = ""
		after.ReviewNotes, after.ReviewSevere = []string{}, false
		after.ReviewedBy, after.ReviewedAt = "", nil
	default:
		return false
	}
	return true
}

// Trạng thái hiện tại mà Admin được chuyển sang mỗi trạng thái mới.
var adminSources = map[string][]string{
	// Duyệt tay cả bài chờ duyệt (dùng khi AI hết hạn mức), hoặc hiện lại bài đã ẩn
	models.StatusApproved: {models.StatusPending, models.StatusNeedsReview, models.StatusHidden},
	models.StatusRejected: {models.StatusPending, models.StatusNeedsReview},
	models.StatusHidden:   {models.StatusNeedsReview, models.StatusApproved},
}

func CanDecide(from, to string) bool { return slices.Contains(adminSources[to], from) }

// CanDelete: Admin chỉ xóa sản phẩm đã có quyết định; bài đang chờ thì duyệt hoặc từ chối trước.
func CanDelete(status string) bool {
	return status == models.StatusApproved || status == models.StatusRejected || status == models.StatusHidden
}
