---
title: retry
parent: Packages
nav_order: 12
---

# Package `retry`

Parse HTTP wait hints, wait with cancellation, and space attempts with exponential
backoff. The caller chooses which operations can be replayed, which responses
warrant retrying, and when to give up.

```go
import "github.com/alessiosavi/GoGPUtils/retry"
```

## Server wait hints

`ParseRetryAfter(v, now)` trims surrounding ASCII spaces and tabs. It accepts
ASCII digits of any length as decimal seconds. HTTP dates must match IMF-fixdate,
RFC 850 with GMT, or asctime (day as two digits or space-padded) exactly. An
RFC 850 date more than 50 years in the
future is taken as 100 years earlier. Leap seconds (`:60`) and date candidates
longer than 40 bytes are invalid.

Invalid values return `(0, false)`. A date at or before `now` returns `(0, true)`.
`MaxRetryAfter` is 365 days. A result at that limit means the server asked for
at least that long.

Choose a `waitBudget` that leaves time for another attempt. To honor the server's
hint, give up when the requested wait exceeds the budget or reaches the parser's
limit.

```go
delay, ok := retry.ParseRetryAfter(retryAfter, time.Now())
if !ok || delay > waitBudget || delay == retry.MaxRetryAfter {
    return errRateLimited
}
return retry.Sleep(ctx, delay)
```

If the replay policy permits trying sooner than the server requested, cap the
wait at the caller's budget.

```go
delay, ok := retry.ParseRetryAfter(retryAfter, time.Now())
if !ok {
    return errRateLimited
}
return retry.Sleep(ctx, min(delay, waitBudget))
```

`Sleep(ctx, d)` returns `ctx.Err()` when the context finishes. A finished context
takes precedence over a timer that is also ready and over a nonpositive delay.
The caller can use `errors.Is` with `context.Canceled` or `context.DeadlineExceeded`.
A nil context passed to `Sleep` returns `retry.ErrNilContext`.

## Exponential backoff

Use `Backoff` to compute delays between attempts, including when a server hint is
unavailable. The delay starts at `Base` on the first attempt and doubles with
each attempt, subject to the `Max` cap. Values of `attempt` below one use the
first delay. A nonpositive `Base` gives zero and a nonpositive `Max` uses
`math.MaxInt64` nanoseconds as the cap.

```go
backoff := retry.Backoff{
    Base: 100 * time.Millisecond,
    Max:  2 * time.Second,
    Rand: rand.Int64N, // math/rand/v2
}
delay := backoff.Delay(1)
```

With `Rand` set, `Delay` passes the positive, capped delay in nanoseconds to the
callback. It clamps the callback's result to the interval from zero to the capped
delay, inclusive. Use `rand.Int64N` for full jitter over `[0, delay)` or leave
`Rand` nil for a fixed schedule. Bound the total wait and attempt count in the
calling loop.
