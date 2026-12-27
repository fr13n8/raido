package app

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"

	pb "github.com/fr13n8/raido/proto/service"
	"github.com/fr13n8/raido/proto/service/serviceconnect"
	"github.com/fr13n8/raido/proxy"

	"connectrpc.com/connect"
	"github.com/fr13n8/raido/agent"
	"github.com/fr13n8/raido/config"
	"github.com/fr13n8/raido/proxy/protocol"
	"github.com/fr13n8/raido/proxy/transport"
	"github.com/fr13n8/raido/proxy/transport/quic"
	"github.com/fr13n8/raido/proxy/transport/tcp"
	"github.com/fr13n8/raido/utils/certs"
	"github.com/rs/zerolog/log"
)

var _ serviceconnect.RaidoServiceHandler = (*ServiceHandler)(nil)

type ServiceHandler struct {
	agentManager *agent.Manager
	proxyMu      sync.Mutex
	proxyDone    chan struct{}
	ctx          context.Context
	proxyCancel  context.CancelFunc
	serviceconnect.UnimplementedRaidoServiceHandler
}

func (s *ServiceHandler) ProxyStart(ctx context.Context, req *connect.Request[pb.ProxyStartRequest]) (*connect.Response[pb.ProxyStartResponse], error) {
	log.Info().Any("req", req).Msg("ProxyStart()")

	s.proxyMu.Lock()
	defer s.proxyMu.Unlock()
	if err := s.ctx.Err(); err != nil {
		return nil, err
	}
	if s.proxyDone != nil {
		select {
		case <-s.proxyDone:
		default:
			log.Info().Msg("proxy server instance already exists")
			return nil, fmt.Errorf("proxy server already exists")
		}
	}

	proxyAddr := req.Msg.ProxyAddress
	transportProtocol := req.Msg.TransportProtocol

	cm := certs.NewSelfSignedCertManager("raido_proxy", config.RaidoPath)
	tc, err := cm.GetTLSConfig()
	if err != nil {
		log.Error().Err(err).Msg("failed to get tls config")
		return nil, fmt.Errorf("failed to get tls config")
	}
	tc.NextProtos = []string{protocol.Name}
	tc.VerifyConnection = protocol.VerifyVersion

	var transportImpl transport.Transport
	switch transportProtocol {
	case "quic":
		transportImpl = quic.NewQUICTransport(tc)
	case "tcp":
		transportImpl = tcp.NewTCPTransport(tc)
	default:
		return nil, fmt.Errorf("unsupported transport protocol: %s", transportProtocol)
	}

	certHash, err := cm.GetCertHash()
	if err != nil {
		return nil, fmt.Errorf("get certificate hash: %w", err)
	}
	srv, err := proxy.NewServer(ctx, transportImpl, proxyAddr, s.agentManager)
	if err != nil {
		return nil, err
	}
	runCtx, cancel := context.WithCancel(s.ctx)
	done := make(chan struct{})
	s.proxyCancel = cancel
	s.proxyDone = done
	go func() {
		defer close(done)
		defer cancel()
		if err := srv.Listen(runCtx); err != nil {
			log.Error().Err(err).Msg("proxy stopped")
		}
	}()
	return connect.NewResponse(&pb.ProxyStartResponse{
		CertHash: certHash,
	}), nil
}

func (s *ServiceHandler) ProxyStop(ctx context.Context, req *connect.Request[pb.Empty]) (*connect.Response[pb.Empty], error) {
	if err := s.stopProxy(ctx); err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.Empty{}), nil
}

