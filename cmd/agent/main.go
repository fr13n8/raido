package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"flag"
	"fmt"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/fr13n8/raido/proxy"
	"github.com/fr13n8/raido/proxy/protocol"
	"github.com/fr13n8/raido/proxy/transport"
	"github.com/fr13n8/raido/proxy/transport/quic"
	"github.com/fr13n8/raido/proxy/transport/tcp"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

func main() {
	flagSet := flag.NewFlagSet("agent", flag.ExitOnError)
	proxyAddress := flagSet.String("pa", "", "relay address to connect to (e.g., 192.168.100.7:3333)")
	insecureSkipVerify := flagSet.Bool("isk", false, "skip TLS certificate verification")
	certHash := flagSet.String("ch", "", "certificate hash for accepting self-signed certificates")
	transportProtocol := flagSet.String("tp", "quic", "transport protocol (quic, tcp)")

	flagSet.Usage = func() {
		fmt.Fprintln(os.Stderr, `Start agent.

Usage:
agent [flags]

Flags:`)
		flagSet.PrintDefaults()
		fmt.Fprintln(os.Stderr)
	}

	if err := flagSet.Parse(os.Args[1:]); err != nil {
		return
	}

	log.Logger = log.Output(zerolog.ConsoleWriter{
		Out: os.Stderr,
		FormatTimestamp: func(i any) string {
			return ""
		},
	})

	if *proxyAddress == "" {
		log.Fatal().Msg("please, specify the proxy server listen address -pa host:port")
	}

	host, _, err := net.SplitHostPort(*proxyAddress)
	if err != nil {
		log.Fatal().Err(err).Msg("invalid proxy address, please use host:port")
	}
	tlsConfig := &tls.Config{
		MinVersion:         tls.VersionTLS13,
		NextProtos:         []string{protocol.Name},
		ServerName:         host,
		InsecureSkipVerify: *insecureSkipVerify,
	}
	var pin []byte
	if *certHash != "" {
		pin, err = hex.DecodeString(*certHash)
		if err != nil || len(pin) != sha256.Size {
			log.Fatal().Msg("expected a SHA-256 certificate hash in hex")
		}
		// With a pin, the leaf hash authenticates the self-signed proxy.
		tlsConfig.InsecureSkipVerify = true
	}
	tlsConfig.VerifyConnection = func(state tls.ConnectionState) error {
		if err := protocol.VerifyVersion(state); err != nil {
			return err
		}
		if pin != nil {
			if len(state.PeerCertificates) == 0 {
				return fmt.Errorf("missing proxy certificate")
			}
			sum := sha256.Sum256(state.PeerCertificates[0].Raw)
			if !bytes.Equal(pin, sum[:]) {
				return fmt.Errorf("certificate hash mismatch")
			}
		}
		return nil
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var transportImpl transport.Transport
	switch *transportProtocol {
	case "quic":
		transportImpl = quic.NewQUICTransport(tlsConfig)
	case "tcp":
		transportImpl = tcp.NewTCPTransport(tlsConfig)
	default:
		log.Fatal().Msgf("unsupported transport protocol: %s", *transportProtocol)
		return
	}

	token, err := protocol.LoadToken()
	if err != nil {
		log.Fatal().Err(err).Msg("read registration secret")
	}
	if token != (protocol.Token{}) && *insecureSkipVerify && pin == nil {
		log.Fatal().Msg("agent token requires proxy certificate verification")
	}
	d := proxy.NewDialer(transportImpl, *proxyAddress, token)

	if err := d.Run(ctx); err != nil {
		log.Fatal().Err(err).Msg("failed to run dialer")
		return
	}

	log.Info().Msg("agent stopped")
}
