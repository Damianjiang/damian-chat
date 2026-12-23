package main

import (
	"net/http"
	"strings"
)

const (
	challengeSlider  = "slider"
	challengeCaptcha = "captcha"
	challengeNone    = "none"
)

//
// 环境异常判定全部在服务端完成，前端只根据 /api/auth/policy 返回的 challenge 字段渲染对应 UI；
// 验证接口始终按当前模式强制校验，不信任前端自报的模式。
func (a *App) challengeModeFor(r *http.Request) string {
	if a == nil || r == nil {
		return challengeSlider
	}
	mode := ""
	if a.Sec != nil {
		mode = a.Sec.ChallengeMode
	}
	switch mode {
	case ChallengeModeOff:
		return challengeNone
	case ChallengeModeSlider:
		return challengeSlider
	case ChallengeModeCaptcha:
		return challengeCaptcha
	}
	// 1) 请求指纹异常：无头/自动化 UA，或同时缺少 Accept-Language 与 Sec-Fetch-* 头（真实浏览器同源请求必带）
	ua := strings.ToLower(r.Header.Get("User-Agent"))
	for _, bad := range []string{"headless", "phantomjs", "puppeteer", "playwright", "selenium", "webdriver"} {
		if strings.Contains(ua, bad) {
			return challengeCaptcha
		}
	}
	if strings.TrimSpace(r.Header.Get("Accept-Language")) == "" &&
		strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")) == "" &&
		strings.TrimSpace(r.Header.Get("Sec-Fetch-Mode")) == "" &&
		strings.TrimSpace(r.Header.Get("Sec-Fetch-Dest")) == "" {
		return challengeCaptcha
	}
	// 2) 行为异常：同一 IP 近期多次失败，或滑块验证已被锁定（此时改用图形验证码放行正常用户）
	ip := clientIP(r)
	if a.Guard != nil && a.Guard.RecentIPFailures(ip) >= 3 {
		return challengeCaptcha
	}
	if a.Slider != nil && a.Slider.IsLockedOut(ip) {
		return challengeCaptcha
	}
	return challengeSlider
}

type humanCheckResult struct {
	Mode   string
	Passed bool
	Msg    string
	Reason string
}

func (a *App) verifyHuman(r *http.Request, captchaId, captcha, passToken, ip string) humanCheckResult {
	mode := a.challengeModeFor(r)
	if mode == challengeNone {
		return humanCheckResult{Mode: mode, Passed: true}
	}
	if mode == challengeCaptcha {
		if strings.TrimSpace(captcha) == "" {
			return humanCheckResult{Mode: mode, Msg: "请先完成图形验证码验证", Reason: "captcha-missing"}
		}
		if a.Captcha != nil && a.Captcha.Verify(captchaId, captcha, ip) {
			return humanCheckResult{Mode: mode, Passed: true}
		}
		return humanCheckResult{Mode: mode, Msg: "图形验证码错误或已过期，请刷新重试", Reason: "captcha-fail"}
	}
	if a.Slider == nil {
		return humanCheckResult{Mode: mode, Msg: "请先完成滑块验证", Reason: "slider-missing"}
	}
	switch a.Slider.ConsumePass(passToken, ip) {
	case SliderPassOK:
		return humanCheckResult{Mode: mode, Passed: true}
	case SliderPassNotReady:
		return humanCheckResult{Mode: mode, Msg: "安全检测尚未完成，请稍候重试", Reason: "slider-not-ready"}
	default:
		return humanCheckResult{Mode: mode, Msg: "请先完成滑块验证", Reason: "slider-missing"}
	}
}

// failChallenge 返回错误并在响应里附带当前要求的验证方式，前端据此弹出滑块或图形验证码弹窗。
// needCaptcha 兼容旧前端字段（含义：需要完成人机验证）；needSlider 仅在滑块模式为 true。
func failChallenge(w http.ResponseWriter, status int, msg, challenge string) {
	if challenge != challengeCaptcha && challenge != challengeNone {
		challenge = challengeSlider
	}
	writeJSON(w, status, map[string]any{
		"error":       localizeMessage(writerLang(w), msg),
		"challenge":   challenge,
		"needCaptcha": challenge != challengeNone,
		"needSlider":  challenge == challengeSlider,
	})
}
