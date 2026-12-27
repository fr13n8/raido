package sysnetops

import "testing"

func TestTunMTU(t *testing.T) {
	for raw, want := range map[string]int{
		"": 9000, "1280": 1280, "1500": 1500, "32768": 32768, "65535": 65535,
		"1279": 0, "0": 0, "-1": 0, "65536": 0, "auto": 0,
	} {
		got, err := tunMTU(raw)
		if got != want || (err != nil) != (want == 0) {
			t.Errorf("MTU %q gave %d, %v, want %d", raw, got, err, want)
		}
	}
}
