package redact_test

import (
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/alessiosavi/GoGPUtils/redact"
)

func FuzzURL(f *testing.F) {
	cases := []struct {
		template string
		want     string
		encode   bool
	}{
		{"https://a%%6cice:%s@example.test/a%%2fb?mode=keep#anchor", "https://a%6cice:REDACTED@example.test/a%2fb?mode=keep#anchor", true},
		{"//%s@example.test/p?keep=a+b", "//REDACTED@example.test/p?keep=a+b", false},
		{"/p?keep=%%2b;%%70assword=%s&&k=a=b", "/p?keep=%2b;%70assword=REDACTED&&k=a=b", true},
		{"/p?key=%s&keep=1#key=public", "/p?key=REDACTED&keep=1#key=public", false},
		{"/p?keep=one#keep=two&token=%s", "/p?keep=one#keep=two&token=REDACTED", true},
		{"data:%s", "data:REDACTED", false},
		{"/p?keep=1;token=prefix;%s&next=keep", "/p?keep=1;token=REDACTED&next=keep", true},
		{"/p;key=keep;token2=%s/next", "/p;key=keep;token2=REDACTED/next", true},
		{"postgresql://app:12#%s@db.example/app", redact.Marker, false},
		{"POSTGRESQL://app:12?%s@db.example/app", redact.Marker, true},
		{"postgresql://db.example/app?password=12#%s&sslmode=require", redact.Marker, false},
		{"redis://app:12/%s@cache.example/0", redact.Marker, false},
		{"amqp://app:%s@queue.example/vhost%%40replica?mode=keep", "amqp://app:REDACTED@queue.example/vhost%40replica?mode=keep", true},
		{"HTTPS://app:%s@example.test/path@replica#anchor", "HTTPS://app:REDACTED@example.test/path@replica#anchor", false},
	}
	for i := range cases {
		f.Add(i, []byte{byte(i), 0x80})
	}
	f.Add(0, []byte("https://a:%xx@[::1"))
	f.Add(1, []byte("/a#%xx=fixture"))
	f.Add(2, []byte{})
	f.Add(3, []byte("?token=REDACTED;fixture&next=keep"))
	f.Add(4, []byte("https:////app:fixture@example.test/path"))
	f.Fuzz(func(t *testing.T, index int, data []byte) {
		safe := redact.URL(string(data))
		if again := redact.URL(safe); again != safe {
			t.Errorf("URL(%q) = %q on the second pass", safe, again)
		}
		test := cases[uint(index)%uint(len(cases))]
		secret := fuzzSecret(data)
		value := secret
		if test.encode {
			value = escapeFuzzSecret(secret)
		}
		got := redact.URL(fmt.Sprintf(test.template, value))
		assertFixtureRemoved(t, got, secret)
		if got != test.want {
			t.Errorf("URL = %q, want %q", got, test.want)
		}
	})
}

