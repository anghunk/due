package core

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
)

const Limit = 32 << 20

func Key() string {
	b := make([]byte, 32)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// Reject duplicate object keys before unmarshalling into maps (last-wins
// decoding would silently discard earlier records with the same UUID).
func unique(dec *json.Decoder, depth int) error {
	if depth > 32 {
		return errors.New("文件层级异常")
	}
	tok, e := dec.Token()
	if e != nil {
		return e
	}
	if tok != json.Delim('{') && tok != json.Delim('[') {
		return nil
	}
	seen := map[string]bool{}
	for dec.More() {
		if tok == json.Delim('{') {
			k, e := dec.Token()
			if e != nil {
				return e
			}
			name := fmt.Sprint(k)
			if seen[name] {
				return errors.New("文件含重复字段或标识")
			}
			seen[name] = true
		}
		if e := unique(dec, depth+1); e != nil {
			return e
		}
	}
	_, e = dec.Token()
	return e
}
func Parse(raw string) (Package, error) {
	var p Package
	if len(raw) > Limit {
		return p, errors.New("超过 32 MiB")
	}
	if e := Strict(raw, &p); e != nil {
		return p, e
	}
	// Avoid silently dropping fields or coercing null / case variants on import.
	canonical, _ := json.Marshal(p)
	if raw == string(canonical) {
		return p, p.Check()
	}
	if e := unique(json.NewDecoder(strings.NewReader(raw)), 0); e != nil {
		return p, errors.New("文件含重复字段、重复 ID 或异常层级")
	}
	var a, b any
	json.Unmarshal(canonical, &a)
	json.Unmarshal([]byte(raw), &b)
	if !reflect.DeepEqual(a, b) {
		return p, errors.New("字段缺失或格式不匹配")
	}
	return p, p.Check()
}
func Crypt(raw, key string, seal bool) (string, error) {
	k, e := base64.RawURLEncoding.Strict().DecodeString(key)
	bad := errors.New("恢复密钥不匹配、文件损坏或版本不支持")
	if e != nil || len(k) != 32 {
		return "", bad
	}
	block, e := aes.NewCipher(k)
	if e != nil {
		return "", bad
	}
	g, e := cipher.NewGCMWithRandomNonce(block)
	if e != nil {
		return "", bad
	}
	id := sha256.Sum256(k)
	header := "DUE.1.AES256GCM." + hex.EncodeToString(id[:8]) + "."
	if seal {
		if _, e := Parse(raw); e != nil {
			return "", e
		}
		out := header + base64.StdEncoding.EncodeToString(g.Seal(nil, nil, []byte(raw), []byte(header)))
		if len(out) > Limit {
			return "", errors.New("加密包超过 32 MiB，请导出完整 JSON")
		}
		return out, nil
	}
	if len(raw) > Limit || !strings.HasPrefix(raw, header) {
		return "", bad
	}
	body, e := base64.StdEncoding.Strict().DecodeString(raw[len(header):])
	if e != nil {
		return "", bad
	}
	plain, e := g.Open(nil, nil, body, []byte(header))
	if e != nil {
		return "", bad
	}
	if _, e = Parse(string(plain)); e != nil {
		return "", e
	}
	return string(plain), nil
}

// KeyID is the public identifier in the container, never the recovery secret.
func KeyID(key string) string {
	b, e := base64.RawURLEncoding.Strict().DecodeString(key)
	if e != nil || len(b) != 32 {
		return ""
	}
	id := sha256.Sum256(b)
	return hex.EncodeToString(id[:8])
}
