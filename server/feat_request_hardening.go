package main

import (
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
)

var apiMultipartRoutes = map[string]bool{
	"POST /api/files/upload":                  true,
	"POST /api/admin/slider/backgrounds":      true,
	"POST /api/admin/login-background/images": true,
}

var apiBinaryRoutes = map[string]bool{
	"/api/files/upload/chunk": true,
}

func isWriteMethod(m string) bool {
	switch m {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	}
	return false
}

func isReadMethod(m string) bool {
	return m == http.MethodGet || m == http.MethodHead || m == http.MethodOptions
}

func validPortNumber(p string) bool {
	n, err := strconv.Atoi(p)
	return err == nil && n > 0 && n <= 65535
}

func validHostnameChars(h string) bool {
	if h == "" || len(h) > 253 {
		return false
	}
	if strings.Contains(h, "..") {
		return false
	}
	for i := 0; i < len(h); i++ {
		c := h[i]
		ok := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') ||
			c == '-' || c == '.' || c == '_'
		if !ok {
			return false
		}
	}
	return true
}

func validHostHeader(host string) bool {
	host = strings.TrimSpace(host)
	if host == "" || len(host) > 255 {
		return false
	}
	for i := 0; i < len(host); i++ {
		c := host[i]
		if c <= 0x20 || c >= 0x7f || strings.IndexByte("/\\@?#,", c) >= 0 {
			return false
		}
	}
	if strings.HasPrefix(host, "[") {
		if strings.HasSuffix(host, "]") {
			return net.ParseIP(strings.Trim(host, "[]")) != nil
		}
		h, p, err := net.SplitHostPort(host)
		if err != nil || !validPortNumber(p) {
			return false
		}
		return net.ParseIP(strings.Trim(h, "[]")) != nil
	}
	if strings.Count(host, ":") > 1 {
		return net.ParseIP(host) != nil
	}
	if strings.Contains(host, ":") {
		h, p, err := net.SplitHostPort(host)
		if err != nil || !validHostnameChars(h) || !validPortNumber(p) {
			return false
		}
		return true
	}
	return validHostnameChars(host)
}

func parseAllowedHosts(raw string) map[string]bool {
	set := map[string]bool{}
	for _, part := range strings.Split(raw, ",") {
		part = strings.ToLower(strings.TrimSpace(part))
		if part != "" && part != "*" {
			set[part] = true
		}
	}
	return set
}

func requestHostName(host string) string {
	h := strings.ToLower(strings.TrimSpace(host))
	if hh, _, err := net.SplitHostPort(h); err == nil {
		h = hh
	}
	return strings.Trim(h, "[]")
}

func hostInAllowlist(host string, allow map[string]bool) bool {
	if len(allow) == 0 {
		return true
	}
	full := strings.ToLower(strings.TrimSpace(host))
	if allow[full] {
		return true
	}
	name := requestHostName(host)
	if allow[name] {
		return true
	}
	for pat := range allow {
		if strings.HasPrefix(pat, "*.") && strings.HasSuffix(name, pat[1:]) && len(name) > len(pat)-1 {
			return true
		}
	}
	return false
}

func validApiContentType(r *http.Request) string {
	raw := strings.TrimSpace(r.Header.Get("Content-Type"))
	mt := ""
	if raw != "" {
		parsed, _, err := mime.ParseMediaType(raw)
		if err != nil {
			return "Content-Type 格式无效"
		}
		mt = strings.ToLower(parsed)
	}
	key := r.Method + " " + r.URL.Path
	if apiMultipartRoutes[key] {
		if mt != "multipart/form-data" {
			return "该上传接口仅接受 multipart/form-data"
		}
		return ""
	}
	if apiBinaryRoutes[r.URL.Path] {
		if mt != "application/octet-stream" {
			return "分片上传接口仅接受 application/octet-stream"
		}
		return ""
	}
	if mt != "application/json" && !strings.HasSuffix(mt, "+json") {
		return "Content-Type 必须为 application/json"
	}
	return ""
}

func mwRequestHeaderGuard(isAdmin bool, next http.Handler) http.Handler {
	allowHosts := map[string]bool{}
	if !isAdmin {
		allowHosts = parseAllowedHosts(os.Getenv("WX_ALLOWED_HOSTS"))
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodTrace, http.MethodConnect, "TRACK":
			w.Header().Set("Allow", "GET, HEAD, POST, PUT, PATCH, DELETE, OPTIONS")
			fail(w, http.StatusMethodNotAllowed, "不支持的请求方法")
			return
		}
		if !isAdmin {
			if !validHostHeader(r.Host) {
				fail(w, http.StatusBadRequest, "无效的 Host 请求头")
				return
			}
			if len(allowHosts) > 0 && !hostInAllowlist(r.Host, allowHosts) {
				fail(w, http.StatusForbidden, "Host 不在允许访问的域名列表内")
				return
			}
		}
		if len(r.Header) > 128 {
			fail(w, http.StatusRequestHeaderFieldsTooLarge, "请求头数量过多")
			return
		}
		for k, vals := range r.Header {
			if len(k) > 128 {
				fail(w, http.StatusRequestHeaderFieldsTooLarge, "请求头名称过长")
				return
			}
			for _, v := range vals {
				if len(v) > 16384 {
					fail(w, http.StatusRequestHeaderFieldsTooLarge, "请求头内容过长")
					return
				}
			}
		}
		if strings.TrimSpace(r.Header.Get("Proxy")) != "" {
			fail(w, http.StatusBadRequest, "拒绝非法请求头")
			return
		}
		if ce := strings.TrimSpace(r.Header.Get("Content-Encoding")); ce != "" && !strings.EqualFold(ce, "identity") {
			fail(w, http.StatusUnsupportedMediaType, "不支持压缩请求体")
			return
		}
		if pathHasPrefix(r.URL.Path, "/api") && isWriteMethod(r.Method) {
			hasBody := r.ContentLength != 0 || len(r.TransferEncoding) > 0 || strings.TrimSpace(r.Header.Get("Content-Type")) != ""
			if hasBody {
				if msg := validApiContentType(r); msg != "" {
					fail(w, http.StatusUnsupportedMediaType, msg)
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

func refererTrusted(raw, host string, extras map[string]bool) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return false
	}
	if strings.EqualFold(u.Scheme, "http") || strings.EqualFold(u.Scheme, "https") {
		if strings.EqualFold(u.Host, strings.TrimSpace(host)) {
			return true
		}
		origin := strings.ToLower(u.Scheme + "://" + u.Host)
		return extras[origin]
	}
	return false
}

func isHTTPSRequest(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	// X-Forwarded-Proto 可被调用方伪造；只在请求确实来自可信反代时采信，
	// 否则 Cookie 的 Secure 标记可能被降级。
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if !isTrustedProxyIP(normalizeIPString(host)) {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https")
}
