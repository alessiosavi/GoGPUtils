package redact

import (
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"log/slog"
)

// Marker replaces a redacted credential.
const Marker = "REDACTED"

// Secret holds a string and redacts it when formatted, logged with slog, or
// marshaled as text. Its zero value represents an empty string.
type Secret struct {
	_ [0]func()

	// fmt can inspect unexported fields of a container without calling Format.
	// Holding a pointer keeps fmt from printing the string in that case.
	value *string
}

// NewSecret wraps v. An empty string produces the zero Secret.
func NewSecret(v string) Secret {
	if v == "" {
		return Secret{}
	}
	return Secret{value: &v}
}

// Reveal returns the original string.
func (s Secret) Reveal() string {
	if s.IsZero() {
		return ""
	}
	return *s.value
}

// IsZero reports whether s is empty.
func (s Secret) IsZero() bool {
	return s.value == nil
}

// Equal compares two secrets in constant time when their lengths match.
func (s Secret) Equal(o Secret) bool {
	return subtle.ConstantTimeCompare([]byte(s.Reveal()), []byte(o.Reveal())) == 1
}

// Format writes Marker for every formatting verb it receives, or nothing
// for a zero Secret.
func (s Secret) Format(f fmt.State, _ rune) {
	_, _ = io.WriteString(f, s.redacted())
}

// LogValue returns the redacted string for slog.
func (s Secret) LogValue() slog.Value {
	return slog.StringValue(s.redacted())
}

// MarshalText returns Marker, or empty text for a zero Secret.
func (s Secret) MarshalText() ([]byte, error) {
	return []byte(s.redacted()), nil
}

// UnmarshalText loads the original string, refusing the exact Marker.
func (s *Secret) UnmarshalText(b []byte) error {
	if s == nil {
		return errors.New("redact: cannot unmarshal into a nil Secret")
	}
	if string(b) == Marker {
		return errors.New("redact: cannot load a redacted secret")
	}
	*s = NewSecret(string(b))
	return nil
}

func (s Secret) redacted() string {
	if s.IsZero() {
		return ""
	}
	return Marker
}
