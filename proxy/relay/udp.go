package relay

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"time"
)

const UDPIdleTimeout = 2 * time.Minute

// PipeUDP preserves packet boundaries with a two-byte big-endian size.
// Either direction can keep the flow alive. UDP has no FIN, so tear down
// both directions on EOF, inactivity, or a terminal error.
func PipeUDP(ctx context.Context, stream, socket Stream) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	timer := time.AfterFunc(UDPIdleTimeout, cancel)
	defer timer.Stop()
	touch := func() { timer.Reset(UDPIdleTimeout) }
	err := duplex(ctx, stream, socket, func() error { return framePackets(stream, socket, touch) }, func() error { return unframePackets(socket, stream, touch) }, true)
	// The other direction normally reports a deadline after the first exits.
	if errors.Is(err, context.Canceled) {
		return nil
	}
	return err
}

func framePackets(dst io.Writer, src io.Reader, touch func()) error {
	buf := buffers.Get().(*[bufferSize]byte)
	defer buffers.Put(buf)
	for {
		n, err := src.Read(buf[2:])
		if err != nil {
			return packetError(err)
		}
		binary.BigEndian.PutUint16(buf[:], uint16(n))
		if err := writePacket(dst, buf[:n+2]); err != nil {
			return packetError(err)
		}
		touch()
	}
}

func unframePackets(dst io.Writer, src io.Reader, touch func()) error {
	buf := buffers.Get().(*[bufferSize]byte)
	defer buffers.Put(buf)
	for {
		if _, err := io.ReadFull(src, buf[:2]); err != nil {
			return packetError(err)
		}
		n := binary.BigEndian.Uint16(buf[:2])
		if _, err := io.ReadFull(src, buf[:n]); err != nil {
			if err == io.EOF {
				return io.ErrUnexpectedEOF
			}
			return packetError(err)
		}
		if err := writePacket(dst, buf[:n]); err != nil {
			return packetError(err)
		}
		touch()
	}
}

func writePacket(w io.Writer, buf []byte) error {
	n, err := w.Write(buf)
	if err == nil && n != len(buf) {
		return io.ErrShortWrite
	}
	return err
}
func packetError(err error) error {
	if err == io.EOF || errors.Is(err, os.ErrDeadlineExceeded) || IsOKNetworkError(err) {
		return nil
	}
	return err
}
