package transporttest

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net/netip"
	"testing"
	"time"

	"github.com/fr13n8/raido/proxy/protocol"
	"github.com/fr13n8/raido/proxy/transport"
	"github.com/fr13n8/raido/viface/netstack"
	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/adapters/gonet"
	"gvisor.dev/gvisor/pkg/tcpip/header"
	"gvisor.dev/gvisor/pkg/tcpip/link/pipe"
	"gvisor.dev/gvisor/pkg/tcpip/network/ipv4"
	"gvisor.dev/gvisor/pkg/tcpip/stack"
	"gvisor.dev/gvisor/pkg/tcpip/transport/tcp"
	"gvisor.dev/gvisor/pkg/tcpip/transport/udp"
)

// A second gVisor stack stands in for the host kernel.
func forwardHost(t testing.TB, server transport.StreamConn, mtu uint32) (context.Context, *stack.Stack, tcpip.FullAddress) {
	t.Helper()
	left, right := pipe.New("", "", mtu)
	host := stack.New(stack.Options{
		NetworkProtocols:   []stack.NetworkProtocolFactory{ipv4.NewProtocol},
		TransportProtocols: []stack.TransportProtocolFactory{tcp.NewProtocol, udp.NewProtocol},
	})
	t.Cleanup(host.Destroy)
	if err := host.CreateNIC(1, left); err != nil {
		t.Fatal(err)
	}
	prefix := netip.MustParsePrefix("192.0.2.1/32")
	if err := host.AddProtocolAddress(1, tcpip.ProtocolAddress{Protocol: ipv4.ProtocolNumber, AddressWithPrefix: prefix}, stack.AddressProperties{}); err != nil {
		t.Fatal(err)
	}
	host.SetRouteTable([]tcpip.Route{{Destination: header.IPv4EmptySubnet, NIC: 1}})
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	proxy, err := netstack.NewNetStack(ctx, right, server)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	t.Cleanup(proxy.Close)
	t.Cleanup(cancel)
	target := tcpip.FullAddress{NIC: 1, Addr: netip.MustParseAddr("192.0.2.2"), Port: 443}
	return ctx, host, target
}

// Forward measures TCP segmentation and reassembly, Raido's forwarder, and
// the encrypted stream in both directions.
func Forward[C transport.StreamConn](b *testing.B, pair func(testing.TB) (C, C)) {
	for _, mtu := range []uint32{1500, 9000, 32768, 65535} {
		for _, reverse := range []bool{false, true} {
			b.Run(fmt.Sprintf("mtu=%d/reverse=%t", mtu, reverse), func(b *testing.B) {
				server, client := pair(b)
				forwardTCP(b, server, client, mtu, reverse)
			})
		}
	}
}

func forwardTCP(b *testing.B, server, client transport.StreamConn, mtu uint32, reverse bool) {
	b.Cleanup(func() { client.Close() })
	b.Cleanup(func() { server.Close() })
	ctx, host, target := forwardHost(b, server, mtu)
	local, err := gonet.DialContextTCP(ctx, host, target, ipv4.ProtocolNumber)
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { local.Close() })
	remote, err := client.AcceptStream(ctx)
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { remote.Close() })
	deadline, _ := ctx.Deadline()
	remote.SetDeadline(deadline)
	local.SetDeadline(deadline)
	req, err := protocol.ReadRequest(remote)
	if err != nil || req.Command != protocol.TCP || req.Target.String() != "192.0.2.2:443" {
		b.Fatal(req, err)
	}
	if err := protocol.WriteResponse(remote, true); err != nil {
		b.Fatal(err)
	}

	var src io.Reader = remote
	var dst io.Writer = local
	if reverse {
		src, dst = local, remote
	}
	data := bytes.Repeat([]byte("raido123"), 1<<17)
	buf := make([]byte, len(data))
	done := make(chan error, 1)
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	for b.Loop() {
		go func() {
			_, err := io.ReadFull(src, buf)
			done <- err
		}()
		if n, err := dst.Write(data); err != nil || n != len(data) {
			b.Fatalf("sent %d bytes: %v", n, err)
		}
		if err := <-done; err != nil {
			b.Fatal(err)
		}
	}
	if !bytes.Equal(data, buf) {
		b.Fatal("forwarded data mismatch")
	}
}

// ForwardUDP verifies a burst before dial confirmation, followed by
// coalesced replies over a single encrypted stream.
func ForwardUDP(t *testing.T, server, client transport.StreamConn) {
	t.Helper()
	t.Cleanup(func() { server.Close() })
	t.Cleanup(func() { client.Close() })
	ctx, host, target := forwardHost(t, server, 9000)
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	deadline, _ := ctx.Deadline()
	local, err := gonet.DialUDP(host, nil, &target, ipv4.ProtocolNumber)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { local.Close() })
	local.SetDeadline(deadline)
	packets := [][]byte{[]byte("first"), bytes.Repeat([]byte{42}, 4096), []byte("last")}
	var wire []byte
	for _, packet := range packets {
		if _, err := local.Write(packet); err != nil {
			t.Fatal(err)
		}
		wire = binary.BigEndian.AppendUint16(wire, uint16(len(packet)))
		wire = append(wire, packet...)
	}

	remote, err := client.AcceptStream(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { remote.Close() })
	remote.SetDeadline(deadline)
	req, err := protocol.ReadRequest(remote)
	if err != nil || req.Command != protocol.UDP || req.Target.String() != "192.0.2.2:443" {
		t.Fatal(req, err)
	}
	buf := make([]byte, len(wire))
	if _, err := io.ReadFull(remote, buf); err != nil || !bytes.Equal(buf, wire) {
		t.Fatalf("incorrect outgoing datagrams, err %v", err)
	}
	if _, err := remote.Write(append([]byte{1}, wire...)); err != nil {
		t.Fatal(err)
	}
	for i, packet := range packets {
		if n, err := local.Read(buf); err != nil || !bytes.Equal(buf[:n], packet) {
			t.Fatalf("datagram %d got %d bytes, want %d, err %v", i, n, len(packet), err)
		}
	}
}
