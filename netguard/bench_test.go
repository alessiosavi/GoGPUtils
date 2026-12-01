package netguard_test

import (
	"context"
	"errors"
	"net/http"
	"net/netip"
	"testing"

	"github.com/alessiosavi/GoGPUtils/internal/benchkit"
	"github.com/alessiosavi/GoGPUtils/netguard"
)

func BenchmarkCheck(b *testing.B) {
	for _, tt := range []struct {
		address string
		blocked bool
	}{
		{"8.8.8.8", false},
		{"2606:4700::1111", false},
		{"169.254.169.254", true},
	} {
		b.Run(tt.address, func(b *testing.B) {
			addr := netip.MustParseAddr(tt.address)
			var err error
			b.ReportAllocs()
			for b.Loop() {
				err = netguard.Check(addr)
			}
			if (tt.blocked && !errors.Is(err, netguard.ErrBlocked)) || (!tt.blocked && err != nil) {
				b.Fatalf("Check(%s) returned %v, want blocked = %t", addr, err, tt.blocked)
			}
		})
	}
}

func BenchmarkCheckHost(b *testing.B) {
	records := []netip.Addr{netip.MustParseAddr("::ffff:8.8.8.8"), netip.MustParseAddr("2606:4700::1111")}
	benchmarkCheckHost(b, records)
}

func BenchmarkCheckHostSizes(b *testing.B) {
	benchkit.Run(b, benchkit.Sizes, func(b *testing.B, n int) {
		const prefixBytes = 4
		prefix := netip.MustParseAddr("2606:4700::").As16()
		suffixBytes := len(prefix) - prefixBytes
		data := benchkit.Bytes(n * suffixBytes)
		records := make([]netip.Addr, n)
		for i := range records {
			addr := prefix
			copy(addr[prefixBytes:], data[i*suffixBytes:(i+1)*suffixBytes])
			records[i] = netip.AddrFrom16(addr)
		}
		benchmarkCheckHost(b, records)
	})
}

func benchmarkCheckHost(b *testing.B, records []netip.Addr) {
	b.Helper()
	r := resolverFunc(func(context.Context, string, string) ([]netip.Addr, error) {
		return records, nil
	})
	ctx := b.Context()
	var err error
	b.ReportAllocs()
	for b.Loop() {
		_, err = netguard.CheckHost(ctx, r, "fetch.example", nil)
	}
	if err != nil {
		b.Fatal(err)
	}
}

func BenchmarkControl(b *testing.B) {
	control := netguard.Control(nil)
	var err error
	b.ReportAllocs()
	for b.Loop() {
		err = control("tcp4", "8.8.8.8:443", nil)
	}
	if err != nil {
		b.Fatal(err)
	}
}

func BenchmarkTransport(b *testing.B) {
	var transport *http.Transport
	b.ReportAllocs()
	for b.Loop() {
		transport = netguard.Transport(nil)
	}
	transport.CloseIdleConnections()
}
