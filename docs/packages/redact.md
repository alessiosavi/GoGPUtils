---
title: redact
parent: Packages
nav_order: 12
---

# Package `redact`

Redact credentials when printing configuration, URLs, and PostgreSQL connection strings.

```go
import "github.com/alessiosavi/GoGPUtils/redact"
```

## Secret values

```go
config := struct {
    User     string
    Password redact.Secret
}{
    User:     "app",
    Password: redact.NewSecret("fixture"),
}
fmt.Printf("%+v\n", config)
// {User:app Password:REDACTED}
```

`Secret` prints `redact.Marker` with `fmt` and logs the marker with `slog`.
The zero value represents an empty string. `fmt` handles `%T` and `%p`
directly and can display the type or an address. When `fmt` inspects an
unexported field, it can also display an address for the stored value.

`MarshalText` emits the marker or empty text for a zero value. JSON marshaling
uses the same representation. `UnmarshalText` loads literal text from
compatible config decoders and rejects the exact marker. This prevents a
redacted dump from being loaded back as a credential.

Use `IsZero` to check for an empty value and `Equal` to compare secrets.
`Equal` takes constant time for strings of equal length. Call `Reveal` at
the point where the original value is needed. Reflection dumpers that follow
unexported pointers and memory dumps can expose the original.

## URL references

```go
fmt.Println(redact.URL("https://app:fixture@example.test/api?limit=5"))
// https://app:REDACTED@example.test/api?limit=5
```

`URL` keeps the username when userinfo includes a password and replaces a
lone userinfo value with the marker. It splits queries on `&` and `;` and
decodes each name before matching. Recognized names, undecodable names, and
the exact decoded query name `key` have their values replaced.

Fragments with a literal `=` use the same pair rules with the ordinary
credential name matcher. Other fragments remain as supplied. The function
preserves the original bytes and order of untouched fields. If `net/url`
rejects the URL, including a malformed fragment escape, the result is the
marker. Opaque URLs retain the scheme followed by the marker.

## PostgreSQL connection strings

```go
fmt.Println(redact.DSN("host=db.example dbname=app password='fixture'"))
// host=db.example dbname=app password=REDACTED
```

`DSN` applies `URL` rules to strings that start with a scheme and `://`.
It reads other inputs as libpq keyword/value strings. This syntax supports
single-quoted values and backslash escapes. A semicolon or double quote in an
unquoted value is an ordinary byte. Unknown keywords are accepted if their
syntax is valid.

Recognized credential values are replaced. Values containing a decoded `=`
or `@` are also replaced, including their surrounding quotes, to cover
embedded assignments and userinfo. Invalid syntax yields the marker.
Keyword/value parsing is specific to libpq.

## Recognized credential names

`IsSecretKey` lowercases the name and examines segments delimited by
non-alphanumeric characters or transitions from lowercase to uppercase.
It matches credential terms such as `password`, `secret`, and `accesskey`
across the joined segments and terms such as `token`, `auth`, and
`signature` in the final segment. Name-based redaction covers recognized
names only. A matching name such as `credential_rate_limit_per_minute` can
also have a public value that is redacted.
