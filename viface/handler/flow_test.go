package handler

import (
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"os"
	"testing"
	"testing/synctest"
	"time"

	"github.com/fr13n8/raido/proxy/protocol"
	"github.com/fr13n8/raido/proxy/transport"
	"gvisor.dev/gvisor/pkg/tcpip/stack"
)

type testConn struct {
	transport.StreamConn
	stream transport.Stream
}

func (c testConn) OpenStream(context.Context) (transport.Stream, error) { return c.stream, nil }

type pipeStream struct{ net.Conn }

func (s pipeStream) CloseWrite() error { return s.Close() }

func startFlow(t *testing.T, ctx context.Context, cmd protocol.Command) (transport.Stream, net.Conn) {
	t.Helper()
	local, remote := net.Pipe()
	t.Cleanup(func() { local.Close(); remote.Close() })
	remote.SetDeadline(time.Now().Add(2 * time.Second))
	type result struct {
		req protocol.Request
		err error
	}
	read := make(chan result, 1)
	go func() {
		req, err := protocol.ReadRequest(remote)
		read <- result{req, err}
	}()
	id := stack.TransportEndpointID{Local: netip.MustParseAddrPort("192.0.2.1:443")}
	stream, err := openFlow(ctx, testConn{stream: pipeStream{local}}, id, cmd)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { stream.Close() })
	if got := <-read; got.err != nil || got.req.Command != cmd || got.req.Target.String() != "192.0.2.1:443" {
		t.Fatal(got)
	}
	return stream, remote
}

func TestPayloadBeforeConnectResponse(t *testing.T) {
	for _, cmd := range []protocol.Command{protocol.TCP, protocol.UDP} {
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		defer cancel()
		stream, peer := startFlow(t, ctx, cmd)
		done := make(chan error, 1)
		go func() {
			var b [4]byte
			if _, err := io.ReadFull(peer, b[:]); err != nil || string(b[:]) != "ping" {
				done <- errors.New("missing initial payload")
				peer.Close()
				return
			}
			// A coalesced status and server banner must leave the banner intact.
			_, err := peer.Write([]byte("\x01pong"))
			done <- err
		}()
		if _, err := stream.Write([]byte("ping")); err != nil {
			t.Fatal(err)
		}
		var b [4]byte
		if _, err := io.ReadFull(stream, b[:]); err != nil || string(b[:]) != "pong" {
			t.Fatalf("read %q, err %v", b, err)
		}
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
}

func TestConnectResponseRequired(t *testing.T) {
	t.Run("reject", func(t *testing.T) {
		stream, peer := startFlow(t, t.Context(), protocol.TCP)
		go peer.Write([]byte("\x00bad"))
		if n, err := stream.Read(make([]byte, 3)); n != 0 || err == nil {
			t.Fatalf("rejected flow returned %d bytes, err %v", n, err)
		}
	})
	t.Run("early EOF", func(t *testing.T) {
		stream, peer := startFlow(t, t.Context(), protocol.TCP)
		peer.Close()
		if _, err := stream.Read(make([]byte, 1)); !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatal(err)
		}
	})
	t.Run("cancel", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		stream, _ := startFlow(t, ctx, protocol.UDP)
		cancel()
		if _, err := stream.Read(make([]byte, 1)); err == nil {
			t.Fatal("canceled handshake succeeded")
		}
	})
}

func TestHandshakeDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stream, peer := startFlow(t, t.Context(), protocol.TCP)
		peer.SetDeadline(time.Time{})
		start := time.Now()
		if _, err := stream.Read(make([]byte, 1)); !errors.Is(err, os.ErrDeadlineExceeded) {
			t.Fatalf("unresponsive peer returned %v", err)
		}
		if elapsed := time.Since(start); elapsed != protocol.HandshakeTimeout {
			t.Fatalf("timeout after %v", elapsed)
		}
	})
	synctest.Test(t, func(t *testing.T) {
		stream, peer := startFlow(t, t.Context(), protocol.TCP)
		peer.SetDeadline(time.Time{})
		go func() {
			protocol.WriteResponse(peer, true)
			time.Sleep(2 * protocol.HandshakeTimeout)
			peer.Write([]byte("x"))
		}()
		var b [1]byte
		if _, err := io.ReadFull(stream, b[:]); err != nil || b[0] != 'x' {
			t.Fatalf("established flow expired, err %v", err)
		}
	})
}
