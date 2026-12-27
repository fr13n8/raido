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

func TestStoppedRouteEdits(t *testing.T) {
	link := &testLink{}
	tun := &Tunnel{link: link, configuredRoutes: make(routes)}
	if err := tun.AddRoutes("10.1.2.3/24", "10.3.0.4/32"); err != nil {
		t.Fatal(err)
	}
	if err := tun.Stop(); err != nil {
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
		t.Fatalf("stopped tunnel routes %v, installed %v, error %v", got, link.installed, err)
	}
	for range 2 {
		if err := tun.Start(); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(link.installed, want) || link.down {
			t.Fatalf("started link: %+v", link)
		}
	}
}

func TestStartFailureAndRetry(t *testing.T) {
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
			if err := tun.Start(); !errors.Is(err, conflict) || !link.down || len(link.installed) != 0 {
				t.Fatalf("failed start: %+v, error %v", link, err)
			}
			link.failRoutes, link.failLoopback = nil, nil
			if err := tun.Start(); err != nil || link.down || !slices.Equal(link.installed, []string{"10.3.0.0/24"}) {
				t.Fatalf("retry: %+v, error %v", link, err)
			}
		})
	}
}

func TestActiveRoutesExcludeUnmanagedPrefixes(t *testing.T) {
	link := &testLink{installed: []string{"fe80::/64", "10.2.0.0/24"}}
	tun := &Tunnel{link: link, configuredRoutes: routes{"10.2.0.0/24": {}}}
	got, err := tun.ActiveRoutes()
	if err != nil || !slices.Equal(got, []string{"10.2.0.0/24"}) {
		t.Fatal(got, err)
	}
}
