package proxy

import (
	"context"
	"fmt"
	"net/netip"
	"strings"
	"sync"
	"unicode"

	"github.com/fr13n8/raido/agent"
	"github.com/fr13n8/raido/proxy/protocol"
	"github.com/fr13n8/raido/proxy/transport"
	"github.com/rs/zerolog/log"
)

type Server struct {
	listener     transport.StreamListener
	agentManager *agent.Manager
	token        protocol.Token
}

func NewServer(ctx context.Context, tr transport.Transport, address string, manager *agent.Manager) (*Server, error) {
	token, err := protocol.LoadToken()
	if err != nil {
		return nil, fmt.Errorf("read registration secret: %w", err)
	}
	if token == (protocol.Token{}) {
		log.Warn().Msg("agent registration is open, restrict listener access or configure RAIDO_AGENT_TOKEN_FILE")
	}
	listener, err := tr.Listen(ctx, address)
	if err != nil {
		return nil, fmt.Errorf("could not listen on address: %w", err)
	}
	return &Server{listener: listener, agentManager: manager, token: token}, nil
}

func (s *Server) Address() string {
	return s.listener.Addr().String()
}

func (s *Server) Listen(ctx context.Context) error {
	log.Info().Stringer("addr", s.listener.Addr()).Msg("proxy server started")
	ctx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	// Bound unauthenticated sessions while allowing established agents to stay connected.
	handshakes := make(chan struct{}, 128)
	stop := context.AfterFunc(ctx, func() { s.listener.Close() })
	defer func() {
		if stop() {
			s.listener.Close()
		}
		cancel()
		wg.Wait()
	}()
	for {
		conn, err := s.listener.Accept(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("accept agent: %w", err)
		}
		select {
		case handshakes <- struct{}{}:
			wg.Go(func() {
				stop := context.AfterFunc(ctx, func() { conn.Close() })
				defer stop()
				info, err := requestRoutes(ctx, conn, s.token)
				<-handshakes
				if err != nil {
					log.Warn().Err(err).Msg("agent handshake failed")
					conn.Close()
					return
				}
				s.serveAgent(ctx, conn, info)
			})
		default:
			conn.Close()
		}
	}
}

func (s *Server) serveAgent(ctx context.Context, conn transport.StreamConn, info protocol.Routes) {
	routes := make([]string, 0, len(info.Routes))
	for _, route := range info.Routes {
		prefix, err := netip.ParsePrefix(route)
		if err != nil || prefix.Bits() == 0 || !prefix.Addr().IsGlobalUnicast() {
			continue
		}
		routes = append(routes, route)
	}
	name := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, info.Name)
	a := s.agentManager.AddAgent(agent.New(name, conn, routes))
	// All streams originate at the proxy. A new inbound stream is a protocol
	// violation. Any disconnect, including transport errors, removes the agent.
	if stream, err := conn.AcceptStream(ctx); err == nil {
		stream.Close()
	}
	if err := s.agentManager.RemoveAgent(a.ID); err != nil {
		log.Error().Err(err).Str("agent_id", a.ID).Msg("failed to remove agent")
	}
}
