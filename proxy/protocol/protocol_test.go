package protocol

import (
	"bytes"
	"crypto/tls"
	"io"
	"net/netip"
	"strings"
	"testing"
	"testing/iotest"
)

func TestRequests(t *testing.T) {
	for _, req := range []Request{{Command: GetRoutes}, {TCP, netip.MustParseAddrPort("192.0.2.1:443")}, {UDP, netip.MustParseAddrPort("[2001:db8::1]:53")}} {
		var buf bytes.Buffer
		if err := WriteRequest(&buf, req); err != nil {
			t.Fatal(err)
		}
		frame := buf.Bytes()
		for i := range frame {
			if _, err := ReadRequest(bytes.NewReader(frame[:i])); err == nil {
				t.Fatalf("accepted truncated request %x", frame[:i])
			}
		}
		buf.WriteString("payload")
		got, err := ReadRequest(iotest.OneByteReader(&buf))
		if err != nil || got != req || buf.String() != "payload" {
			t.Fatalf("got %+v, %v, remaining %q", got, err, buf.String())
		}
	}
	for _, raw := range [][]byte{{3}, {0x80}, {1, 0, 0, 127, 0, 0, 1}} {
		if _, err := ReadRequest(bytes.NewReader(raw)); err == nil {
			t.Errorf("accepted %x", raw)
		}
	}
}

func TestResponseLeavesBanner(t *testing.T) {
	for _, status := range []byte{0, 1, 2} {
		buf := bytes.NewBuffer([]byte{status, 'o', 'k'})
		if err := ReadResponse(buf); (err == nil) != (status == 1) || buf.String() != "ok" {
			t.Fatalf("status %d: %v, remaining %q", status, err, buf)
		}
	}
}

func TestRoutes(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteRoutes(&buf, Routes{Name: strings.Repeat("x", 65536)}); err == nil {
		t.Fatal("oversized advertisement")
	}
	if err := WriteRoutes(&buf, Routes{Name: "host", Routes: []string{"192.0.2.1/24"}}); err != nil {
		t.Fatal(err)
	}
	r, err := ReadRoutes(iotest.OneByteReader(&buf))
	if err != nil || r.Name != "host" || len(r.Routes) != 1 || r.Routes[0] != "192.0.2.1/24" {
		t.Fatal(r, err)
	}
	if _, err := ReadRoutes(bytes.NewReader([]byte{0, 2, 'a'})); err != io.ErrUnexpectedEOF {
		t.Fatal(err)
	}
}

func BenchmarkSetup(b *testing.B) {
	req := Request{TCP, netip.MustParseAddrPort("192.0.2.1:443")}
	var buf bytes.Buffer
	b.ReportAllocs()
	for b.Loop() {
		if err := WriteRequest(&buf, req); err != nil {
			b.Fatal(err)
		}
		if got, err := ReadRequest(&buf); err != nil || got != req {
			b.Fatal(got, err)
		}
		if err := WriteResponse(&buf, true); err != nil {
			b.Fatal(err)
		}
		if err := ReadResponse(&buf); err != nil {
			b.Fatal(err)
		}
	}
}

func TestVersion(t *testing.T) {
	for _, name := range []string{"", "raido", "raido/2", "raido/3"} {
		if err := VerifyVersion(tls.ConnectionState{NegotiatedProtocol: name}); (err == nil) != (name == "raido/2") {
			t.Fatalf("version %q: %v", name, err)
		}
	}
}
