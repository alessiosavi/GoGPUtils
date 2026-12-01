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
		{"scheme-syntax", "A+b-9.0://app:fixture@db.example/app", "A+b-9.0://app:REDACTED@db.example/app"},
		{"malformed-url", "postgres://app:fixture@[::1", "REDACTED"},
		{"empty", "", ""},
		{"whitespace", "\t \v\r\n\f", "\t \v\r\n\f"},
		{"unchanged", `new-option='two words' HOST=local\ host port=5432 app.name=probe;one`, `new-option='two words' HOST=local\ host port=5432 app.name=probe;one`},
		{"keep-other-pairs", " host = db\tpassword \n= fixture\r key=public\n", " host = db\tpassword \n= REDACTED\r key=public\n"},
		{"quoted-secret", `host=db passwd='fix\'ture \\ end' port=5432`, "host=db passwd=REDACTED port=5432"},
		{"empty-secret", "host=db password=", "host=db password=REDACTED"},
		{"repeated", "password=fixture password=other sslpassword=third", "password=REDACTED password=REDACTED sslpassword=REDACTED"},
		{"semicolon-in-secret", "password=fixture;dbname=tail", "password=REDACTED"},
		{"double-quote-ordinary", `application_name="probe password=fixture"`, `application_name="probe password=REDACTED`},
		{"multiple-equals-in-secret", "password=fixture== ", "password=REDACTED "},
		{"escaped-assignment", `host=password\=fixture dbname=app`, "host=REDACTED dbname=app"},
		{"quoted-assignment", "host='password=fixture' dbname=app", "host=REDACTED dbname=app"},
		{"escaped-whitespace", `host=good\ password\=fixture dbname=app`, "host=REDACTED dbname=app"},
		{"space-then-assignment", "host= password=fixture dbname=app", "host= REDACTED dbname=app"},
		{"quoted-at", "host='user:fixture@local' dbname=app", "host=REDACTED dbname=app"},
		{"escaped-at", `host=user:fixture\@local dbname=app`, "host=REDACTED dbname=app"},
		{"over-redaction", "options=-csearch_path=a host=db", "options=REDACTED host=db"},
		{"ado", "Server=db;User=app;Password=fixture", "Server=REDACTED"},
		{"mysql", "root:fixture@tcp(db)/app?timeout=5s", "REDACTED"},
		{"bad-keyword", "host=db naïve=fixture", "REDACTED"},
		{"missing-keyword", "host=db =fixture", "REDACTED"},
		{"missing-equals", "host=db password fixture", "REDACTED"},
		{"unterminated-quote", "host=db password='fixture", "REDACTED"},
		{"escaped-closing-quote", `host=db password='fixture\'`, "REDACTED"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := redact.DSN(test.raw); got != test.want {
				t.Errorf("DSN(%q) = %q, want %q", test.raw, got, test.want)
			}
		})
	}
}
