package netguard

import "net/netip"

// Immutable policy derived from the IANA special-purpose registries.
// See testdata/README.md for the snapshots and package docs for exceptions.
var specialIPv4 = [...]netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
}

var globalIPv6 = netip.MustParsePrefix("2000::/3")

var specialIPv6 = [...]netip.Prefix{
	netip.MustParsePrefix("2001::/23"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("3fff::/20"),
}

func checkAddr(addr netip.Addr) (netip.Addr, Reason) {
	if !addr.IsValid() {
		return addr, ReasonInvalid
	}
	if addr.Zone() != "" {
		return addr, ReasonZone
	}

	addr = addr.Unmap()
	switch {
	case addr.IsUnspecified():
		return addr, ReasonUnspecified
	case addr.IsLoopback():
		return addr, ReasonLoopback
	case addr.IsPrivate():
		return addr, ReasonPrivate
	case addr.IsLinkLocalUnicast():
		return addr, ReasonLinkLocal
	case addr.IsMulticast():
		return addr, ReasonMulticast
	case addr.Is4():
		if containsAddr(specialIPv4[:], addr) {
			return addr, ReasonSpecialPurpose
		}
	case !globalIPv6.Contains(addr):
		return addr, ReasonNotGlobal
	case containsAddr(specialIPv6[:], addr):
		return addr, ReasonSpecialPurpose
	}
	return addr, ""
}

func containsAddr(prefixes []netip.Prefix, addr netip.Addr) bool {
	for _, prefix := range prefixes {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}