func FuzzDSN(f *testing.F) {
	cases := []struct {
		template string
		want     string
	}{
		{"host=db password=%s dbname=app", "host=db password=REDACTED dbname=app"},
		{"host=db password='before\\' %s' port=5432", "host=db password=REDACTED port=5432"},
		{"host=db password=%s;dbname=discard port=5432", "host=db password=REDACTED port=5432"},
		{"host= password=%s dbname=app", "host= REDACTED dbname=app"},
		{"host=pass\\=%s dbname=app", "host=REDACTED dbname=app"},
		{"host='user:%s@db' dbname=app", "host=REDACTED dbname=app"},
		{"application_name=\"probe password=%s\" dbname=app", "REDACTED"},
		{"postgres://a:%s@db.example/app?mode=keep", "postgres://a:REDACTED@db.example/app?mode=keep"},
		{"postgres://a:123#%s@db.example/app", "REDACTED"},
		{"password='%s'port=5432", "password=REDACTED port=5432"},
	}
	for i := range cases {
		f.Add(i, []byte{byte(i), 0x80})
	}
	f.Add(0, []byte("host=db pass='\\"))
	f.Add(1, []byte("localhost = "))
	f.Add(2, []byte{})
	f.Add(3, []byte("password='fixture'port=5432"))
	f.Add(4, []byte(`Server=db;Password="prefix suffix=fixture"`))
	f.Add(5, []byte("postgres://app:123/fixture@db.example/app"))
	f.Add(6, []byte("postgres://app:123?fixture@db.example/app"))
	f.Fuzz(func(t *testing.T, index int, data []byte) {
		raw := string(data)
		safe := redact.DSN(raw)
		if again := redact.DSN(safe); again != safe {
			t.Errorf("DSN(%q) = %q on the second pass", safe, again)
		}
		if parsed, err := url.Parse(raw); err == nil && parsed.Scheme != "" && strings.HasPrefix(raw[len(parsed.Scheme):], "://") {
			// Parse preserves the original path in RawPath when it differs
			// from the path's default escaping, which leaves '@' literal.
			path := parsed.RawPath
			if path == "" {
				path = parsed.Path
			}
			if (strings.Contains(path, "@") || strings.Contains(parsed.RawQuery, "@")) && safe != redact.Marker {
				t.Errorf("DSN(%q) = %q, want Marker for raw @ outside the authority", raw, safe)
			}
		}
		test := cases[uint(index)%uint(len(cases))]
		secret := fuzzSecret(data)
		got := redact.DSN(fmt.Sprintf(test.template, secret))
		assertFixtureRemoved(t, got, secret)
		if got != test.want {
			t.Errorf("DSN = %q, want %q", got, test.want)
		}
	})
}

func fuzzSecret(data []byte) string {
	const alphabet = "JQVWXZ"
	if len(data) == 0 {
		data = []byte{0}
	}
	var result [24]byte
	for i := range result {
		result[i] = alphabet[int(data[i%len(data)])%len(alphabet)]
	}
	return string(result[:])
}

func escapeFuzzSecret(secret string) string {
	const hex = "0123456789ABCDEF"
	var out strings.Builder
	out.Grow(3 * len(secret))
	for i := range len(secret) {
		c := secret[i]
		out.WriteByte('%')
		out.WriteByte(hex[c>>4])
		out.WriteByte(hex[c&15])
	}
	return out.String()
}

func assertFixtureRemoved(t *testing.T, got, secret string) {
	t.Helper()
	if strings.Contains(got, secret) {
		t.Fatal("fixture survived in raw output")
	}
	decoded, err := url.QueryUnescape(got)
	if err != nil {
		t.Fatalf("template output failed URL decoding: %v", err)
	}
	if strings.Contains(decoded, secret) {
		t.Fatal("fixture survived after URL decoding")
	}
}

func FuzzExact(f *testing.F) {
	for i := range 5 {
		f.Add(i, []byte{byte(i), 0x80})
	}
	f.Add(0, []byte{})
	f.Add(1, []byte(`%4A\u0051\/++++\uD83E\uDDEA`))
	f.Fuzz(func(t *testing.T, index int, data []byte) {
		secret := fuzzSecret(data)
		redact.Exact(secret, string(data[:min(len(data), 24)]))(string(data))

		secrets := []string{secret}
		value := secret
		switch uint(index) % 5 {
		case 1:
			value = escapeFuzzSecret(secret)
		case 2:
			value = secret[:8] + escapeFuzzSecret(secret[8:16])
			for i := 16; i < len(secret); i++ {
				value += fmt.Sprintf(`\u%04x`, secret[i])
			}
		case 3:
			secrets = []string{secret[:13], secret[12:]}
		case 4:
			secrets = []string{secret[:12], secret[12:]}
			value = escapeFuzzSecret(secret[:12]) + secret[12:]
		}
		got := redact.Exact(secrets...)("request=" + value + " status=ok")
		assertFixtureRemoved(t, got, secret)
		if want := "request=REDACTED status=ok"; got != want {
			t.Errorf("Exact = %q, want %q", got, want)
		}
	})
}
