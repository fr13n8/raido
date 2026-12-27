package quic

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/quic-go/quic-go"
	"github.com/rs/zerolog"
)

func TestLogStats(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		var out bytes.Buffer
		stats := quic.ConnectionStats{
			SmoothedRTT: 80 * time.Millisecond, CongestionWindow: 35000,
			PacketsSent: 100, PacketsLost: 2,
		}
		samples := 0
		go logStats(ctx, zerolog.New(&out), func() quic.ConnectionStats {
			samples++
			if samples == 3 {
				// A late acknowledgment can correct the loss estimate.
				stats.PacketsLost--
			}
			return stats
		})
		time.Sleep(3500 * time.Millisecond)
		cancel()
		synctest.Wait()
		if samples != 3 || strings.Count(out.String(), "QUIC stats") != 2 {
			t.Fatalf("expected two distinct reports over three samples, got %q", out.String())
		}
		for _, field := range []string{`"rtt":"80ms"`, `"cwnd_bytes":35000`, `"packets_sent":100`, `"packets_lost":2`, `"packets_lost":1`} {
			if !strings.Contains(out.String(), field) {
				t.Errorf("missing %s in %q", field, out.String())
			}
		}
	})
}
