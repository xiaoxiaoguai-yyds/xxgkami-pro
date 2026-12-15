package util

import (
	"encoding/base64"
	"errors"
	"net/url"
	"strings"
)

// CustomCardObfuscator is a drop-in port of the Java implementation:
// URL-encode -> reverse -> Base64 -> replace 'e' with '*' and 'U' with '-'.
func Obfuscate(raw string) string {
	encoded := url.QueryEscape(raw)
	runes := []rune(encoded)
	for i, j := 0, len(runes)-1; i < j; i, j = i+1, j-1 {
		runes[i], runes[j] = runes[j], runes[i]
	}
	b64 := base64.StdEncoding.EncodeToString([]byte(string(runes)))
	b64 = strings.ReplaceAll(b64, "e", "*")
	b64 = strings.ReplaceAll(b64, "U", "-")
	return b64
}

func Deobfuscate(obfuscated string) (string, error) {
	s := strings.ReplaceAll(obfuscated, "*", "e")
	s = strings.ReplaceAll(s, "-", "U")
	decoded, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return "", errors.New("无效的加密卡密格式")
	}
	runes := []rune(string(decoded))
	for i, j := 0, len(runes)-1; i < j; i, j = i+1, j-1 {
		runes[i], runes[j] = runes[j], runes[i]
	}
	raw, err := url.QueryUnescape(string(runes))
	if err != nil {
		return "", errors.New("无效的加密卡密格式")
	}
	return raw, nil
}
