package netguard_test

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"syscall"
	"time"

	"github.com/alessiosavi/GoGPUtils/netguard"
)

func ExampleTransport() {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	// For customer URLs, use a transport with the default address policy.
	transport := netguard.Transport(nil)
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 5 * time.Second}
	resp, err := client.Get(server.URL)
	if resp != nil {
		_ = resp.Body.Close()
	}
	fmt.Println("local destination blocked:", errors.Is(err, netguard.ErrBlocked))
	var blocked *netguard.BlockedError
	fmt.Println("loopback reason:", errors.As(err, &blocked) && blocked.Reason == netguard.ReasonLoopback)

	// Permit this exact local endpoint for the test fixture.
	fixture := netip.MustParseAddrPort(server.Listener.Addr().String())
	testTransport := netguard.Transport(func(addr netip.AddrPort) bool { return addr == fixture })
	defer testTransport.CloseIdleConnections()
	testClient := &http.Client{Transport: testTransport, Timeout: 5 * time.Second}
	resp, err = testClient.Get(server.URL)
	if err != nil {
		fmt.Println(err)
		return
	}
	if err := resp.Body.Close(); err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("fixture status:", resp.StatusCode)

	// Output:
	// local destination blocked: true
	// loopback reason: true
	// fixture status: 204
}

func ExampleControl() {
	// Use a synthetic prefix to stand in for the deployment's NAT64 prefix.
	translation := netip.MustParsePrefix("2001:db9:64::/96")
	dialer := net.Dialer{
		ControlContext: func(_ context.Context, _, address string, _ syscall.RawConn) error {
			target, err := netip.ParseAddrPort(address)
			if err != nil {
				return err
			}
			addr := target.Addr().Unmap()
			if translation.Contains(addr) {
				return &netguard.BlockedError{Addr: addr, Reason: netguard.ReasonSpecialPurpose}
			}
			return nil
		},
	}
	dialer.SetMultipathTCP(false)

	// A non-nil ControlContext suppresses Control, so compose the hooks here.
	control := netguard.Control(nil)
	existingControl := dialer.ControlContext
	dialer.ControlContext = func(ctx context.Context, network, address string, c syscall.RawConn) error {
		if err := control(network, address, c); err != nil {
			return err
		}
		return existingControl(ctx, network, address, c)
	}

	// Exercise the hook without opening a socket. DialContext calls this
	// same hook with the resolved address before connecting.
	const fixture = "[2001:db9:64::808:808]:443"
	fmt.Println("base policy allows fixture:", control("tcp6", fixture, nil) == nil)
	ctx := context.Background()
	err := dialer.ControlContext(ctx, "tcp6", fixture, nil)
	fmt.Println("deployment translation prefix blocked:", errors.Is(err, netguard.ErrBlocked))
	err = dialer.ControlContext(ctx, "tcp6", "[2606:4700::1111]:443", nil)
	fmt.Println("public address allowed:", err == nil)

	// Output:
	// base policy allows fixture: true
	// deployment translation prefix blocked: true
	// public address allowed: true
}
