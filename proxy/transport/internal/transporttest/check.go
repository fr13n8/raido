// Package transporttest contains shared checks for multiplexed transports.
package transporttest

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"io"
	"testing"
	"time"

	"github.com/fr13n8/raido/proxy/protocol"
	"github.com/fr13n8/raido/proxy/relay"
	"github.com/fr13n8/raido/proxy/transport"
	"github.com/fr13n8/raido/utils/certs"
)

func TLS(t testing.TB) (*tls.Config, *tls.Config) {
	t.Helper()
	server, err := certs.NewSelfSignedCertManager("localhost", t.TempDir()).GetTLSConfig()
	if err != nil {
		t.Fatal(err)
	}
	server.NextProtos = []string{protocol.Name}
	server.VerifyConnection = protocol.VerifyVersion
	cert, err := x509.ParseCertificate(server.Certificates[0].Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(cert)
	client := &tls.Config{RootCAs: roots, ServerName: "localhost", MinVersion: tls.VersionTLS13, NextProtos: []string{protocol.Name}, VerifyConnection: protocol.VerifyVersion}
	return server, client
}

// Exercise more flows than the old stream pool held, including replies
// sent only after the requester's FIN.
func SequentialStreams(t *testing.T, server, client transport.StreamConn) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	defer server.Close()
	defer client.Close()
	done := make(chan error, 1)
	go func() {
		for i := range 32 {
			stream, err := server.OpenStream(ctx)
			if err != nil {
				done <- err
				return
			}
			if err := exchange(stream, byte(i)); err != nil {
				done <- err
				return
			}
		}
		done <- nil
	}()
	for i := range 32 {
		stream, err := client.AcceptStream(ctx)
		if err != nil {
			t.Fatal(err)
		}
		stream.SetDeadline(time.Now().Add(3 * time.Second))
		data, err := io.ReadAll(stream)
		if err != nil || len(data) != 1 || data[0] != byte(i) {
			t.Fatalf("flow %d: %x %v", i, data, err)
		}
		if _, err := stream.Write(data); err != nil {
			t.Fatal(err)
		}
		if err := stream.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func exchange(s transport.Stream, i byte) error {
	defer s.Close()
	s.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := s.Write([]byte{i}); err != nil {
		return err
	}
	if err := s.CloseWrite(); err != nil {
		return err
	}
	data, err := io.ReadAll(s)
	if err != nil {
		return err
	}
	if len(data) != 1 || data[0] != i {
		return io.ErrUnexpectedEOF
	}
	return nil
}

// Bulk measures multiplexing, encryption and relay copies over one session.
func Bulk(b *testing.B, server, client transport.StreamConn) {
	defer client.Close()
	defer server.Close()
	data := make([]byte, 1<<20)
	src := bytes.NewReader(data)
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	done := make(chan error, 1)
	for b.Loop() {
		ctx, cancel := context.WithTimeout(b.Context(), 10*time.Second)
		go func() {
			stream, err := client.AcceptStream(ctx)
			if err == nil {
				stream.SetDeadline(time.Now().Add(10 * time.Second))
				var n int64
				n, err = relay.Copy(io.Discard, stream)
				if err == nil && n != int64(len(data)) {
					err = io.ErrUnexpectedEOF
				}
				stream.Close()
			}
			done <- err
		}()
		stream, err := server.OpenStream(ctx)
		if err != nil {
			cancel()
			b.Fatal(err)
		}
		stream.SetDeadline(time.Now().Add(10 * time.Second))
		src.Reset(data)
		if _, err := relay.Copy(stream, src); err != nil {
			cancel()
			b.Fatal(err)
		}
		stream.CloseWrite()
		err = <-done
		stream.Close()
		cancel()
		if err != nil {
			b.Fatal(err)
		}
	}
}
