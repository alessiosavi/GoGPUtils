package redact

import (
	"strings"
	"unicode"
)

// IsSecretKey reports whether key is a recognized credential name.
// It ignores case and splits at non-alphanumeric runes and lower-to-upper
// transitions.
func IsSecretKey(key string) bool {
	var joined strings.Builder
	var previous rune
	lastSegment := 0
	for _, current := range key {
		if !unicode.IsLetter(current) && !unicode.IsNumber(current) {
			previous = 0
			continue
		}
		if previous == 0 || unicode.IsLower(previous) && unicode.IsUpper(current) {
			lastSegment = joined.Len()
		}
		joined.WriteRune(unicode.ToLower(current))
		previous = current
	}

	normalized := joined.String()
	last := strings.TrimRightFunc(normalized[lastSegment:], unicode.IsDigit)
	switch last {
	case "pass", "auth", "sig", "jwt", "bearer":
		return true
	}
	for _, suffix := range [...]string{"token", "signature", "cookie", "authorization", "pwd"} {
		if strings.HasSuffix(last, suffix) {
			return true
		}
	}
	for _, term := range [...]string{
		"password", "passwd", "passphrase", "secret", "credential",
		"apikey", "accesskey", "privatekey", "accesstoken", "authtoken",
		"refreshtoken", "sessiontoken", "idtoken", "securitytoken",
		"pepper", "hmac",
	} {
		if strings.Contains(normalized, term) {
			return true
		}
	}
	return false
}
