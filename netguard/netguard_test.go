package netguard_test

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"testing"

	"github.com/alessiosavi/GoGPUtils/netguard"
)

func TestCheck(t *testing.T) {
	tests := []struct {
		address string
		want    netguard.Reason
	}{
		{"", "invalid"},
		{"::ffff:8.8.8.8%eth0", "zone"},
		{"::%eth0", "zone"},
		{"fe80::1%eth0", "zone"},
		{"0.0.0.0", "unspecified"},
		{"::", "unspecified"},
		{"127.0.0.1", "loopback"},
		{"::1", "loopback"},
		{"10.0.0.1", "private"},
		{"172.31.0.1", "private"},
		{"192.168.0.1", "private"},
		{"fc00::1", "private"},
		{"fdff::1", "private"},
		{"169.254.169.254", "link-local"},
		{"fe80::1", "link-local"},
		{"224.0.0.1", "multicast"},
		{"ff02::1", "multicast"},
		{"ff0e::1", "multicast"},
		{"255.255.255.255", "special-purpose"},
		{"::2", "not-global"},
		{"64:ff9b::808:808", "not-global"},
		{"64:ff9b:1::1", "not-global"},
		{"100::1", "not-global"},
		{"100:0:0:1::1", "not-global"},
		{"5f00::1", "not-global"},
		{"fec0::1", "not-global"},
		{"2001:4:112::1", "special-purpose"},
		{"2001:20::1", "special-purpose"},
		{"8.8.8.8", ""},
		{"2001:4860:4860::8888", ""},
		{"2620:4f:8000::1", ""},
	}

	for _, tt := range tests {
		t.Run(tt.address, func(t *testing.T) {
			var addr netip.Addr
			if tt.address != "" {
				addr = netip.MustParseAddr(tt.address)
			}
			assertCheck(t, addr, tt.want)
		})
	}
}

func TestCheckBoundaries(t *testing.T) {
	tests := []struct {
		prefix string
		first  netguard.Reason
		last   netguard.Reason
		before netguard.Reason
		after  netguard.Reason
	}{
		{"0.0.0.0/8", "unspecified", "special-purpose", "invalid", ""},
		{"10.0.0.0/8", "private", "private", "", ""},
		{"100.64.0.0/10", "special-purpose", "special-purpose", "", ""},
		{"127.0.0.0/8", "loopback", "loopback", "", ""},
		{"169.254.0.0/16", "link-local", "link-local", "", ""},
		{"172.16.0.0/12", "private", "private", "", ""},
		{"192.0.0.0/24", "special-purpose", "special-purpose", "", ""},
		{"192.0.2.0/24", "special-purpose", "special-purpose", "", ""},
		{"192.88.99.0/24", "special-purpose", "special-purpose", "", ""},
		{"192.168.0.0/16", "private", "private", "", ""},
		{"198.18.0.0/15", "special-purpose", "special-purpose", "", ""},
		{"198.51.100.0/24", "special-purpose", "special-purpose", "", ""},
		{"203.0.113.0/24", "special-purpose", "special-purpose", "", ""},
		{"224.0.0.0/4", "multicast", "multicast", "", "special-purpose"},
		{"240.0.0.0/4", "special-purpose", "special-purpose", "multicast", "invalid"},
		{"2000::/3", "", "", "not-global", "not-global"},
		{"2001::/23", "special-purpose", "special-purpose", "", ""},
		{"2001:db8::/32", "special-purpose", "special-purpose", "", ""},
		{"2002::/16", "special-purpose", "special-purpose", "", ""},
		{"3fff::/20", "special-purpose", "special-purpose", "", ""},
		{"fc00::/7", "private", "private", "not-global", "not-global"},
		{"fe80::/10", "link-local", "link-local", "not-global", "not-global"},
		{"ff00::/8", "multicast", "multicast", "not-global", "invalid"},
	}

	for _, tt := range tests {
		t.Run(tt.prefix, func(t *testing.T) {
			prefix := netip.MustParsePrefix(tt.prefix)
			first, last := prefix.Addr(), lastAddr(prefix)
			assertCheck(t, first, tt.first)
			assertCheck(t, last, tt.last)
			assertCheck(t, first.Prev(), tt.before)
			assertCheck(t, last.Next(), tt.after)
		})
	}
}

