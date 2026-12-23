package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
)

func deriveCacheKey(master, sid string) string {
	if master == "" || sid == "" {
		return ""
	}
	h := hmac.New(sha256.New, []byte(master))
	_, _ = h.Write([]byte("wx-local-cache|" + sid))
	return base64.StdEncoding.EncodeToString(h.Sum(nil))
}
