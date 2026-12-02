package redact_test

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"testing"

	"github.com/alessiosavi/GoGPUtils/internal/benchkit"
	"github.com/alessiosavi/GoGPUtils/redact"
)

const benchAlphabet = "abcdefghijklmnopqrstuvwxyz0123456789"

func BenchmarkNewSecret(b *testing.B) {
	value := benchkit.Strings(1, benchkit.Sizes[0], benchAlphabet)[0]
	b.ReportAllocs()
	for b.Loop() {
		redact.NewSecret(value)
	}
}

func BenchmarkSecret_Reveal(b *testing.B) {
	secret := benchmarkSecret()
	b.ReportAllocs()
	for b.Loop() {
		secret.Reveal()
	}
}

func BenchmarkSecret_IsZero(b *testing.B) {
	secret := benchmarkSecret()
	b.ReportAllocs()
	for b.Loop() {
		secret.IsZero()
	}
}

func BenchmarkSecret_Equal(b *testing.B) {
	value := benchkit.Strings(1, benchkit.Sizes[0], benchAlphabet)[0]
	left, right := redact.NewSecret(value), redact.NewSecret(value)
	b.ReportAllocs()
	for b.Loop() {
		left.Equal(right)
	}
}

func BenchmarkSecret_Format(b *testing.B) {
	secret := benchmarkSecret()
	b.ReportAllocs()
	for b.Loop() {
		_, _ = fmt.Fprint(io.Discard, secret)
	}
}

func BenchmarkSecret_LogValue(b *testing.B) {
	secret := benchmarkSecret()
	b.ReportAllocs()
	for b.Loop() {
		secret.LogValue()
	}
}

func BenchmarkSecret_MarshalText(b *testing.B) {
	secret := benchmarkSecret()
	b.ReportAllocs()
	for b.Loop() {
		_, _ = secret.MarshalText()
	}
}

