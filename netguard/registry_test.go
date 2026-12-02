package netguard_test

import (
	"encoding/csv"
	"errors"
	"net/netip"
	"os"
	"strings"
	"testing"

	"github.com/alessiosavi/GoGPUtils/netguard"
)

func TestRegistry(t *testing.T) {
	const (
		refuse = iota
		permit
		stricter
		mapped
	)
	want := map[string]int{
		"0.0.0.0/8":                      refuse,
		"0.0.0.0/32":                     refuse,
		"10.0.0.0/8":                     refuse,
		"100.64.0.0/10":                  refuse,
		"127.0.0.0/8":                    refuse,
		"169.254.0.0/16":                 refuse,
		"172.16.0.0/12":                  refuse,
		"192.0.0.0/24":                   refuse,
		"192.0.0.0/29":                   refuse,
		"192.0.0.8/32":                   refuse,
		"192.0.0.9/32":                   stricter,
		"192.0.0.10/32":                  stricter,
		"192.0.0.170/32, 192.0.0.171/32": refuse,
		"192.0.2.0/24":                   refuse,
		"192.31.196.0/24":                permit,
		"192.52.193.0/24":                permit,
		"192.88.99.0/24":                 refuse,
		"192.88.99.2/32":                 refuse,
		"192.168.0.0/16":                 refuse,
		"192.175.48.0/24":                permit,
		"198.18.0.0/15":                  refuse,
		"198.51.100.0/24":                refuse,
		"203.0.113.0/24":                 refuse,
		"240.0.0.0/4":                    refuse,
		"255.255.255.255/32":             refuse,
		"::1/128":                        refuse,
		"::/128":                         refuse,
		"::ffff:0:0/96":                  mapped,
		"64:ff9b::/96":                   stricter,
		"64:ff9b:1::/48":                 refuse,
		"100::/64":                       refuse,
		"100:0:0:1::/64":                 refuse,
		"2001::/23":                      refuse,
		"2001::/32":                      refuse,
		"2001:1::1/128":                  stricter,
		"2001:1::2/128":                  stricter,
		"2001:1::3/128":                  stricter,
		"2001:2::/48":                    refuse,
		"2001:3::/32":                    stricter,
		"2001:4:112::/48":                stricter,
		"2001:10::/28":                   refuse,
		"2001:20::/28":                   stricter,
		"2001:30::/28":                   stricter,
		"2001:db8::/32":                  refuse,
		"2002::/16":                      refuse,
		"2620:4f:8000::/48":              permit,
		"3fff::/20":                      refuse,
		"5f00::/16":                      refuse,
		"fc00::/7":                       refuse,
		"fe80::/10":                      refuse,
	}
	for _, family := range []string{"ipv4", "ipv6"} {
		t.Run(family, func(t *testing.T) {
			data, err := os.ReadFile("testdata/iana-" + family + "-special-registry-1.csv")
			if err != nil {
				t.Fatal(err)
			}

			rows, err := csv.NewReader(strings.NewReader(string(data))).ReadAll()
			if err != nil {
				t.Fatal(err)
			}
			const addressBlock, terminationDate, globallyReachable = 0, 4, 8
			if len(rows) == 0 || len(rows[0]) <= globallyReachable ||
				rows[0][addressBlock] != "Address Block" ||
				rows[0][terminationDate] != "Termination Date" ||
				rows[0][globallyReachable] != "Globally Reachable" {
				t.Fatal("unexpected IANA CSV header")
			}

			for _, row := range rows[1:] {
				block, _, _ := strings.Cut(row[addressBlock], " [")
				t.Run(block, func(t *testing.T) {
					verdict, ok := want[block]
					if !ok {
						t.Fatalf("registry row needs an explicit verdict: %q", row)
					}
					delete(want, block)
					reachable := row[globallyReachable] == "True" &&
						(row[terminationDate] == "N/A" || row[terminationDate] == "")
					if reachable != (verdict == permit || verdict == stricter) {
						t.Errorf("registry classification changed: %q", row)
					}

					for raw := range strings.SplitSeq(block, ", ") {
						prefix := netip.MustParsePrefix(raw)
						for _, addr := range []netip.Addr{prefix.Addr(), lastAddr(prefix)} {
							if verdict == mapped {
								assertMappedVerdict(t, addr)
							} else {
								assertRegistryVerdict(t, addr, verdict == permit)
								if addr.Is4() {
									assertRegistryVerdict(t, netip.AddrFrom16(addr.As16()), verdict == permit)
								}
							}
						}
					}
					if verdict == mapped {
						assertCheck(t, netip.MustParseAddr("8.8.8.8"), "")
						assertCheck(t, netip.MustParseAddr("10.0.0.1"), netguard.ReasonPrivate)
					}
				})
			}
		})
	}
	for block := range want {
		t.Errorf("missing registry row %s", block)
	}
}

func assertRegistryVerdict(t *testing.T, addr netip.Addr, allowed bool) {
	t.Helper()
	err := netguard.Check(addr)
	if allowed && err != nil || !allowed && !errors.Is(err, netguard.ErrBlocked) {
		t.Errorf("Check(%s) = %v, want allowed = %t", addr, err, allowed)
	}
}

func assertMappedVerdict(t *testing.T, addr netip.Addr) {
	t.Helper()
	var blocked *netguard.BlockedError
	err := netguard.Check(addr.Unmap())
	switch {
	case errors.As(err, &blocked):
		assertBlocked(t, netguard.Check(addr), "", addr, blocked.Reason)
	case err == nil:
		assertBlocked(t, netguard.Check(addr), "", addr, "")
	default:
		t.Errorf("Check(%s) = %v, want success or BlockedError", addr.Unmap(), err)
	}
}

func lastAddr(prefix netip.Prefix) netip.Addr {
	addr := prefix.Masked().Addr()
	bytes := addr.AsSlice()
	for bit := prefix.Bits(); bit < addr.BitLen(); bit++ {
		bytes[bit/8] |= 0x80 >> (bit % 8)
	}
	last, _ := netip.AddrFromSlice(bytes)
	return last
}