func assertCheck(t *testing.T, addr netip.Addr, want netguard.Reason) {
	t.Helper()
	assertBlocked(t, netguard.Check(addr), "", addr, want)
	if addr.Is4() {
		mapped := netip.AddrFrom16(addr.As16())
		assertBlocked(t, netguard.Check(mapped), "", mapped, want)
	}
}

func assertBlocked(t *testing.T, err error, host string, addr netip.Addr, want netguard.Reason) {
	t.Helper()
	if want == "" {
		if err != nil {
			t.Errorf("%q %v: got %v, want success", host, addr, err)
		}
		return
	}

	var blocked *netguard.BlockedError
	if !errors.Is(err, netguard.ErrBlocked) || !errors.As(err, &blocked) {
		t.Errorf("%q %v: got %v, want BlockedError with reason %q", host, addr, err, want)
		return
	}
	if want != "zone" {
		addr = addr.Unmap()
	}
	if blocked.Host != host || blocked.Addr != addr || blocked.Reason != want {
		t.Errorf("got %+v (%#v), want host %q, address %v, reason %q", blocked, blocked, host, addr, want)
	}
}

func TestCheckAllocs(t *testing.T) {
	addr := netip.MustParseAddr("8.8.8.8")
	var err error
	allocs := testing.AllocsPerRun(100, func() {
		err = netguard.Check(addr)
	})
	if err != nil || allocs != 0 {
		t.Fatalf("Check returned %v and allocated %g times per run", err, allocs)
	}
}

type resolverFunc func(context.Context, string, string) ([]netip.Addr, error)

func (f resolverFunc) LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error) {
	return f(ctx, network, host)
}

var _ netguard.Resolver = (*net.Resolver)(nil)

func TestCheckHost(t *testing.T) {
	lookupErr := errors.New("lookup failed")
	resolverRefusal := fmt.Errorf("resolver refused lookup: %w", netguard.ErrBlocked)
	tests := []struct {
		name      string
		host      string
		records   []string
		lookupErr error
		lookups   int
		allow     bool
		calls     []string
		want      []string
		wantAddr  string
		wantErr   netguard.Reason
	}{
		{name: "empty", wantErr: "empty-host", allow: true},
		{name: "empty answer", host: "empty.example", lookups: 1, wantErr: "no-address", allow: true},
		{name: "lookup error", host: "error.example", lookupErr: lookupErr, lookups: 1, allow: true},
		{name: "resolver refusal", host: "refused.example", lookupErr: resolverRefusal, lookups: 1, allow: true},
		{name: "literal", host: "8.8.4.4", want: []string{"8.8.4.4"}, allow: true},
		{name: "mapped literal", host: "::ffff:8.8.8.8", want: []string{"8.8.8.8"}, allow: true},
		{name: "zone literal", host: "fe80::1%eth0", wantErr: "zone", wantAddr: "fe80::1%eth0", allow: true},
		{name: "loopback literal", host: "127.0.0.1", wantErr: "loopback", wantAddr: "127.0.0.1"},
		{name: "override mapped literal", host: "::ffff:127.0.0.1", allow: true, calls: []string{"127.0.0.1"}, want: []string{"127.0.0.1"}},
		{name: "uppercase and trailing dot", host: "Fetch.EXAMPLE.", records: []string{"::ffff:8.8.4.4", "2606:4700::1111", "8.8.4.4"}, lookups: 1, allow: true, want: []string{"8.8.4.4", "2606:4700::1111", "8.8.4.4"}},
		{name: "mixed answer", host: "mixed.example", records: []string{"8.8.8.8", "::ffff:10.0.0.1", "2606:4700::1111"}, lookups: 1, wantErr: "private", wantAddr: "10.0.0.1"},
		{name: "zero address", host: "zero.example", records: []string{"8.8.8.8", ""}, lookups: 1, allow: true, wantErr: "invalid"},
		{name: "zone answer", host: "zone.example", records: []string{"::ffff:8.8.8.8%eth0"}, lookups: 1, allow: true, wantErr: "zone", wantAddr: "::ffff:8.8.8.8%eth0"},
		{name: "mixed with overrides", host: "override.example", records: []string{"8.8.8.8", "::ffff:0.0.0.0", "::1", "10.0.0.1", "169.254.169.254", "ff02::1", "2001:db8::5", "64:ff9b::1", "2606:4700::1111"}, lookups: 1, allow: true,
			calls: []string{"0.0.0.0", "::1", "10.0.0.1", "169.254.169.254", "ff02::1", "2001:db8::5", "64:ff9b::1"},
			want:  []string{"8.8.8.8", "0.0.0.0", "::1", "10.0.0.1", "169.254.169.254", "ff02::1", "2001:db8::5", "64:ff9b::1", "2606:4700::1111"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			records := parseAddrs(tt.records)
			original := slices.Clone(records)
			lookups := 0
			r := resolverFunc(func(gotCtx context.Context, network, host string) ([]netip.Addr, error) {
				lookups++
				if gotCtx != ctx || network != "ip" || host != tt.host {
					t.Errorf("resolver got context %v, network %q, host %q", gotCtx, network, host)
				}
				return records, tt.lookupErr
			})
			var calls []netip.Addr
			var allow func(netip.Addr) bool
			if tt.allow {
				allow = func(addr netip.Addr) bool {
					calls = append(calls, addr)
					return true
				}
			}

			got, err := netguard.CheckHost(ctx, r, tt.host, allow)
			if want := parseAddrs(tt.want); !slices.Equal(got, want) || (want == nil && got != nil) {
				t.Errorf("addresses: got %v, want %v", got, want)
			}
			if !slices.Equal(records, original) {
				t.Errorf("resolver records changed: got %v, want %v", records, original)
			}
			if lookups != tt.lookups || !slices.Equal(calls, parseAddrs(tt.calls)) {
				t.Errorf("got %d lookups and allow calls %v, want %d lookups and allow calls %v", lookups, calls, tt.lookups, tt.calls)
			}
			if tt.lookupErr != nil {
				if !errors.Is(errors.Unwrap(err), tt.lookupErr) || !errors.Is(err, tt.lookupErr) {
					t.Errorf("got %v, want error wrapping %v", err, tt.lookupErr)
				}
				if errors.Is(err, netguard.ErrBlocked) != errors.Is(tt.lookupErr, netguard.ErrBlocked) {
					t.Errorf("got %v, want the same ErrBlocked match as %v", err, tt.lookupErr)
				}
				return
			}
			var wantAddr netip.Addr
			if tt.wantAddr != "" {
				wantAddr = netip.MustParseAddr(tt.wantAddr)
			}
			assertBlocked(t, err, tt.host, wantAddr, tt.wantErr)
		})
	}
}

