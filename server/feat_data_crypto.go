package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
)

const dbPayloadMagic = "DAMIANDB1"
const dbPayloadNonceLen = 12

var (
	dataKeyOnce sync.Once
	dataKeyVal  []byte
	dataKeyErr  error
)

func dataEncryptionKey() ([]byte, error) {
	dataKeyOnce.Do(func() {
		if v := strings.TrimSpace(os.Getenv("WX_DATA_KEY")); v != "" {
			b, err := base64.StdEncoding.DecodeString(v)
			if err != nil || len(b) != 32 {
				dataKeyErr = errors.New("WX_DATA_KEY 必须是 32 字节密钥的 base64 编码")
				return
			}
			dataKeyVal = b
			return
		}
		path := configFile("data.key")
		if b, err := os.ReadFile(path); err == nil {
			key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(b)))
			if err != nil || len(key) != 32 {
				dataKeyErr = fmt.Errorf("数据加密密钥文件 %s 格式不正确", path)
				return
			}
			dataKeyVal = key
			return
		}
		key := make([]byte, 32)
		if _, err := rand.Read(key); err != nil {
			dataKeyErr = err
			return
		}
		if err := writeFileAtomic(path, []byte(base64.StdEncoding.EncodeToString(key))); err != nil {
			dataKeyErr = err
			return
		}
		restrictToOwner(path)
		dataKeyVal = key
	})
	return dataKeyVal, dataKeyErr
}

func dbCipher() (cipher.AEAD, error) {
	key, err := dataEncryptionKey()
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func dbNonce(key, plain []byte) []byte {
	h := hmac.New(sha256.New, key)
	_, _ = h.Write([]byte("wx-db-nonce|"))
	_, _ = h.Write(plain)
	return h.Sum(nil)[:dbPayloadNonceLen]
}

func sealDBPayload(aad string, plain []byte) ([]byte, error) {
	key, err := dataEncryptionKey()
	if err != nil {
		return nil, err
	}
	g, err := dbCipher()
	if err != nil {
		return nil, err
	}
	nonce := dbNonce(key, plain)
	out := make([]byte, 0, len(dbPayloadMagic)+dbPayloadNonceLen+len(plain)+g.Overhead())
	out = append(out, dbPayloadMagic...)
	out = append(out, nonce...)
	return g.Seal(out, nonce, plain, []byte(aad)), nil
}

func openDBPayload(aad string, raw []byte) ([]byte, error) {
	if !bytes.HasPrefix(raw, []byte(dbPayloadMagic)) {
		return raw, nil
	}
	g, err := dbCipher()
	if err != nil {
		return nil, err
	}
	start := len(dbPayloadMagic)
	if len(raw) < start+dbPayloadNonceLen+g.Overhead() {
		return nil, errors.New("加密数据不完整")
	}
	nonce := raw[start : start+dbPayloadNonceLen]
	return g.Open(nil, nonce, raw[start+dbPayloadNonceLen:], []byte(aad))
}
