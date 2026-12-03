package handlers

import (
	"fmt"
	"testing"
	"time"
)

func TestLoginLimiterBlocksAfterFiveFailures(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	l := newLoginLimiter()
	l.now = func() time.Time { return now }

	for i := 0; i < maxPerAccount; i++ {
		if wait := l.attempt("A@x.com", "1.1.1.1"); wait != 0 {
			t.Fatalf("lần %d bị chặn sớm", i+1)
		}
	}
	if l.attempt("a@x.com ", "1.1.1.1") == 0 {
		t.Fatal("lần thứ 6 phải bị chặn, không phân biệt hoa thường")
	}
	if l.attempt("a@x.com", "2.2.2.2") != 0 {
		t.Fatal("người khác IP không được bị khóa lây")
	}
	now = now.Add(loginWindow)
	if l.attempt("a@x.com", "1.1.1.1") != 0 {
		t.Fatal("hết thời gian chờ phải thử lại được")
	}
}

func TestLoginLimiterSuccessResetsAccount(t *testing.T) {
	l := newLoginLimiter()
	for i := 0; i < 100; i++ {
		if l.attempt("a@x.com", "1.1.1.1") != 0 {
			t.Fatalf("đăng nhập đúng liên tục không được bị chặn (lần %d)", i+1)
		}
		l.success("a@x.com", "1.1.1.1")
	}
}

func TestLoginLimiterCapsOneIPAcrossEmails(t *testing.T) {
	l := newLoginLimiter()
	for i := 0; i < maxPerIP; i++ {
		l.attempt(fmt.Sprintf("u%d@x.com", i), "9.9.9.9")
	}
	if l.attempt("new@x.com", "9.9.9.9") == 0 {
		t.Fatal("một IP thử quá nhiều email phải bị chặn")
	}
}
