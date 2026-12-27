package app

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/fr13n8/raido/proto/service"
	"github.com/fr13n8/raido/proto/service/serviceconnect"

	"connectrpc.com/connect"
	"github.com/fr13n8/raido/config"
)

type ClientKey struct{}

type Client struct {
	serviceClient serviceconnect.RaidoServiceClient
}

func NewClient(ctx context.Context, cfg *config.ServiceDialer) *Client {
	network, address, _ := strings.Cut(cfg.ServiceAddress, "://")
	return newClient(func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, address)
	})
}

func newClient(dial func(context.Context, string, string) (net.Conn, error)) *Client {
	protocols := new(http.Protocols)
	protocols.SetUnencryptedHTTP2(true)
	roundTripper := &http.Transport{Protocols: protocols, DialContext: dial}
	serviceAddr := "http://localhost"
	client := &http.Client{
		Transport: roundTripper,
		Timeout:   time.Second * 5,
	}

	dClient := serviceconnect.NewRaidoServiceClient(client, serviceAddr, connect.WithGRPC())

	return &Client{
		serviceClient: dClient,
	}
}

func (c *Client) TunnelList(ctx context.Context) ([]*service.Tunnel, error) {
	resp, err := c.serviceClient.TunnelList(ctx, &connect.Request[service.Empty]{})
	if err != nil {
		return nil, fmt.Errorf("failed to request tunnels: %w", err)
	}

	return resp.Msg.GetTunnels(), nil
}

func (c *Client) AgentRemove(ctx context.Context, agentID string) error {
	_, err := c.serviceClient.AgentRemove(ctx, connect.NewRequest(&service.AgentRequest{AgentId: agentID}))
	return err
}

func (c *Client) ProxyStart(ctx context.Context, proxyAddr, protocol string) ([]byte, error) {
	pStartResp, err := c.serviceClient.ProxyStart(ctx, &connect.Request[service.ProxyStartRequest]{
		Msg: &service.ProxyStartRequest{
			ProxyAddress:      proxyAddr,
			TransportProtocol: protocol,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("failed to request proxy start: %w", err)
	}

	return pStartResp.Msg.GetCertHash(), nil
}

func (c *Client) ProxyStop(ctx context.Context) error {
	_, err := c.serviceClient.ProxyStop(ctx, &connect.Request[service.Empty]{})
	if err != nil {
		return fmt.Errorf("failed to request proxy stop: %w", err)
	}

	return nil
}

func (c *Client) AgentList(ctx context.Context) (map[string]*service.Agent, error) {
	resp, err := c.serviceClient.AgentList(ctx, &connect.Request[service.Empty]{})
	if err != nil {
		return nil, fmt.Errorf("failed to request agents: %w", err)
	}

	return resp.Msg.GetAgents(), nil
}

func (c *Client) TunnelStart(ctx context.Context, agentID string, routes []string) error {
	_, err := c.serviceClient.TunnelStart(ctx, connect.NewRequest(&service.TunnelStartRequest{AgentId: agentID, Routes: routes}))
	return err
}

func (c *Client) TunnelStop(ctx context.Context, agentID string) error {
	_, err := c.serviceClient.TunnelStop(ctx, connect.NewRequest(&service.AgentRequest{AgentId: agentID}))
	return err
}

func (c *Client) TunnelRestart(ctx context.Context, agentID string) error {
	_, err := c.serviceClient.TunnelRestart(ctx, connect.NewRequest(&service.AgentRequest{AgentId: agentID}))
	return err
}

func (c *Client) TunnelRemove(ctx context.Context, agentID string) error {
	_, err := c.serviceClient.TunnelRemove(ctx, connect.NewRequest(&service.AgentRequest{AgentId: agentID}))
	return err
}

func (c *Client) TunnelAddRoute(ctx context.Context, agentID string, routes []string) error {
	_, err := c.serviceClient.TunnelAddRoute(ctx, connect.NewRequest(&service.TunnelRouteRequest{AgentId: agentID, Routes: routes}))
	return err
}

func (c *Client) TunnelRemoveRoute(ctx context.Context, agentID string, routes []string) error {
	_, err := c.serviceClient.TunnelRemoveRoute(ctx, connect.NewRequest(&service.TunnelRouteRequest{AgentId: agentID, Routes: routes}))
	return err
}

func (c *Client) ProxyStatus(ctx context.Context) (*service.ProxyStatusResponse, error) {
	resp, err := c.serviceClient.ProxyStatus(ctx, connect.NewRequest(&service.Empty{}))
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}
