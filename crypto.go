package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
)

func hmacSHA256(body []byte, secret string) []byte {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	return mac.Sum(nil)
}

func decodeHex(value string) ([]byte, error) {
	return hex.DecodeString(value)
}

func equalBytes(a, b []byte) bool {
	return hmac.Equal(a, b)
}
