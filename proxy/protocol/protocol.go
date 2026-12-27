// Package protocol implements the raido/2 stream protocol. Each stream carries
// exactly one request. A successful connect switches directly to payload bytes.
package protocol

import (
	"crypto/tls"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"time"
)

const (
	Name             = "raido/2" // TLS ALPN, shared by QUIC and TCP
	ApplicationOK    = 0
	HandshakeTimeout = 10 * time.Second
)

type Command byte

const (
	GetRoutes Command = iota
	TCP
	UDP
	ipv6Flag byte = 0x80
)

type Request struct {
	Command Command
	Target  netip.AddrPort
}

// WriteRequest sends the command, then (for connects) a big-endian port
// and 4 or 16 address bytes. The command's top bit selects IPv6.
func WriteRequest(w io.Writer, req Request) error {
	if req.Command == GetRoutes {
		return write(w, []byte{byte(GetRoutes)})
	}
	addr := req.Target.Addr().Unmap()
	if (req.Command != TCP && req.Command != UDP) || !addr.IsValid() || addr.Zone() != "" || req.Target.Port() == 0 {
		return errors.New("invalid connection request")
	}
	var buf [19]byte
	buf[0] = byte(req.Command)
	if addr.Is6() {
		buf[0] |= ipv6Flag
	}
	binary.BigEndian.PutUint16(buf[1:], req.Target.Port())
	n := copy(buf[3:], addr.AsSlice())
	return write(w, buf[:3+n])
}

func ReadRequest(r io.Reader) (Request, error) {
	var buf [19]byte
	if _, err := io.ReadFull(r, buf[:1]); err != nil {
		return Request{}, err
	}
	if buf[0] == byte(GetRoutes) {
		return Request{Command: GetRoutes}, nil
	}
	cmd := Command(buf[0] &^ ipv6Flag)
	if cmd != TCP && cmd != UDP {
		return Request{}, fmt.Errorf("unknown command %d", buf[0])
	}
	n := 7
	if buf[0]&ipv6Flag != 0 {
		n = 19
	}
	if _, err := io.ReadFull(r, buf[1:n]); err != nil {
		return Request{}, err
	}
	addr, _ := netip.AddrFromSlice(buf[3:n])
	port := binary.BigEndian.Uint16(buf[1:])
	if port == 0 || addr.Is4In6() {
		return Request{}, errors.New("invalid target")
	}
	return Request{Command: cmd, Target: netip.AddrPortFrom(addr, port)}, nil
}

func WriteResponse(w io.Writer, established bool) error {
	if established {
		return write(w, []byte{1})
	}
	return write(w, []byte{0})
}

func ReadResponse(r io.Reader) error {
	var status [1]byte
	if _, err := io.ReadFull(r, status[:]); err != nil {
		return err
	}
	if status[0] != 1 {
		return errors.New("agent did not establish connection")
	}
	return nil
}

type Routes struct {
	Name   string
	Routes []string
}

// Route advertisements are infrequent and limited to 65535 bytes.
func WriteRoutes(w io.Writer, routes Routes) error {
	data, err := json.Marshal(routes)
	if err != nil {
		return err
	}
	if len(data) > 65535 {
		return errors.New("route advertisement too large")
	}
	return write(w, append(binary.BigEndian.AppendUint16(nil, uint16(len(data))), data...))
}

func ReadRoutes(r io.Reader) (Routes, error) {
	var size [2]byte
	if _, err := io.ReadFull(r, size[:]); err != nil {
		return Routes{}, err
	}
	data := make([]byte, binary.BigEndian.Uint16(size[:]))
	if _, err := io.ReadFull(r, data); err != nil {
		return Routes{}, err
	}
	var routes Routes
	if err := json.Unmarshal(data, &routes); err != nil {
		return Routes{}, err
	}
	return routes, nil
}

func write(w io.Writer, data []byte) error {
	n, err := w.Write(data)
	if err == nil && n != len(data) {
		return io.ErrShortWrite
	}
	return err
}

// VerifyVersion also rejects TCP peers that omitted ALPN entirely.
func VerifyVersion(state tls.ConnectionState) error {
	if state.NegotiatedProtocol != Name {
		return fmt.Errorf("expected %s, negotiated %q", Name, state.NegotiatedProtocol)
	}
	return nil
}
