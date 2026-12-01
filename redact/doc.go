// Package redact removes credentials from configuration dumps and log values.
//
// Secret redacts itself for fmt, slog, and text marshaling, including JSON
// encoding. A marshaled Secret is suitable for display. UnmarshalText refuses
// Marker so a redacted configuration fails to load as a credential. Reveal
// exposes the original value. Reflection dumpers that follow unexported
// pointers and memory dumps can also expose it.
//
// URL redacts userinfo, recognized query names, and recognized names in
// key/value fragments. DSN handles PostgreSQL URLs and libpq keyword/value
// connection strings. Their name-based guarantees cover recognized names
// only. The literal name "key" is also redacted in URL queries. Malformed
// structured input that cannot be parsed becomes Marker.
package redact
