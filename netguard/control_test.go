package netguard_test

import (
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alessiosavi/GoGPUtils/netguard"
)

func TestControl(t *testing.T) {
	tests := []struct {
		network  string
		address  string
		allow    bool
		wantCall bool
		wantIP   string
		wantErr  netguard.Reason
	}{
		{network: "unix", address: "/tmp/example", allow: true, wantErr: netguard.ReasonNetwork},
		{network: "ip", address: "8.8.8.8:80", allow: true, wantErr: netguard.ReasonNetwork},
		{network: "tcp", address: ":80", allow: true, wantErr: netguard.ReasonInvalid},
		{network: "tcp6", address: "::1:80", allow: true, wantErr: netguard.ReasonInvalid},
		{network: "tcp4", address: "127.0.0.1:99999", allow: true, wantErr: netguard.ReasonInvalid},
		{network: "udp", address: "example.com:53", allow: true, wantErr: netguard.ReasonInvalid},
		{network: "tcp6", address: "[fe80::1%eth0]:80", allow: true, wantIP: "fe80::1%eth0", wantErr: netguard.ReasonZone},
		{network: "tcp6", address: "[::ffff:8.8.8.8%eth0]:80", allow: true, wantIP: "::ffff:8.8.8.8%eth0", wantErr: netguard.ReasonZone},
		{network: "tcp4", address: "8.8.8.8:80", allow: true},
		{network: "udp6", address: "[2001:4860:4860::8888]:53", allow: true},
		{network: "tcp", address: "[::ffff:127.0.0.1]:80", wantCall: true, wantIP: "127.0.0.1", wantErr: netguard.ReasonLoopback},
		{network: "tcp", address: "[::ffff:0.0.0.0]:80", allow: true, wantCall: true},
		{network: "tcp4", address: "127.0.0.1:80", allow: true, wantCall: true},
		{network: "tcp4", address: "10.0.0.1:80", allow: true, wantCall: true},
		{network: "tcp4", address: "169.254.169.254:80", allow: true, wantCall: true},
		{network: "udp6", address: "[ff02::1]:53", allow: true, wantCall: true},
		{network: "tcp6", address: "[2001:db8::1]:80", allow: true, wantCall: true},
		{network: "tcp6", address: "[64:ff9b::1]:80", allow: true, wantCall: true},
	}
	for _, tt := range tests {
		t.Run(tt.network+"/"+tt.address, func(t *testing.T) {
			var calls []netip.AddrPort
			control := netguard.Control(func(addr netip.AddrPort) bool {
				calls = append(calls, addr)
				return tt.allow
			})
			err := control(tt.network, tt.address, nil)
			if tt.wantCall {
				parsed := netip.MustParseAddrPort(tt.address)
				want := netip.AddrPortFrom(parsed.Addr().Unmap(), parsed.Port())
				if len(calls) != 1 || calls[0] != want {
					t.Errorf("allow got %v, want [%v]", calls, want)
				}
			} else if len(calls) != 0 {
				t.Errorf("allow got %v, want no calls", calls)
			}

			var wantIP netip.Addr
			if tt.wantIP != "" {
				wantIP = netip.MustParseAddr(tt.wantIP)
			}
			assertBlocked(t, err, "", wantIP, tt.wantErr)
		})
	}
}

func TestControlDialer(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(server.Close)
	addr := server.Listener.Addr().String()
	want := netip.MustParseAddrPort(addr)

	dialer := net.Dialer{Control: netguard.Control(nil)}
	conn, err := dialer.DialContext(t.Context(), "tcp", addr)
	if conn != nil {
		_ = conn.Close()
	}
	assertBlocked(t, err, "", want.Addr(), netguard.ReasonLoopback)

	conn, err = dialer.DialContext(t.Context(), "tcp", net.JoinHostPort("localhost", strconv.Itoa(int(want.Port()))))
	if conn != nil {
		_ = conn.Close()
	}
	var blocked *netguard.BlockedError
	if !errors.Is(err, netguard.ErrBlocked) || !errors.As(err, &blocked) || blocked.Reason != netguard.ReasonLoopback {
		t.Errorf("dial localhost: got %v, want loopback refusal", err)
	}

	dialer.Control = netguard.Control(func(addr netip.AddrPort) bool { return addr == want })
	transport := &http.Transport{DialContext: dialer.DialContext}
	t.Cleanup(transport.CloseIdleConnections)
	client := &http.Client{Transport: transport, Timeout: 5 * time.Second}
	get(t, client, server.URL)
	if got := hits.Load(); got != 1 {
		t.Errorf("handler ran %d times, want one", got)
	}
}

