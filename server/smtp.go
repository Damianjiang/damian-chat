package main

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

type smtpSettings struct {
	Host string
	Port int
	User string
	Pass string
	From string
	SSL  bool
}

// resolveSMTP 统一解析 SMTP 配置：
// 未填服务器时按登录邮箱后缀套用主流邮箱预设（含企业/自定义域名由后台主动选择），
// 也可以完全手工填写主机、端口、加密方式与发件人。
func resolveSMTP(sec *SecuritySettings) (smtpSettings, bool) {
	if sec == nil {
		return smtpSettings{}, false
	}
	user := strings.TrimSpace(sec.SmtpUser)
	pass := strings.TrimSpace(sec.SmtpPass)
	host := strings.TrimSpace(sec.SmtpHost)
	if user == "" || pass == "" {
		return smtpSettings{}, false
	}
	p := smtpProviderFor(user)
	// 手工填写的主机也可能来自预设（管理端选择预设后自动填入），据此补齐 From 约束。
	if hp := smtpProviderByHost(host); hp != nil {
		p = hp
	}
	var port int
	var ssl bool
	if host == "" {
		if p == nil {
			return smtpSettings{}, false
		}
		host, port, ssl = p.Host, p.Port, p.SSL
	} else {
		port, ssl = sec.SmtpPort, sec.SmtpSsl
		if port <= 0 {
			port = 465
		}
		// 常规端口约定：465 为隐式 TLS，587 为 STARTTLS，避免管理端勾错导致连不上。
		if port == 465 {
			ssl = true
		} else if port == 587 {
			ssl = false
		}
	}
	from := strings.TrimSpace(sec.SmtpFrom)
	if p != nil && p.ForceFrom {
		// QQ / 网易 / Gmail 等服务要求 From 与登录账号一致，否则会被判为伪造发件人拒收。
		from = user
	}
	if from == "" {
		from = user
	}
	for _, v := range []string{host, user, pass, from} {
		if strings.ContainsAny(v, "\r\n") {
			return smtpSettings{}, false
		}
	}
	// 进入邮件头的值必须是常规邮箱/主机名，杜绝 SMTP 头注入与被服务商拒收。
	if !validMailHeaderAddress(from) || !validSMTPHost(host) {
		return smtpSettings{}, false
	}
	return smtpSettings{Host: host, Port: port, User: user, Pass: pass, From: from, SSL: ssl}, true
}

// 纯文本验证码邮件，不发送 HTML。
// validMailHeaderAddress 允许「a@b.com」或「显示名 <a@b.com>」两种常规发件人写法，
// 但坚决拒绝换行等可注入邮件头的字符。
func validMailHeaderAddress(v string) bool {
	v = strings.TrimSpace(v)
	if validEmail(v) {
		return true
	}
	lt := strings.LastIndexByte(v, '<')
	if lt < 0 || !strings.HasSuffix(v, ">") || strings.ContainsAny(v, "\r\n") {
		return false
	}
	name := strings.TrimSpace(v[:lt])
	if name == "" || strings.ContainsAny(name, "<>") || len(name) > 128 {
		return false
	}
	return validEmail(strings.TrimSpace(v[lt+1 : len(v)-1]))
}

// headerEmailAddress 从「显示名 <a@b.com>」中提取纯邮箱，供 SMTP MAIL FROM 使用。
func headerEmailAddress(v string) string {
	if lt := strings.LastIndexByte(v, '<'); lt >= 0 && strings.HasSuffix(v, ">") {
		return strings.TrimSpace(v[lt+1 : len(v)-1])
	}
	return strings.TrimSpace(v)
}

// validSMTPHost 只允许常规主机名/IP 字面量，避免把带控制字符或非法符号的配置拼进邮件头与 TLS 握手。
func validSMTPHost(h string) bool {
	if h == "" || len(h) > 253 || strings.ContainsAny(h, "\r\n\t /\\@:") {
		return false
	}
	for i := 0; i < len(h); i++ {
		c := h[i]
		ok := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '.' || c == '-' || c == '[' || c == ']'
		if !ok {
			return false
		}
	}
	return true
}

