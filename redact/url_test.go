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
		{"https-fragment", "https://example.test/path#anchor", "https://example.test/path#anchor"},
		{"https-at-in-path", "HTTPS://app:fixture@example.test/path@replica", "HTTPS://app:REDACTED@example.test/path@replica"},
		{"ws-fragment", "ws://example.test/path#anchor", "ws://example.test/path#anchor"},
		{"wss-fragment", "wss://example.test/path#anchor", "wss://example.test/path#anchor"},
		{"ftp-fragment", "ftp://example.test/path#anchor", "ftp://example.test/path#anchor"},
		{"user-token", "//fi%78ture@example.test/path?q=@keep", "//REDACTED@example.test/path?q=@keep"},
		{"empty-password", "https://alice:@example.test", "https://alice:REDACTED@example.test"},
		{"last-at", "https://alice:fix@ture@example.test", "https://alice:REDACTED@example.test"},
		{"postgres-hash-in-userinfo", "postgresql://app:12#fixture@db.example/app", "REDACTED"},
		{"postgres-question-in-userinfo", "postgresql://app:12?afixture@db.example/app", "REDACTED"},
		{"postgres-hash-in-query-value", "postgresql://db.example/app?user=a&password=12#fixture&sslmode=require", "REDACTED"},
		{"postgres-escaped-userinfo-and-path", "postgres://app:12%3F%23fixture@db.example/app%40replica?sslmode=require", "postgres://app:REDACTED@db.example/app%40replica?sslmode=require"},
		{"redis-hash-in-userinfo", "redis://app:12#fixture@cache.example/0", "REDACTED"},
		{"amqp-question-in-userinfo", "amqp://app:12?fixture@queue.example/vhost", "REDACTED"},
		{"mysql-at-in-path", "mysql://app:fixture@db.example/app@replica", "REDACTED"},
		{"s3-fragment", "s3://bucket.example/object#anchor", "REDACTED"},
		{"s3-escaped-path-and-query", "S3://bucket.example/object%23tag%40owner?mode=keep&X-Amz-Signature=fixture", "S3://bucket.example/object%23tag%40owner?mode=keep&X-Amz-Signature=REDACTED"},
		{"uppercase-strict-scheme", "POSTGRESQL://app:12?fixture@db.example/app", "REDACTED"},
		{"query-pairs", "/p?b=a=b;&%70ass%77ord=fixture&&%6bey=fixture&KEY=keep&token=fixture#anchor", "/p?b=a=b;&%70ass%77ord=REDACTED&&%6bey=REDACTED&KEY=keep&token=REDACTED#anchor"},
		{"query-semicolon-value", "/p?mode=keep;token=prefix;fixture&next=keep", "/p?mode=keep;token=REDACTED&next=keep"},
		{"query-marker-prefix", "/p?token=REDACTED;fixture&next=keep", "/p?token=REDACTED&next=keep"},
		{"query-no-equals", "?token;next=discard&keep=1", "?token=REDACTED&keep=1"},
		{"query-repeated-decoded-name", "/p?token=fixture&mode=keep&%74oken=second-fixture&next=keep", "/p?token=REDACTED&mode=keep&%74oken=REDACTED&next=keep"},
		{"query-encoding", "?a%26b=x%3btoken%3Dkeep&access+token=a=b&name=%GG", "?a%26b=x%3btoken%3Dkeep&access+token=REDACTED&name=%GG"},
		{"query-invalid-name", "?%xx=fixture&k=keep", "?%xx=REDACTED&k=keep"},
		{"query-empty-value", "?token=&keep&;x=1", "?token=REDACTED&keep&;x=1"},
		{"fragment-pairs", "/p?keep=%2B#key=keep;%74oken=prefix;fixture&&q=a+b", "/p?keep=%2B#key=keep;%74oken=REDACTED&&q=a+b"},
		{"fragment-anchor", "/p#token", "/p#token"},
		{"fragment-escaped-equals", "/p#token%3Dfixture", "/p#token%3Dfixture"},
		{"fragment-malformed", "/p?k=keep#%GG=fixture", "REDACTED"},
		{"fragment-malformed-value", "/p#token=%GG", "REDACTED"},
		{"fragment-malformed-anchor", "/p#%GG", "REDACTED"},
		{"opaque", "MailTo:fixture?mode=keep", "MailTo:REDACTED"},
		{"opaque-at", "MailTo:fixture@example.test?mode=keep", "REDACTED"},
		{"opaque-fragment", "data:fixture#anchor", "REDACTED"},
		{"opaque-invalid-fragment", "data:fixture#%GG", "REDACTED"},
		{"hierarchical", "file:/tmp/%66ile?token=fixture", "file:/tmp/%66ile?token=REDACTED"},
		{"single-slash-authority", "https:/app:fixture@example.test/path", "REDACTED"},
		{"four-slash-authority", "https:////app:fixture@example.test/path", "REDACTED"},
		{"four-slash-no-at", "https:////example.test/path", "REDACTED"},
		{"empty-host-at-in-query", "https:/path?q=a@b", "REDACTED"},
		{"double-slash-path-with-host", "https://example.test//path", "https://example.test//path"},
		{"relative-extra-slash-authority", "///app:fixture@example.test/path", "REDACTED"},
		{"relative-mixed-slash-authority", `/\app:fixture@example.test/path`, "REDACTED"},
		{"relative-backslash-authority", `\\fixture@example.test/path`, "REDACTED"},
		{"relative-extra-slash-at-in-query", "///path?q=a@b", "REDACTED"},
		{"relative-extra-slash-without-at", "///example.test/path", "///example.test/path"},
		{"schemeless-assignment", "host=db password=fixture", "REDACTED"},
		{"schemeless-leading-space-assignment", " host=db password=fixture", "REDACTED"},
		{"schemeless-spaced-assignment", "host =db/path?sslmode=require", "REDACTED"},
		{"rooted-equals", "/assets/build=abc", "/assets/build=abc"},
		{"rooted-at", "/people/app@example.test", "/people/app@example.test"},
		{"relative-equals-after-slash", "assets/build=abc", "assets/build=abc"},
		{"equals-without-assignment-name", "my file=abc", "my file=abc"},
		{"matrix-rooted", "/foo;token=fixture/bar;password=other", "/foo;token=REDACTED/bar;password=REDACTED"},
		{"matrix-relative", "foo;token=fixture", "foo;token=REDACTED"},
		{"matrix-only-suffix", "/token=literal;key=keep;%74oken=prefix;fixture&mode=keep", "/token=literal;key=keep;%74oken=REDACTED&mode=keep"},
		{"matrix-raw-boundaries", "https://app:fixture@example.test/a%2Fb%3Btoken=keep/c;token=a%2Fb?keep=1", "https://app:REDACTED@example.test/a%2Fb%3Btoken=keep/c;token=REDACTED?keep=1"},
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
