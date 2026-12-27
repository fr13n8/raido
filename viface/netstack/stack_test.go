package netstack

import (
	"context"
	"testing"

	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/link/loopback"
	"gvisor.dev/gvisor/pkg/tcpip/transport/tcp"
)

func TestStackLifecycle(t *testing.T) {
	for range 3 {
		ctx, cancel := context.WithCancel(t.Context())
		s, err := NewNetStack(ctx, loopback.New(), nil)
		cancel()
		if err != nil {
			t.Fatal(err)
		}
		s.Close()
	}
}

func TestLocalAcknowledgments(t *testing.T) {
	for mtu, want := range map[uint32]bool{1280: true, 1500: true, 9000: false, 32768: false} {
		link := loopback.New()
		link.SetMTU(mtu)
		ctx, cancel := context.WithCancel(t.Context())
		ns, err := NewNetStack(ctx, link, nil)
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		var got tcpip.TCPDelayedACKEnabled
		optErr := ns.Stack.TransportProtocolOption(tcp.ProtocolNumber, &got)
		cancel()
		ns.Close()
		if optErr != nil || bool(got) != want {
			t.Errorf("MTU %d, delayed ACK %v, err %v, want %v", mtu, got, optErr, want)
		}
	}
}
