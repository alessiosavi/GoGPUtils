package netguard

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
)

// ErrBlocked is the sentinel matched by every [BlockedError].
var ErrBlocked = errors.New("netguard: blocked destination")

// ErrNilContext is returned by [CheckHost] when ctx is nil.
var ErrNilContext = errors.New("netguard: nil context")

// Reason describes why a destination was refused.
type Reason string

const (
	// ReasonInvalid denotes an invalid IP address or a destination that
	// [Control] cannot parse as an IP address and port. The refusal applies
	// regardless of the allow callback.
	ReasonInvalid Reason = "invalid"

	// ReasonZone denotes an IP address with a zone. The refusal applies
	// regardless of the allow callback.
	ReasonZone Reason = "zone"

	// ReasonUnspecified denotes an unspecified IP address.
	// An allow callback can override it.
	ReasonUnspecified Reason = "unspecified"

	// ReasonLoopback denotes a loopback address.
	// An allow callback can override it.
	ReasonLoopback Reason = "loopback"

	// ReasonPrivate denotes an RFC 1918 IPv4 or unique local IPv6 address.
	// An allow callback can override it.
	ReasonPrivate Reason = "private"

	// ReasonLinkLocal denotes a link-local unicast address.
	// An allow callback can override it.
	ReasonLinkLocal Reason = "link-local"

	// ReasonMulticast denotes a multicast address.
	// An allow callback can override it.
	ReasonMulticast Reason = "multicast"

	// ReasonSpecialPurpose denotes an address in a refused special-purpose
	// prefix. An allow callback can override it.
	ReasonSpecialPurpose Reason = "special-purpose"

	// ReasonNotGlobal denotes an IPv6 address outside 2000::/3 that passed
	// the earlier address checks. An allow callback can override it.
	ReasonNotGlobal Reason = "not-global"

	// ReasonEmptyHost denotes an empty host passed to [CheckHost].
	// The refusal applies regardless of the allow callback.
	ReasonEmptyHost Reason = "empty-host"

	// ReasonNoAddress denotes a successful resolver lookup with no addresses
	// in [CheckHost]. The refusal applies regardless of the allow callback.
	ReasonNoAddress Reason = "no-address"

	// ReasonNetwork denotes a network passed to [Control] whose name starts
	// with neither "tcp" nor "udp". The refusal applies regardless of the
	// allow callback.
	ReasonNetwork Reason = "network"
)

// BlockedError describes a destination refused by the guard.
type BlockedError struct {
	Host   string     // Name passed to CheckHost, empty for an address or dial check.
	Addr   netip.Addr // Checked address, zero when no address was involved.
	Reason Reason
}

// Error returns a description of the refusal.
func (e *BlockedError) Error() string {
	if e.Host != "" {
		if e.Addr.IsValid() {
			return fmt.Sprintf("netguard: blocked host %q at %s (%s)", e.Host, e.Addr, e.Reason)
		}
		return fmt.Sprintf("netguard: blocked host %q (%s)", e.Host, e.Reason)
	}
	if e.Addr.IsValid() {
		return fmt.Sprintf("netguard: blocked address %s (%s)", e.Addr, e.Reason)
	}
	return fmt.Sprintf("netguard: blocked destination (%s)", e.Reason)
}

// Unwrap returns [ErrBlocked].
func (e *BlockedError) Unwrap() error { return ErrBlocked }

// Check reports whether addr is refused by the address policy. IPv4-mapped
// addresses are checked as IPv4 after the zone check.
func Check(addr netip.Addr) error {
	addr, reason := checkAddr(addr)
	if reason != "" {
		return &BlockedError{Addr: addr, Reason: reason}
	}
	return nil
}

// Resolver looks up IP addresses for a host. [net.Resolver] implements it.
type Resolver interface {
	LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error)
}

// CheckHost checks every address for host and returns the unmapped addresses in
// resolver order. Pass an unbracketed host without its port, as returned by
// url.URL.Hostname. IP literals bypass DNS. A nil r uses [net.DefaultResolver].
//
// The optional allow callback may permit an address refused by the address
// policy. It receives only valid, zone-free, unmapped addresses. Lookup
// errors wrap the resolver error. A resolver error that matches [ErrBlocked]
// keeps that match and represents the resolver's own refusal. CheckHost
// returns [ErrNilContext] when ctx is nil.
//
// Use CheckHost for early feedback and [Control] at dial time. A custom dial
// function can instead dial exactly the addresses returned by CheckHost to
// enforce whole-host refusal against its own resolver.
func CheckHost(ctx context.Context, r Resolver, host string, allow func(netip.Addr) bool) ([]netip.Addr, error) {
	if ctx == nil {
		return nil, ErrNilContext
	}
	if host == "" {
		return nil, &BlockedError{Reason: ReasonEmptyHost}
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		addr, err = checkHostAddr(host, addr, allow)
		if err != nil {
			return nil, err
		}
		return []netip.Addr{addr}, nil
	}

	if r == nil {
		r = net.DefaultResolver
	}
	addrs, err := r.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, fmt.Errorf("netguard: lookup %q: %w", host, err)
	}
	if len(addrs) == 0 {
		return nil, &BlockedError{Host: host, Reason: ReasonNoAddress}
	}

	checked := make([]netip.Addr, len(addrs))
	for i, addr := range addrs {
		addr, err = checkHostAddr(host, addr, allow)
		if err != nil {
			return nil, err
		}
		checked[i] = addr
	}
	return checked, nil
}

func checkHostAddr(host string, addr netip.Addr, allow func(netip.Addr) bool) (netip.Addr, error) {
	addr, reason := checkAddr(addr)
	if reason == "" || (allow != nil && reason.overridable() && allow(addr)) {
		return addr, nil
	}
	return netip.Addr{}, &BlockedError{Host: host, Addr: addr, Reason: reason}
}

func (r Reason) overridable() bool {
	switch r {
	case ReasonUnspecified, ReasonLoopback, ReasonPrivate, ReasonLinkLocal,
		ReasonMulticast, ReasonSpecialPurpose, ReasonNotGlobal:
		return true
	default:
		return false
	}
}
