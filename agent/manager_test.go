package agent

import (
	"sync"
	"sync/atomic"
	"testing"

	"github.com/fr13n8/raido/proxy/transport"
	"github.com/fr13n8/raido/proxy/tunnel"
)

type testConn struct {
	transport.StreamConn
	closes atomic.Int32
}

func (c *testConn) CloseWithError(uint64, string) error { c.closes.Add(1); return nil }

func TestManagerSnapshot(t *testing.T) {
	m := NewAgentManager()
	conn := new(testConn)
	a := m.AddAgent(New("host", conn, []string{"192.0.2.1/24"}))
	snapshot := m.GetAllAgents()
	a.Routes()[0] = "changed"
	if a.Routes()[0] == "changed" {
		t.Fatal("route alias")
	}
	var removals atomic.Int32
	var wg sync.WaitGroup
	for range 32 {
		wg.Go(func() {
			removed, err := m.RemoveAgentIfPresent(a.ID)
			if err != nil {
				t.Error(err)
			}
			if removed {
				removals.Add(1)
			}
			for _, item := range snapshot {
				if item != a {
					t.Error("wrong agent")
				}
			}
		})
	}
	wg.Wait()
	if removals.Load() != 1 || snapshot[a.ID] != a || m.GetAgent(a.ID) != nil || conn.closes.Load() != 1 {
		t.Fatal("inconsistent agent removal")
	}
	if err := a.TunnelStart(t.Context(), nil); err == nil {
		t.Fatal("removed agent started tunnel")
	}
}

func TestTunnelCommandState(t *testing.T) {
	a := New("host", new(testConn), nil)
	if info, err := a.TunnelInfo(); info != nil || err != nil {
		t.Fatal(info, err)
	}
	if err := a.TunnelStop(); err == nil {
		t.Fatal("stopped a nonexistent tunnel")
	}
	if err := a.TunnelRemove(); err == nil {
		t.Fatal("removed a nonexistent tunnel")
	}
	a.tunnel = new(tunnel.Tunnel)
	if err := a.TunnelStart(t.Context(), []string{"10.1.0.1/32"}); err == nil {
		t.Fatal("ignored routes on duplicate start")
	}
	if a.TunnelAddRoutes() == nil || a.TunnelRemoveRoutes() == nil {
		t.Fatal("empty route edits succeeded")
	}
}
