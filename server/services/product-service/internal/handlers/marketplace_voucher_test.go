package handlers

import "testing"

func TestVoucherDiscountNeverExceedsCommission(t *testing.T) {
	cases := []struct {
		name                          string
		percent, subtotal, commission float64
		want                          float64
		capped                        bool
	}{
		{"voucher nhỏ hơn phí sàn", 5, 1_000_000, 100_000, 50_000, false},
		{"voucher bằng phí sàn", 10, 1_000_000, 100_000, 100_000, false},
		{"voucher 15% bị chặn ở mức phí sàn 10%", 15, 1_000_000, 100_000, 100_000, true},
		{"phí sàn lẻ được làm tròn xuống", 50, 1_000_000, 99_999.6, 99_999, true},
		{"đơn không có supplier thì không có phí sàn để giảm", 20, 500_000, 0, 0, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, capped := voucherDiscount(tc.percent, tc.subtotal, tc.commission)
			if got != tc.want || capped != tc.capped {
				t.Fatalf("voucherDiscount(%v, %v, %v) = %v, %v; muốn %v, %v", tc.percent, tc.subtotal, tc.commission, got, capped, tc.want, tc.capped)
			}
			if got > tc.commission {
				t.Fatalf("tiền giảm %v vượt phí sàn %v: sàn sẽ lỗ", got, tc.commission)
			}
		})
	}
}
