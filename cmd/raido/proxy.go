package main

import (
	"context"
	"fmt"

	"github.com/fr13n8/raido/app"
	"github.com/fr13n8/raido/config"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
)

var (
	proxyCmd = &cobra.Command{
		Use:   "proxy",
		Short: "Proxy commands",
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			c := app.NewClient(cmd.Context(), &config.ServiceDialer{
				ServiceAddress: serviceAddr,
			})

			ctx := context.WithValue(cmd.Context(), app.ClientKey{}, c)
			cmd.SetContext(ctx)

			return nil
		},
	}

	proxyStartCmd = &cobra.Command{
		Use:   "start",
		Short: "Start proxy",
		RunE: func(cmd *cobra.Command, args []string) error {
			c := cmd.Context().Value(app.ClientKey{}).(*app.Client)

			certHash, err := c.ProxyStart(cmd.Context(), proxyAddr, proxyProtocol)
			if err != nil {
				return fmt.Errorf("failed to start proxy: %w", err)
			}

			log.Info().Msgf("proxy started with cert hash: %X", certHash)
			return nil
		},
	}

	proxyStopCmd = &cobra.Command{
		Use:   "stop",
		Short: "Stop proxy",
		RunE: func(cmd *cobra.Command, args []string) error {
			c := cmd.Context().Value(app.ClientKey{}).(*app.Client)

			err := c.ProxyStop(cmd.Context())
			if err != nil {
				return fmt.Errorf("failed to stop proxy: %w", err)
			}

			log.Info().Msg("proxy stopped")
			return nil
		},
	}
)

func init() {
	proxyStartCmd.Flags().StringVar(&proxyAddr, "proxy-addr", "0.0.0.0:8787", "Proxy listen address (e.g., :8787)")
	proxyStartCmd.Flags().StringVar(&proxyProtocol, "proxy-protocol", "quic", "Proxy type (e.g., quic, tcp)")

	proxyCmd.AddCommand(
		proxyStartCmd, proxyStopCmd,
	)
}
