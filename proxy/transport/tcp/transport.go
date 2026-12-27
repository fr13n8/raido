package tcp

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"

	"github.com/fr13n8/raido/proxy/protocol"
	"github.com/fr13n8/raido/proxy/transport"
	"github.com/hashicorp/yamux"
)

// TCPTransport implements the Transport interface for TCP with yamux multiplexing.
type TCPTransport struct {
	tlsConfig *tls.Config
}

// NewTCPTransport creates a new TCPTransport instance.
func NewTCPTransport(tlsConfig *tls.Config) *TCPTransport {
	return &TCPTransport{tlsConfig: tlsConfig}
}

// Dial establishes a TCP connection and wraps it with a yamux session.
func (t *TCPTransport) Dial(ctx context.Context, addr string) (transport.StreamConn, error) {
	if t.tlsConfig == nil {
		return nil, fmt.Errorf("TCP transport requires TLS")
	}
	conn, err := (&tls.Dialer{Config: t.tlsConfig}).DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("could not dial address: %w", err)
	}
	session, err := yamux.Client(conn, muxConfig())
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("could not establish yamux session: %w", err)
	}

	return &TCPStreamConn{session: session}, nil
}

// Listen sets up a TCP listener and wraps accepted connections with yamux.
func (t *TCPTransport) Listen(ctx context.Context, addr string) (transport.StreamListener, error) {
	if t.tlsConfig == nil {
		return nil, fmt.Errorf("TCP transport requires TLS")
	}
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	return &TCPStreamListener{listener: tls.NewListener(listener, t.tlsConfig)}, nil
}

// TCPStreamConn wraps a yamux session as a StreamConn.
type TCPStreamConn struct {
	session *yamux.Session
}

func (c *TCPStreamConn) RemoteAddr() net.Addr { return c.session.RemoteAddr() }

func (c *TCPStreamConn) OpenStream(ctx context.Context) (transport.Stream, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s, err := c.session.OpenStream()
	if err != nil {
		return nil, err
	}
	return stream{s}, nil
}

func (c *TCPStreamConn) AcceptStream(ctx context.Context) (transport.Stream, error) {
	s, err := c.session.AcceptStreamWithContext(ctx)
	if err != nil {
		return nil, err
	}
	return stream{s}, nil
}

func (c *TCPStreamConn) Close() error {
	return c.session.Close()
}

func (c *TCPStreamConn) CloseWithError(code uint64, reason string) error {
	return c.session.Close()
}

// TCPStreamListener wraps a net.Listener to produce yamux sessions.
type TCPStreamListener struct {
	listener net.Listener
}

func (l *TCPStreamListener) Accept(ctx context.Context) (transport.StreamConn, error) {
	conn, err := l.listener.Accept()
	if err != nil {
		return nil, err
	}
	session, err := yamux.Server(conn, muxConfig())
	if err != nil {
		conn.Close()
		return nil, err
	}

	return &TCPStreamConn{session: session}, nil
}

func (l *TCPStreamListener) Close() error {
	return l.listener.Close()
}

func (l *TCPStreamListener) Addr() net.Addr {
	return l.listener.Addr()
}

type stream struct{ *yamux.Stream }

func (s stream) CloseWrite() error { return s.Stream.Close() }

func muxConfig() *yamux.Config {
	cfg := yamux.DefaultConfig()
	// Yamux normally updates credit after half a window. Leave enough
	// credit for one more RTT at 200 Mbit/s and 150 ms (3.75 MB).
	cfg.MaxStreamWindowSize = 8 << 20
	cfg.StreamOpenTimeout = protocol.HandshakeTimeout
	return cfg
}
