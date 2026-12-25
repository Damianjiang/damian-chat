package main

import (
	"crypto/sha256"
)

// cachedSealLocked 缓存每行数据的加密结果：只保存明文摘要 + 密文，
// 不再同时保留一份明文拷贝，整库内存占用约减半；未改动的行直接复用密文，避免重复 AES-GCM。
func (s *DataStore) cachedSealLocked(table, key string, plain []byte) ([]byte, error) {
	if s.payloadCache == nil {
		s.payloadCache = map[string]*dbPayloadCache{}
	}
	k := table + "\x00" + key
	sum := sha256.Sum256(plain)
	if c, ok := s.payloadCache[k]; ok && c.hash == sum {
		return c.sealed, nil
	}
	enc, err := sealDBPayload(table, plain)
	if err != nil {
		return nil, err
	}
	s.payloadCache[k] = &dbPayloadCache{hash: sum, sealed: enc}
	return enc, nil
}
