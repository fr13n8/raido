package proxy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net"
	"os"
	"os/user"
	"sync"
	"time"

	"github.com/fr13n8/raido/proxy/protocol"
	"github.com/fr13n8/raido/proxy/relay"
	"github.com/fr13n8/raido/proxy/transport"
)

type Dialer struct {
	address string
	tr      transport.Transport
	token   protocol.Token
}

func NewDialer(tr transport.Transport, address string, token protocol.Token) *Dialer {
	return &Dialer{tr: tr, address: address, token: token}
}

func (d *Dialer) Run(ctx context.Context) error {
	return retrySessions(ctx, d.session)
}

// session reports whether the proxy accepted registration before disconnecting.
func (d *Dialer) session(ctx context.Context) (bool, error) {
	dialCtx, cancel := context.WithTimeout(ctx, protocol.HandshakeTimeout)
	conn, err := d.tr.Dial(dialCtx, d.address)
	cancel()
	if err != nil {
		return false, err
	}
	if err := register(ctx, conn, d.token, GetNetRoutes); err != nil {
		conn.Close()
		return false, err
	}
	slog.Info("connected to proxy", "addr", d.address)
	return true, d.serve(ctx, conn)
}

func retrySessions(ctx context.Context, session func(context.Context) (bool, error)) error {
	// Limit startup retries for configuration errors. Give an established
	// agent longer to recover from outages and spread reconnects over time.
	retries := 4
	for failures := 0; ctx.Err() == nil; failures++ {
		registered, err := session(ctx)
		if ctx.Err() != nil || (registered && errors.Is(err, io.EOF)) {
			return nil
		}
		if registered {
			retries = 12
			failures = 0
		}
		if failures >= retries {
			return fmt.Errorf("proxy connection failed: %w", err)
		}
		limit := (250 * time.Millisecond) << min(failures, 6)
		delay := limit/2 + rand.N(limit/2)
		slog.Warn("proxy disconnected, retrying", "err", err, "delay", delay)
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(delay):
		}
	}
	return nil
}

func (d *Dialer) serve(ctx context.Context, conn transport.StreamConn) error {
	ctx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	defer func() {
		cancel()
		conn.Close()
		wg.Wait()
	}()
	// Cap concurrent target sockets even for transports without stream limits.
	slots := make(chan struct{}, 1024)
	for {
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
			return ctx.Err()
		}
		stream, err := conn.AcceptStream(ctx)
		if err != nil {
			return err
		}
		wg.Go(func() {
			defer func() { <-slots }()
			defer stream.Close()
			if err := handleStream(ctx, stream); err != nil && ctx.Err() == nil {
				slog.Debug("stream ended", "err", err)
			}
		})
	}
}

func handleStream(ctx context.Context, stream transport.Stream) error {
	if err := stream.SetDeadline(time.Now().Add(protocol.HandshakeTimeout)); err != nil {
		return err
	}
	req, err := protocol.ReadRequest(stream)
	if err != nil {
		return err
	}
	if req.Command == protocol.GetRoutes {
		return errors.New("already registered")
	}
	network := "tcp"
	if req.Command == protocol.UDP {
		network = "udp"
	}
	dialCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	target, err := (&net.Dialer{}).DialContext(dialCtx, network, req.Target.String())
	cancel()
	if err != nil {
		_ = protocol.WriteResponse(stream, false)
		return err
	}
	defer target.Close()
	if err := protocol.WriteResponse(stream, true); err != nil {
		return err
	}
	if err := stream.SetDeadline(time.Time{}); err != nil {
		return err
	}
	if req.Command == protocol.UDP {
		return relay.PipeUDP(ctx, stream, target)
	}
	return relay.Pipe(ctx, stream, target.(*net.TCPConn))
}

func GetNetRoutes() ([]string, error) {
	netifaces, err := net.Interfaces()
	if err != nil {
		return nil, fmt.Errorf("could not get network interfaces: %w", err)
	}

	var addrs []string
	for _, iface := range netifaces {
		addresses, err := iface.Addrs()
		if err != nil {
			slog.Warn("could not get network addresses", "err", err)
			continue
		}
		for _, addr := range addresses {
			addrs = append(addrs, addr.String())
		}
	}

	return addrs, nil
}

func GetUserAndHostname() string {
	hostname, _ := os.Hostname()
	userinfo, err := user.Current()
	if err != nil {
		slog.Warn("could not get user info", "err", err)
		return fmt.Sprintf("unknown@%s", hostname)
	}
	return fmt.Sprintf("%s@%s", userinfo.Username, hostname)
}
