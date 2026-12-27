package agent

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"sync"

	"github.com/fr13n8/raido/proxy/protocol"
	"github.com/fr13n8/raido/proxy/transport"
	"github.com/fr13n8/raido/proxy/tunnel"
	"github.com/rs/zerolog/log"
)

type Agent struct {
	ID       string
	Hostname string
	conn     transport.StreamConn
	mu       sync.RWMutex
	routes   []string
	tunnel   *tunnel.Tunnel
	closed   bool
}

func New(name string, conn transport.StreamConn, routes []string) *Agent {
	return &Agent{
		ID:       rand.Text(),
		Hostname: name,
		conn:     conn,
		routes:   slices.Clone(routes),
	}
}

func (a *Agent) Close() error {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.closed {
		return nil
	}
	a.closed = true
	var err error
	if a.tunnel != nil {
		err = a.tunnel.Close()
		a.tunnel = nil
	}
	return errors.Join(err, a.conn.CloseWithError(protocol.ApplicationOK, "server closing down"))
}

// The agent may advertise the same VPN subnet that carries its connection.
// Keep the peer reachable outside Raido, even if the VPN route has a higher metric.
func selectRoutes(remote net.Addr, advertised, requested []string) ([]string, error) {
	peer, err := netip.ParseAddrPort(remote.String())
	if err != nil {
		return nil, fmt.Errorf("determine agent address: %w", err)
	}
	ip := net.IP(peer.Addr().AsSlice())
	automatic := len(requested) == 0
	if automatic {
		requested = advertised
	}
	selected := make([]string, 0, len(requested))
	for _, route := range requested {
		_, network, err := net.ParseCIDR(route)
		if err != nil {
			return nil, err
		}
		if network.Contains(ip) {
			if !automatic {
				return nil, fmt.Errorf("route %s includes agent address %s, specify a narrower route that excludes it", network, ip)
			}
			log.Warn().Stringer("route", network).IPAddr("peer", ip).Msg("skipping route that includes the agent connection")
			continue
		}
		selected = append(selected, route)
	}
	return selected, nil
}

func (a *Agent) TunnelStart(ctx context.Context, routes []string) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.closed {
		return fmt.Errorf("agent disconnected")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if a.tunnel != nil {
		if len(routes) != 0 {
			return fmt.Errorf("tunnel already exists, use tunnel route add or tunnel route remove to edit its routes")
		}
		if a.tunnel.Status() != "down" {
			return fmt.Errorf("tunnel is already running")
		}
		return a.tunnel.Start()
	}

	routes, err := selectRoutes(a.conn.RemoteAddr(), a.routes, routes)
	if err != nil {
		return err
	}

	tun, err := tunnel.NewTunnel(ctx, a.conn)
	if err != nil {
		return fmt.Errorf("failed to create tunnel: %w", err)
	}

	if err := tun.AddRoutes(routes...); err != nil {
		return errors.Join(fmt.Errorf("failed to add routes to tunnel: %w", err), tun.Close())
	}
	a.tunnel = tun

	return nil
}

func (a *Agent) TunnelRemove() error {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.tunnel == nil {
		return fmt.Errorf("tunnel is not initialized")
	}

	t := a.tunnel
	a.tunnel = nil

	return t.Close()
}

func (a *Agent) TunnelAddRoutes(routes ...string) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	if len(routes) == 0 {
		return fmt.Errorf("at least one route is required")
	}
	if a.tunnel == nil {
		return fmt.Errorf("tunnel is not initialized")
	}

	selected, err := selectRoutes(a.conn.RemoteAddr(), nil, routes)
	if err != nil {
		return err
	}
	return a.tunnel.AddRoutes(selected...)
}

func (a *Agent) TunnelRemoveRoutes(routes ...string) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	if len(routes) == 0 {
		return fmt.Errorf("at least one route is required")
	}
	if a.tunnel == nil {
		return fmt.Errorf("tunnel is not initialized")
	}

	return a.tunnel.RemoveRoutes(routes...)
}

func (a *Agent) TunnelStop() error {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.tunnel == nil {
		return fmt.Errorf("tunnel is not initialized")
	}

	return a.tunnel.Stop()
}

// TunnelRestart holds the agent lock across both transitions so a concurrent
// remove or route edit cannot change the tunnel between stop and start.
func (a *Agent) TunnelRestart() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.tunnel == nil {
		return fmt.Errorf("tunnel is not initialized")
	}
	if err := a.tunnel.Stop(); err != nil {
		return err
	}
	return a.tunnel.Start()
}

type TunnelInfo struct {
	Name     string
	Status   string
	Routes   []string
	Loopback string
}

// TunnelInfo takes one snapshot while the tunnel cannot be replaced or closed.
// A registered agent may have no tunnel yet.
func (a *Agent) TunnelInfo() (*TunnelInfo, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()

	t := a.tunnel
	if t == nil {
		return nil, nil
	}
	routes, err := t.ActiveRoutes()
	if err != nil {
		return nil, err
	}
	loopback, err := t.GetLoopbackRoute()
	if err != nil {
		return nil, err
	}
	return &TunnelInfo{Name: t.Name(), Status: t.Status(), Routes: routes, Loopback: loopback}, nil
}

func (a *Agent) Routes() []string {
	a.mu.RLock()
	defer a.mu.RUnlock()

	return slices.Clone(a.routes)
}
