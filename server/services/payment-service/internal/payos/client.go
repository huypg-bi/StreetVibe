// Package payos gọi API payOS (tạo link thanh toán, tra cứu, hủy) và kiểm chữ ký webhook.
package payos

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

// ErrNotConfigured báo thiếu khóa payOS trong .env.
var ErrNotConfigured = errors.New("chưa cấu hình khóa payOS (PAYOS_CLIENT_ID, PAYOS_API_KEY, PAYOS_CHECKSUM_KEY)")

type Client struct {
	clientID, apiKey, checksumKey, baseURL string
	http                                   *http.Client
}

func New(clientID, apiKey, checksumKey, baseURL string) *Client {
	return &Client{
		clientID: clientID, apiKey: apiKey, checksumKey: checksumKey,
		baseURL: strings.TrimRight(baseURL, "/"),
		http:    &http.Client{Timeout: 15 * time.Second},
	}
}

func (c *Client) Configured() bool {
	return c.clientID != "" && c.apiKey != "" && c.checksumKey != ""
}

type Item struct {
	Name     string `json:"name"`
	Quantity int    `json:"quantity"`
	Price    int64  `json:"price"`
}

type CreateInput struct {
	OrderCode   int64
	Amount      int64
	Description string
	Items       []Item
	ReturnURL   string
	CancelURL   string
	ExpiredAt   int64 // unix giây
}

// Link là dữ liệu payOS trả về; QRCode là chuỗi VietQR để tự vẽ mã.
type Link struct {
	Bin           string `json:"bin"`
	AccountNumber string `json:"accountNumber"`
	AccountName   string `json:"accountName"`
	Amount        int64  `json:"amount"`
	Description   string `json:"description"`
	OrderCode     int64  `json:"orderCode"`
	PaymentLinkID string `json:"paymentLinkId"`
	Status        string `json:"status"`
	CheckoutURL   string `json:"checkoutUrl"`
	QRCode        string `json:"qrCode"`
}

// Info là trạng thái giao dịch khi tra cứu.
type Info struct {
	OrderCode    int64  `json:"orderCode"`
	Amount       int64  `json:"amount"`
	AmountPaid   int64  `json:"amountPaid"`
	Status       string `json:"status"` // PENDING, PAID, CANCELLED, EXPIRED, PROCESSING, FAILED
	Transactions []struct {
		Reference string `json:"reference"`
	} `json:"transactions"`
}

func (i Info) Reference() string {
	if len(i.Transactions) > 0 {
		return i.Transactions[0].Reference
	}
	return ""
}

type envelope struct {
	Code string          `json:"code"`
	Desc string          `json:"desc"`
	Data json.RawMessage `json:"data"`
}

func sign(key, data string) string {
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(data))
	return hex.EncodeToString(mac.Sum(nil))
}

func (c *Client) do(method, path string, body interface{}, out interface{}) error {
	if !c.Configured() {
		return ErrNotConfigured
	}
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, c.baseURL+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-client-id", c.clientID)
	req.Header.Set("x-api-key", c.apiKey)
	res, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("không gọi được payOS: %w", err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	var env envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return fmt.Errorf("payOS trả dữ liệu không đọc được (HTTP %d)", res.StatusCode)
	}
	if env.Code != "00" {
		return fmt.Errorf("payOS từ chối [%s]: %s", env.Code, env.Desc)
	}
	if out == nil || len(env.Data) == 0 || string(env.Data) == "null" {
		return nil
	}
	return json.Unmarshal(env.Data, out)
}

