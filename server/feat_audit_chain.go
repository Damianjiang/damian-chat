package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const auditGenesisHash = "0000000000000000000000000000000000000000000000000000000000000000"

type auditChainState struct {
	seq  uint64
	head string
}

var (
	auditKeyOnce sync.Once
	auditKeyVal  []byte
	auditKeyErr  error
)

func auditChainKey() ([]byte, error) {
	auditKeyOnce.Do(func() {
		if v := strings.TrimSpace(os.Getenv("WX_AUDIT_KEY")); v != "" {
			b, err := base64.StdEncoding.DecodeString(v)
			if err != nil || len(b) != 32 {
				auditKeyErr = errors.New("WX_AUDIT_KEY 必须是 32 字节密钥的 base64 编码")
				return
			}
			auditKeyVal = b
			return
		}
		path := configFile("audit.key")
		if b, err := os.ReadFile(path); err == nil {
			key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(b)))
			if err != nil || len(key) != 32 {
				auditKeyErr = fmt.Errorf("审计链密钥文件 %s 格式不正确", path)
				return
			}
			auditKeyVal = key
			return
		}
		key := make([]byte, 32)
		if _, err := rand.Read(key); err != nil {
			auditKeyErr = err
			return
		}
		if err := writeFileAtomic(path, []byte(base64.StdEncoding.EncodeToString(key))); err != nil {
			auditKeyErr = err
			return
		}
		restrictToOwner(path)
		auditKeyVal = key
	})
	return auditKeyVal, auditKeyErr
}

func auditRecordHash(key []byte, name string, payload []byte) string {
	h := hmac.New(sha256.New, key)
	_, _ = h.Write([]byte("wx-audit|" + name + "|"))
	_, _ = h.Write(payload)
	return hex.EncodeToString(h.Sum(nil))
}

func auditHeadPath(l *LogService, name string) string {
	return filepath.Join(l.dir, name+".head")
}

func readAuditHead(l *LogService, name string) *auditChainState {
	st := &auditChainState{head: auditGenesisHash}
	if b, err := os.ReadFile(auditHeadPath(l, name)); err == nil {
		var v struct {
			Seq  uint64 `json:"seq"`
			Hash string `json:"hash"`
		}
		if json.Unmarshal(b, &v) == nil && v.Seq > 0 && len(v.Hash) == 64 {
			st.seq = v.Seq
			st.head = v.Hash
		}
	}
	return st
}

func (l *LogService) loadAuditHeadLocked(name string) *auditChainState {
	st := readAuditHead(l, name)
	l.chains[name] = st
	return st
}

func (l *LogService) chainAppendLocked(name string, line []byte) []byte {
	key, err := auditChainKey()
	if err != nil {
		return line
	}
	if l.chains == nil {
		l.chains = map[string]*auditChainState{}
	}
	st := l.chains[name]
	if st == nil {
		st = l.loadAuditHeadLocked(name)
	}
	var rec map[string]any
	if json.Unmarshal(bytes.TrimRight(line, "\n"), &rec) != nil {
		return line
	}
	st.seq++
	rec["seq"] = st.seq
	rec["prev"] = st.head
	payload, err := json.Marshal(rec)
	if err != nil {
		return line
	}
	st.head = auditRecordHash(key, name, payload)
	rec["hash"] = st.head
	out, err := json.Marshal(rec)
	if err != nil {
		return line
	}
	l.saveAuditHeadsLocked(false)
	return append(out, '\n')
}

func (l *LogService) saveAuditHeadsLocked(force bool) {
	if !force && time.Since(l.headSavedAt) < 2*time.Second {
		return
	}
	l.headSavedAt = time.Now()
	for name, st := range l.chains {
		b, err := json.Marshal(map[string]any{"seq": st.seq, "hash": st.head})
		if err != nil {
			continue
		}
		path := auditHeadPath(l, name)
		if writeFileAtomic(path, b) == nil {
			restrictToOwner(path)
		}
	}
}

func (l *LogService) VerifyChain(name string) map[string]any {
	res := map[string]any{"valid": true, "count": 0, "legacy": 0, "brokenAt": 0, "anchored": false, "message": ""}
	key, err := auditChainKey()
	if err != nil {
		res["valid"] = false
		res["message"] = "审计链密钥不可用"
		return res
	}
	l.Flush()
	var lines []string
	for _, p := range logArchivePaths(filepath.Join(l.dir, name+".jsonl")) {
		lines = append(lines, readLogLines(p)...)
	}
	prev := ""
	expected := uint64(0)
	count := 0
	bySeq := map[uint64]string{}
	for _, line := range lines {
		var rec map[string]any
		if json.Unmarshal([]byte(line), &rec) != nil {
			res["valid"] = false
			res["brokenAt"] = count + 1
			res["message"] = "日志行无法解析"
			return res
		}
		hash, ok := rec["hash"].(string)
		if !ok || len(hash) != 64 {
			res["legacy"] = res["legacy"].(int) + 1
			continue
		}
		sq, _ := rec["seq"].(float64)
		pv, _ := rec["prev"].(string)
		seq := uint64(sq)
		if count == 0 {
			expected = seq
		} else if seq != expected {
			res["valid"] = false
			res["brokenAt"] = seq
			res["message"] = "序号不连续"
			return res
		}
		if count > 0 && pv != prev {
			res["valid"] = false
			res["brokenAt"] = seq
			res["message"] = "前后链接不匹配"
			return res
		}
		delete(rec, "hash")
		payload, err := json.Marshal(rec)
		if err != nil || auditRecordHash(key, name, payload) != hash {
			res["valid"] = false
			res["brokenAt"] = seq
			res["message"] = "内容哈希不匹配"
			return res
		}
		prev = hash
		bySeq[seq] = hash
		count++
		expected = seq + 1
	}
	res["count"] = count
	res["message"] = "完整"
	st := readAuditHead(l, name)
	if st.seq > 0 {
		if count == 0 {
			res["valid"] = false
			res["message"] = "检测到日志缺失"
			return res
		}
		if st.seq > expected-1 {
			res["valid"] = false
			res["message"] = "检测到尾部截断"
			return res
		}
		if h, ok := bySeq[st.seq]; ok && h == st.head {
			res["anchored"] = true
		}
	}
	return res
}

func (a *App) handleAdminLogsVerify(w http.ResponseWriter, r *http.Request) {
	typ := r.URL.Query().Get("type")
	if typ == "" {
		typ = "requests"
	}
	if typ != "requests" && typ != "auth" && typ != "reports" && typ != "firewall" {
		fail(w, http.StatusBadRequest, "type 只能是 requests / auth / reports / firewall")
		return
	}
	res := a.Log.VerifyChain(typ)
	a.Log.Write("auth", map[string]any{
		"ts":     Now(),
		"result": "admin-audit-verify",
		"type":   typ,
		"valid":  res["valid"],
	})
	ok(w, map[string]any{
		"valid":    res["valid"],
		"count":    res["count"],
		"legacy":   res["legacy"],
		"brokenAt": res["brokenAt"],
		"anchored": res["anchored"],
		"message":  res["message"],
	})
}
