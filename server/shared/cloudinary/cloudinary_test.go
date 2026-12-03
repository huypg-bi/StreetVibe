package cloudinary

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	if c, err := Parse("", ""); c != nil || err != nil {
		t.Fatal("không cấu hình thì không dùng Cloudinary")
	}
	c, err := Parse("cloudinary://123:s3cret@mycloud", "")
	if err != nil || c.Cloud != "mycloud" || c.Folder != "streetvibe" {
		t.Fatalf("parse sai: %+v %v", c, err)
	}
	for _, bad := range []string{"https://123:s@mycloud", "cloudinary://mycloud", "cloudinary://123@mycloud", "cloudinary://<api_key>:<api_secret>@mycloud", "cloudinary://1:**********@mycloud"} {
		if _, err := Parse(bad, ""); err == nil {
			t.Errorf("phải từ chối %q", bad)
		} else if strings.Contains(err.Error(), "s3cret") {
			t.Error("lỗi không được lộ secret")
		}
	}
}

func TestUploadSignsRequest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1_1/mycloud/image/upload" {
			t.Errorf("sai đường dẫn %s", r.URL.Path)
		}
		file, _, err := r.FormFile("file")
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(file)
		signed := "asset_folder=streetvibe&public_id=streetvibe/abc-1&timestamp=" + r.FormValue("timestamp") + "s3cret"
		sum := sha1.Sum([]byte(signed))
		if r.FormValue("signature") != hex.EncodeToString(sum[:]) || r.FormValue("api_key") != "123" || string(data) != "ảnh" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"message":"Invalid Signature"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"secure_url":"https://res.cloudinary.com/mycloud/image/upload/v1/streetvibe/abc-1.png"}`))
	}))
	defer server.Close()
	c, _ := Parse("cloudinary://123:s3cret@mycloud", "")
	c.APIBase = server.URL
	got, err := c.Upload(context.Background(), "abc-1.png", strings.NewReader("ảnh"))
	if err != nil || !c.Owns(got) {
		t.Fatalf("upload: %q %v", got, err)
	}
}

func TestOwns(t *testing.T) {
	c, _ := Parse("cloudinary://123:s@mycloud", "streetvibe")
	if !c.Owns("https://res.cloudinary.com/mycloud/image/upload/v1733/streetvibe/17-ab.jpg") {
		t.Fatal("ảnh của mình phải được nhận")
	}
	for _, bad := range []string{
		"http://res.cloudinary.com/mycloud/image/upload/v1/streetvibe/a.jpg",
		"https://res.cloudinary.com/other/image/upload/v1/streetvibe/a.jpg",
		"https://res.cloudinary.com/mycloud/image/upload/v1/veggiepal/a.jpg",
		"https://res.cloudinary.com/mycloud/image/fetch/v1/streetvibe/a.jpg",
		"https://res.cloudinary.com/mycloud/image/upload/v1/streetvibe/%2e%2e%2fa.jpg",
		"https://res.cloudinary.com/mycloud/image/upload/v1/streetvibe/a.jpg?x=1",
		"https://res.cloudinary.com.evil.com/mycloud/image/upload/v1/streetvibe/a.jpg",
		"https://x@res.cloudinary.com/mycloud/image/upload/v1/streetvibe/a.jpg",
	} {
		if c.Owns(bad) {
			t.Errorf("không được nhận %q", bad)
		}
	}
	var none *Client
	if none.Owns("https://res.cloudinary.com/mycloud/image/upload/v1/streetvibe/a.jpg") {
		t.Fatal("chưa cấu hình thì không nhận ảnh ngoài")
	}
}