// CreateLink tạo link thanh toán và nhận về chuỗi QR.
func (c *Client) CreateLink(in CreateInput) (*Link, error) {
	// payOS yêu cầu chữ ký trên các trường sắp theo thứ tự chữ cái
	data := fmt.Sprintf("amount=%d&cancelUrl=%s&description=%s&orderCode=%d&returnUrl=%s",
		in.Amount, in.CancelURL, in.Description, in.OrderCode, in.ReturnURL)
	body := map[string]interface{}{
		"orderCode":   in.OrderCode,
		"amount":      in.Amount,
		"description": in.Description,
		"items":       in.Items,
		"cancelUrl":   in.CancelURL,
		"returnUrl":   in.ReturnURL,
		"expiredAt":   in.ExpiredAt,
		"signature":   sign(c.checksumKey, data),
	}
	var link Link
	if err := c.do(http.MethodPost, "/v2/payment-requests", body, &link); err != nil {
		return nil, err
	}
	if link.QRCode == "" {
		return nil, errors.New("payOS không trả mã QR")
	}
	return &link, nil
}

// GetInfo tra cứu trạng thái theo orderCode.
func (c *Client) GetInfo(orderCode int64) (*Info, error) {
	var info Info
	if err := c.do(http.MethodGet, fmt.Sprintf("/v2/payment-requests/%d", orderCode), nil, &info); err != nil {
		return nil, err
	}
	return &info, nil
}

// Cancel hủy link chưa trả tiền.
func (c *Client) Cancel(orderCode int64, reason string) error {
	return c.do(http.MethodPost, fmt.Sprintf("/v2/payment-requests/%d/cancel", orderCode),
		map[string]string{"cancellationReason": reason}, nil)
}

// ConfirmWebhook đăng ký URL nhận webhook; payOS sẽ gọi thử URL này nên URL phải truy cập được từ internet.
func (c *Client) ConfirmWebhook(url string) error {
	return c.do(http.MethodPost, "/confirm-webhook", map[string]string{"webhookUrl": url}, nil)
}

// WebhookData là phần data của webhook giao dịch thành công.
type WebhookData struct {
	OrderCode     int64  `json:"orderCode"`
	Amount        int64  `json:"amount"`
	Description   string `json:"description"`
	Reference     string `json:"reference"`
	PaymentLinkID string `json:"paymentLinkId"`
	Code          string `json:"code"`
}

// VerifyWebhook kiểm chữ ký rồi trả dữ liệu; sai chữ ký là lỗi, không được tin nội dung.
func (c *Client) VerifyWebhook(body []byte) (*WebhookData, error) {
	var payload struct {
		Code      string          `json:"code"`
		Success   bool            `json:"success"`
		Data      json.RawMessage `json:"data"`
		Signature string          `json:"signature"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, errors.New("webhook không phải JSON")
	}
	if payload.Signature == "" || len(payload.Data) == 0 {
		return nil, errors.New("webhook thiếu chữ ký hoặc dữ liệu")
	}
	dataString, err := signingString(payload.Data)
	if err != nil {
		return nil, err
	}
	expected := sign(c.checksumKey, dataString)
	if !hmac.Equal([]byte(expected), []byte(strings.ToLower(payload.Signature))) {
		return nil, errors.New("chữ ký webhook không khớp")
	}
	var data WebhookData
	if err := json.Unmarshal(payload.Data, &data); err != nil {
		return nil, err
	}
	// Giao dịch chỉ tính là thành công khi cả webhook lẫn data cùng mã 00
	if payload.Code != "00" || data.Code != "00" {
		return &data, errors.New("webhook không phải giao dịch thành công")
	}
	return &data, nil
}

// signingString nối các trường của data theo thứ tự chữ cái: key=value&key=value.
// Giá trị null thành chuỗi rỗng; số giữ nguyên dạng chữ gốc để không lệch chữ ký.
func signingString(raw json.RawMessage) (string, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var fields map[string]interface{}
	if err := decoder.Decode(&fields); err != nil {
		return "", errors.New("data của webhook không hợp lệ")
	}
	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		var value string
		switch v := fields[key].(type) {
		case nil:
			value = ""
		case string:
			value = v
		case json.Number:
			value = v.String()
		case bool:
			value = fmt.Sprintf("%t", v)
		default:
			encoded, _ := json.Marshal(v)
			value = string(encoded)
		}
		if value == "null" || value == "undefined" {
			value = ""
		}
		parts = append(parts, key+"="+value)
	}
	return strings.Join(parts, "&"), nil
}
