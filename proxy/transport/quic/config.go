package quic

import (
	"time"

	"github.com/quic-go/quic-go"
)

var qConfig = &quic.Config{
	HandshakeIdleTimeout:  5 * time.Second,
	MaxIdleTimeout:        30 * time.Second,
	KeepAlivePeriod:       5 * time.Second,
	MaxIncomingStreams:    1024,
	MaxIncomingUniStreams: -1,
	// Let quic-go grow receive windows for high bandwidth-delay paths,
	// retaining a connection-wide ceiling across simultaneous transfers.
	MaxConnectionReceiveWindow: 32 << 20,
	MaxStreamReceiveWindow:     16 << 20,
	Versions:                   []quic.Version{quic.Version2},
}
