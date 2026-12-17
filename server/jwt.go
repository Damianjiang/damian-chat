package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

type Claims struct {
	Sub   string `json:"sub"`
	Sid   string `json:"sid,omitempty"`
	Pwd   int64  `json:"pwd"`
	Phone string `json:"phone"`
	Jti   string `json:"jti"`
	Iss   string `json:"iss"`
	Aud   string `json:"aud"`
	Nbf   int64  `json:"nbf"`
	Exp   int64  `json:"exp"`
	Iat   int64  `json:"iat,omitempty"`
}

const jwtIssuer = "wechat-web"

func b64url(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func signJWT(claims *Claims) string {
	header := b64url([]byte(`{"alg":"HS256","typ":"JWT"}`))
	payload, _ := json.Marshal(claims)
	body := header + "." + b64url(payload)
	mac := hmac.New(sha256.New, jwtSecretKey())
	mac.Write([]byte(body))
	sig := b64url(mac.Sum(nil))
	return body + "." + sig
}

func CreateTokens(user *User, sessionId string) (accessToken, refreshToken string) {
	now := time.Now().UTC()
	claims := &Claims{
		Sub:   user.Id,
		Sid:   sessionId,
		Pwd:   now.Unix(),
		Phone: user.Phone,
		Jti:   newID(),
		Iss:   jwtIssuer,
		Aud:   jwtIssuer,
		Nbf:   now.Unix(),
		Iat:   now.Unix(),
		Exp:   now.Add(2 * time.Hour).Unix(),
	}
	return signJWT(claims), newID()
}

var errInvalidToken = errors.New("invalid token")

const clockSkew = time.Minute

func ValidateToken(token string) (*Claims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, errInvalidToken
	}
	hb, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, errInvalidToken
	}
	var hdr struct {
		Alg string `json:"alg"`
	}
	if err := json.Unmarshal(hb, &hdr); err != nil || hdr.Alg != "HS256" {
		return nil, errInvalidToken
	}
	mac := hmac.New(sha256.New, jwtSecretKey())
	mac.Write([]byte(parts[0] + "." + parts[1]))
	expected := mac.Sum(nil)
	got, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || !hmac.Equal(expected, got) {
		return nil, errInvalidToken
	}
	pb, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, errInvalidToken
	}
	var c Claims
	if err := json.Unmarshal(pb, &c); err != nil {
		return nil, errInvalidToken
	}
	if c.Iss != jwtIssuer || c.Aud != jwtIssuer {
		return nil, errInvalidToken
	}
	now := time.Now().UTC()
	if c.Exp == 0 || now.After(time.Unix(c.Exp, 0).Add(clockSkew)) {
		return nil, errInvalidToken
	}
	if c.Nbf != 0 && now.Before(time.Unix(c.Nbf, 0).Add(-clockSkew)) {
		return nil, errInvalidToken
	}
	if c.Sub == "" {
		return nil, errInvalidToken
	}
	return &c, nil
}
