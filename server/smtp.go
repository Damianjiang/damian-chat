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

// resolveSMTP 统一解析 SMTP 配置：QQ / Foxmail 邮箱自动使用 smtp.qq.com:465 SSL，
// 管理端只需要填写邮箱地址和授权码。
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
	if host == "" && isQQMailbox(user) {
		host = "smtp.qq.com"
	}
	if host == "" {
		return smtpSettings{}, false
	}
	port := sec.SmtpPort
	if port <= 0 {
		port = 465
	}
	ssl := sec.SmtpSsl
	from := strings.TrimSpace(sec.SmtpFrom)
	if isQQMailbox(user) && strings.EqualFold(host, "smtp.qq.com") {
		if port <= 0 {
			port = 465
		}
		if port == 465 {
			ssl = true
		}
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
	return smtpSettings{Host: host, Port: port, User: user, Pass: pass, From: from, SSL: ssl}, true
}

// 纯文本验证码邮件，不发送 HTML。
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
	body = fmt.Sprintf("这是一封来自大面聊天的测试邮件。\r\n\r\n如果你收到这封邮件，说明 QQ 邮箱 SMTP 配置正常，可以正常发送验证码邮件。\r\n发送时间：%s\r\n\r\n请勿回复本邮件。\r\n", now.Format("2006-01-02 15:04:05"))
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
	auth := smtp.PlainAuth("", cfg.User, cfg.Pass, cfg.Host)
	dialer := &net.Dialer{Timeout: 15 * time.Second}
	deadline := time.Now().Add(30 * time.Second)

	writeAndSend := func(c *smtp.Client) error {
		if err := c.Auth(auth); err != nil {
			return err
		}
		if err := c.Mail(cfg.User); err != nil {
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