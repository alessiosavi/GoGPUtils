// Package gputils provides a collection of well-tested, idiomatic Go utilities
// for common programming tasks.
//
// # Design Philosophy
//
// This library follows several key principles:
//
//   - Errors over panics: All functions return errors instead of panicking
//   - Zero global state: No singletons; all state is explicit
//   - Generic when useful: Uses generics to reduce duplication without over-abstraction
//   - Minimal dependencies: Utilities use the standard library, golang.org/x/text
//     for Unicode text processing, and golang.org/x/net/html for HTML tokenization.
//     AWS helpers use the AWS SDK v2.
//   - Context-aware: Blocking operations accept context.Context
//
// # Packages
//
// The library is organized into focused packages:
//
//   - sliceutil: Generic slice operations (filter, map, chunk, etc.)
//   - stringutil: String manipulation and similarity algorithms
//   - mathutil: Mathematical and statistical operations
//   - fileutil: File system operations with proper error handling
//   - cryptoutil: Secure AES-GCM encryption
//   - randutil: Cryptographically secure random generation
//   - collection: Generic data structures (Stack, Queue, Set, BST)
//   - textnorm: Deterministic text normalization pipelines
//   - structdata: Lossless JSON-LD extraction from HTML
//   - redact: Credential redaction for config dumps, URLs, PostgreSQL connection strings, and known secret values
//   - minhash: Deterministic MinHash and LSH for near-duplicate text
//   - cache: Generic in-memory cache (SIEVE eviction, TTL, deduplicated loading)
//   - retry: HTTP Retry-After parsing, cancellable waits, and exponential backoff
//   - netguard: Dial-time address checks for untrusted URLs
//   - aws: AWS SDK v2 helpers (S3, DynamoDB, SQS, SSM, Secrets Manager, Lambda)
//
// # Example Usage
//
//	import "github.com/alessiosavi/GoGPUtils/sliceutil"
//
//	numbers := []int{1, 2, 3, 4, 5}
//	evens := sliceutil.Filter(numbers, func(n int) bool { return n%2 == 0 })
//	// evens = [2, 4]
package gputils
