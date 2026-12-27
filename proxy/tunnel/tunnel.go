package tunnel

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/fr13n8/raido/proxy/transport"
	"github.com/fr13n8/raido/viface/netstack"
	"github.com/fr13n8/raido/viface/sysnetops"
	"github.com/fr13n8/raido/viface/tun"
)

type Tunnel struct {
	stack        *netstack.NetStack
	device       tun.TUNDevice
	link         *sysnetops.LinkTun
	activeRoutes routes
	cancel       context.CancelFunc
}

func NewTunnel(ctx context.Context, conn transport.StreamConn) (*Tunnel, error) {
	link, err := sysnetops.NewLinkTun()
	if err != nil {
		return nil, fmt.Errorf("failed to create TUN interface: %w", err)
	}

	if err := link.AddLoopbackRoute(); err != nil {
		return nil, errors.Join(fmt.Errorf("failed to add loopback route: %w", err), link.Destroy())
	}

	tun, err := tun.Open(link.Name())
	if err != nil {
		return nil, errors.Join(fmt.Errorf("failed to open TUN device: %w", err), link.Destroy())
	}

	ctx, cancel := context.WithCancel(ctx)
	s, err := netstack.NewNetStack(ctx, tun.Device(), conn)
	if err != nil {
		cancel()
		return nil, errors.Join(fmt.Errorf("failed to create network stack: %w", err), tun.Close(), link.Destroy())
	}

	return &Tunnel{
		stack:        s,
		cancel:       cancel,
		activeRoutes: make(routes),
		link:         link,
		device:       tun,
	}, nil
}

func (t *Tunnel) Close() error {
	t.cancel()
	t.stack.Close()
	return errors.Join(t.device.Close(), t.link.Destroy())
}

func (t *Tunnel) Name() string {
	return t.link.Name()
}

func (t *Tunnel) AddRoutes(routes ...string) error {
	if t.link == nil {
		return fmt.Errorf("tunnel is not initialized")
	}

	return t.activeRoutes.update(true, t.link.AddRoutes, routes...)
}

func (t *Tunnel) RemoveRoutes(routes ...string) error {
	if t.link == nil {
		return fmt.Errorf("tunnel is not initialized")
	}
	return t.activeRoutes.update(false, t.link.RemoveRoutes, routes...)
}

func (t *Tunnel) Pause() error {
	if t.link == nil {
		return fmt.Errorf("tunnel is not initialized")
	}

	return t.link.SetDown()
}

func (t *Tunnel) Resume() error {
	if t.link == nil {
		return fmt.Errorf("tunnel is not initialized")
	}

	if err := t.link.SetUp(); err != nil {
		return fmt.Errorf("failed to bring up interface: %w", err)
	}

	if err := t.link.AddRoutes(slices.Sorted(maps.Keys(t.activeRoutes))...); err != nil {
		return fmt.Errorf("failed to add active routes: %w", err)
	}

	if err := t.link.AddLoopbackRoute(); err != nil {
		return fmt.Errorf("failed to add loopback route: %w", err)
	}

	return nil
}

func (t *Tunnel) ActiveRoutes() ([]string, error) {
	routes, err := t.link.Routes()
	if err != nil {
		return nil, fmt.Errorf("failed to get active routes: %w", err)
	}

	return routes, nil
}

func (t *Tunnel) Status() string {
	return t.link.Status()
}

func (t *Tunnel) GetLoopbackRoute() (string, error) {
	addr, err := t.link.GetLoopbackRoute()
	if err != nil {
		return "", fmt.Errorf("failed to get address: %w", err)
	}

	return addr, nil
}
