package relay

import (
	"context"
	"errors"
	"io"
	"sync"
	"time"
)

type Stream interface {
	io.ReadWriteCloser
	SetDeadline(time.Time) error
}

type TCPStream interface {
	Stream
	CloseWrite() error
}

// Pipe propagates FIN independently. The caller owns both endpoints and
// closes them when Pipe returns. Cancellation interrupts even a blocked write.
func Pipe(ctx context.Context, a, b TCPStream) error {
	return duplex(ctx, a, b, func() error { return copyTCP(a, b) }, func() error { return copyTCP(b, a) }, false)
}

func copyTCP(dst, src TCPStream) error {
	if _, err := Copy(dst, src); err != nil {
		return err
	}
	return dst.CloseWrite()
}

func duplex(ctx context.Context, a, b Stream, forward, reverse func() error, stopOnEOF bool) error {
	interrupt := func() {
		now := time.Now()
		a.SetDeadline(now)
		b.SetDeadline(now)
	}
	stop := context.AfterFunc(ctx, interrupt)
	defer stop()
	done := make(chan error, 1)
	run := func(copyData func() error) error {
		err := copyData()
		if err != nil || stopOnEOF {
			interrupt()
		}
		return err
	}
	go func() { done <- run(forward) }()
	err := run(reverse)
	other := <-done
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return errors.Join(err, other)
}

const bufferSize = 64 * 1024

var buffers = sync.Pool{New: func() any { return new([bufferSize]byte) }}

// Copy uses a pooled buffer in both directions. TCPConn's WriterTo and
// ReaderFrom fall back to a fresh buffer for non-file streams like QUIC.
func Copy(dst io.Writer, src io.Reader) (int64, error) {
	buf := buffers.Get().(*[bufferSize]byte)
	defer buffers.Put(buf)
	var written int64
	for {
		n, readErr := src.Read(buf[:])
		if n > 0 {
			m, err := dst.Write(buf[:n])
			written += int64(m)
			if err != nil {
				return written, err
			}
			if n != m {
				return written, io.ErrShortWrite
			}
		}
		if readErr != nil {
			if readErr == io.EOF {
				readErr = nil
			}
			return written, readErr
		}
	}
}
