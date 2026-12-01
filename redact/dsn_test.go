package redact_test

import (
	"testing"

	"github.com/alessiosavi/GoGPUtils/redact"
)

func TestDSN(t *testing.T) {
	for _, test := range []struct {
		name string
		raw  string
		want string
	}{
		{"url", "PostgreSQL://app:fixture@db.example/app?sslmode=require", "PostgreSQL://app:REDACTED@db.example/app?sslmode=require"},
		{"url-semicolon-password", "postgresql://db.example/app?password=prefix;fixture&sslmode=require", "postgresql://db.example/app?password=REDACTED&sslmode=require"},
		{"url-question-in-password", "postgresql://app:123?fixture@db.example/app?sslmode=require", "REDACTED"},
		{"url-slash-in-password", "postgresql://app:123/fixture@db.example/app?sslmode=require", "REDACTED"},
		{"url-hash-in-password", "postgresql://app:prefix#fixture@db.example/app", "REDACTED"},
		{"url-hash-after-numeric-prefix", "postgresql://app:123#fixture@db.example/app", "REDACTED"},
		{"url-hash-after-path", "postgresql://app:fixture@db.example/app#fragment", "REDACTED"},
		{"url-escaped-question", "postgresql://app:123%3Ffixture@db.example/app?sslmode=require", "postgresql://app:REDACTED@db.example/app?sslmode=require"},
		{"url-escaped-hash", "postgresql://app:prefix%23fixture@db.example/app?sslmode=require", "postgresql://app:REDACTED@db.example/app?sslmode=require"},
		{"url-at-in-path-after-userinfo", "postgresql://app:fixture@db.example/app@replica", "REDACTED"},
		{"url-at-in-query-without-userinfo", "postgresql://db.example/app?application_name=keep@other", "REDACTED"},
		{"url-escaped-at-outside-authority", "postgresql://app:fixture@db.example/app%40replica?application_name=keep%40other", "postgresql://app:REDACTED@db.example/app%40replica?application_name=keep%40other"},
		{"url-socket-host", "postgresql://app:fixture@%2Fvar%2Frun%2Fpostgresql/app", "REDACTED"},
		{"url-multi-host-with-port", "postgresql://app:fixture@h1:5432,h2/app", "REDACTED"},
		{"url-multi-host", "postgresql://app:fixture@h1,h2/app", "REDACTED"},
		{"url-query-host-list", "postgresql://db.example/app?host=h1,h2&password=fixture", "postgresql://db.example/app?host=h1,h2&password=REDACTED"},
		{"url-query-socket-host", "postgresql://db.example/app?host=%2Fvar%2Frun%2Fpostgresql&password=fixture", "postgresql://db.example/app?host=%2Fvar%2Frun%2Fpostgresql&password=REDACTED"},
		{"url-comma-in-userinfo-and-path", "postgresql://app:prefix,fixture@db.example/a,b", "postgresql://app:REDACTED@db.example/a,b"},
		{"url-trailing-backslash", `postgresql://app:fixture@db.example/app\`, "REDACTED"},
		{"scheme-syntax", "A+b-9.0://app:fixture@db.example/app", "A+b-9.0://app:REDACTED@db.example/app"},
		{"web-scheme-fragment", "HTTPS://app:fixture@db.example/app#anchor", "REDACTED"},
		{"web-scheme-at-in-path", "https://app:fixture@db.example/app@replica", "REDACTED"},
		{"malformed-url", "postgres://app:fixture@[::1", "REDACTED"},
		{"empty", "", ""},
		{"whitespace", "\t \v\r\n\f", "\t \v\r\n\f"},
		{"unchanged", `new-option='two words' HOST=local\ host port=5432 app.name='probe;"one"'`, `new-option='two words' HOST=local\ host port=5432 app.name='probe;"one"'`},
		{"keep-other-pairs", " host = db\tpassword \n= fixture\r key=public\n", " host = db\tpassword \n= REDACTED\r key=public\n"},
		{"quoted-secret", `host=db passwd='fix\'ture \\ end' port=5432`, "host=db passwd=REDACTED port=5432"},
		{"quoted-secret-adjacent-pair", "password='fixture'port=5432", "password=REDACTED port=5432"},
		{"empty-secret", "host=db password=", "host=db password=REDACTED"},
		{"repeated", "password=fixture password=other sslpassword=third", "password=REDACTED password=REDACTED sslpassword=REDACTED"},
		{"semicolon-in-secret", "password=fixture;dbname=tail", "password=REDACTED"},
		{"double-quote-in-unquoted-public-value", `application_name="probe password=fixture"`, "REDACTED"},
		{"double-quote-in-unquoted-secret-value", `host=db password=before"fixture`, "REDACTED"},
		{"escaped-double-quote-in-unquoted-value", `host=db password=before\"fixture`, "REDACTED"},
		{"semicolon-in-unquoted-public-value", "host=db probe=first;second port=5432", "REDACTED"},
		{"escaped-semicolon-in-unquoted-public-value", `host=db application_name=prefix\;fixture`, "REDACTED"},
		{"multiple-equals-in-secret", "password=fixture== ", "password=REDACTED "},
		{"escaped-assignment", `host=password\=fixture dbname=app`, "host=REDACTED dbname=app"},
		{"quoted-assignment", "host='password=fixture' dbname=app", "host=REDACTED dbname=app"},
		{"escaped-whitespace", `host=good\ password\=fixture dbname=app`, "host=REDACTED dbname=app"},
		{"space-then-assignment", "host= password=fixture dbname=app", "host= REDACTED dbname=app"},
		{"quoted-at", "host='user:fixture@local' dbname=app", "host=REDACTED dbname=app"},
		{"escaped-at", `host=user:fixture\@local dbname=app`, "host=REDACTED dbname=app"},
		{"over-redaction", "options=-csearch_path=a host=db", "options=REDACTED host=db"},
		{"ado", "Server=db;User=app;Password=fixture", "REDACTED"},
		{"ado-double-quoted-password", `Server=db;Password="prefix suffix=fixture"`, "REDACTED"},
		{"mysql", "root:fixture@tcp(db)/app?timeout=5s", "REDACTED"},
		{"bad-keyword", "host=db naïve=fixture", "REDACTED"},
		{"missing-keyword", "host=db =fixture", "REDACTED"},
		{"missing-equals", "host=db password fixture", "REDACTED"},
		{"unterminated-quote", "host=db password='fixture", "REDACTED"},
		{"escaped-closing-quote", `host=db password='fixture\'`, "REDACTED"},
		{"unquoted-trailing-backslash", `host=db password=fixture\`, "REDACTED"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := redact.DSN(test.raw); got != test.want {
				t.Errorf("DSN(%q) = %q, want %q", test.raw, got, test.want)
			}
		})
	}
}
