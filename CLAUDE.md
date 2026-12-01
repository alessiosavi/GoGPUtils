# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

GoGPUtils (module `github.com/alessiosavi/GoGPUtils`) is a library of independent Go utility packages; there is no application to run. The minimum Go version is the `go` directive in `go.mod`.

## Commands

```bash
go build ./... && go vet ./...
go test -count=1 -race ./...                                      # unit tests, as CI runs them
go test -count=1 -v -run 'TestFixtures/basic' ./internal/benchcov # one test / subtest
go test -run '^$' -fuzz '^FuzzPipeline$' -fuzztime=10s ./textnorm # one fuzz target
go test -run '^$' -bench '^BenchmarkFilter$' -benchtime=2x ./sliceutil # one benchmark, smoke
golangci-lint run                                                 # v2 config; not blocking in CI, tree has existing findings
GOOS=linux GOARCH=386 CGO_ENABLED=0 go vet ./...                  # compile check for the 32-bit CI job
```

Integration tests cover s3, dynamodb, sqs, secretsmanager and ssm. They have the `integration` build tag and run against LocalStack:

```bash
docker compose -f aws/docker-compose.yml up -d
go test -count=1 -race -tags=integration ./aws/...                # LOCALSTACK_ENDPOINT overrides http://localhost:4566
```

They skip when LocalStack is unreachable, so a green run does not prove they executed; check with `-v`. `aws/lambda` has no integration tests.

Benchmark tooling (conventions and comparison rules in `docs/benchmarks.md`; results go to the ignored `bench-out/`):

```bash
make bench PKG=./sliceutil BENCH=Filter
make bench-compare BASE=master PKG=./sliceutil BENCH=Filter       # benchstat; always filter, a full run takes hours
make bench-profile PKG=./sliceutil BENCH=BenchmarkFilter
make bench-cov                                                    # the coverage gate described below
```

CI runs the unit tests on the `go.mod` Go version and on stable Go, the unit tests again on linux/386, the LocalStack integration tests, lint, and every in-scope benchmark for two iterations (`bench-smoke`).

## Benchmark coverage gate

`go test ./...` includes `internal/benchcov`, which fails if an exported function or method outside `aws/` and `internal/` lacks its canonical benchmark:

- `Foo` needs `BenchmarkFoo` and `T.M` needs `BenchmarkT_M`; by convention they live in the package's `bench_test.go`. A benchmark that exists only in a build-constrained file does not count.
- The only alternative is a line with a reason in `internal/benchcov/exempt.txt`, limited to `Error`/`Unwrap`/`String` presentation methods and truly transparent delegation. Exemptions are capped at 5% of the API, and stale ones fail.
- Benchmark inputs come from `internal/benchkit` (seeded, standard sizes). Existing benchmark names and workloads are frozen so revisions stay comparable: a changed workload gets a new case name.

## Architecture

Three dependency layers; keep them separate:

- **Standard library only**: `sliceutil`, `mathutil`, `fileutil`, `cryptoutil`, `randutil`, `collection`, `cache`, `minhash`, `netguard`, `redact`, `retry`, `textnorm/stopwords`.
- **`golang.org/x/text`**: `stringutil` and `textnorm` only.
- **AWS SDK v2**: `aws/...` only.

Utility packages do not import each other (non-test code), and AWS service packages import only the shared `aws` package, never one another. `internal/constraints` and `aws/internal/pagination` exist but nothing imports them; `mathutil` defines its own constraints.

Design rules from the README: errors instead of panics, no global state, `context.Context` on blocking operations. Functions return new values unless the name says otherwise (`FilterInPlace`).

**AWS services** share one shape: an `API` interface listing the SDK calls used, a `Client`, `NewClient(*aws.Config)` (config comes from `aws.LoadConfig`), and `NewClientWithAPI` for mocks. Known SDK failures map to package sentinels (`s3.ErrObjectNotFound`); other errors are wrapped with `aws.WrapError(service, operation, err)`. Because this repo's package is also named `aws`, service code imports the SDK one as `awssdk`.

**textnorm** is an immutable pipeline: each method on `Pipeline` appends a `Stage` and returns a new `Pipeline`. `SplitTokens()` moves to `TokenPipeline`, and `JoinTokens()` moves back. `Run` returns an error as well as the result. Presets are ordered compositions of stages and the order is deliberate: in the presets that normalize, normalization runs again after width folding, and `SearchPreset` also normalizes after filtering so its keys stay idempotent.

**cache** is split into power-of-two shards, each an independent SIEVE list with its own lock and in-flight load table. Hits take only the read lock. `OnEvict` callbacks run outside the locks. The full contract is in `cache/doc.go`.

**minhash** output is a persisted format specified in `minhash/doc.go`. Never regenerate the golden vectors in `minhash/golden_test.go`: a change to token encoding, hashing, permutations or band keys must bump `SignatureVersion` and add new vectors next to the old ones.

## Test conventions

- No assertion library: tests use the standard `testing` package directly.
- `zz_*oracle_test.go` files hold reference implementations, mostly frozen copies of earlier code, and compare the current code with them. An intentional behavior change also has to update the affected oracle.
- Other `zz_*` files include allocation and memory-retention guards. Some tests differ under `-race` (`//go:build race` / `!race` files), so run the affected package both ways.

## Documentation

`docs/` is the Jekyll site published to GitHub Pages from `master`. A new package is listed in `README.md`, `doc.go`, `docs/index.md`, `docs/architecture.md`, `docs/packages/index.md` and `docs/superpowers/skills/gputils/SKILL.md`, and gets its own `docs/packages/<pkg>.md`. Each existing package has a page under `docs/packages/` or `docs/aws/` to keep in sync with behavior changes.

`Migration.md` is archived `v2` guidance and does not describe the current module.