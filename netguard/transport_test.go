package netguard

import (
	"net"
	"testing"
	"time"
)

func TestTransportDialerDefaults(t *testing.T) {
	dialer := newDialer(nil)
	if dialer.Timeout != 30*time.Second || dialer.KeepAlive != 30*time.Second {
		t.Errorf("dialer timeout = %v, keep-alive = %v, want 30s each", dialer.Timeout, dialer.KeepAlive)
	}
}

func TestTransportDialerDisablesMultipathTCP(t *testing.T) {
	t.Setenv("GODEBUG", "multipathtcp=1")
	var unconfigured net.Dialer
	if !unconfigured.MultipathTCP() {
		t.Fatal("GODEBUG did not enable MPTCP for an unconfigured dialer")
	}
	if newDialer(nil).MultipathTCP() {
		t.Error("Transport dialer enabled MPTCP under GODEBUG=multipathtcp=1")
	}
}
