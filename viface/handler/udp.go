package handler

import (
	"context"

	"github.com/fr13n8/raido/proxy/protocol"
	"github.com/fr13n8/raido/proxy/relay"
	"github.com/fr13n8/raido/proxy/transport"
	"github.com/rs/zerolog/log"
	"gvisor.dev/gvisor/pkg/tcpip/adapters/gonet"
	"gvisor.dev/gvisor/pkg/tcpip/transport/udp"
	"gvisor.dev/gvisor/pkg/waiter"
)

type UDPHandler struct {
	conn transport.StreamConn
}

func NewUDPHandler(conn transport.StreamConn) *UDPHandler {
	return &UDPHandler{conn: conn}
}

func (h *UDPHandler) HandleRequest(ctx context.Context, fr *udp.ForwarderRequest) {
	// Create endpoint as quickly as possible to avoid UDP
	// race conditions, when user sends multiple frames
	// one after another.
	id := fr.ID()
	var wq waiter.Queue
	ep, tcperr := fr.CreateEndpoint(&wq)
	if tcperr != nil {
		log.Error().Msgf("could not create UDP endpoint: %s", tcperr)
		return
	}

	// Set up the UDP connection with the new endpoint and pipe data
	local := gonet.NewUDPConn(&wq, ep)
	// Register the endpoint synchronously before dispatching more packets.
	go func() {
		defer local.Close()
		stream, err := openFlow(ctx, h.conn, id, protocol.UDP)
		if err != nil {
			log.Debug().Err(err).Msg("failed to open UDP flow")
			return
		}
		defer stream.Close()
		if err := relay.PipeUDP(ctx, stream, local); err != nil && ctx.Err() == nil {
			log.Debug().Err(err).Msg("UDP relay ended")
		}
	}()
}
