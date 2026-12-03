package handlers

import (
	"strings"
	"sync"
	"time"
)

const (
	loginWindow   = 15 * time.Minute
	maxPerAccount = 5  // số lần sai cho một email từ một IP
	maxPerIP      = 30 // số lần sai cho một IP, chặn việc thử lần lượt nhiều email
)

type loginBucket struct {
	count int
	reset time.Time
}

// loginLimiter chống dò mật khẩu. Lưu trong bộ nhớ: đủ cho một instance auth-service.
type loginLimiter struct {
	mu      sync.Mutex
	buckets map[string]*loginBucket
	now     func() time.Time
}

func newLoginLimiter() *loginLimiter {
	return &loginLimiter{buckets: map[string]*loginBucket{}, now: time.Now}
}

func accountKey(email, ip string) string {
	return "account:" + strings.ToLower(strings.TrimSpace(email)) + "|" + ip
}

func ipKey(ip string) string { return "ip:" + ip }

func (l *loginLimiter) bucket(key string, now time.Time) *loginBucket {
	b := l.buckets[key]
	if b == nil || !now.Before(b.reset) {
		b = &loginBucket{reset: now.Add(loginWindow)}
		l.buckets[key] = b
	}
	return b
}

// attempt giữ chỗ một lượt thử trước khi kiểm mật khẩu, nên gửi nhiều yêu cầu cùng lúc cũng không vượt hạn mức.
// Trả về thời gian phải chờ; bằng 0 nghĩa là được thử.
func (l *loginLimiter) attempt(email, ip string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if len(l.buckets) > 10000 {
		for key, b := range l.buckets {
			if !now.Before(b.reset) {
				delete(l.buckets, key)
			}
		}
	}
	account, address := l.bucket(accountKey(email, ip), now), l.bucket(ipKey(ip), now)
	if account.count >= maxPerAccount {
		return account.reset.Sub(now)
	}
	if address.count >= maxPerIP {
		return address.reset.Sub(now)
	}
	account.count++
	address.count++
	return 0
}

// release trả lại lượt vừa giữ khi lần thử không phải là sai mật khẩu.
func (l *loginLimiter) release(email, ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, key := range []string{accountKey(email, ip), ipKey(ip)} {
		if b := l.buckets[key]; b != nil && b.count > 0 {
			b.count--
		}
	}
}

// success xóa số lần sai của tài khoản sau khi đăng nhập đúng.
func (l *loginLimiter) success(email, ip string) {
	l.release(email, ip)
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.buckets, accountKey(email, ip))
}
