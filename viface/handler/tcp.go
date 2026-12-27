package handler

import (
	"context"

	"github.com/fr13n8/raido/proxy/protocol"
	"github.com/fr13n8/raido/proxy/relay"
	"github.com/fr13n8/raido/proxy/transport"
	"github.com/rs/zerolog/log"
	"gvisor.dev/gvisor/pkg/tcpip/adapters/gonet"
	"gvisor.dev/gvisor/pkg/tcpip/transport/tcp"
	"gvisor.dev/gvisor/pkg/waiter"
)

type TCPHandler struct {
	conn transport.StreamConn
}

func NewTCPHandler(conn transport.StreamConn) *TCPHandler {
	return &TCPHandler{conn: conn}
}

func (h *TCPHandler) HandleRequest(ctx context.Context, fr *tcp.ForwarderRequest) {
	// Create a waiter queue and TCP endpoint for the forwarded connection.
	id := fr.ID()
	var wq waiter.Queue
	ep, tcperr := fr.CreateEndpoint(&wq)
	if tcperr != nil {
		log.Error().Msgf("failed to create TCP endpoint: %s", tcperr)
		fr.Complete(true)
		return
	}
	fr.Complete(false)

	// Convert the TCP endpoint into a Go net TCP connection.
	local := gonet.NewTCPConn(&wq, ep)
	defer local.Close()
	stream, err := openFlow(ctx, h.conn, id, protocol.TCP)
	if err != nil {
		log.Debug().Err(err).Msg("failed to open TCP flow")
		return
	}
	defer stream.Close()
	if err := relay.Pipe(ctx, stream, local); err != nil && ctx.Err() == nil {
		log.Debug().Err(err).Msg("TCP relay ended")
	}
}
