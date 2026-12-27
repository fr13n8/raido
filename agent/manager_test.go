package agent

import (
	"sync"
	"sync/atomic"
	"testing"

	"github.com/fr13n8/raido/proxy/transport"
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
	var wg sync.WaitGroup
	for range 32 {
		wg.Go(func() {
			if err := m.RemoveAgent(a.ID); err != nil {
				t.Error(err)
			}
			for _, item := range snapshot {
				if item != a {
					t.Error("wrong agent")
				}
			}
		})
	}
	wg.Wait()
	if snapshot[a.ID] != a || m.GetAgent(a.ID) != nil || conn.closes.Load() != 1 {
		t.Fatal("inconsistent agent removal")
	}
	if err := a.TunnelStart(t.Context(), nil); err == nil {
		t.Fatal("removed agent started tunnel")
	}
}
