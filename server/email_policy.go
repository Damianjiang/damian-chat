package main

import "strings"

// 常见临时邮箱 / 一次性邮箱域名与关键字，用于拦截临时邮箱注册（可在后台开关）。
var disposableEmailDomains = map[string]struct{}{
	"10minutemail.com":       {},
	"10minutemail.net":       {},
	"10minutemail.org":       {},
	"10minutemail.de":        {},
	"10minutemail.co.za":     {},
	"20minutemail.com":       {},
	"33mail.com":             {},
	"1secmail.com":           {},
	"1secmail.net":           {},
	"1secmail.org":           {},
	"1secmail.xyz":           {},
	"burnermail.io":          {},
	"chacuo.net":             {},
	"cool.fr.nf":             {},
	"deadaddress.com":        {},
	"discard.email":          {},
	"discardmail.com":        {},
	"discardmail.de":         {},
	"dodgeit.com":            {},
	"dodgit.com":             {},
	"email-temp.com":         {},
	"emailfake.com":          {},
	"emailondeck.com":        {},
	"fakeinbox.com":          {},
	"fakemailgenerator.com":  {},
	"getairmail.com":         {},
	"getnada.com":            {},
	"grr.la":                 {},
	"guerrillamail.com":      {},
	"guerrillamail.de":       {},
	"guerrillamail.info":     {},
	"guerrillamail.net":      {},
	"guerrillamail.org":      {},
	"guerrillamail.co":       {},
	"inboxbear.com":          {},
	"inboxkitten.com":        {},
	"invisumail.com":         {},
	"jetable.fr.nf":          {},
	"linshiyou.com":          {},
	"linshiyouxiang.net":     {},
	"luxusmail.org":          {},
	"mail.gw":                {},
	"mail.tm":                {},
	"mailcatch.com":          {},
	"maildrop.cc":            {},
	"mailforspam.com":        {},
	"mailinator.com":         {},
	"mailinator.net":         {},
	"mailinator.org":         {},
	"mailinator2.com":        {},
	"mailnesia.com":          {},
	"mailnull.com":           {},
	"mailpoof.com":           {},
	"mintemail.com":          {},
	"moakt.cc":               {},
	"moakt.com":              {},
	"mohmal.com":             {},
	"mytemp.email":           {},
	"mytempemail.com":        {},
	"mytempmail.com":         {},
	"nada.email":             {},
	"nada.ltd":               {},
	"nomail.xl.cx":           {},
	"nospam.ze.tc":           {},
	"sharklasers.com":        {},
	"snapmail.cc":            {},
	"spam4.me":               {},
	"spambox.us":             {},
	"spamex.com":             {},
	"spamfree24.org":         {},
	"spamgourmet.com":        {},
	"spamgourmet.net":        {},
	"spamgourmet.org":        {},
	"temp-mail.com":          {},
	"temp-mail.de":           {},
	"temp-mail.io":           {},
	"temp-mail.net":          {},
	"temp-mail.org":          {},
	"tempail.com":            {},
	"tempemail.co":           {},
	"tempemail.net":          {},
	"tempemail.org":          {},
	"tempinbox.co.uk":        {},
	"tempinbox.com":          {},
	"tempmail.de":            {},
	"tempmail.net":           {},
	"tempmail.org":           {},
	"tempmail.com":           {},
	"tempmailaddress.com":    {},
	"tempmailo.com":          {},
	"tempr.email":            {},
	"throwaway.email":        {},
	"throwawaymail.com":      {},
	"tmpeml.com":             {},
	"tmpmail.net":            {},
	"tmpmail.org":            {},
	"trash-mail.com":         {},
	"trashmail.com":          {},
	"trashmail.net":          {},
	"yopmail.com":            {},
	"yopmail.fr":             {},
	"yopmail.net":            {},
}

var disposableEmailKeywords = []string{
	"10minutemail", "20minutemail", "tempmail", "temp-mail", "tempemail",
	"temp-inbox", "tempinbox", "fakeinbox", "mailinator", "guerrillamail",
	"sharklasers", "mailnesia", "getnada", "mohmal", "yopmail", "trashmail",
	"trash-mail", "throwawaymail", "throwaway.email", "disposablemail",
	"maildrop.cc", "burnermail", "emailondeck", "spamgourmet", "mytemp.email",
}

func emailDomain(email string) string {
	em := normalizeEmail(email)
	at := strings.LastIndexByte(em, '@')
	if at <= 0 || at >= len(em)-1 {
		return ""
	}
	return strings.TrimSuffix(em[at+1:], ".")
}

func isDisposableEmail(email string) bool {
	domain := emailDomain(email)
	if domain == "" {
		return false
	}
	for d := domain; d != ""; {
		if _, ok := disposableEmailDomains[d]; ok {
			return true
		}
		i := strings.IndexByte(d, '.')
		if i < 0 {
			break
		}
		d = d[i+1:]
	}
	for _, kw := range disposableEmailKeywords {
		if strings.Contains(domain, kw) {
			return true
		}
	}
	return false
}

func isQQMailbox(email string) bool {
	d := emailDomain(email)
	return d == "qq.com" || d == "foxmail.com"
}