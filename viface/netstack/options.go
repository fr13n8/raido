package netstack

import (
	"context"
	"errors"
	"fmt"

	"github.com/fr13n8/raido/proxy/transport"
	"github.com/fr13n8/raido/viface/handler"
	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/header"
	"gvisor.dev/gvisor/pkg/tcpip/network/ipv4"
	"gvisor.dev/gvisor/pkg/tcpip/network/ipv6"
	"gvisor.dev/gvisor/pkg/tcpip/stack"
	"gvisor.dev/gvisor/pkg/tcpip/transport/tcp"
	"gvisor.dev/gvisor/pkg/tcpip/transport/udp"
)

type Option func(*stack.Stack) error

func icmpHandler(ctx context.Context, conn transport.StreamConn) Option {
	return func(s *stack.Stack) error {
		return handler.NewICMPHandler(s, conn).Start(ctx)
	}
}

// Standard MTUs benefit from fewer ACKs. On jumbo links a delayed ACK can
// stall a one-way transfer for 40 ms while waiting for a remote response.
func tcpAcknowledgments(mtu uint32) Option {
	return func(s *stack.Stack) error {
		delayed := tcpip.TCPDelayedACKEnabled(mtu <= 1500)
		if err := s.SetTransportProtocolOption(tcp.ProtocolNumber, &delayed); err != nil {
			return fmt.Errorf("configure delayed TCP acknowledgments: %s", err)
		}
		return nil
	}
}

func tcpHandler(ctx context.Context, conn transport.StreamConn) Option {
	return func(s *stack.Stack) error {
		// Set the TCP forwarder with a larger backlog size to handle more concurrent connections.
		h := handler.NewTCPHandler(conn)
		tcpForwarder := tcp.NewForwarder(s, 0, 1024, func(fr *tcp.ForwarderRequest) {
			h.HandleRequest(ctx, fr)
		})
		s.SetTransportProtocolHandler(tcp.ProtocolNumber, tcpForwarder.HandlePacket)
		return nil
	}
}

func udpHandler(ctx context.Context, conn transport.StreamConn) Option {
	return func(s *stack.Stack) error {
		h := handler.NewUDPHandler(conn)
		udpForwarder := udp.NewForwarder(s, func(fr *udp.ForwarderRequest) bool {
			h.HandleRequest(ctx, fr)
			return true
		})
		s.SetTransportProtocolHandler(udp.ProtocolNumber, udpForwarder.HandlePacket)
		return nil
	}
}

func ttlOption(ttl uint8) Option {
	return func(s *stack.Stack) error {
		opt := tcpip.DefaultTTLOption(ttl)
		if tcpipErr := s.SetNetworkProtocolOption(ipv4.ProtocolNumber, &opt); tcpipErr != nil {
			return fmt.Errorf("could not set ttl for ipv4: %w", errors.New(tcpipErr.String()))
		}
		if tcpipErr := s.SetNetworkProtocolOption(ipv6.ProtocolNumber, &opt); tcpipErr != nil {
			return fmt.Errorf("could not set ttl for ipv6: %w", errors.New(tcpipErr.String()))
		}

		return nil
	}
}

func routeTableOption(NICID tcpip.NICID) Option {
	return func(s *stack.Stack) error {
		s.SetRouteTable([]tcpip.Route{
			{
				Destination: header.IPv4EmptySubnet,
				NIC:         NICID,
			},
			{
				Destination: header.IPv6EmptySubnet,
				NIC:         NICID,
			},
		})
		return nil
	}
}

func createNicOption(nicID tcpip.NICID, device stack.LinkEndpoint) Option {
	return func(s *stack.Stack) error {
		if err := s.CreateNIC(nicID, device); err != nil {
			return fmt.Errorf("create NIC: %s", err)
		}
		return nil
	}
}

func promiscuousModeOption(NICID tcpip.NICID, v bool) Option {
	return func(s *stack.Stack) error {
		if tcperr := s.SetPromiscuousMode(NICID, v); tcperr != nil {
			return fmt.Errorf("set promiscuous mode error: %w", errors.New(tcperr.String()))
		}
		return nil
	}
}

func spoofingOption(NICID tcpip.NICID, v bool) Option {
	return func(s *stack.Stack) error {
		if tcperr := s.SetSpoofing(NICID, v); tcperr != nil {
			return fmt.Errorf("set spoofing error: %w", errors.New(tcperr.String()))
		}
		return nil
	}
}

func forwardingOption(v bool) Option {
	return func(s *stack.Stack) error {
		if tcperr := s.SetForwardingDefaultAndAllNICs(ipv4.ProtocolNumber, v); tcperr != nil {
			return fmt.Errorf("set ipv4 forwarding error: %w", errors.New(tcperr.String()))
		}
		if tcperr := s.SetForwardingDefaultAndAllNICs(ipv6.ProtocolNumber, v); tcperr != nil {
			return fmt.Errorf("set ipv6 forwarding error: %w", errors.New(tcperr.String()))
		}
		return nil
	}
}
