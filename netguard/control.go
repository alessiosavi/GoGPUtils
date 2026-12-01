package netguard

import (
	"net/netip"
	"strings"
	"syscall"
)

// Control returns a [net.Dialer.Control] hook that checks each TCP or UDP
// candidate address after resolution and before connecting. The optional
// allow callback receives a valid, zone-free, unmapped pre-connect candidate
// refused by the address policy and may permit it. Allowing an unspecified
// address can connect to the local host.
//
// A non-nil ControlContext suppresses Control. Call this hook inside
// ControlContext before running any existing checks, as in ExampleControl.
// On a custom dialer, call SetMultipathTCP(false) because the hook checks only
// the initial Multipath TCP subflow.
//
// The hook runs for each new socket. A host with mixed records can still be
// reached through an allowed address. For whole-host refusal, use [CheckHost]
// in a custom dial function.
func Control(allow func(netip.AddrPort) bool) func(network, address string, c syscall.RawConn) error {
	return func(network, address string, _ syscall.RawConn) error {
		if !strings.HasPrefix(network, "tcp") && !strings.HasPrefix(network, "udp") {
			return &BlockedError{Reason: reasonNetwork}
		}
		target, err := netip.ParseAddrPort(address)
		if err != nil {
			return &BlockedError{Reason: reasonInvalid}
		}

		addr, reason := checkAddr(target.Addr())
		if reason == "" || (allow != nil && reason.overridable() && allow(netip.AddrPortFrom(addr, target.Port()))) {
			return nil
		}
		return &BlockedError{Addr: addr, Reason: reason}
	}
}
