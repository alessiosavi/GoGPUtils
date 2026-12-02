package netguard_test

import (
	"net/netip"
	"testing"

	"github.com/alessiosavi/GoGPUtils/netguard"
)

var oracleCIDRs = []struct {
	prefix netip.Prefix
	reason netguard.Reason
}{
	{netip.MustParsePrefix("0.0.0.0/32"), netguard.ReasonUnspecified},
	{netip.MustParsePrefix("::/128"), netguard.ReasonUnspecified},
	{netip.MustParsePrefix("127.0.0.0/8"), netguard.ReasonLoopback},
	{netip.MustParsePrefix("::1/128"), netguard.ReasonLoopback},
	{netip.MustParsePrefix("10.0.0.0/8"), netguard.ReasonPrivate},
	{netip.MustParsePrefix("172.16.0.0/12"), netguard.ReasonPrivate},
	{netip.MustParsePrefix("192.168.0.0/16"), netguard.ReasonPrivate},
	{netip.MustParsePrefix("fc00::/7"), netguard.ReasonPrivate},
	{netip.MustParsePrefix("169.254.0.0/16"), netguard.ReasonLinkLocal},
	{netip.MustParsePrefix("fe80::/10"), netguard.ReasonLinkLocal},
	{netip.MustParsePrefix("224.0.0.0/4"), netguard.ReasonMulticast},
	{netip.MustParsePrefix("ff00::/8"), netguard.ReasonMulticast},
	{netip.MustParsePrefix("0.0.0.0/8"), netguard.ReasonSpecialPurpose},
	{netip.MustParsePrefix("100.64.0.0/10"), netguard.ReasonSpecialPurpose},
	{netip.MustParsePrefix("192.0.0.0/24"), netguard.ReasonSpecialPurpose},
	{netip.MustParsePrefix("192.0.2.0/24"), netguard.ReasonSpecialPurpose},
	{netip.MustParsePrefix("192.88.99.0/24"), netguard.ReasonSpecialPurpose},
	{netip.MustParsePrefix("198.18.0.0/15"), netguard.ReasonSpecialPurpose},
	{netip.MustParsePrefix("198.51.100.0/24"), netguard.ReasonSpecialPurpose},
	{netip.MustParsePrefix("203.0.113.0/24"), netguard.ReasonSpecialPurpose},
	{netip.MustParsePrefix("240.0.0.0/4"), netguard.ReasonSpecialPurpose},
	{netip.MustParsePrefix("2001::/23"), netguard.ReasonSpecialPurpose},
	{netip.MustParsePrefix("2001:db8::/32"), netguard.ReasonSpecialPurpose},
	{netip.MustParsePrefix("2002::/16"), netguard.ReasonSpecialPurpose},
	{netip.MustParsePrefix("3fff::/20"), netguard.ReasonSpecialPurpose},
	{netip.MustParsePrefix("::/3"), netguard.ReasonNotGlobal},
	{netip.MustParsePrefix("4000::/2"), netguard.ReasonNotGlobal},
	{netip.MustParsePrefix("8000::/1"), netguard.ReasonNotGlobal},
}

func oracleReason(addr netip.Addr) netguard.Reason {
	if !addr.IsValid() {
		return netguard.ReasonInvalid
	}
	if addr.Zone() != "" {
		return netguard.ReasonZone
	}
	addr = addr.Unmap()
	for _, rule := range oracleCIDRs {
		if rule.prefix.Contains(addr) {
			return rule.reason
		}
	}
	return ""
}

func FuzzCheck(f *testing.F) {
	for _, rule := range oracleCIDRs {
		f.Add(rule.prefix.Addr().AsSlice())
	}
	for _, text := range []string{"8.8.8.8", "::ffff:8.8.8.8", "::ffff:10.0.0.1", "2001:4860:4860::8888"} {
		f.Add(netip.MustParseAddr(text).AsSlice())
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		addr, ok := netip.AddrFromSlice(data)
		if !ok {
			return
		}
		assertBlocked(t, netguard.Check(addr), "", addr, oracleReason(addr))
		if addr.Is4() {
			mapped := netip.AddrFrom16(addr.As16())
			assertBlocked(t, netguard.Check(mapped), "", mapped, oracleReason(addr))
		}
	})
}
