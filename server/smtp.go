package main

import (
	"crypto/tls"
	"fmt"
	"net"
	"net/smtp"
	"strings"
	"time"
)

func sendSMTP(sec *SecuritySettings, to, code, lang string) error {
	host := strings.TrimSpace(sec.SmtpHost)
	port := sec.SmtpPort
	if port <= 0 {
		port = 465
	}
	addr := net.JoinHostPort(host, fmt.Sprintf("%d", port))
	from := strings.TrimSpace(sec.SmtpFrom)
	if from == "" {
		from = strings.TrimSpace(sec.SmtpUser)
	}
	subject := localizeMessage(lang, "大面聊天 验证码")
	bodyTpl := localizeMessage(lang, "你的验证码是：%s\n10 分钟内有效。若非本人操作请忽略本邮件。\r\n")
	body := fmt.Sprintf(bodyTpl, code)
	msg := []byte("From: " + from + "\r\n" +
		"To: " + to + "\r\n" +
		"Subject: =?UTF-8?B?" + base64Std(subject) + "?=\r\n" +
		"MIME-Version: 1.0\r\n" +
		"Content-Type: text/plain; charset=UTF-8\r\n" +
		"Content-Transfer-Encoding: 8bit\r\n\r\n" + body)

	auth := smtp.PlainAuth("", sec.SmtpUser, sec.SmtpPass, host)
	dialer := &net.Dialer{Timeout: 15 * time.Second}

	if sec.SmtpSsl && port != 587 {
		conn, err := tls.DialWithDialer(dialer, "tcp", addr, &tls.Config{ServerName: host})
		if err != nil {
			return err
		}
		c, err := smtp.NewClient(conn, host)
		if err != nil {
			return err
		}
		defer c.Close()
		if err := c.Auth(auth); err != nil {
			return err
		}
		if err := c.Mail(sec.SmtpUser); err != nil {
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
			return err
		}
		if err := wc.Close(); err != nil {
			return err
		}
		return c.Quit()
	}

	conn, err := dialer.Dial("tcp", addr)
	if err != nil {
		return err
	}
	c, err := smtp.NewClient(conn, host)
	if err != nil {
		return err
	}
	defer c.Close()
	if ok, _ := c.Extension("STARTTLS"); ok {
		if err := c.StartTLS(&tls.Config{ServerName: host}); err != nil {
			return err
		}
	}
	if ok, _ := c.Extension("AUTH"); ok {
		if err := c.Auth(auth); err != nil {
			return err
		}
	}
	if err := c.Mail(sec.SmtpUser); err != nil {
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
		return err
	}
	if err := wc.Close(); err != nil {
		return err
	}
	return c.Quit()
}
