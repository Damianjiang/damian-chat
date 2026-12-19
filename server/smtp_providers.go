package main

import "strings"

// smtpProvider 是主流邮箱服务商的常规发信参数预设。
// 参数取自各服务商公开的客户端配置说明；后台可随时手工覆盖主机/端口/加密/发件人。
// ForceFrom 表示服务商要求 From 与登录账号一致（否则常见 553 拒收）。
type smtpProvider struct {
	ID        string   `json:"id"`
	Domains   []string `json:"domains"`
	Host      string   `json:"host"`
	Port      int      `json:"port"`
	SSL       bool     `json:"ssl"`
	ForceFrom bool     `json:"forceFrom"`
}

// 465 = 隐式 SSL/TLS，587 = STARTTLS；与 resolveSMTP 的端口约定保持一致。
var smtpProviders = []smtpProvider{
	{ID: "qq", Domains: []string{"qq.com", "foxmail.com"}, Host: "smtp.qq.com", Port: 465, SSL: true, ForceFrom: true},
	{ID: "netease163", Domains: []string{"163.com"}, Host: "smtp.163.com", Port: 465, SSL: true, ForceFrom: true},
	{ID: "netease126", Domains: []string{"126.com"}, Host: "smtp.126.com", Port: 465, SSL: true, ForceFrom: true},
	{ID: "neteaseYeah", Domains: []string{"yeah.net"}, Host: "smtp.yeah.net", Port: 465, SSL: true, ForceFrom: true},
	{ID: "netease188", Domains: []string{"188.com"}, Host: "smtp.188.com", Port: 465, SSL: true, ForceFrom: true},
	{ID: "gmail", Domains: []string{"gmail.com", "googlemail.com"}, Host: "smtp.gmail.com", Port: 465, SSL: true, ForceFrom: true},
	{ID: "outlook", Domains: []string{"outlook.com", "hotmail.com", "live.com", "live.cn", "msn.com"}, Host: "smtp-mail.outlook.com", Port: 587, SSL: false, ForceFrom: true},
	{ID: "yahoo", Domains: []string{"yahoo.com", "yahoo.co.jp", "yahoo.co.uk", "ymail.com", "rocketmail.com"}, Host: "smtp.mail.yahoo.com", Port: 465, SSL: true, ForceFrom: true},
	{ID: "icloud", Domains: []string{"icloud.com", "me.com", "mac.com"}, Host: "smtp.mail.me.com", Port: 587, SSL: false, ForceFrom: true},
	{ID: "aol", Domains: []string{"aol.com"}, Host: "smtp.aol.com", Port: 465, SSL: true, ForceFrom: true},
	{ID: "sina", Domains: []string{"sina.com", "sina.cn", "vip.sina.com"}, Host: "smtp.sina.com", Port: 465, SSL: true, ForceFrom: true},
	{ID: "sohu", Domains: []string{"sohu.com", "vip.sohu.com"}, Host: "smtp.sohu.com", Port: 465, SSL: true, ForceFrom: true},
	{ID: "139", Domains: []string{"139.com"}, Host: "smtp.139.com", Port: 465, SSL: true, ForceFrom: true},
	{ID: "aliyun", Domains: []string{"aliyun.com"}, Host: "smtp.aliyun.com", Port: 465, SSL: true, ForceFrom: true},
	{ID: "tom", Domains: []string{"tom.com"}, Host: "smtp.tom.com", Port: 465, SSL: true, ForceFrom: true},
	{ID: "21cn", Domains: []string{"21cn.com"}, Host: "smtp.21cn.com", Port: 465, SSL: true, ForceFrom: true},
	{ID: "zoho", Domains: []string{"zoho.com", "zohomail.com"}, Host: "smtp.zoho.com", Port: 465, SSL: true, ForceFrom: true},
	{ID: "fastmail", Domains: []string{"fastmail.com", "fastmail.fm"}, Host: "smtp.fastmail.com", Port: 465, SSL: true, ForceFrom: true},
	{ID: "yandex", Domains: []string{"yandex.com", "yandex.ru", "ya.ru"}, Host: "smtp.yandex.com", Port: 465, SSL: true, ForceFrom: true},
	{ID: "mailru", Domains: []string{"mail.ru", "inbox.ru", "bk.ru", "list.ru"}, Host: "smtp.mail.ru", Port: 465, SSL: true, ForceFrom: true},
	{ID: "gmx", Domains: []string{"gmx.com", "gmx.de", "gmx.net"}, Host: "mail.gmx.com", Port: 587, SSL: false, ForceFrom: true},
	// 企业/自定义域名邮箱：无法靠后缀自动识别，由管理员在后台主动选择或手工填写。
	{ID: "exmail", Domains: []string{}, Host: "smtp.exmail.qq.com", Port: 465, SSL: true, ForceFrom: true},
	{ID: "aliyunQiye", Domains: []string{}, Host: "smtp.qiye.aliyun.com", Port: 465, SSL: true, ForceFrom: true},
	{ID: "mxhichina", Domains: []string{}, Host: "smtp.mxhichina.com", Port: 465, SSL: true, ForceFrom: true},
	{ID: "neteaseQiye", Domains: []string{}, Host: "smtp.qiye.163.com", Port: 465, SSL: true, ForceFrom: true},
	{ID: "microsoft365", Domains: []string{}, Host: "smtp.office365.com", Port: 587, SSL: false, ForceFrom: true},
}

// smtpProviderFor 按登录邮箱后缀匹配预设；无匹配返回 nil（后台可手工配置）。
func smtpProviderFor(email string) *smtpProvider {
	d := emailDomain(email)
	if d == "" {
		return nil
	}
	for i := range smtpProviders {
		for _, dom := range smtpProviders[i].Domains {
			if strings.EqualFold(d, dom) {
				return &smtpProviders[i]
			}
		}
	}
	return nil
}

// smtpProviderByHost 用于识别后台「选预设后自动填入主机」的场景。
func smtpProviderByHost(host string) *smtpProvider {
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" {
		return nil
	}
	for i := range smtpProviders {
		if strings.EqualFold(smtpProviders[i].Host, host) {
			return &smtpProviders[i]
		}
	}
	return nil
}

// smtpProvidersPayload 供管理后台下拉选择；Domains 为空表示企业/自定义域名需手动选择。
func smtpProvidersPayload() []map[string]any {
	out := make([]map[string]any, 0, len(smtpProviders))
	for _, p := range smtpProviders {
		out = append(out, map[string]any{
			"id":        p.ID,
			"domains":   p.Domains,
			"host":      p.Host,
			"port":      p.Port,
			"ssl":       p.SSL,
			"forceFrom": p.ForceFrom,
		})
	}
	return out
}
