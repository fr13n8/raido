package quic

import (
	"context"
	"net/netip"
	"testing"
	"time"

	"github.com/fr13n8/raido/proxy/transport/internal/transporttest"
	"github.com/quic-go/quic-go"
	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/adapters/gonet"
	"gvisor.dev/gvisor/pkg/tcpip/header"
	"gvisor.dev/gvisor/pkg/tcpip/link/loopback"
	"gvisor.dev/gvisor/pkg/tcpip/network/ipv4"
	"gvisor.dev/gvisor/pkg/tcpip/stack"
	"gvisor.dev/gvisor/pkg/tcpip/transport/udp"
)

// Use gVisor UDP over a loopback NIC, so the real QUIC handshake and
// flow control run without host sockets or a privileged TUN device.
func pair(t testing.TB) (*QUICStreamConn, *QUICStreamConn) {
	s := stack.New(stack.Options{
		NetworkProtocols:   []stack.NetworkProtocolFactory{ipv4.NewProtocol},
		TransportProtocols: []stack.TransportProtocolFactory{udp.NewProtocol},
	})
	t.Cleanup(s.Destroy)
	if err := s.CreateNIC(1, loopback.New()); err != nil {
		t.Fatal(err)
	}
	prefix := netip.MustParsePrefix("127.0.0.1/32")
	if err := s.AddProtocolAddress(1, tcpip.ProtocolAddress{Protocol: ipv4.ProtocolNumber, AddressWithPrefix: prefix}, stack.AddressProperties{}); err != nil {
		t.Fatal(err)
	}
	s.SetRouteTable([]tcpip.Route{{Destination: header.IPv4EmptySubnet, NIC: 1}})
	socket := func(port uint16) *gonet.UDPConn {
		c, err := gonet.DialUDP(s, &tcpip.FullAddress{NIC: 1, Addr: prefix.Addr(), Port: port}, nil, ipv4.ProtocolNumber)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	a, b := socket(8787), socket(8788)
	t.Cleanup(func() { a.Close() })
	t.Cleanup(func() { b.Close() })
	server, client := transporttest.TLS(t)
	cfg := qConfig.Clone()
	cfg.MaxIncomingStreams = -1
	l, err := quic.Listen(a, server, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	remote, err := quic.Dial(ctx, b, a.LocalAddr(), client, qConfig)
	if err != nil {
		t.Fatal(err)
	}
	local, err := l.Accept(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return &QUICStreamConn{conn: local}, &QUICStreamConn{conn: remote}
}

func TestSequentialStreams(t *testing.T) {
	server, client := pair(t)
	transporttest.SequentialStreams(t, server, client)
}

func BenchmarkBulk(b *testing.B) {
	server, client := pair(b)
	transporttest.Bulk(b, server, client)
}

func TestForwardUDP(t *testing.T) {
	server, client := pair(t)
	transporttest.ForwardUDP(t, server, client)
}

func BenchmarkForward(b *testing.B) {
	transporttest.Forward(b, pair)
}
