package quic

import (
	"context"
	"os"
	"time"

	"github.com/quic-go/quic-go"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

func newStreamConn(conn *quic.Conn) *QUICStreamConn {
	if os.Getenv("RAIDO_QUIC_STATS") == "1" {
		logger := log.With().Stringer("peer", conn.RemoteAddr()).Logger()
		go logStats(conn.Context(), logger, conn.ConnectionStats)
	}
	return &QUICStreamConn{conn: conn}
}

// Follow the lifetime of the QUIC connection. The Dial and Accept contexts
// can expire immediately after the handshake.
func logStats(ctx context.Context, logger zerolog.Logger, snapshot func() quic.ConnectionStats) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	var last quic.ConnectionStats
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s := snapshot()
			if s == last {
				continue
			}
			last = s
			// Loss estimates can decrease when delayed packets arrive. Report
			// snapshots so a correction never underflows an unsigned delta.
			logger.Info().
				Str("rtt", s.SmoothedRTT.Round(time.Microsecond).String()).
				Str("min_rtt", s.MinRTT.Round(time.Microsecond).String()).
				Uint64("cwnd_bytes", s.CongestionWindow).
				Uint64("packets_sent", s.PacketsSent).
				Uint64("packets_lost", s.PacketsLost).
				Uint64("bytes_sent", s.BytesSent).
				Uint64("bytes_received", s.BytesReceived).
				Msg("QUIC stats")
		}
	}
}