func BenchmarkSecret_UnmarshalText(b *testing.B) {
	value := []byte(benchkit.Strings(1, benchkit.Sizes[0], benchAlphabet)[0])
	var secret redact.Secret
	b.ReportAllocs()
	for b.Loop() {
		if err := secret.UnmarshalText(value); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkIsSecretKey(b *testing.B) {
	prefix := benchkit.Strings(1, benchkit.Sizes[0], benchAlphabet)[0]
	b.Run("case=credential", func(b *testing.B) {
		key := prefix + "AccessToken"
		b.ReportAllocs()
		for b.Loop() {
			redact.IsSecretKey(key)
		}
	})
	b.Run("case=public", func(b *testing.B) {
		key := prefix + "_max_tokens"
		b.ReportAllocs()
		for b.Loop() {
			redact.IsSecretKey(key)
		}
	})
}

func BenchmarkURL(b *testing.B) {
	value := benchkit.Strings(1, benchkit.Sizes[0], benchAlphabet)[0]
	for _, test := range []struct {
		name string
		raw  string
	}{
		{"case=credential", "https://app:" + value + "@example.test/path?keep=1&token=" + value},
		{"case=public", "https://example.test/path?keep=1&request=" + value},
	} {
		b.Run(test.name, func(b *testing.B) {
			b.SetBytes(int64(len(test.raw)))
			b.ReportAllocs()
			for b.Loop() {
				redact.URL(test.raw)
			}
		})
	}
}

func BenchmarkDSN(b *testing.B) {
	value := benchkit.Strings(1, benchkit.Sizes[0], benchAlphabet)[0]
	for _, test := range []struct {
		name string
		raw  string
	}{
		{"case=keyword-value", "host=db.example password='" + value + "' dbname=app"},
		{"case=url", "postgres://app:" + value + "@db.example/app?sslmode=require"},
	} {
		b.Run(test.name, func(b *testing.B) {
			b.SetBytes(int64(len(test.raw)))
			b.ReportAllocs()
			for b.Loop() {
				redact.DSN(test.raw)
			}
		})
	}
}

func benchmarkSecret() redact.Secret {
	return redact.NewSecret(benchkit.Strings(1, benchkit.Sizes[0], benchAlphabet)[0])
}

func BenchmarkExact(b *testing.B) {
	value := benchkit.Strings(1, benchkit.Sizes[0], benchAlphabet)[0]
	b.Run("case=build", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			redact.Exact(value, "another fixture")
		}
	})
	for _, test := range []struct{ name, input, secret string }{
		{"case=line", "upstream failed password=" + value, value},
		{"case=dense-overlaps", strings.Repeat("a%62", 1024) + "a", "aba"},
		{"case=oversized-secret", strings.Repeat("info", 1000), strings.Repeat("x", 20000)},
	} {
		b.Run(test.name, func(b *testing.B) {
			apply := redact.Exact(test.secret)
			b.SetBytes(int64(len(test.input)))
			b.ReportAllocs()
			for b.Loop() {
				apply(test.input)
			}
		})
	}

	var distinct, duplicates []string
	for i := range 24 {
		distinct = append(distinct, strings.Repeat("a", i+8)+strconv.Itoa(i))
		duplicates = append(duplicates, strings.Repeat("a", 24)+"b")
	}
	for _, test := range []struct {
		name, pattern string
		secrets       []string
	}{
		{"plain-512-byte-secret", "info ", []string{strings.Repeat("a", 511) + "b"}},
		{"dense-512-byte-secret", "a", []string{strings.Repeat("a", 511) + "b"}},
		{"24-distinct-secrets", "a", distinct},
		{"24-duplicate-secrets", "a", duplicates},
		{"escape-dense", `a%61\u0061`, []string{strings.Repeat("a", 127) + "b"}},
		{"disjoint-matches", "fixture_", []string{"fixture"}},
		{"disjoint-expanding-matches", "x_", []string{"x"}},
	} {
		b.Run("case=4MiB-"+test.name, func(b *testing.B) {
			const size = 4 * 1024 * 1024
			input := strings.Repeat(test.pattern, (size+len(test.pattern)-1)/len(test.pattern))[:size]
			apply := redact.Exact(test.secrets...)
			b.SetBytes(size)
			b.ReportAllocs()
			for b.Loop() {
				apply(input)
			}
		})
	}
	b.Run("case=4MiB-dense-with-end-512-byte-secret", func(b *testing.B) {
		const size = 4 << 20
		input := strings.Repeat("a", size-2) + "!b"
		apply := redact.Exact(strings.Repeat("a", 511) + "b")
		b.SetBytes(size)
		b.ReportAllocs()
		for b.Loop() {
			if got := apply(input); got != input {
				b.Fatal("unexpected match")
			}
		}
	})

	bearer, secrets := longExactSecrets()
	b.Run("case=long-token-build", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			redact.Exact(secrets...)
		}
	})
	for _, test := range []struct {
		name, prefix string
		size         int
	}{
		{"echo-at-start-32KiB", "HTTP 401: " + bearer + " ", 32 << 10},
		{"echo-at-start-1MiB", "HTTP 401: " + bearer + " ", 1 << 20},
		{"echo-at-start-4MiB", "HTTP 401: " + bearer + " ", 4 << 20},
		{"no-echo-1MiB", "", 1 << 20},
	} {
		b.Run("case=long-token-"+test.name, func(b *testing.B) {
			input := test.prefix + benchkit.Text(test.size-len(test.prefix), benchkit.ASCII)
			apply := redact.Exact(secrets...)
			b.SetBytes(int64(len(input)))
			b.ReportAllocs()
			for b.Loop() {
				apply(input)
			}
		})
	}
}

func longExactSecrets() (string, []string) {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
	const tokenSize = 1536
	token := "eyJ" + benchkit.Strings(1, tokenSize-4, alphabet)[0] + "Z"
	bearer := "Bearer " + token
	return bearer, []string{
		"Authorization: " + bearer,
		"authorization: " + bearer,
		`"Authorization":"` + bearer + `"`,
		`"authorization": "` + bearer + `"`,
		bearer,
		token,
	}
}
