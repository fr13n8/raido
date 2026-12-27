package agent

import (
	"net"
	"slices"
	"strings"
	"testing"
)

func TestAutomaticRoutesKeepAgentReachable(t *testing.T) {
	for _, tc := range []struct {
		name   string
		peer   net.Addr
		prefix string
	}{
		{"QUIC over VPN", &net.UDPAddr{IP: net.ParseIP("10.8.0.1"), Port: 54128}, "10.8.0.1/24"},
		{"TCP over VPN", &net.TCPAddr{IP: net.ParseIP("10.8.0.1"), Port: 50123}, "10.8.0.0/24"},
		{"host route", &net.UDPAddr{IP: net.ParseIP("10.8.0.1")}, "10.8.0.1/32"},
		{"IPv6", &net.TCPAddr{IP: net.ParseIP("fd00::1234")}, "fd00::1/64"},
		{"mapped IPv4", &net.TCPAddr{IP: net.ParseIP("10.8.0.1")}, "::ffff:10.8.0.0/120"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			advertised := []string{tc.prefix, "10.2.0.3/16", "fd01::1/64"}
			before := slices.Clone(advertised)
			got, err := selectRoutes(tc.peer, advertised, nil)
			if err != nil || !slices.Equal(got, before[1:]) || !slices.Equal(advertised, before) {
				t.Fatalf("selected %v from %v, err %v", got, advertised, err)
			}
			if got, err := selectRoutes(tc.peer, advertised, []string{"10.2.0.4/32", tc.prefix}); err == nil || len(got) != 0 || !strings.Contains(err.Error(), "includes agent address") {
				t.Fatalf("explicit conflict gave %v, %v", got, err)
			}
		})
	}
}

func TestExplicitRoutesCanSelectAnotherVPNHost(t *testing.T) {
	peer := &net.UDPAddr{IP: net.ParseIP("10.8.0.1")}
	requested := []string{"10.8.0.42/32"}
	got, err := selectRoutes(peer, []string{"10.8.0.1/24"}, requested)
	if err != nil || !slices.Equal(got, requested) {
		t.Fatal(got, err)
	}
}
