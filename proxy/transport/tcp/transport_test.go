package tcp

import (
	"crypto/tls"
	"net"
	"testing"

	"github.com/fr13n8/raido/proxy/transport/internal/transporttest"
	"github.com/hashicorp/yamux"
)

func pair(t testing.TB) (*TCPStreamConn, *TCPStreamConn) {
	server, client := transporttest.TLS(t)
	a, b := net.Pipe()
	t.Cleanup(func() { a.Close() })
	t.Cleanup(func() { b.Close() })
	acceptor, err := yamux.Server(tls.Server(a, server), muxConfig())
	if err != nil {
		t.Fatal(err)
	}
	dialer, err := yamux.Client(tls.Client(b, client), muxConfig())
	if err != nil {
		t.Fatal(err)
	}
	return &TCPStreamConn{session: acceptor}, &TCPStreamConn{session: dialer}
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
