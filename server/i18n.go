package main

import (
	"bufio"
	"context"
	"net"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const (
	langZhHans = "zh-Hans"
	langZhHant = "zh-Hant"
	langEn     = "en"
)

type langCtxKey struct{}

type langResponseWriter struct {
	http.ResponseWriter
	lang string
}

func (lw *langResponseWriter) Lang() string { return lw.lang }

func (lw *langResponseWriter) Unwrap() http.ResponseWriter { return lw.ResponseWriter }

func (lw *langResponseWriter) Flush() {
	if f, ok := lw.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (lw *langResponseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	hj, ok := lw.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, http.ErrNotSupported
	}
	return hj.Hijack()
}

func normalizeSupportedLang(raw string) (string, bool) {
	v := strings.ToLower(strings.TrimSpace(raw))
	if v == "" {
		return "", false
	}
	v = strings.ReplaceAll(v, "_", "-")
	if v == "zh" || strings.HasPrefix(v, "zh-") {
		if strings.Contains(v, "hant") || strings.Contains(v, "-tw") || strings.Contains(v, "-hk") || strings.Contains(v, "-mo") {
			return langZhHant, true
		}
		if v == "zh" || strings.Contains(v, "hans") || strings.Contains(v, "-cn") || strings.Contains(v, "-sg") || strings.Contains(v, "-my") {
			return langZhHans, true
		}
		return langZhHans, true
	}
	if v == "en" || strings.HasPrefix(v, "en-") {
		return langEn, true
	}
	return "", false
}

func bestAcceptLanguage(header string) (string, bool) {
	type candidate struct {
		lang string
		q    float64
		idx  int
	}
	var list []candidate
	parts := strings.Split(header, ",")
	for i, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		tag := p
		q := 1.0
		if semi := strings.Index(p, ";"); semi >= 0 {
			tag = strings.TrimSpace(p[:semi])
			rest := p[semi+1:]
			for _, kv := range strings.Split(rest, ";") {
				kv = strings.TrimSpace(kv)
				if strings.HasPrefix(strings.ToLower(kv), "q=") {
					if f, err := strconv.ParseFloat(strings.TrimSpace(kv[2:]), 64); err == nil {
						q = f
					}
				}
			}
		}
		if q <= 0 {
			continue
		}
		if lang, ok := normalizeSupportedLang(tag); ok {
			list = append(list, candidate{lang: lang, q: q, idx: i})
		}
	}
	if len(list) == 0 {
		return "", false
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].q != list[j].q {
			return list[i].q > list[j].q
		}
		return list[i].idx < list[j].idx
	})
	return list[0].lang, true
}

func resolveRequestLang(r *http.Request) string {
	if r == nil {
		return langZhHans
	}
	for _, h := range []string{r.Header.Get("X-Lang"), r.Header.Get("X-Chat-Lang")} {
		if lang, ok := normalizeSupportedLang(h); ok {
			return lang
		}
	}
	if lang, ok := bestAcceptLanguage(r.Header.Get("Accept-Language")); ok {
		return lang
	}
	return langZhHans
}

func requestLang(r *http.Request) string {
	if r == nil {
		return langZhHans
	}
	if v, ok := r.Context().Value(langCtxKey{}).(string); ok && v != "" {
		return v
	}
	return resolveRequestLang(r)
}

func mwLang(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lang := resolveRequestLang(r)
		ctx := context.WithValue(r.Context(), langCtxKey{}, lang)
		w.Header().Add("Vary", "Accept-Language, X-Lang")
		lw := &langResponseWriter{ResponseWriter: w, lang: lang}
		next.ServeHTTP(lw, r.WithContext(ctx))
	})
}

func writerLang(w http.ResponseWriter) string {
	for i := 0; w != nil && i < 16; i++ {
		if lc, ok := w.(interface{ Lang() string }); ok {
			if l := lc.Lang(); l != "" {
				return l
			}
		}
		if u, ok := w.(interface{ Unwrap() http.ResponseWriter }); ok {
			w = u.Unwrap()
			continue
		}
		break
	}
	return langZhHans
}

func languageHeaderTag(lang string) string {
	switch lang {
	case langZhHant:
		return "zh-TW"
	case langEn:
		return "en"
	default:
		return "zh-CN"
	}
}

type compiledTemplate struct {
	re   *regexp.Regexp
	hant string
	en   string
}

var compiledTemplates []compiledTemplate

func init() {
	for _, tpl := range i18nTemplates {
		quoted := regexp.QuoteMeta(tpl.Src)
		pat := strings.NewReplacer(
			"%dx%d", `(-?\d+)x(-?\d+)`,
			"%d", `(-?\d+)`,
			"%s", `([\s\S]+?)`,
			"%v", `([\s\S]+?)`,
		).Replace(quoted)
		re, err := regexp.Compile("^" + pat + "$")
		if err != nil {
			continue
		}
		compiledTemplates = append(compiledTemplates, compiledTemplate{re: re, hant: tpl.Hant, en: tpl.En})
	}
}

func fillTemplate(tpl string, args []string) string {
	var b strings.Builder
	ai := 0
	for i := 0; i < len(tpl); {
		if tpl[i] == '%' && i+1 < len(tpl) {
			c := tpl[i+1]
			if c == 'd' || c == 's' || c == 'v' {
				if ai < len(args) {
					b.WriteString(args[ai])
					ai++
				}
				i += 2
				continue
			}
		}
		b.WriteByte(tpl[i])
		i++
	}
	return b.String()
}

func localizeMessage(lang, msg string) string {
	if lang == "" || lang == langZhHans || msg == "" {
		return msg
	}
	if lang == langZhHant {
		if v, ok := i18nMessagesHant[msg]; ok {
			return v
		}
	} else if lang == langEn {
		if v, ok := i18nMessagesEn[msg]; ok {
			return v
		}
	}
	for _, tpl := range compiledTemplates {
		m := tpl.re.FindStringSubmatch(msg)
		if m == nil {
			continue
		}
		src := tpl.hant
		if lang == langEn {
			src = tpl.en
		}
		return fillTemplate(src, m[1:])
	}
	return msg
}

func localizeForRequest(r *http.Request, msg string) string {
	return localizeMessage(requestLang(r), msg)
}
