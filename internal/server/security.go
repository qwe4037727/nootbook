package server

import (
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// validatePublicURL 校验 BaseURL 不会指向内网/回环/链路本地地址（SSRF 防护）。
// 允许 127.0.0.0/8（本地 LLM/Ollama 等），但阻断 10/8、172.16/12、192.168/16、169.254/16、CGNAT。
func validatePublicURL(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errInvalidBaseURL
	}
	host := u.Hostname()
	if host == "" {
		return errInvalidBaseURL
	}
	ips, err := net.LookupIP(host)
	if err != nil {
		// DNS 不可用时放行：直连 IP 字面量的拦截不依赖 DNS（IP 字面量直接命中
		// isBlockedIP），仅牺牲对"解析后再变址"这类攻击的防护，不因网络故障阻塞配置保存。
		return nil
	}
	for _, ip := range ips {
		if isBlockedIP(ip) {
			return errPrivateURL
		}
	}
	return nil
}

var (
	errInvalidBaseURL = &urlValidationError{"Base URL 需要是 http:// 或 https:// 地址"}
	errPrivateURL    = &urlValidationError{"Base URL 不能指向内网或保留地址"}
)

type urlValidationError struct{ msg string }

func (e *urlValidationError) Error() string { return e.msg }

// isBlockedIP 判断 IP 是否在禁止范围（回环除外——本地 LLM 合法）。
func isBlockedIP(ip net.IP) bool {
	if ip.IsLoopback() {
		return false
	}
	if ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsUnspecified() || ip.IsMulticast() {
		return true
	}
	// CGNAT 100.64.0.0/10
	if ip.To4() != nil && ip.To4()[0] == 100 && ip.To4()[1] >= 64 && ip.To4()[1] <= 127 {
		return true
	}
	return false
}

// rateLimiter 是简单的每 IP 令牌桶限流器。
type rateLimiter struct {
	mu      sync.Mutex
	buckets map[string]*tokenBucket
	rate    float64       // tokens per second
	burst   int           // max tokens
	ttl     time.Duration // idle bucket expiry
}

type tokenBucket struct {
	tokens float64
	last   time.Time
}

func newRateLimiter(rate float64, burst int) *rateLimiter {
	return &rateLimiter{
		buckets: make(map[string]*tokenBucket),
		rate:    rate,
		burst:   burst,
		ttl:     5 * time.Minute,
	}
}

func (rl *rateLimiter) Allow(key string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	now := time.Now()
	b, ok := rl.buckets[key]
	if !ok {
		b = &tokenBucket{tokens: float64(rl.burst), last: now}
		rl.buckets[key] = b
	} else if now.Sub(b.last) > rl.ttl {
		b.tokens = float64(rl.burst)
		b.last = now
	}
	elapsed := now.Sub(b.last).Seconds()
	b.tokens = min(b.tokens+elapsed*rl.rate, float64(rl.burst))
	b.last = now
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

func (rl *rateLimiter) cleanup() {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	now := time.Now()
	for k, b := range rl.buckets {
		if now.Sub(b.last) > rl.ttl {
			delete(rl.buckets, k)
		}
	}
}

// rateLimit 返回一个中间件，对昂贵端点（LLM 调用、图像生成、任务创建）按 IP 限流。
func (s *Server) rateLimit(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.limiter != nil && !s.limiter.Allow(r.RemoteAddr) {
			writeError(w, http.StatusTooManyRequests, "请求过于频繁，请稍后再试")
			return
		}
		next(w, r)
	}
}
