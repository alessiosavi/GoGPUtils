// Package redact removes credentials from configuration dumps and log values.
// Exact redacts known credential values, including occurrences that mix raw
// bytes and one layer of encoding.
//
// Secret redacts itself for fmt, slog, and text marshaling, including JSON
// encoding. A marshaled Secret is suitable for display. UnmarshalText refuses
// Marker so a redacted configuration fails to load as a credential. Reveal
// exposes the original value. Reflection dumpers that follow unexported
// pointers and memory dumps can also expose it.
//
// URL redacts userinfo and recognized names in queries, path parameters,
// and key/value fragments. For schemes other than http, https, ws, wss, and
// ftp (case-insensitive), URL returns Marker for a literal '#' anywhere or a
// literal '@' outside the authority. DSN handles PostgreSQL URLs with the
// same rule for every scheme and also accepts libpq keyword/value connection
// strings. Their name-based guarantees cover recognized names only. The
// literal name "key" is also redacted in URL queries. Malformed or ambiguous
// structured input becomes Marker.
//
// Redact before truncating. Exact covers raw, percent-encoded, and JSON-escaped
// occurrences. Doubly encoded occurrences are outside its scope. The marker
// and adjacent bytes can form a secret in the output even after every input
// occurrence is removed.
//
// With a fixed set of secrets, Exact scans ordinary text in time linear in
// the input length. When candidate starts are dense, the worst-case time is
// proportional to the input length times the total length of the secrets.
// Bound untrusted bodies before redacting them. For a body over the limit,
// suppress the whole field.
package redact