func verificationMailText(lang, code string) (subject, body string) {
	switch lang {
	case "zhHant":
		subject = "大面聊天 驗證碼"
		body = fmt.Sprintf("你的驗證碼是：%s\r\n10 分鐘內有效。\r\n請勿告訴他人。\r\n如果收件匣沒有收到，請檢查垃圾郵件箱。\r\n若非本人操作請忽略本郵件。\r\n", code)
	case "en":
		subject = "Damian Chat verification code"
		body = fmt.Sprintf("Your verification code is: %s\r\nValid for 10 minutes.\r\nDo not share this code with anyone.\r\nIf you cannot find it in your inbox, please check your spam folder.\r\nIf you did not request this, please ignore this email.\r\n", code)
	default:
		subject = "大面聊天 验证码"
		body = fmt.Sprintf("你的验证码是：%s\r\n10 分钟内有效。\r\n请勿告诉他人。\r\n如果收件箱没有收到，请检查垃圾邮件箱。\r\n若非本人操作请忽略本邮件。\r\n", code)
	}
	return subject, body
}

func testMailText(now time.Time) (subject, body string) {
	subject = "大面聊天 测试邮件"
	body = fmt.Sprintf("这是一封来自大面聊天的测试邮件。\r\n\r\n如果你收到这封邮件，说明邮件服务（SMTP）配置正常，可以正常发送验证码邮件。\r\n发送时间：%s\r\n\r\n请勿回复本邮件。\r\n", now.Format("2006-01-02 15:04:05"))
	return subject, body
}

func sendSMTP(sec *SecuritySettings, to, code, lang string) error {
	subject, body := verificationMailText(lang, code)
	return sendPlainMail(sec, to, subject, body)
}

func sendTestSMTP(sec *SecuritySettings, to string) error {
	subject, body := testMailText(time.Now())
	return sendPlainMail(sec, to, subject, body)
}

func sendPlainMail(sec *SecuritySettings, to, subject, body string) error {
	cfg, ok := resolveSMTP(sec)
	if !ok {
		return errors.New("smtp not configured")
	}
	to = normalizeEmail(to)
	if !validEmail(to) || strings.ContainsAny(to, "\r\n") {
		return errors.New("invalid recipient")
	}
	msg := []byte("From: " + cfg.From + "\r\n" +
		"To: " + to + "\r\n" +
		"Subject: =?UTF-8?B?" + base64Std(subject) + "?=\r\n" +
		"Date: " + time.Now().Format(time.RFC1123Z) + "\r\n" +
		fmt.Sprintf("Message-ID: <%d@%s>\r\n", time.Now().UnixNano(), cfg.Host) +
		"MIME-Version: 1.0\r\n" +
		"Content-Type: text/plain; charset=UTF-8\r\n" +
		"Content-Transfer-Encoding: 8bit\r\n\r\n" + body)

	addr := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	sender := headerEmailAddress(cfg.From)
	auth := smtp.PlainAuth("", cfg.User, cfg.Pass, cfg.Host)
	dialer := &net.Dialer{Timeout: 15 * time.Second}
	deadline := time.Now().Add(30 * time.Second)

	writeAndSend := func(c *smtp.Client) error {
		if err := c.Auth(auth); err != nil {
			return err
		}
		if err := c.Mail(sender); err != nil {
			return err
		}
		if err := c.Rcpt(to); err != nil {
			return err
		}
		wc, err := c.Data()
		if err != nil {
			return err
		}
		if _, err := wc.Write(msg); err != nil {
			_ = wc.Close()
			return err
		}
		if err := wc.Close(); err != nil {
			return err
		}
		return c.Quit()
	}

	if cfg.SSL && cfg.Port != 587 {
		conn, err := tls.DialWithDialer(dialer, "tcp", addr, &tls.Config{
			ServerName: cfg.Host,
			MinVersion: tls.VersionTLS12,
		})
		if err != nil {
			return err
		}
		_ = conn.SetDeadline(deadline)
		c, err := smtp.NewClient(conn, cfg.Host)
		if err != nil {
			_ = conn.Close()
			return err
		}
		defer c.Close()
		return writeAndSend(c)
	}

	conn, err := dialer.Dial("tcp", addr)
	if err != nil {
		return err
	}
	_ = conn.SetDeadline(deadline)
	c, err := smtp.NewClient(conn, cfg.Host)
	if err != nil {
		_ = conn.Close()
		return err
	}
	defer c.Close()
	if ok, _ := c.Extension("STARTTLS"); !ok {
		return errors.New("smtp server does not support STARTTLS")
	}
	if err := c.StartTLS(&tls.Config{ServerName: cfg.Host, MinVersion: tls.VersionTLS12}); err != nil {
		return err
	}
	if ok, _ := c.Extension("AUTH"); !ok {
		return errors.New("smtp server does not support AUTH")
	}
	return writeAndSend(c)
}
