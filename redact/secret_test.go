package redact_test

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"reflect"
	"strings"
	"testing"
	"text/template"

	"github.com/alessiosavi/GoGPUtils/redact"
)

func TestSecretLeakMatrix(t *testing.T) {
	const fixture = "fixture-f0c7013d"
	secret := redact.NewSecret(fixture)
	exported := struct{ Value redact.Secret }{secret}
	unexported := struct{ value redact.Secret }{secret}
	containers := []struct {
		name        string
		value       any
		showsMarker bool
	}{
		{"top", secret, true},
		{"exported-field", exported, true},
		{"unexported-field", unexported, false},
		{"map", map[string]redact.Secret{"fixture": secret}, true},
		{"slice", []redact.Secret{secret}, true},
		{"pointer", &secret, true},
	}

	type rendering struct {
		name        string
		render      func(*testing.T) string
		exact       bool
		showsMarker bool
	}
	var cases []rendering
	addFormat := func(name, format string, value any, marker, exact bool) {
		cases = append(cases, rendering{
			name, func(*testing.T) string { return fmt.Sprintf(format, value) }, exact, marker,
		})
	}
	for _, container := range containers {
		for _, verb := range []string{
			"v", "+v", "#v", "s", "q", "x", "X", "t", "b", "c", "d", "o", "O",
			"U", "e", "E", "f", "F", "g", "G", "w", "T", "p", "%", "8.2s", "🧪",
		} {
			usesFormatter := verb != "T" && verb != "p" && verb != "w" && verb != "%"
			marker := usesFormatter && container.showsMarker
			exact := marker && (container.name == "top" || container.name == "pointer")
			addFormat("fmt/"+container.name+"/"+verb, "%"+verb, container.value, marker, exact)
		}
	}
	var zero redact.Secret
	addFormat("fmt/zero", "%#v", zero, false, true)

	for _, container := range containers {
		for _, handler := range []struct {
			name string
			new  func(*bytes.Buffer) slog.Handler
		}{
			{"text", func(out *bytes.Buffer) slog.Handler { return slog.NewTextHandler(out, nil) }},
			{"json", func(out *bytes.Buffer) slog.Handler { return slog.NewJSONHandler(out, nil) }},
		} {
			cases = append(cases, rendering{
				name: "slog/" + handler.name + "/" + container.name,
				render: func(*testing.T) string {
					var out bytes.Buffer
					slog.New(handler.new(&out)).Info("dump", "value", container.value)
					return out.String()
				},
				showsMarker: container.showsMarker,
			})
		}
		cases = append(cases, rendering{
			name: "json/" + container.name,
			render: func(t *testing.T) string {
				t.Helper()
				out, err := json.Marshal(container.value)
				if err != nil {
					t.Fatal(err)
				}
				return string(out)
			},
			showsMarker: container.showsMarker,
		})
	}
	cases = append(cases, rendering{
		name: "json/refuse-round-trip",
		render: func(t *testing.T) string {
			t.Helper()
			out, err := json.Marshal(exported)
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(out, &exported); err == nil {
				t.Fatal("accepted a redacted config")
			}
			return string(out)
		},
		showsMarker: true,
	}, rendering{
		name: "text-template",
		render: func(t *testing.T) string {
			t.Helper()
			var out bytes.Buffer
			tmpl := template.Must(template.New("dump").Parse("{{.Value}}"))
			if err := tmpl.Execute(&out, exported); err != nil {
				t.Fatal(err)
			}
			return out.String()
		},
		exact: true, showsMarker: true,
	})

	encoded := hex.EncodeToString([]byte(fixture))
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := c.render(t)
			if strings.Contains(got, fixture) || strings.Contains(strings.ToLower(got), encoded) {
				t.Fatalf("formatting exposed the fixture: %q", got)
			}
			if c.exact {
				want := ""
				if c.showsMarker {
					want = "REDACTED"
				}
				if got != want {
					t.Fatalf("got %q, want %q", got, want)
				}
			} else if c.showsMarker && !strings.Contains(got, "REDACTED") {
				t.Fatalf("missing marker in %q", got)
			}
		})
	}
}

func TestSecretValues(t *testing.T) {
	for _, test := range []struct {
		name string
		text string
		want string
	}{
		{"zero", "", ""},
		{"set", "fixture", "REDACTED"},
		{"whitespace", " ", "REDACTED"},
		{"marker-as-value", "REDACTED", "REDACTED"},
	} {
		t.Run(test.name, func(t *testing.T) {
			s := redact.NewSecret(test.text)
			if s.Reveal() != test.text || s.IsZero() != (test.text == "") {
				t.Fatal("incorrect revealed value or zero state")
			}
			other := redact.NewSecret(strings.Clone(test.text))
			if !s.Equal(other) || !reflect.DeepEqual(s, other) ||
				s.Equal(redact.NewSecret(test.text+"x")) {
				t.Fatal("incorrect comparison")
			}
			if out, err := s.MarshalText(); err != nil || string(out) != test.want {
				t.Fatalf("MarshalText = %q, %v, want %q", out, err, test.want)
			}
			if got := s.LogValue().String(); got != test.want {
				t.Fatalf("LogValue = %q, want %q", got, test.want)
			}
		})
	}
	if redact.NewSecret("same").Equal(redact.NewSecret("size")) {
		t.Fatal("equal lengths compared equal")
	}
	if reflect.TypeFor[redact.Secret]().Comparable() {
		t.Fatal("Secret must be non-comparable")
	}
}

func TestSecretUnmarshalText(t *testing.T) {
	for _, test := range []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{"literal", "fixture", "fixture", false},
		{"empty", "", "", false},
		{"exact-marker", "REDACTED", "original", true},
		{"different-case", "redacted", "redacted", false},
		{"surrounding-space", " REDACTED ", " REDACTED ", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			s := redact.NewSecret("original")
			input := []byte(test.input)
			err := s.UnmarshalText(input)
			clear(input)
			if (err != nil) != test.wantErr || s.Reveal() != test.want {
				t.Fatalf("UnmarshalText(%q) gave error %v and incorrect value or state", test.input, err)
			}
		})
	}
	var loaded redact.Secret
	if err := json.Unmarshal([]byte(`"fixture"`), &loaded); err != nil || loaded.Reveal() != "fixture" {
		t.Fatalf("loading a JSON string failed: %v", err)
	}
}
