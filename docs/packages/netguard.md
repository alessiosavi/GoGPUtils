---
title: netguard
parent: Packages
nav_order: 13
---

# Package `netguard`

Check destination addresses when a service fetches URLs supplied by its users.

```go
import "github.com/alessiosavi/GoGPUtils/netguard"
```

## Direct HTTP requests

Use `Transport(nil)` with an HTTP client. Its dialer runs `Control` on each
candidate address after resolution and before connecting. The check applies to
new sockets opened for redirects. Requests using keep-alive reuse a socket that
was checked when it was opened. Mixed DNS answers can still connect through
an allowed candidate.

```go
client := &http.Client{
    Transport: netguard.Transport(nil),
    Timeout:   10 * time.Second,
}
```

`Transport` uses direct dialing and the standard default transport's HTTP/2,
idle-connection and timeout settings. Setting `Proxy` moves the check to the
proxy's address and leaves the target unchecked. Replacing `DialContext` or
setting `DialTLSContext` or `DialTLS` can bypass the guard. URL schemes and
redirect policy are caller decisions.

For a custom TCP or UDP dialer, install `Control(nil)` as its `Control` hook.
If the dialer has a `ControlContext` hook, Go uses it in place of `Control`.
Call the guard inside `ControlContext` before invoking the existing hook, as
shown in `ExampleControl`. Call `SetMultipathTCP(false)` on the dialer because
the hook checks only the initial Multipath TCP subflow.

A custom `allow(addr netip.AddrPort) bool` receives the pre-connect address
and port and can permit a candidate the policy refused. Allowing an
unspecified address can connect to the local host.

## Whole-host checks

`CheckHost(ctx, resolver, host, allow)` takes the host as returned by
`url.URL.Hostname()`. It checks a literal directly and uses
`LookupNetIP(ctx, "ip", host)` for a name. A nil resolver uses
`net.DefaultResolver`. Any record that stays refused after `allow` refuses the
whole host. A successful check returns the unmapped addresses in resolver
order.

- For early user-visible errors, run `CheckHost` as a pre-flight and use
  `Control` to enforce the policy when the connection resolves the name again.
- For whole-host refusal at dial time, run `CheckHost` inside your custom dial
  function with your resolver and dial exactly the returned IP addresses.

The optional `CheckHost` callback accepts an address without a port. Both
callbacks run only for a valid, zone-free address refused by the policy. They
receive the address in unmapped form.

Refusals match `errors.Is(err, netguard.ErrBlocked)`. Use `errors.As` with
`*netguard.BlockedError` to inspect `Host`, `Addr`, and `Reason`. Resolver
failures wrap the resolver's error. If that error matches `ErrBlocked`, the
match is preserved and represents the resolver's own refusal. A nil context
passed to `CheckHost` returns `netguard.ErrNilContext`.

Compare `BlockedError.Reason` directly with these constants.

| Constant | Value | Overridable by `allow` |
| --- | --- | --- |
| `netguard.ReasonInvalid` | `invalid` | No |
| `netguard.ReasonZone` | `zone` | No |
| `netguard.ReasonUnspecified` | `unspecified` | Yes |
| `netguard.ReasonLoopback` | `loopback` | Yes |
| `netguard.ReasonPrivate` | `private` | Yes |
| `netguard.ReasonLinkLocal` | `link-local` | Yes |
| `netguard.ReasonMulticast` | `multicast` | Yes |
| `netguard.ReasonSpecialPurpose` | `special-purpose` | Yes |
| `netguard.ReasonNotGlobal` | `not-global` | Yes |
| `netguard.ReasonEmptyHost` | `empty-host` | No |
| `netguard.ReasonNoAddress` | `no-address` | No |
| `netguard.ReasonNetwork` | `network` | No |

## Address policy

`Check(addr)` rejects invalid and zoned addresses before applying the IPv4
policy to IPv4-mapped addresses. The policy refuses unspecified, loopback,
private, link-local unicast, multicast, and special-purpose addresses. It also
refuses IPv6 outside `2000::/3`. The special-purpose policy derives from the
IPv4 and IPv6 IANA registries dated October 13, 2026.
[IANA IPv4 CSV](https://www.iana.org/assignments/iana-ipv4-special-registry/iana-ipv4-special-registry-1.csv) · [IANA IPv6 CSV](https://www.iana.org/assignments/iana-ipv6-special-registry/iana-ipv6-special-registry-1.csv)

The policy refuses all of `192.0.0.0/24` and `2001::/23`, including reachable
infrastructure such as AS112 in `2001:4:112::/48` and ORCHIDv2 in
`2001:20::/28`. It also refuses transition ranges including `64:ff9b::/96`,
`2002::/16`, and `2001::/32`.

On an IPv6-only network that uses DNS64 with the well-known prefix,
IPv4-only destinations resolve into `64:ff9b::/96`. To permit them, supply
callbacks to both `CheckHost` and `Control` that check the embedded IPv4
address before accepting it. Network-specific translation prefixes can be
inside `2000::/3`. The guard classifies addresses independently of deployment
routing. Compose a local refusal after `Control` for deployment-specific
prefixes, as shown in `ExampleControl`.