func TestTransport(t *testing.T) {
	original := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = original })
	http.DefaultTransport = &http.Transport{MaxIdleConns: 7}

	transport := netguard.Transport(nil)
	if transport.Proxy != nil || transport.DialContext == nil || !transport.ForceAttemptHTTP2 ||
		transport.MaxIdleConns != 100 || transport.IdleConnTimeout != 90*time.Second ||
		transport.TLSHandshakeTimeout != 10*time.Second ||
		transport.ExpectContinueTimeout != time.Second {
		t.Errorf("unexpected transport configuration: %+v", transport)
	}
	if transport == netguard.Transport(nil) {
		t.Error("Transport returned a shared instance")
	}
}

func TestControlPassesPreConnectCandidate(t *testing.T) {
	want := netip.MustParseAddrPort("0.0.0.0:443")
	var candidates []netip.AddrPort
	dialer := net.Dialer{Control: netguard.Control(func(candidate netip.AddrPort) bool {
		candidates = append(candidates, candidate)
		return false
	})}
	dialer.SetMultipathTCP(false)
	conn, err := dialer.DialContext(t.Context(), "tcp4", want.String())
	if conn != nil {
		_ = conn.Close()
		t.Error("dial connected after allow refused the candidate")
	}
	assertBlocked(t, err, "", want.Addr(), netguard.ReasonUnspecified)
	if len(candidates) != 1 || candidates[0] != want {
		t.Errorf("allow got %v, want [%v]", candidates, want)
	}
}

func TestRedirect(t *testing.T) {
	var originHits, refusedHits atomic.Int32
	refused := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		refusedHits.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(refused.Close)
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		originHits.Add(1)
		http.Redirect(w, r, refused.URL, http.StatusFound)
	}))
	t.Cleanup(origin.Close)

	originAddr := netip.MustParseAddrPort(origin.Listener.Addr().String())
	transport := netguard.Transport(func(addr netip.AddrPort) bool { return addr == originAddr })
	t.Cleanup(transport.CloseIdleConnections)
	client := &http.Client{Transport: transport, Timeout: 5 * time.Second}
	resp, err := client.Get(origin.URL)
	if err == nil {
		_ = resp.Body.Close()
	}
	refusedAddr := netip.MustParseAddrPort(refused.Listener.Addr().String())
	assertBlocked(t, err, "", refusedAddr.Addr(), netguard.ReasonLoopback)
	if got := originHits.Load(); got != 1 {
		t.Errorf("origin handler ran %d times, want one", got)
	}
	if got := refusedHits.Load(); got != 0 {
		t.Errorf("refused handler ran %d times, want zero", got)
	}
}

func TestRedirectReusesConnection(t *testing.T) {
	var hits, dials atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.URL.Path == "/" {
			http.Redirect(w, r, "/done", http.StatusFound)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(server.Close)
	addr := netip.MustParseAddrPort(server.Listener.Addr().String())
	transport := netguard.Transport(func(candidate netip.AddrPort) bool {
		dials.Add(1)
		return candidate == addr
	})
	t.Cleanup(transport.CloseIdleConnections)
	client := &http.Client{Transport: transport, Timeout: 5 * time.Second}
	get(t, client, server.URL)
	if got := hits.Load(); got != 2 {
		t.Errorf("handler ran %d times, want two", got)
	}
	if got := dials.Load(); got != 1 {
		t.Errorf("allow ran %d times, want one", got)
	}
}

func get(t *testing.T, client *http.Client, url string) {
	t.Helper()
	resp, err := client.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if _, err := io.Copy(io.Discard, resp.Body); err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusNoContent {
		t.Errorf("got status %d, want %d", resp.StatusCode, http.StatusNoContent)
	}
}
