package main

import (
	"fmt"

	"github.com/fr13n8/raido/app"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
)

var (
	proxyCmd = &cobra.Command{
		Use:               "proxy",
		Short:             "Proxy commands",
		PersistentPreRunE: connectService,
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

	proxyStatusCmd = &cobra.Command{
		Use:   "status",
		Short: "Show proxy status, address, and transport",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			c := cmd.Context().Value(app.ClientKey{}).(*app.Client)
			status, err := c.ProxyStatus(cmd.Context())
			if err != nil {
				return fmt.Errorf("get proxy status: %w", err)
			}
			if !status.Running {
				fmt.Fprintln(cmd.OutOrStdout(), "stopped")
				return nil
			}
			fmt.Fprintf(cmd.OutOrStdout(), "running  %s  %s\n", status.TransportProtocol, status.ProxyAddress)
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
		proxyStartCmd, proxyStopCmd, proxyStatusCmd,
	)
}
