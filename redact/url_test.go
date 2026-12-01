package redact_test

import (
	"testing"

	"github.com/alessiosavi/GoGPUtils/redact"
)

func TestURL(t *testing.T) {
	for _, test := range []struct {
		name string
		raw  string
		want string
	}{
		{"unchanged", "HTTP://Example.test/a%2fb?b=a+b;b=%2b&&keyless=x#anchor", "HTTP://Example.test/a%2fb?b=a+b;b=%2b&&keyless=x#anchor"},
		{"empty-markers", "/path?#", "/path?#"},
		{"empty", "", ""},
		{"password", "HTTPS://a%6cice:fi%3axture@Example.test:443/a%2fb?#", "HTTPS://a%6cice:REDACTED@Example.test:443/a%2fb?#"},
		{"user-token", "//fi%78ture@example.test/path?q=@keep", "//REDACTED@example.test/path?q=@keep"},
		{"empty-password", "https://alice:@example.test", "https://alice:REDACTED@example.test"},
		{"last-at", "https://alice:fix@ture@example.test", "https://alice:REDACTED@example.test"},
		{"query-pairs", "/p?b=a=b;&%70ass%77ord=fixture&&%6bey=fixture;KEY=keep&token=fixture#anchor", "/p?b=a=b;&%70ass%77ord=REDACTED&&%6bey=REDACTED;KEY=keep&token=REDACTED#anchor"},
		{"query-encoding", "?a%26b=x%3btoken%3Dkeep&access+token=a=b&name=%GG", "?a%26b=x%3btoken%3Dkeep&access+token=REDACTED&name=%GG"},
		{"query-invalid-name", "?%xx=fixture&k=keep", "?%xx=REDACTED&k=keep"},
		{"query-empty-value", "?token=&keep&;x=1", "?token=REDACTED&keep&;x=1"},
		{"fragment-pairs", "/p?keep=%2B#%74oken=fixture;key=keep&&q=a+b", "/p?keep=%2B#%74oken=REDACTED;key=keep&&q=a+b"},
		{"fragment-anchor", "/p#token", "/p#token"},
		{"fragment-escaped-equals", "/p#token%3Dfixture", "/p#token%3Dfixture"},
		{"fragment-malformed", "/p?k=keep#%GG=fixture", "REDACTED"},
		{"fragment-malformed-value", "/p#token=%GG", "REDACTED"},
		{"fragment-malformed-anchor", "/p#%GG", "REDACTED"},
		{"opaque", "MailTo:fixture@example.test?mode=keep#anchor", "MailTo:REDACTED"},
		{"opaque-invalid-fragment", "data:fixture#%GG", "REDACTED"},
		{"hierarchical", "file:/tmp/%66ile?token=fixture", "file:/tmp/%66ile?token=REDACTED"},
		{"bad-userinfo", "https://alice:%GG@example.test", "REDACTED"},
		{"bad-host", "https://alice:fixture@[::1", "REDACTED"},
		{"bad-path", "https://example.test/%GG", "REDACTED"},
		{"control-byte", "/p?password=fixture\n", "REDACTED"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := redact.URL(test.raw); got != test.want {
				t.Errorf("URL(%q) = %q, want %q", test.raw, got, test.want)
			}
		})
	}
}
