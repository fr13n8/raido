package proxy

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/fr13n8/raido/proxy/protocol"
	"github.com/fr13n8/raido/proxy/transport"
)

type testConn struct {
	transport.StreamConn
	net.Conn
}

type testStream struct{ net.Conn }

func (s testStream) CloseWrite() error { return s.Close() }
func (c testConn) OpenStream(context.Context) (transport.Stream, error) {
	return testStream{c.Conn}, nil
}
func (c testConn) AcceptStream(context.Context) (transport.Stream, error) {
	return testStream{c.Conn}, nil
}
func (c testConn) Close() error         { return c.Conn.Close() }
func (c testConn) RemoteAddr() net.Addr { return c.Conn.RemoteAddr() }

func TestRegistration(t *testing.T) {
	for _, tc := range []struct{ server, client protocol.Token }{
		{}, {protocol.Token{1}, protocol.Token{1}}, {protocol.Token{1}, protocol.Token{2}}, {protocol.Token{}, protocol.Token{1}}, {protocol.Token{1}, protocol.Token{}},
	} {
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		server, client := net.Pipe()
		done := make(chan error, 1)
		go func() {
			done <- register(ctx, testConn{Conn: client}, tc.client, func() ([]string, error) { return []string{"192.0.2.1/24"}, nil })
		}()
		info, err := requestRoutes(ctx, testConn{Conn: server}, tc.server)
		agentErr := <-done
		cancel()
		if tc.server == tc.client {
			if err != nil || agentErr != nil || len(info.Routes) != 1 {
				t.Fatal(err, agentErr, info)
			}
		} else if err == nil || agentErr == nil {
			t.Fatal("mismatched secrets accepted")
		}
	}
}
