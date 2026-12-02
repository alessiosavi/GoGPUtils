package redact_test

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/alessiosavi/GoGPUtils/internal/benchkit"
	"github.com/alessiosavi/GoGPUtils/redact"
)

func TestExact(t *testing.T) {
	cases := []struct {
		name    string
		secrets []string
		input   string
		want    string
	}{
		{"none", nil, "public", "public"},
		{"empty", []string{"", ""}, "public", "public"},
		{"raw", []string{"FIXTURE", ""}, "left FIXTURE right FIXTURE", "left REDACTED right REDACTED"},
		{"whole field", []string{"FIXTURE"}, "FIXTURE", redact.Marker},
		{"mixed-length whole field", []string{"z", "xy", "xyz"}, "xy", redact.Marker},
		{"final space as plus", []string{"fixture "}, "fixture+", redact.Marker},
		{"final short JSON escape", []string{"fixture\n"}, `fixture\n`, redact.Marker},
		{"percent case", []string{"zoé?"}, "left %7ao%c3%A9%3f right", "left REDACTED right"},
		{"mixed byte forms", []string{"é"}, "left %c3\xa9 right", "left REDACTED right"},
		{"JSON Unicode", []string{"é🧪/"}, `left \u00E9\uD83e\uDdea\/ right`, "left REDACTED right"},
		{"JSON three-byte rune", []string{"雪"}, `left \u96EA right`, "left REDACTED right"},
		{"malformed percent escape", []string{"@"}, "keep=%4G remove=%40", "keep=%4G remove=REDACTED"},
		{"JSON short", []string{"\b\f\n\r\t\"\\/"}, `left \b\f\n\r\t\"\\\/ right`, "left REDACTED right"},
		{"mixed forms", []string{"a b/é+🧪"}, `left a+\u0062\/%c3%A9%2b\ud83e\uddea right`, "left REDACTED right"},
		{"invalid UTF-8", []string{"\xff"}, "left %Ff right", "left REDACTED right"},
		{"overlap", []string{"aba"}, "left ababa right", "left REDACTED right"},
		{"overlap different secrets", []string{"bcd", "abc", "de"}, "left abcde right", "left REDACTED right"},
		{"encoded overlap", []string{"a%", "b"}, "left a%62 right", "left REDACTED right"},
		{"touching", []string{"ab", "CD"}, "left %61bCD right", "left REDACTED right"},
		{"ambiguous encoding", []string{"%", "a b"}, "left %25a%20b right", "left REDACTED right"},
		{"a shorter branch succeeds", []string{"%2"}, "left %25 right", "left REDACTED5 right"},
		{"one layer", []string{"!"}, `left %2521 \u005cu0021 right`, `left %2521 \u005cu0021 right`},
		{"marker formation", []string{"FIXTURE", "REDACTEDtail"}, "FIXTUREtail", "REDACTEDtail"},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if got := redact.Exact(test.secrets...)(test.input); got != test.want {
				t.Errorf("Exact applied to %q = %q, want %q", test.input, got, test.want)
			}
		})
	}
}

func TestExactDisjointMatchAllocations(t *testing.T) {
	const size = 64 * 1024
	line := strings.Repeat("fixture_", size/len("fixture_"))
	apply := redact.Exact("fixture")
	want := strings.Repeat(redact.Marker+"_", size/len("fixture_"))
	allocated := testing.Benchmark(func(b *testing.B) {
		for b.Loop() {
			if got := apply(line); got != want {
				b.Fatal("incorrect disjoint match output")
			}
		}
	}).AllocedBytesPerOp()
	if allocated > 3*size {
		t.Errorf("Exact allocated %d B/op on %d input bytes, limit %d B/op", allocated, size, 3*size)
	}
}

