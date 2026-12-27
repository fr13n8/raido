package netstack

import (
	"context"
	"fmt"

	"github.com/fr13n8/raido/proxy/transport"
	"gvisor.dev/gvisor/pkg/tcpip/network/ipv4"
	"gvisor.dev/gvisor/pkg/tcpip/network/ipv6"
	"gvisor.dev/gvisor/pkg/tcpip/stack"
	"gvisor.dev/gvisor/pkg/tcpip/transport/icmp"
	"gvisor.dev/gvisor/pkg/tcpip/transport/tcp"
	"gvisor.dev/gvisor/pkg/tcpip/transport/udp"
)

type NetStack struct {
	Stack *stack.Stack
}

// NewNetStack creates and configures a new network stack.
func NewNetStack(ctx context.Context, device stack.LinkEndpoint, conn transport.StreamConn) (*NetStack, error) {
	// Initialize the network stack with the necessary protocols.
	s := stack.New(stack.Options{
		NetworkProtocols: []stack.NetworkProtocolFactory{
			ipv4.NewProtocol,
			ipv6.NewProtocol,
		},
		TransportProtocols: []stack.TransportProtocolFactory{
			tcp.NewProtocol,
			udp.NewProtocol,
			icmp.NewProtocol4,
			icmp.NewProtocol6,
		},
	})

	// Get the next NIC ID from the stack.
	nicID := s.NextNICID()

	// gVisor enables SACK, RACK and receive autotuning by default. Keep
	// the initial TCP buffers below their maximum so busy flows can grow.
	options := []Option{
		tcpAcknowledgments(device.MTU()),
		routeTableOption(nicID),
		forwardingOption(true),
		ttlOption(64),
		icmpHandler(ctx, conn),
		tcpHandler(ctx, conn),
		udpHandler(ctx, conn),
		createNicOption(nicID, device),
		promiscuousModeOption(nicID, true),
		spoofingOption(nicID, true),
	}

	// Apply the options and return any errors encountered.
	for _, opt := range options {
		if err := opt(s); err != nil {
			s.Destroy()
			return nil, fmt.Errorf("failed to apply option: %w", err) // Return error instead of logging fatally.
		}
	}

	return &NetStack{
		Stack: s,
	}, nil
}

func (ns *NetStack) Close() {
	ns.Stack.Destroy()
}
