package main

import (
	"context"
	"encoding/base64"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
)

type App struct {
	Dir     string
	WebRoot string

	Store     *DataStore
	Sec       *SecuritySettings
	GroupCfg  *GroupConfig
	Welcome   *WelcomeNoticeStore
	Log       *LogService
	AdminKey  string
	StartedAt time.Time

	Guard      *LoginGuard
	EmailCodes *EmailCodeService
	ActionRL   *ActionRateLimiter
	FloodRL    *MessageFloodLimiter
	Captcha    *CaptchaService
	Slider     *SliderService

	SliderBgs *SliderBackgroundStore
	LoginBg   *LoginBackgroundStore
	Files     *FileStore
	Feedback  *FeedbackStore
	Honey     *HoneypotService
	Sw        *SensitiveWordService
	Hub       *Hub

	AdminAuth *AdminAuthService
	FW        *firewallState

	HubMaxConnections int
	HubMaxPerUser     int

	extraOrigin []string
}

func base64Std(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

type ctxKey string

const claimsKey ctxKey = "claims"

func setClaims(r *http.Request, c *Claims) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), claimsKey, c))
}

func currentClaims(r *http.Request) *Claims {
	if v, ok := r.Context().Value(claimsKey).(*Claims); ok {
		return v
	}
	return nil
}

func currentUserID(r *http.Request) string {
	if c := currentClaims(r); c != nil {
		return c.Sub
	}
	return ""
}

func currentSid(r *http.Request) string {
	if c := currentClaims(r); c != nil {
		return c.Sid
	}
	return ""
}

var trustedProxyNets = func() []*net.IPNet {
	nets := []*net.IPNet{}
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s == "" {
			return
		}
		if strings.Contains(s, "/") {
			if _, n, err := net.ParseCIDR(s); err == nil {
				nets = append(nets, n)
			}
			return
		}
		if ip := net.ParseIP(s); ip != nil {
			bits := 32
			if ip.To4() == nil {
				bits = 128
			}
			nets = append(nets, &net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)})
		}
	}
	for _, part := range strings.Split(os.Getenv("WX_TRUSTED_PROXIES"), ",") {
		add(part)
	}
	_, lo4, _ := net.ParseCIDR("127.0.0.0/8")
	_, lo6, _ := net.ParseCIDR("::1/128")
	if lo4 != nil {
		nets = append(nets, lo4)
	}
	if lo6 != nil {
		nets = append(nets, lo6)
	}
	return nets
}()

func normalizeIPString(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
		s = s[1 : len(s)-1]
	}
	if i := strings.IndexByte(s, '%'); i >= 0 {
		s = s[:i]
	}
	ip := net.ParseIP(s)
	if ip == nil {
		return ""
	}
	if v4 := ip.To4(); v4 != nil {
		return v4.String()
	}
	return ip.String()
}

func isTrustedProxyIP(ipStr string) bool {
	ip := net.ParseIP(ipStr)
	if ip == nil {
		return false
	}
	for _, n := range trustedProxyNets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

// remoteIP 只取真实 TCP 对端地址，绝不被任何请求头影响。
// 「仅本机访问」这类安全边界必须用它判断，不能让伪造头把外部请求伪装成 127.0.0.1。
func remoteIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if ip := normalizeIPString(host); ip != "" {
		return ip
	}
	return host
}

// trustProxyHeaders 仅当部署者显式声明「反代会覆盖这些头」时才启用，避免客户端伪造 IP 绕过防火墙/限速。
func trustProxyHeaders() bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("WX_TRUST_PROXY_HEADERS")))
	return v == "1" || v == "true" || v == "yes"
}

func clientIP(r *http.Request) string {
	remote := remoteIP(r)
	if !isTrustedProxyIP(remote) {
		return remote
	}
	// 可信反代：按标准 XFF 链从右往左找第一个非可信代理地址（最接近真实来源且不可被客户端伪造）。
	if xff := strings.Join(r.Header.Values("X-Forwarded-For"), ","); xff != "" {
		parts := strings.Split(xff, ",")
		for i := len(parts) - 1; i >= 0; i-- {
			p := normalizeIPString(parts[i])
			if p == "" {
				continue
			}
			if isTrustedProxyIP(p) {
				continue
			}
			return p
		}
	}
	if trustProxyHeaders() {
		for _, name := range []string{"X-Real-IP", "CF-Connecting-IP"} {
			if p := normalizeIPString(r.Header.Get(name)); p != "" && !isLoopbackIP(p) {
				return p
			}
		}
	}
	return remote
}

func isLoopbackIP(ipStr string) bool {
	ip := net.ParseIP(ipStr)
	return ip != nil && ip.IsLoopback()
}

func (a *App) findUser(r *http.Request) *User {
	uid := currentUserID(r)
	if uid == "" {
		return nil
	}
	return a.Store.Users[uid]
}

func requireUserID(w http.ResponseWriter, r *http.Request) string {
	uid := currentUserID(r)
	if uid == "" {
		fail(w, http.StatusUnauthorized, "未认证")
		return ""
	}
	return uid
}

func userAgentHeader(r *http.Request) string { return r.UserAgent() }

func bearerToken(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if len(h) > 7 && strings.EqualFold(h[:7], "Bearer ") {
		return strings.TrimSpace(h[7:])
	}
	return ""
}

func pathHasPrefix(p, prefix string) bool {
	if p == prefix {
		return true
	}
	if strings.HasPrefix(p, prefix) {
		if strings.HasSuffix(prefix, "/") {
			return true
		}
		if len(p) > len(prefix) && p[len(prefix)] == '/' {
			return true
		}
	}
	return false
}
