// Package retry provides primitives for caller-owned retry loops.
// ParseRetryAfter reads server wait hints, Sleep waits with cancellation, and
// Backoff spaces attempts with an optional cap and jitter. Callers decide
// which operations can be replayed and how much time to spend waiting.
package retry