func TestCheckHostDefaultResolver(t *testing.T) {
	addrs, err := netguard.CheckHost(t.Context(), nil, "localhost", nil)
	if addrs != nil {
		t.Errorf("CheckHost returned %v, want no addresses", addrs)
	}
	var blocked *netguard.BlockedError
	if !errors.Is(err, netguard.ErrBlocked) || !errors.As(err, &blocked) ||
		blocked.Host != "localhost" || blocked.Reason != "loopback" || !blocked.Addr.IsLoopback() {
		t.Errorf("CheckHost returned %v, want a refusal of a localhost loopback address", err)
	}
}

func TestCheckHostRejectedOverride(t *testing.T) {
	private := netip.MustParseAddr("10.0.0.1")
	r := resolverFunc(func(context.Context, string, string) ([]netip.Addr, error) {
		return []netip.Addr{private, netip.MustParseAddr("::1")}, nil
	})
	calls := 0
	addrs, err := netguard.CheckHost(t.Context(), r, "mixed.example", func(addr netip.Addr) bool {
		calls++
		if addr != private {
			t.Errorf("allow got %v, want %v", addr, private)
		}
		return false
	})
	if calls != 1 || addrs != nil {
		t.Errorf("got %d allow calls and %v, want one call and no addresses", calls, addrs)
	}
	assertBlocked(t, err, "mixed.example", private, "private")
}

func parseAddrs(values []string) []netip.Addr {
	if values == nil {
		return nil
	}
	addrs := make([]netip.Addr, len(values))
	for i, value := range values {
		if value != "" {
			addrs[i] = netip.MustParseAddr(value)
		}
	}
	return addrs
}

func TestCheckHostNilContext(t *testing.T) {
	var nilCtx context.Context
	for _, host := range []string{"localhost", "8.8.8.8"} {
		if _, err := netguard.CheckHost(nilCtx, nil, host, nil); err == nil || errors.Is(err, netguard.ErrBlocked) {
			t.Errorf("CheckHost(nil, %q) error = %v, want a non-blocked error", host, err)
		}
	}
}