func (s *ServiceHandler) stopProxy(ctx context.Context) error {
	s.proxyMu.Lock()
	defer s.proxyMu.Unlock()
	if s.proxyDone != nil {
		s.proxyCancel()
		select {
		case <-s.proxyDone:
			s.proxyDone = nil
			s.proxyCancel = nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

func (s *ServiceHandler) AgentList(ctx context.Context, req *connect.Request[pb.Empty]) (*connect.Response[pb.AgentListResponse], error) {
	log.Info().Any("req", req).Msg("GetAgents()")
	agentsResponse := s.agentManager.GetAllAgents()

	agents := make(map[string]*pb.Agent, len(agentsResponse))
	for id, a := range agentsResponse {
		agents[id] = &pb.Agent{
			Name:   a.Hostname,
			Routes: a.Routes(),
		}
	}

	return connect.NewResponse(&pb.AgentListResponse{
		Agents: agents,
	}), nil
}

func (s *ServiceHandler) TunnelStart(ctx context.Context, req *connect.Request[pb.TunnelStartRequest]) (*connect.Response[pb.Empty], error) {
	log.Info().Any("req", req).Msg("AgentTunnelStart()")

	id := req.Msg.AgentId

	a := s.agentManager.GetAgent(id)
	if a == nil {
		log.Info().Msgf("agent with id \"%s\" doesnt exist", id)
		return nil, fmt.Errorf("agent with id \"%s\" doesnt exist", id)
	}

	if err := a.TunnelStart(s.ctx, req.Msg.Routes); err != nil {
		log.Error().Err(err).Msgf("failed to start tunnel for \"%s\"", id)
		return nil, fmt.Errorf("failed to start tunnel for %q: %w", id, err)
	}

	return connect.NewResponse(&pb.Empty{}), nil
}

func (s *ServiceHandler) TunnelStop(ctx context.Context, req *connect.Request[pb.TunnelStopRequest]) (*connect.Response[pb.Empty], error) {
	log.Info().Any("req", req).Msg("AgentTunnelStop()")

	id := req.Msg.AgentId

	a := s.agentManager.GetAgent(id)
	if a == nil {
		log.Error().Msgf("agent with id \"%s\" doesnt exist", id)
		return nil, fmt.Errorf("agent with id \"%s\" doesnt exist", id)
	}

	if err := a.TunnelClose(); err != nil {
		log.Error().Err(err).Msgf("could not stop tunnel for \"%s\"", id)
		return nil, fmt.Errorf("could not stop tunnel for \"%s\"", id)
	}

	return connect.NewResponse(&pb.Empty{}), nil
}

func (s *ServiceHandler) TunnelAddRoute(ctx context.Context, req *connect.Request[pb.TunnelAddRouteRequest]) (*connect.Response[pb.Empty], error) {
	log.Info().Any("req", req).Msg("AgentTunnelAddRoute()")

	id := req.Msg.AgentId

	a := s.agentManager.GetAgent(id)
	if a == nil {
		log.Error().Msgf("agent with id \"%s\" doesnt exist", id)
		return nil, fmt.Errorf("agent with id \"%s\" doesnt exist", id)
	}

	if err := a.TunnelAddRoutes(req.Msg.Routes...); err != nil {
		log.Error().Err(err).Msgf("failed to add route to tunnel for \"%s\"", id)
		return nil, fmt.Errorf("failed to add route to tunnel for %q: %w", id, err)
	}

	return connect.NewResponse(&pb.Empty{}), nil
}

func (s *ServiceHandler) TunnelRemoveRoute(ctx context.Context, req *connect.Request[pb.TunnelRemoveRouteRequest]) (*connect.Response[pb.Empty], error) {
	log.Info().Any("req", req).Msg("AgentTunnelRemoveRoute()")

	id := req.Msg.AgentId

	a := s.agentManager.GetAgent(id)
	if a == nil {
		log.Error().Msgf("agent with id \"%s\" doesnt exist", id)
		return nil, fmt.Errorf("agent with id \"%s\" doesnt exist", id)
	}

	if err := a.TunnelRemoveRoutes(req.Msg.Routes...); err != nil {
		log.Error().Err(err).Msgf("failed to remove route from tunnel for \"%s\"", id)
		return nil, fmt.Errorf("failed to remove route from tunnel for \"%s\"", id)
	}

	return connect.NewResponse(&pb.Empty{}), nil
}

func (s *ServiceHandler) TunnelPause(ctx context.Context, req *connect.Request[pb.TunnelPauseRequest]) (*connect.Response[pb.Empty], error) {
	log.Info().Any("req", req).Msg("AgentTunnelPause()")

	id := req.Msg.AgentId

	a := s.agentManager.GetAgent(id)
	if a == nil {
		log.Error().Msgf("agent with id \"%s\" doesnt exist", id)
		return nil, fmt.Errorf("agent with id \"%s\" doesnt exist", id)
	}

	if err := a.TunnelPause(); err != nil {
		log.Error().Err(err).Msgf("failed to pause tunnel for \"%s\"", id)
		return nil, fmt.Errorf("failed to pause tunnel for \"%s\"", id)
	}

	return connect.NewResponse(&pb.Empty{}), nil
}

func (s *ServiceHandler) TunnelResume(ctx context.Context, req *connect.Request[pb.TunnelResumeRequest]) (*connect.Response[pb.Empty], error) {
	log.Info().Any("req", req).Msg("AgentTunnelResume()")

	id := req.Msg.AgentId

	a := s.agentManager.GetAgent(id)
	if a == nil {
		log.Error().Msgf("agent with id \"%s\" doesnt exist", id)
		return nil, fmt.Errorf("agent with id \"%s\" doesnt exist", id)
	}

	if err := a.TunnelResume(); err != nil {
		log.Error().Err(err).Msgf("failed to resume tunnel for \"%s\"", id)
		return nil, fmt.Errorf("failed to resume tunnel for \"%s\"", id)
	}

	return connect.NewResponse(&pb.Empty{}), nil
}

func (s *ServiceHandler) TunnelList(ctx context.Context, req *connect.Request[pb.Empty]) (*connect.Response[pb.TunnelListResponse], error) {
	log.Info().Any("req", req).Msg("AgentTunnelList()")

	agents := s.agentManager.GetAllAgents()
	tunnels := make([]*pb.Tunnel, 0, len(agents))
	for id, a := range agents {
		routes, err := a.TunnelActiveRoutes()
		if err != nil {
			log.Error().Err(err).Msgf("failed to get routes for \"%s\"", id)
			continue
		}

		addr, err := a.TunnelLoopbackRoute()
		if err != nil {
			log.Error().Err(err).Msgf("failed to get address for \"%s\"", id)
		}

		tunnels = append(tunnels, &pb.Tunnel{
			Routes:    routes,
			Status:    a.TunnelStatus(),
			AgentId:   id,
			Interface: a.TunnelName(),
			Loopback:  addr,
		})
	}

	return connect.NewResponse(&pb.TunnelListResponse{
		Tunnels: tunnels,
	}), nil
}

func (s *ServiceHandler) AgentRemove(ctx context.Context, req *connect.Request[pb.AgentRemoveRequest]) (*connect.Response[pb.Empty], error) {
	log.Info().Any("req", req).Msg("AgentRemove()")

	id := req.Msg.AgentId
	if err := s.agentManager.RemoveAgent(id); err != nil {
		log.Error().Err(err).Msgf("failed to remove agent with id \"%s\"", id)
		return nil, fmt.Errorf("failed to remove agent with id \"%s\"", id)
	}

	return connect.NewResponse(&pb.Empty{}), nil
}

type Server struct {
	serverInstance *http.Server
	handler        *ServiceHandler
	ctx            context.Context
}

func NewServer(ctx context.Context, cfg *config.ServiceServer) *Server {
	mux := http.NewServeMux()
	handler := &ServiceHandler{
		agentManager: agent.NewAgentManager(),
		ctx:          ctx,
	}
	mux.Handle(serviceconnect.NewRaidoServiceHandler(handler))

	protocols := new(http.Protocols)
	protocols.SetUnencryptedHTTP2(true)
	srv := &http.Server{
		Protocols:         protocols,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       time.Minute,
		Handler:           mux,
	}

	return &Server{
		serverInstance: srv,
		handler:        handler,
		ctx:            ctx,
	}
}

func (s *Server) Run(listener net.Listener) error {
	stop := context.AfterFunc(s.ctx, func() { s.serverInstance.Close() })
	defer stop()
	err := s.serverInstance.Serve(listener)
	if errors.Is(err, http.ErrServerClosed) {
		err = nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), config.ShutdownTimeout)
	defer cancel()
	return errors.Join(err, s.handler.stopProxy(ctx))
}
