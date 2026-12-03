// Package cloudinary tải ảnh lên Cloudinary và nhận diện ảnh thuộc về hệ thống.
// Dùng khi deploy lên nơi không có ổ đĩa lâu dài; không cấu hình thì ảnh vẫn lưu trên đĩa như cũ.
package cloudinary

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	defaultFolder  = "streetvibe"
	defaultAPIBase = "https://api.cloudinary.com"
	deliveryHost   = "res.cloudinary.com"
)

var (
	safeName    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	versionPart = regexp.MustCompile(`^v\d+$`)
)

type Client struct {
	Cloud   string
	Folder  string
	APIBase string
	key     string
	secret  string
	http    *http.Client
}

// Parse đọc chuỗi CLOUDINARY_URL dạng cloudinary://<api_key>:<api_secret>@<cloud_name>.
// Chuỗi rỗng trả về nil, nil: không dùng Cloudinary.
func Parse(rawURL, folder string) (*Client, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return nil, nil
	}
	// Không đưa lỗi gốc vào thông báo: nó chứa nguyên chuỗi có api_secret
	invalid := errors.New("CLOUDINARY_URL phải có dạng cloudinary://<api_key>:<api_secret>@<cloud_name>")
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Scheme != "cloudinary" || parsed.Host == "" || parsed.User == nil {
		return nil, invalid
	}
	secret, ok := parsed.User.Password()
	if !ok || secret == "" || parsed.User.Username() == "" || strings.ContainsAny(secret, "<>*") {
		return nil, invalid
	}
	folder = strings.Trim(strings.TrimSpace(folder), "/")
	if folder == "" {
		folder = defaultFolder
	}
	if !safeName.MatchString(folder) {
		return nil, errors.New("CLOUDINARY_FOLDER chỉ gồm chữ, số, dấu chấm, gạch ngang, gạch dưới")
	}
	return &Client{
		Cloud: parsed.Host, Folder: folder, APIBase: defaultAPIBase,
		key: parsed.User.Username(), secret: secret, http: &http.Client{Timeout: 60 * time.Second},
	}, nil
}

// sign ký các tham số theo quy tắc của Cloudinary: sắp theo tên, nối bằng &, thêm api_secret rồi băm SHA-1.
func sign(params map[string]string, secret string) string {
	keys := make([]string, 0, len(params))
	for key := range params {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	pairs := make([]string, len(keys))
	for i, key := range keys {
		pairs[i] = key + "=" + params[key]
	}
	sum := sha1.Sum([]byte(strings.Join(pairs, "&") + secret))
	return hex.EncodeToString(sum[:])
}

// Upload tải một ảnh lên thư mục của dự án và trả về địa chỉ https công khai.
func (c *Client) Upload(ctx context.Context, fileName string, content io.Reader) (string, error) {
	name := strings.TrimSuffix(fileName, path.Ext(fileName))
	if !safeName.MatchString(name) {
		return "", fmt.Errorf("tên file không hợp lệ: %q", fileName)
	}
	params := map[string]string{
		"public_id":    c.Folder + "/" + name,
		"asset_folder": c.Folder,
		"timestamp":    strconv.FormatInt(time.Now().Unix(), 10),
	}
	body := &bytes.Buffer{}
	form := multipart.NewWriter(body)
	for key, value := range params {
		if err := form.WriteField(key, value); err != nil {
			return "", err
		}
	}
	_ = form.WriteField("api_key", c.key)
	_ = form.WriteField("signature", sign(params, c.secret))
	part, err := form.CreateFormFile("file", fileName)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(part, content); err != nil {
		return "", err
	}
	if err := form.Close(); err != nil {
		return "", err
	}

	endpoint := fmt.Sprintf("%s/v1_1/%s/image/upload", c.APIBase, url.PathEscape(c.Cloud))
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, body)
	if err != nil {
		return "", err
	}
	request.Header.Set("Content-Type", form.FormDataContentType())
	res, err := c.http.Do(request)
	if err != nil {
		return "", fmt.Errorf("không kết nối được Cloudinary: %w", err)
	}
	defer res.Body.Close()
	var out struct {
		SecureURL string `json:"secure_url"`
		Error     struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	decodeErr := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&out)
	if res.StatusCode != http.StatusOK || decodeErr != nil || out.SecureURL == "" {
		return "", fmt.Errorf("Cloudinary trả mã %d: %s", res.StatusCode, out.Error.Message)
	}
	return out.SecureURL, nil
}

// Owns cho biết địa chỉ có đúng là ảnh trong thư mục dự án trên cloud của mình.
// Chỉ những địa chỉ này mới được server tải về, nên người dùng không điều khiển được server gọi đi đâu.
func (c *Client) Owns(raw string) bool {
	if c == nil {
		return false
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "https" || parsed.Host != deliveryHost || parsed.User != nil ||
		parsed.RawQuery != "" || parsed.RawPath != "" {
		return false
	}
	// /<cloud>/image/upload/v<số>/<folder>/<tên file>
	parts := strings.Split(strings.TrimPrefix(parsed.Path, "/"), "/")
	return len(parts) == 6 && parts[0] == c.Cloud && parts[1] == "image" && parts[2] == "upload" &&
		versionPart.MatchString(parts[3]) && parts[4] == c.Folder && safeName.MatchString(parts[5])
}
