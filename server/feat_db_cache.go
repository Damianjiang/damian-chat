package main

import "bytes"

func (s *DataStore) cachedSealLocked(table, key string, plain []byte) ([]byte, error) {
	if s.payloadCache == nil {
		s.payloadCache = map[string]*dbPayloadCache{}
	}
	k := table + "\x00" + key
	if c, ok := s.payloadCache[k]; ok && bytes.Equal(c.plain, plain) {
		return c.sealed, nil
	}
	enc, err := sealDBPayload(table, plain)
	if err != nil {
		return nil, err
	}
	s.payloadCache[k] = &dbPayloadCache{plain: plain, sealed: enc}
	return enc, nil
}
