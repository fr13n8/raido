package relay

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"sync"
	"testing"
	"testing/iotest"
	"time"
)

type mockStream struct {
	readData  []byte
	writeData []byte
	closed    bool
	readErr   error
	writeErr  error
	mu        sync.Mutex
}

func newMockStream(data []byte) *mockStream {
	return &mockStream{
		readData:  data,
		writeData: make([]byte, 0, len(data)),
	}
}

func (m *mockStream) Read(p []byte) (n int, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.closed {
		return 0, errors.New("use of closed network connection")
	}
	if m.readErr != nil {
		return 0, m.readErr
	}
	if len(m.readData) == 0 {
		return 0, io.EOF
	}
	n = copy(p, m.readData)
	m.readData = m.readData[n:]
	return n, nil
}

func (m *mockStream) Write(p []byte) (n int, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.closed {
		return 0, errors.New("use of closed network connection")
	}
	if m.writeErr != nil {
		return 0, m.writeErr
	}
	m.writeData = append(m.writeData, p...)
	return len(p), nil
}

func (m *mockStream) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.closed = true
	return nil
}

func (m *mockStream) SetDeadline(time.Time) error { return nil }
func (m *mockStream) CloseWrite() error           { return nil }

func TestPipeBidirectional(t *testing.T) {
	tests := []struct {
		name           string
		downstreamData []byte
		upstreamData   []byte
		expectError    bool
	}{
		{
			name:           "Basic bidirectional copy",
			downstreamData: []byte("downstream data"),
			upstreamData:   []byte("upstream data"),
			expectError:    false,
		},
		{
			name:           "Empty data transfer",
			downstreamData: []byte{},
			upstreamData:   []byte{},
			expectError:    false,
		},
		{
			name:           "Large data transfer",
			downstreamData: bytes.Repeat([]byte("D"), 16000), // 16KB downstream
			upstreamData:   bytes.Repeat([]byte("U"), 16000), // 16KB upstream
			expectError:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			downstream := newMockStream(tt.downstreamData)
			upstream := newMockStream(tt.upstreamData)

			var wg sync.WaitGroup

			wg.Go(func() {
				err := Pipe(t.Context(), downstream, upstream)
				if tt.expectError && err == nil {
					t.Error("expected error but got nil")
				}
				if !tt.expectError && err != nil {
					t.Errorf("unexpected error: %v", err)
				}
			})

			done := make(chan struct{})
			go func() {
				wg.Wait()
				close(done)
			}()

			select {
			case <-done:
				// Success
			case <-time.After(5 * time.Second):
				t.Fatal("test timed out waiting for PipeBidirectional to complete")
			}

			if !bytes.Equal(downstream.writeData, tt.upstreamData) {
				t.Errorf("downstream received incorrect data.\nwant: %v\ngot: %v", tt.upstreamData, downstream.writeData)
			}
			if !bytes.Equal(upstream.writeData, tt.downstreamData) {
				t.Errorf("upstream received incorrect data.\nwant: %v\ngot: %v", tt.downstreamData, upstream.writeData)
			}
		})
	}
}

func TestCopy(t *testing.T) {
	tests := []struct {
		name        string
		data        []byte
		expectError bool
	}{
		{
			name:        "Basic copy",
			data:        []byte("test data"),
			expectError: false,
		},
		{
			name:        "Empty data",
			data:        []byte{},
			expectError: false,
		},
		{
			name:        "Large data",
			data:        bytes.Repeat([]byte("large data block "), 1000),
			expectError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src := bytes.NewReader(tt.data)
			dst := &bytes.Buffer{}

			written, err := Copy(dst, src)

			if tt.expectError && err == nil {
				t.Error("expected error but got nil")
			}
			if !tt.expectError && err != nil {
				t.Errorf("unexpected error: %v", err)
			}
			if written != int64(len(tt.data)) {
				t.Errorf("incorrect number of bytes written. want: %d, got: %d", len(tt.data), written)
			}
			if !bytes.Equal(dst.Bytes(), tt.data) {
				t.Errorf("copied data doesn't match.\nwant: %v\ngot: %v", tt.data, dst.Bytes())
			}
		})
	}
}

