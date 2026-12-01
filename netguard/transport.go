package netguard

import (
	"net"
	"net/http"
	"net/netip"
	"time"
)

// Transport returns a new [http.Transport] with the standard default transport
// settings for dialing, timeouts, idle connections, and HTTP/2. It dials
// directly using [Control]. Redirect hops that open new sockets are
// checked, and keep-alive requests reuse sockets checked when they were opened.
//
// Setting Proxy moves the check to the proxy's address and leaves the target
// unchecked. Replacing DialContext or setting DialTLSContext or DialTLS can
// bypass the check.
func Transport(allow func(netip.AddrPort) bool) *http.Transport {
	dialer := newDialer(allow)
	return &http.Transport{
		DialContext:           dialer.DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: time.Second,
	}
}

func newDialer(allow func(netip.AddrPort) bool) *net.Dialer {
	dialer := &net.Dialer{
		Timeout:   30 * time.Second,
		KeepAlive: 30 * time.Second,
		Control:   Control(allow),
	}
	dialer.SetMultipathTCP(false)
	return dialer
}
