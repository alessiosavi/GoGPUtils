package netguard_test

import (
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
	// fixture status: 204
}

func ExampleControl() {
	// Use a synthetic prefix to stand in for the deployment's NAT64 prefix.
	translation := netip.MustParsePrefix("2001:db9:64::/96")
	control := netguard.Control(nil)
	dialer := net.Dialer{
		Control: func(network, address string, c syscall.RawConn) error {
			if err := control(network, address, c); err != nil {
				return err
			}
			target, err := netip.ParseAddrPort(address)
			if err != nil {
				return err
			}
			addr := target.Addr().Unmap()
			if translation.Contains(addr) {
				return &netguard.BlockedError{Addr: addr, Reason: "special-purpose"}
			}
			return nil
		},
	}

	// Exercise the hook without opening a socket. DialContext calls this
	// same hook with the resolved address before connecting.
	err := dialer.Control("tcp6", "[2001:db9:64::808:808]:443", nil)
	fmt.Println("deployment translation prefix blocked:", errors.Is(err, netguard.ErrBlocked))
	err = dialer.Control("tcp6", "[2606:4700::1111]:443", nil)
	fmt.Println("public address allowed:", err == nil)

	// Output:
	// deployment translation prefix blocked: true
	// public address allowed: true
}
