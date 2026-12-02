---
title: redact
parent: Packages
nav_order: 14
---

# Package `redact`

Redact credentials in configuration, URLs, and PostgreSQL connection strings,
and remove known secret values from log messages.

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
lone userinfo value with the marker. Query names start after `&` or `;` and
are decoded individually. For recognized names, undecodable names, and the
exact decoded query name `key`, the value is replaced through the next `&`
or the end of the query. This can remove text after a semicolon because some
parsers keep semicolons inside the value. Every repeated name is checked.

The pair rules also apply to parameters after the first `;` of each path
segment and to fragments that contain a literal `=`. In those positions
the name `key` has no special treatment. Segment names, other fragments,
and untouched fields keep their original bytes and order.

`URL` returns the marker when `net/url` rejects the reference, including
malformed fragment escapes. The schemes `http`, `https`, `ws`, `wss`, and
`ftp` (in any letter case) and schemeless references use `net/url` boundaries.
For every other scheme, a literal `#` anywhere or a literal `@` outside the
authority yields the marker. Some clients scan for userinfo beyond the
authority boundary used by `net/url`.

The marker also replaces schemeless inputs that start with an assignment such
as `host=db`, including after leading whitespace. A reference with a scheme
and an empty host yields the marker when it contains `@` after the scheme or
its path starts with `//`. A schemeless reference with an empty host and an
`@` anywhere yields the marker when it starts with at least two slashes or
backslashes in any combination.
Rooted paths such as `/assets/build=abc` keep their segment names. Opaque
URLs that pass these checks retain the scheme followed by the marker.

## PostgreSQL connection strings

```go
fmt.Println(redact.DSN("host=db.example dbname=app password='fixture'"))
// host=db.example dbname=app password=REDACTED
```

`DSN` applies `URL` rules to strings that start with a scheme and `://`.
For every scheme, a literal `#` anywhere or a literal `@` outside the
authority yields the marker because libpq can scan for userinfo beyond the
authority boundary used by `net/url`. A percent-encoded socket host or a
host list in the URI authority also yields the marker, as does a trailing
backslash. Query host overrides such as `?host=h1,h2` and
`?host=%2Fvar%2Frun%2Fpostgresql` follow the query pair rules and retain their
original bytes.

Keyword/value parsing follows libpq syntax, including single-quoted values
and backslash escapes. Unknown keywords with valid syntax are accepted.
Any double quote in an unquoted value, or a semicolon in an unquoted
non-secret value, yields the marker for the whole input. This also covers
ambiguous strings from dialects such as ADO. Invalid syntax yields the
marker.

Recognized credential values are replaced. Values containing a decoded `=`
or `@` are also replaced, including surrounding quotes, to cover embedded
assignments and userinfo. That rule also redacts public values such as
`options=-csearch_path=a`.

## Known credential values

```go
redactLine := redact.Exact("my fixture")
fmt.Println(redactLine("upstream rejected my+fixture"))
// upstream rejected REDACTED
```

`Exact` returns a function safe for concurrent use. It covers raw bytes,
percent escapes with either hex case, a plus for a space, and JSON escapes.
A single occurrence can mix these forms. Overlapping and touching matches
produce one marker per contiguous region. Doubly encoded values are outside
its scope. The marker and nearby bytes can spell a secret in the output.

With a fixed set of secrets, `Exact` scans ordinary text in time linear in
the input length. When candidate starts are dense, the worst-case time is
proportional to the input length times the total length of the secrets.
Bound untrusted bodies before calling `Exact`. For a body over the limit,
suppress the whole field.

In benchmarks with two iterations per case on an Apple M4 Pro, `Exact` scanned
4 MiB of plain text with no candidate starts at 3.1 GB/s with a 512-byte secret.
It scanned text with repeated percent and JSON escapes at 918 MB/s with a
128-byte secret whose final byte was absent in all supported forms.
It scanned at 1.06 MB/s with a secret of 511 `a` bytes followed by `b`
and an input of `a` bytes ending in `!b`. Both filters passed, and the
input contained no match.

With six forms of a 1.5 KiB bearer token, a 1 MiB body with an echo at the start
scanned at 1.38 GB/s. Building the matcher allocated about 82 KB.

## Recognized credential names

`IsSecretKey` lowercases the name and examines segments delimited by
non-alphanumeric characters or transitions from lowercase to uppercase.
It matches credential terms such as `password`, `secret`, and `accesskey`
across the joined segments. In the final segment it ignores trailing digits
and matches the suffixes `token`, `signature`, `cookie`, `authorization`,
and `pwd`, or the whole segment `pass`, `auth`, `sig`, `jwt`, or `bearer`.
Name-based redaction covers recognized names only. A matching name such as
`credential_rate_limit_per_minute` can also have a public value that is
redacted.
