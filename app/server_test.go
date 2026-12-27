package app

import (
	"context"
	"net"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/fr13n8/raido/config"
)

func TestService(t *testing.T) {
	l := &pipeListener{conns: make(chan net.Conn), done: make(chan struct{})}
	defer l.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	srv := NewServer(ctx, &config.ServiceServer{})
	done := make(chan error, 1)
	go func() { done <- srv.Run(l) }()
	client := newClient(l.dial)
	agents, err := client.AgentList(ctx)
	if err != nil || len(agents) != 0 {
		t.Fatal(agents, err)
	}
	if err := client.AgentRemove(ctx, "missing"); connect.CodeOf(err) != connect.CodeNotFound {
		t.Fatalf("remove missing agent: %v", err)
	}
	if err := client.TunnelStart(ctx, "missing", nil); connect.CodeOf(err) != connect.CodeNotFound {
		t.Fatalf("start missing agent: %v", err)
	}
	for action, run := range map[string]func(context.Context, string) error{
		"stop":    client.TunnelStop,
		"restart": client.TunnelRestart,
		"remove":  client.TunnelRemove,
	} {
		if err := run(ctx, "missing"); connect.CodeOf(err) != connect.CodeNotFound {
			t.Fatalf("%s tunnel for missing agent: %v", action, err)
		}
	}
	if status, err := client.ProxyStatus(ctx); err != nil || status.Running {
		t.Fatalf("idle proxy status %v, error %v", status, err)
	}
	if err := client.ProxyStop(ctx); err != nil {
		t.Fatal(err)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

type pipeListener struct {
	conns chan net.Conn
	done  chan struct{}
	once  sync.Once
}

func (l *pipeListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.conns:
		return c, nil
	case <-l.done:
		return nil, net.ErrClosed
	}
}
func (l *pipeListener) Addr() net.Addr { return &net.UnixAddr{Name: "mock", Net: "unix"} }
func (l *pipeListener) Close() error   { l.once.Do(func() { close(l.done) }); return nil }

func (l *pipeListener) dial(ctx context.Context, _, _ string) (net.Conn, error) {
	server, client := net.Pipe()
	select {
	case l.conns <- server:
		return client, nil
	case <-l.done:
	case <-ctx.Done():
	}
	client.Close()
	server.Close()
	return nil, net.ErrClosed
}
