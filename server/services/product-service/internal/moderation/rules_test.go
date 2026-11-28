package moderation

import (
	"slices"
	"testing"

	"streetvibe/product-service/internal/models"

	"github.com/google/uuid"
)

func product() models.Product {
	return models.Product{
		Name: "Track Top Z.N.E. Woven 2000", Description: "Áo khoác chạy bộ, vải nhẹ 100% polyester, size 38-45.",
		Image: "http://localhost:8080/uploads/a.png", Images: []string{"http://localhost:8080/uploads/a.png", "http://localhost:8080/uploads/b.png"},
		CategoryID: uuid.New(),
	}
}

func TestPrecheck(t *testing.T) {
	if notes := Precheck(product()); len(notes) != 0 {
		t.Fatalf("sản phẩm hợp lệ bị bắt: %v", notes)
	}
	for _, text := range []string{
		"Liên hệ 0912345678 để mua", "Zalo 091 234 5678", "+84 912.345.678", "Xem tại https://shop.example",
		"mua ở www.abc.org", "ghé shopgiay.vn nhé",
	} {
		p := product()
		p.Description = text
		if len(Precheck(p)) == 0 {
			t.Errorf("phải bắt: %q", text)
		}
	}
	empty := models.Product{}
	if notes := Precheck(empty); len(notes) != 3 {
		t.Errorf("thiếu tên, mô tả, ảnh: %v", notes)
	}
}

func TestUploadFileName(t *testing.T) {
	hosts := []string{"localhost:8080"}
	for _, good := range []string{"http://localhost:8080/uploads/17-ab.png", "/uploads/x.webp"} {
		if _, ok := UploadFileName(good, hosts); !ok {
			t.Errorf("phải nhận %s", good)
		}
	}
	for _, bad := range []string{
		"http://evil.example/uploads/a.png", "http://auth-service:8081/api/v1/auth/users", "/uploads/../secret",
		"/uploads/a/b.png", "/uploads/.env", "/uploads/a.png?x=1", "data:image/png;base64,AAAA", "",
	} {
		if name, ok := UploadFileName(bad, hosts); ok {
			t.Errorf("phải từ chối %q (được %q)", bad, name)
		}
	}
}

func TestContentChanged(t *testing.T) {
	before := product()
	same := before
	same.Price, same.Stock, same.Fit, same.Gender = 999, 5, "OVERSIZED", "Nam"
	same.Description = before.Description + "\r\n"
	if ContentChanged(before, same) {
		t.Error("đổi giá, kho, form dáng không phải duyệt lại")
	}
	for name, change := range map[string]func(*models.Product){
		"tên":      func(p *models.Product) { p.Name = "Khác" },
		"mô tả":    func(p *models.Product) { p.Description = "Khác" },
		"danh mục": func(p *models.Product) { p.CategoryID = uuid.New() },
		"ảnh":      func(p *models.Product) { p.Images = []string{p.Image} },
	} {
		after := product()
		after.CategoryID = before.CategoryID
		change(&after)
		if !ContentChanged(before, after) {
			t.Errorf("đổi %s phải duyệt lại", name)
		}
	}
}

func TestAfterSupplierEdit(t *testing.T) {
	changes := map[string]func(*models.Product){
		"không đổi": func(*models.Product) {},
		"giá":       func(p *models.Product) { p.Price = 99 },
		"giới tính": func(p *models.Product) { p.Gender = "Nữ" },
		"môn":       func(p *models.Product) { id := uuid.New(); p.SportID = &id },
		"form":      func(p *models.Product) { p.Fit = "OVERSIZED" },
		"tên":       func(p *models.Product) { p.Name = "Khác" },
	}
	const keep = ""
	cases := []struct {
		status, reviewer, change, want string // want rỗng = giữ nguyên trạng thái
	}{
		{models.StatusApproved, "ai", "giá", keep},
		{models.StatusApproved, models.ReviewerAdmin, "giới tính", keep},
		{models.StatusApproved, models.ReviewerAdmin, "tên", models.StatusPending},
		{models.StatusPending, "", "tên", models.StatusPending},
		{models.StatusNeedsReview, "ai", "tên", models.StatusPending},
		{models.StatusRejected, models.ReviewerAdmin, "không đổi", keep},
		{models.StatusRejected, models.ReviewerAdmin, "giá", models.StatusNeedsReview},
		{models.StatusRejected, models.ReviewerAdmin, "giới tính", models.StatusNeedsReview},
		{models.StatusRejected, models.ReviewerAdmin, "môn", models.StatusNeedsReview},
		{models.StatusRejected, models.ReviewerAdmin, "form", models.StatusNeedsReview},
		{models.StatusRejected, "", "tên", models.StatusNeedsReview},
		{models.StatusHidden, models.ReviewerAdmin, "giá", keep},
		{models.StatusHidden, models.ReviewerAdmin, "tên", models.StatusNeedsReview},
		// Đã gửi lại, đang chờ Admin: sửa thêm không đưa sang cho AI duyệt
		{models.StatusNeedsReview, models.ReviewerAdmin, "tên", keep},
	}
	for _, test := range cases {
		before := product()
		before.Status, before.ReviewedBy, before.RejectionReason = test.status, test.reviewer, "sai giới tính"
		after := before
		changes[test.change](&after)
		pending := AfterSupplierEdit(before, &after)
		want := test.want
		if want == keep {
			want = test.status
		}
		wantPending := test.want != keep || (test.status == models.StatusNeedsReview && test.reviewer == models.ReviewerAdmin)
		if after.Status != want || pending != wantPending {
			t.Errorf("%s/%s đổi %s: got %s %v, want %s %v", test.status, test.reviewer, test.change, after.Status, pending, want, wantPending)
		}
		if test.status == models.StatusRejected && after.Status == models.StatusNeedsReview &&
			(len(after.ReviewNotes) != 1 || after.ReviewNotes[0] != "Gửi lại sau khi bị từ chối: sai giới tính") {
			t.Errorf("thiếu ghi chú gửi lại: %v", after.ReviewNotes)
		}
	}
}

func TestAdminActions(t *testing.T) {
	allowed := map[string][]string{
		models.StatusPending:     {models.StatusApproved, models.StatusRejected},
		models.StatusNeedsReview: {models.StatusApproved, models.StatusRejected, models.StatusHidden},
		models.StatusApproved:    {models.StatusHidden},
		models.StatusRejected:    {},
		models.StatusHidden:      {models.StatusApproved},
	}
	deletable := map[string]bool{models.StatusApproved: true, models.StatusRejected: true, models.StatusHidden: true}
	for from, targets := range allowed {
		for _, to := range []string{models.StatusApproved, models.StatusRejected, models.StatusHidden} {
			if got, want := CanDecide(from, to), slices.Contains(targets, to); got != want {
				t.Errorf("%s -> %s: got %v", from, to, got)
			}
		}
		if CanDelete(from) != deletable[from] {
			t.Errorf("xóa %s: got %v", from, CanDelete(from))
		}
	}
}
