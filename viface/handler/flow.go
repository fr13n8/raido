package handler

import (
	"context"
	"fmt"
	"io"
	"net/netip"
	"time"

	"github.com/fr13n8/raido/proxy/protocol"
	"github.com/fr13n8/raido/proxy/transport"
	"github.com/fr13n8/raido/utils/ip"
	"gvisor.dev/gvisor/pkg/tcpip/stack"
)

func openFlow(ctx context.Context, conn transport.StreamConn, id stack.TransportEndpointID, cmd protocol.Command) (transport.Stream, error) {
	target := id.Local
	if !target.IsValid() {
		return nil, fmt.Errorf("invalid flow address")
	}
	if ip.LoopbackRoute.Network.Contains(target.Addr().AsSlice()) {
		target = netip.AddrPortFrom(netip.AddrFrom4([4]byte{127, 0, 0, 1}), target.Port())
	}
	req := protocol.Request{Command: cmd, Target: target}
	ctx, cancel := context.WithTimeout(ctx, protocol.HandshakeTimeout)
	stream, err := conn.OpenStream(ctx)
	if err != nil {
		cancel()
		return nil, err
	}
	// Only expire the stream on a timeout. Clearing a temporary deadline
	// after success could otherwise undo a concurrent relay cancellation.
	stop := context.AfterFunc(ctx, func() { stream.SetDeadline(time.Now()) })
	f := &flow{Stream: stream, stop: stop, cancel: cancel}
	if err := protocol.WriteRequest(stream, req); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

// Start sending as soon as the target header is on the wire. The agent
// buffers data in the stream until its dial succeeds. The relay has one
// reader, which must consume the status before exposing any response bytes.
type flow struct {
	transport.Stream
	stop    func() bool
	cancel  context.CancelFunc
	checked bool
	err     error
}

func (f *flow) Read(p []byte) (int, error) {
	if !f.checked {
		f.checked = true
		f.err = protocol.ReadResponse(f.Stream)
		if !f.stop() && f.err == nil {
			f.err = context.DeadlineExceeded
		}
		f.cancel()
		if f.err == io.EOF {
			f.err = io.ErrUnexpectedEOF
		}
	}
	if f.err != nil {
		return 0, f.err
	}
	return f.Stream.Read(p)
}

func (f *flow) Close() error {
	f.stop()
	f.cancel()
	return f.Stream.Close()
}
