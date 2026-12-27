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

type tunnelLink interface {
	Name() string
	Status() string
	SetUp() error
	SetDown() error
	AddRoutes(...string) error
	RemoveRoutes(...string) error
	Routes() ([]string, error)
	AddLoopbackRoute() error
	GetLoopbackRoute() (string, error)
	Destroy() error
}

type Tunnel struct {
	stack            *netstack.NetStack
	device           tun.TUNDevice
	link             tunnelLink
	configuredRoutes routes
	cancel           context.CancelFunc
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
		stack:            s,
		cancel:           cancel,
		configuredRoutes: make(routes),
		link:             link,
		device:           tun,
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

	apply := t.link.AddRoutes
	if t.Status() == "down" {
		apply = nil
	}
	return t.configuredRoutes.update(true, apply, routes...)
}

func (t *Tunnel) RemoveRoutes(routes ...string) error {
	if t.link == nil {
		return fmt.Errorf("tunnel is not initialized")
	}
	apply := t.link.RemoveRoutes
	if t.Status() == "down" {
		apply = nil
	}
	return t.configuredRoutes.update(false, apply, routes...)
}

func (t *Tunnel) Stop() error {
	if t.link == nil {
		return fmt.Errorf("tunnel is not initialized")
	}

	if t.Status() == "down" {
		return nil
	}
	return t.link.SetDown()
}

func (t *Tunnel) Start() error {
	if t.link == nil {
		return fmt.Errorf("tunnel is not initialized")
	}

	if t.Status() == "up" {
		return nil
	}
	if err := t.link.SetUp(); err != nil {
		return fmt.Errorf("failed to bring up interface: %w", err)
	}

	if err := t.link.AddRoutes(slices.Sorted(maps.Keys(t.configuredRoutes))...); err != nil {
		return errors.Join(fmt.Errorf("restore tunnel routes: %w", err), t.link.SetDown())
	}

	if err := t.link.AddLoopbackRoute(); err != nil {
		return errors.Join(fmt.Errorf("restore loopback route: %w", err), t.link.SetDown())
	}

	return nil
}

func (t *Tunnel) ActiveRoutes() ([]string, error) {
	// Down interfaces lose their kernel routes. Show the configuration
	// that Start will restore, including edits made while stopped.
	if t.Status() == "down" {
		return slices.Sorted(maps.Keys(t.configuredRoutes)), nil
	}
	routes, err := t.link.Routes()
	if err != nil {
		return nil, fmt.Errorf("failed to get active routes: %w", err)
	}

	// Linux may add its own link-local routes when the interface comes up.
	// Only show routes that can be managed through this tunnel.
	routes = slices.DeleteFunc(routes, func(route string) bool {
		_, managed := t.configuredRoutes[route]
		return !managed
	})
	slices.Sort(routes)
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