type pipeEnd struct{ net.Conn }

func (p pipeEnd) CloseWrite() error { return nil }

func TestCancellation(t *testing.T) {
	for _, udp := range []bool{false, true} {
		a, peerA := net.Pipe()
		b, peerB := net.Pipe()
		defer a.Close()
		defer b.Close()
		defer peerA.Close()
		defer peerB.Close()
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)
		go func() {
			if udp {
				done <- PipeUDP(ctx, a, b)
			} else {
				done <- Pipe(ctx, pipeEnd{a}, pipeEnd{b})
			}
		}()
		cancel()
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Fatal("relay remained blocked")
		}
	}
}

type datagrams [][]byte

func (d *datagrams) Read(p []byte) (int, error) {
	if len(*d) == 0 {
		return 0, io.EOF
	}
	n := copy(p, (*d)[0])
	*d = (*d)[1:]
	return n, nil
}
func (d *datagrams) Write(p []byte) (int, error) {
	*d = append(*d, bytes.Clone(p))
	return len(p), nil
}

func TestPackets(t *testing.T) {
	want := datagrams{[]byte("hello"), {}, bytes.Repeat([]byte{123}, 65507), []byte("world")}
	input := want
	var buf bytes.Buffer
	noop := func() {}
	if err := framePackets(&buf, &input, noop); err != nil {
		t.Fatal(err)
	}
	for _, r := range []io.Reader{bytes.NewReader(buf.Bytes()), iotest.OneByteReader(&buf)} {
		var got datagrams
		if err := unframePackets(&got, r, noop); err != nil {
			t.Fatal(err)
		}
		if len(got) != len(want) {
			t.Fatalf("got %d packets", len(got))
		}
		for i := range want {
			if !bytes.Equal(got[i], want[i]) {
				t.Fatalf("packet %d differs", i)
			}
		}
	}
	for _, raw := range [][]byte{{1}, {0, 1}, {0, 2, 1}} {
		if err := unframePackets(io.Discard, bytes.NewReader(raw), noop); err != io.ErrUnexpectedEOF {
			t.Fatal(err)
		}
	}
}

func BenchmarkBulk(b *testing.B) {
	payload := make([]byte, 1<<20)
	src := bytes.NewReader(payload)
	dst := bytes.NewBuffer(make([]byte, 0, len(payload)))
	b.SetBytes(int64(len(payload)))
	b.ReportAllocs()
	for b.Loop() {
		src.Reset(payload)
		dst.Reset()
		if _, err := Copy(dst, src); err != nil {
			b.Fatal(err)
		}
	}
}

// A request sender can finish writing before the target begins its reply.
type halfPipe struct {
	*io.PipeReader
	*io.PipeWriter
}

func (p halfPipe) CloseWrite() error           { return p.PipeWriter.Close() }
func (p halfPipe) Close() error                { return errors.Join(p.PipeReader.Close(), p.PipeWriter.Close()) }
func (p halfPipe) SetDeadline(time.Time) error { return p.Close() }
func pipePair() (halfPipe, halfPipe) {
	a, b := io.Pipe()
	c, d := io.Pipe()
	return halfPipe{a, d}, halfPipe{c, b}
}
func TestHalfClose(t *testing.T) {
	client, left := pipePair()
	right, target := pipePair()
	defer client.Close()
	defer target.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- Pipe(ctx, left, right) }()
	go func() {
		data, err := io.ReadAll(target)
		if err != nil || string(data) != "request" {
			target.Close()
			return
		}
		io.WriteString(target, "response")
		target.CloseWrite()
	}()
	if _, err := io.WriteString(client, "request"); err != nil {
		t.Fatal(err)
	}
	client.CloseWrite()
	got, err := io.ReadAll(client)
	if err != nil || string(got) != "response" {
		t.Fatal(string(got), err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
