package tunnel

import (
	"errors"
	"slices"
	"testing"
)

type testLink struct {
	tunnelLink
	down                     bool
	installed                []string
	failRoutes, failLoopback error
}

func (l *testLink) Status() string {
	if l.down {
		return "down"
	}
	return "up"
}
func (l *testLink) SetDown() error {
	l.installed = nil
	l.down = true
	return nil
}
func (l *testLink) SetUp() error {
	l.down = false
	return nil
}
func (l *testLink) AddLoopbackRoute() error { return l.failLoopback }
func (l *testLink) AddRoutes(values ...string) error {
	if l.down {
		return errors.New("added routes while down")
	}
	l.installed = append(l.installed, values...)
	return l.failRoutes
}
func (l *testLink) Routes() ([]string, error) { return slices.Clone(l.installed), nil }

func TestPausedRouteEdits(t *testing.T) {
	link := &testLink{}
	tun := &Tunnel{link: link, configuredRoutes: make(routes)}
	if err := tun.AddRoutes("10.1.2.3/24", "10.3.0.4/32"); err != nil {
		t.Fatal(err)
	}
	if err := tun.Pause(); err != nil {
		t.Fatal(err)
	}
	if err := tun.RemoveRoutes("10.1.2.0/24"); err != nil {
		t.Fatal(err)
	}
	if err := tun.AddRoutes("2001:db8::1/64"); err != nil {
		t.Fatal(err)
	}
	want := []string{"10.3.0.4/32", "2001:db8::/64"}
	if got, err := tun.ActiveRoutes(); err != nil || !slices.Equal(got, want) || len(link.installed) != 0 {
		t.Fatalf("paused routes %v, installed %v, error %v", got, link.installed, err)
	}
	for range 2 {
		if err := tun.Resume(); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(link.installed, want) || link.down {
			t.Fatalf("resumed link: %+v", link)
		}
	}
}

func TestResumeFailureAndRetry(t *testing.T) {
	conflict := errors.New("conflict")
	for _, fail := range []string{"routes", "loopback"} {
		t.Run(fail, func(t *testing.T) {
			link := &testLink{down: true}
			tun := &Tunnel{link: link, configuredRoutes: routes{"10.3.0.0/24": {}}}
			if fail == "routes" {
				link.failRoutes = conflict
			} else {
				link.failLoopback = conflict
			}
			if err := tun.Resume(); !errors.Is(err, conflict) || !link.down || len(link.installed) != 0 {
				t.Fatalf("failed resume: %+v, error %v", link, err)
			}
			link.failRoutes, link.failLoopback = nil, nil
			if err := tun.Resume(); err != nil || link.down || !slices.Equal(link.installed, []string{"10.3.0.0/24"}) {
				t.Fatalf("retry: %+v, error %v", link, err)
			}
		})
	}
}
