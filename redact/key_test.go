package redact_test

import (
	"testing"

	"github.com/alessiosavi/GoGPUtils/redact"
)

func TestIsSecretKey(t *testing.T) {
	for _, group := range []struct {
		want bool
		keys []string
	}{
		{true, []string{
			"password", "dbPasswd", "pass-phrase", "secretary", "credentials",
			"api-key", "access.KEY", "private_key", "access_token_count", "auth-token",
			"refreshToken", "SessionToken", "id.token", "security token", "pepper", "hmac",
			"token", "db.pwd", "dbPass", "proxyAuth", "proxyAuthorization", "sessionCookie",
			"signature", "sig", "requestJWT", "bearer", "TOKEN_PEPPER", "X-Shopify-Hmac-Sha256",
			"X-Amz-Credential", "X-Amz-Signature", "sslpassword", "clientSecret", "APIKey",
			"credential_rate_limit_per_minute", "trace.Auth!", "préfixeToken", "préfixe—token",
		}},
		{false, []string{
			"", "///", "key", "cache_key", "primary_key", "monkey", "tokens", "max_tokens",
			"prompt_tokens", "tokenizer", "author", "compass", "passed", "auth_method",
			"signature_version", "tokenCount", "0token", "trace.token2", "préfixtoken",
		}},
	} {
		for _, key := range group.keys {
			t.Run(key, func(t *testing.T) {
				if got := redact.IsSecretKey(key); got != group.want {
					t.Errorf("IsSecretKey(%q) = %t, want %t", key, got, group.want)
				}
			})
		}
	}
}
