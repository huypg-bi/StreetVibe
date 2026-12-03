package payos

import (
	"encoding/json"
	"testing"
)

func signedWebhook(t *testing.T, key, data string, mutate func(map[string]interface{})) []byte {
	t.Helper()
	var fields map[string]interface{}
	if err := json.Unmarshal([]byte(data), &fields); err != nil {
		t.Fatal(err)
	}
	str, err := signingString([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	payload := map[string]interface{}{"code": "00", "desc": "success", "success": true, "data": fields, "signature": sign(key, str)}
	if mutate != nil {
		mutate(payload)
	}
	raw, _ := json.Marshal(payload)
	return raw
}

const sample = `{"orderCode":1780000000123,"amount":150000,"description":"SV1780000000123","reference":"FT123","paymentLinkId":"abc","code":"00","desc":"success","counterAccountName":null}`

func TestSigningStringSortsKeysAndBlanksNull(t *testing.T) {
	got, err := signingString([]byte(`{"b":2,"a":"x","c":null,"d":true}`))
	if err != nil {
		t.Fatal(err)
	}
	if want := "a=x&b=2&c=&d=true"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestVerifyWebhookAcceptsValidSignature(t *testing.T) {
	client := New("id", "key", "checksum", "http://x")
	data, err := client.VerifyWebhook(signedWebhook(t, "checksum", sample, nil))
	if err != nil {
		t.Fatalf("webhook hợp lệ bị từ chối: %v", err)
	}
	if data.OrderCode != 1780000000123 || data.Amount != 150000 || data.Reference != "FT123" {
		t.Fatalf("đọc sai dữ liệu: %+v", data)
	}
}

func TestVerifyWebhookRejectsWrongKeyOrTamperedData(t *testing.T) {
	client := New("id", "key", "checksum", "http://x")
	if _, err := client.VerifyWebhook(signedWebhook(t, "wrong-key", sample, nil)); err == nil {
		t.Fatal("webhook ký bằng khóa khác phải bị từ chối")
	}
	tampered := signedWebhook(t, "checksum", sample, func(p map[string]interface{}) {
		p["data"].(map[string]interface{})["amount"] = 1
	})
	if _, err := client.VerifyWebhook(tampered); err == nil {
		t.Fatal("webhook bị sửa số tiền phải bị từ chối")
	}
}

func TestVerifyWebhookRejectsFailedTransaction(t *testing.T) {
	client := New("id", "key", "checksum", "http://x")
	failed := signedWebhook(t, "checksum", sample, func(p map[string]interface{}) { p["code"] = "01" })
	if _, err := client.VerifyWebhook(failed); err == nil {
		t.Fatal("giao dịch không thành công không được tính là đã trả")
	}
}
