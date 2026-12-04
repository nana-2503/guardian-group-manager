package web

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const (
	sessionCookieName = "gg_admin_session"
	maxLoginFailures  = 5
	loginFailWindow   = 10 * time.Minute
	loginLockout      = 10 * time.Minute
)

var (
	errInvalidCredentials = errors.New("用户名或密码错误")
	errTooManyAttempts    = errors.New("登录尝试过于频繁，请稍后再试")
)

type loginFailure struct {
	count int
	since time.Time
	until time.Time
}

type authStore struct {
	mu       sync.Mutex
	username string
	hash     []byte
	prehash  bool
	ttl      time.Duration
	sessions map[string]time.Time
	failures map[string]loginFailure
	now      func() time.Time
}

// newAuthStore 接受明文密码或 bcrypt 哈希（$2a$/$2b$/$2y$ 开头）。
func newAuthStore(username, password string, ttl time.Duration) *authStore {
	a := &authStore{
		username: username,
		ttl:      ttl,
		sessions: make(map[string]time.Time),
		failures: make(map[string]loginFailure),
		now:      time.Now,
	}
	if isBcryptHash(password) {
		a.hash = []byte(password)
		return a
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		// bcrypt 只支持 72 字节以内，超长密码先做 SHA-256。
		sum := sha256.Sum256([]byte(password))
		a.prehash = true
		hash, _ = bcrypt.GenerateFromPassword([]byte(hex.EncodeToString(sum[:])), bcrypt.DefaultCost)
	}
	a.hash = hash
	return a
}

func isBcryptHash(value string) bool {
	return strings.HasPrefix(value, "$2a$") || strings.HasPrefix(value, "$2b$") || strings.HasPrefix(value, "$2y$")
}

func (a *authStore) verifyPassword(password string) bool {
	input := []byte(password)
	if a.prehash {
		sum := sha256.Sum256(input)
		input = []byte(hex.EncodeToString(sum[:]))
	}
	return bcrypt.CompareHashAndPassword(a.hash, input) == nil
}

func (a *authStore) login(ip, username, password string) (string, error) {
	if !a.allowAttempt(ip) {
		return "", errTooManyAttempts
	}
	userOK := subtle.ConstantTimeCompare(
		[]byte(strings.ToLower(strings.TrimSpace(username))),
		[]byte(strings.ToLower(a.username)),
	) == 1
	passOK := a.verifyPassword(password)
	if !userOK || !passOK {
		a.recordFailure(ip)
		return "", errInvalidCredentials
	}
	a.clearFailures(ip)

	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)

	a.mu.Lock()
	now := a.nowLocked()
	a.sessions[token] = now.Add(a.ttl)
	a.mu.Unlock()
	return token, nil
}

func (a *authStore) authenticated(r *http.Request) bool {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil || cookie.Value == "" {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	expires, ok := a.sessions[cookie.Value]
	if !ok {
		return false
	}
	if a.nowLocked().After(expires) {
		delete(a.sessions, cookie.Value)
		return false
	}
	return true
}

func (a *authStore) logout(token string) {
	if token == "" {
		return
	}
	a.mu.Lock()
	delete(a.sessions, token)
	a.mu.Unlock()
}

func (a *authStore) allowAttempt(ip string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	f, ok := a.failures[ip]
	if !ok {
		return true
	}
	now := a.nowLocked()
	if f.until.After(now) {
		return false
	}
	if now.Sub(f.since) > loginFailWindow {
		delete(a.failures, ip)
	}
	return true
}

func (a *authStore) recordFailure(ip string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.nowLocked()
	f := a.failures[ip]
	if f.since.IsZero() || now.Sub(f.since) > loginFailWindow {
		f = loginFailure{since: now}
	}
	f.count++
	if f.count >= maxLoginFailures {
		f.until = now.Add(loginLockout)
	}
	a.failures[ip] = f
}

func (a *authStore) clearFailures(ip string) {
	a.mu.Lock()
	delete(a.failures, ip)
	a.mu.Unlock()
}

// nowLocked 清理过期会话与失败记录；调用方必须持有 a.mu。
func (a *authStore) nowLocked() time.Time {
	now := a.now()
	for token, expires := range a.sessions {
		if now.After(expires) {
			delete(a.sessions, token)
		}
	}
	for ip, f := range a.failures {
		if !f.until.IsZero() && now.After(f.until) && now.Sub(f.since) > loginFailWindow {
			delete(a.failures, ip)
		}
	}
	return now
}

func setSessionCookie(w http.ResponseWriter, r *http.Request, token string, ttl time.Duration) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   requestIsHTTPS(r),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(ttl.Seconds()),
	})
}

func clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

func requestIsHTTPS(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https")
}

func clientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		if i := strings.IndexByte(xff, ','); i >= 0 {
			xff = xff[:i]
		}
		if ip := strings.TrimSpace(xff); ip != "" {
			return ip
		}
	}
	if ip := strings.TrimSpace(r.Header.Get("X-Real-IP")); ip != "" {
		return ip
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}