func TestExactLongTokenAllocations(t *testing.T) {
	bearer, secrets := longExactSecrets()
	t.Run("scan after a match", func(t *testing.T) {
		const size = 1 << 20
		prefix := "HTTP 401: " + bearer + " "
		tail := benchkit.Text(size-len(prefix), benchkit.ASCII)
		line, want := prefix+tail, "HTTP 401: "+redact.Marker+" "+tail
		apply := redact.Exact(secrets...)
		allocated := testing.Benchmark(func(b *testing.B) {
			for b.Loop() {
				if got := apply(line); got != want {
					b.Fatal("incorrect long-token redaction")
				}
			}
		}).AllocedBytesPerOp()
		const limit = size + 128<<10 // Output plus scratch space.
		if allocated > limit {
			t.Errorf("Exact allocated %d B/op, limit %d B/op", allocated, limit)
		}
	})
	t.Run("construction", func(t *testing.T) {
		allocated := testing.Benchmark(func(b *testing.B) {
			for b.Loop() {
				redact.Exact(secrets...)
			}
		}).AllocedBytesPerOp()
		const limit = 200_000
		if allocated > limit {
			t.Errorf("Exact allocated %d B/op, limit %d B/op", allocated, limit)
		}
	})
}

func TestExactConcurrent(t *testing.T) {
	secrets := []string{"fixture"}
	redactLine := redact.Exact(secrets...)
	secrets[0] = "public"
	if got := fmt.Sprintf("%+v %#v", any(redactLine), any(redactLine)); strings.Contains(got, "fixture") {
		t.Fatal("formatting the redactor exposed the fixture")
	}
	var workers sync.WaitGroup
	for range 8 {
		workers.Go(func() {
			if got := redactLine("fixture public"); got != "REDACTED public" {
				t.Errorf("Exact = %q, want REDACTED public", got)
			}
		})
	}
	workers.Wait()
}

func TestExactOversizedSecretAllocations(t *testing.T) {
	line := strings.Repeat("a", 4096)
	oversized := "a" + strings.Repeat("z", len(line))
	fitting := "b" + strings.Repeat("x", 510) + "a"
	for _, test := range []struct {
		name    string
		secrets []string
	}{
		{"oversized only", []string{oversized}},
		{"oversized and fitting", []string{oversized, fitting}},
	} {
		t.Run(test.name, func(t *testing.T) {
			apply := redact.Exact(test.secrets...)
			if got := testing.AllocsPerRun(2, func() {
				if apply(line) != line {
					t.Fatal("unexpected match")
				}
			}); got != 0 {
				t.Errorf("Exact allocated %v times, want 0", got)
			}
		})
	}
}

func TestExactMixedLengthAllocations(t *testing.T) {
	const size = 4 << 20
	longSecret := strings.Repeat("a", (192<<10)-1) + "z"
	bytesPerCall := func(t *testing.T, line, want string, apply func(string) string) int64 {
		t.Helper()
		if got := apply(line); got != want {
			t.Fatal("incorrect redaction")
		}
		return testing.Benchmark(func(b *testing.B) {
			for b.Loop() {
				apply(line)
			}
		}).AllocedBytesPerOp()
	}
	t.Run("disjoint matches", func(t *testing.T) {
		const stride = 4096
		tail := "_" + strings.Repeat("x", stride-len("fixture_"))
		line := strings.Repeat("fixture"+tail, size/stride)
		want := strings.Repeat(redact.Marker+tail, size/stride)
		got := bytesPerCall(t, line, want, redact.Exact("fixture", longSecret))
		t.Logf("%d B/op for %d disjoint matches", got, size/stride)
		if got > 3*size {
			t.Errorf("Exact allocated %d B/op, limit %d B/op", got, 3*size)
		}
	})
	t.Run("no match after a short prefix", func(t *testing.T) {
		line := "az" + strings.Repeat("x", size-2)
		baseline := bytesPerCall(t, line, line, redact.Exact(strings.Repeat("a", 511)+"z"))
		got := bytesPerCall(t, line, line, redact.Exact(longSecret))
		t.Logf("%d B/op with 512 bytes, %d B/op with 192 KiB", baseline, got)
		if limit := baseline + 1024; got > limit {
			t.Errorf("Exact allocated %d B/op, limit %d B/op (shorter secret: %d B/op)", got, limit, baseline)
		}
	})
}
