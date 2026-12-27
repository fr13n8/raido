package main

import (
	"context"
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"charm.land/lipgloss/v2/table"
	"github.com/fr13n8/raido/app"
	"github.com/fr13n8/raido/config"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
)

var (
	tunnelCmd = &cobra.Command{
		Use:   "tunnel",
		Short: "Tunnel commands",
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			c := app.NewClient(cmd.Context(), &config.ServiceDialer{
				ServiceAddress: serviceAddr,
			})

			ctx := context.WithValue(cmd.Context(), app.ClientKey{}, c)
			cmd.SetContext(ctx)

			return nil
		},
	}

	tunnelListCmd = &cobra.Command{
		Use:   "list",
		Short: "List tunnels and their status",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			c := cmd.Context().Value(app.ClientKey{}).(*app.Client)

			tunnels, err := c.TunnelList(cmd.Context())
			if err != nil {
				return fmt.Errorf("failed to get tunnels: %w", err)
			}

			t := table.New().
				Border(lipgloss.NormalBorder()).
				BorderStyle(BorderStyle).
				StyleFunc(func(row, col int) lipgloss.Style {
					if row == table.HeaderRow {
						return HeaderStyle
					}

					return RowStyle
				}).
				Headers("№", "Agent ID", "Interface", "Routes", "Loopback", "Status")

			for id, tunnel := range tunnels {
				t.Row(fmt.Sprintf("%d", id+1), tunnel.AgentId, tunnel.Interface, strings.Join(tunnel.Routes, "\n"), tunnel.Loopback, tunnel.Status)
			}

			lipgloss.Println(t)
			return nil
		},
	}

	tunnelStartCmd = &cobra.Command{
		Use:   "start",
		Short: "Start tunnel",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			c := cmd.Context().Value(app.ClientKey{}).(*app.Client)

			if cmd.Flags().Changed("routes") && len(routes) == 0 {
				return fmt.Errorf("--routes requires at least one CIDR")
			}
			log.Info().Msg("start tunnel...")
			if err := c.TunnelStart(cmd.Context(), agentId, routes); err != nil {
				return fmt.Errorf("failed to start tunnel: %w", err)
			}

			log.Info().Msg("tunnel started")
			return nil
		},
	}

	tunnelStopCmd = &cobra.Command{
		Use:   "stop",
		Short: "Stop tunnel",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			c := cmd.Context().Value(app.ClientKey{}).(*app.Client)

			log.Info().Msg("stop tunnel...")
			if err := c.TunnelStop(cmd.Context(), agentId); err != nil {
				return fmt.Errorf("Failed to stop tunnel: %w", err)
			}

			log.Info().Msg("tunnel stopped")
			return nil
		},
	}

	tunnelAddRouteCmd = &cobra.Command{
		Use:   "add-route",
		Short: "Add route to tunnel",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			c := cmd.Context().Value(app.ClientKey{}).(*app.Client)

			log.Info().Msg("add route to tunnel...")
			if err := c.TunnelAddRoute(cmd.Context(), agentId, routes); err != nil {
				return fmt.Errorf("failed to add route to tunnel: %w", err)
			}

			log.Info().Msg("route added to tunnel")
			return nil
		},
	}

	tunnelRemoveRouteCmd = &cobra.Command{
		Use:   "remove-route",
		Short: "Remove route from tunnel",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			c := cmd.Context().Value(app.ClientKey{}).(*app.Client)

			log.Info().Msg("remove route from tunnel...")
			if err := c.TunnelRemoveRoute(cmd.Context(), agentId, routes); err != nil {
				return fmt.Errorf("failed to remove route from tunnel: %w", err)
			}

			log.Info().Msg("route removed from tunnel")
			return nil
		},
	}

	tunnelPauseCmd = &cobra.Command{
		Use:   "pause",
		Short: "Pause tunnel",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			c := cmd.Context().Value(app.ClientKey{}).(*app.Client)

			log.Info().Msg("pause tunnel...")
			if err := c.TunnelPause(cmd.Context(), agentId); err != nil {
				return fmt.Errorf("failed to pause tunnel: %w", err)
			}

			log.Info().Msg("tunnel paused")
			return nil
		},
	}

	tunnelResumeCmd = &cobra.Command{
		Use:   "resume",
		Short: "Resume tunnel",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			c := cmd.Context().Value(app.ClientKey{}).(*app.Client)

			log.Info().Msg("resume tunnel...")
			if err := c.TunnelResume(cmd.Context(), agentId); err != nil {
				return fmt.Errorf("failed to resume tunnel: %w", err)
			}

			log.Info().Msg("tunnel resumed")
			return nil
		},
	}
)

func init() {
	tunnelStartCmd.Flags().StringVar(&agentId, "agent-id", "", "Agent ID for starting tunnel")
	tunnelStartCmd.MarkFlagRequired("agent-id")
	tunnelStartCmd.Flags().StringSliceVar(&routes, "routes", nil, "Routes to tunnel (e.g., 10.1.0.2/16,10.2.0.2/32,10.3.0.2/24)\nDefaults to advertised routes that exclude the agent connection address")

	tunnelStopCmd.Flags().StringVar(&agentId, "agent-id", "", "Agent ID for stopping tunnel")
	tunnelStopCmd.MarkFlagRequired("agent-id")

	tunnelAddRouteCmd.Flags().StringVar(&agentId, "agent-id", "", "Agent ID to add route to tunnel")
	tunnelAddRouteCmd.MarkFlagRequired("agent-id")
	tunnelAddRouteCmd.Flags().StringSliceVar(&routes, "routes", nil, "Routes to tunnel (e.g., 10.1.0.2/16,10.2.0.2/32,10.3.0.2/24)")
	tunnelAddRouteCmd.MarkFlagRequired("routes")

	tunnelRemoveRouteCmd.Flags().StringVar(&agentId, "agent-id", "", "Agent ID to remove route from tunnel")
	tunnelRemoveRouteCmd.MarkFlagRequired("agent-id")
	tunnelRemoveRouteCmd.Flags().StringSliceVar(&routes, "routes", nil, "Routes to tunnel (e.g., 10.1.0.2/16,10.2.0.2/32,10.3.0.2/24)")
	tunnelRemoveRouteCmd.MarkFlagRequired("routes")

	tunnelPauseCmd.Flags().StringVar(&agentId, "agent-id", "", "Agent ID to pause tunnel")
	tunnelPauseCmd.MarkFlagRequired("agent-id")

	tunnelResumeCmd.Flags().StringVar(&agentId, "agent-id", "", "Agent ID to resume tunnel")
	tunnelResumeCmd.MarkFlagRequired("agent-id")

	tunnelCmd.AddCommand(
		tunnelStartCmd,
		tunnelStopCmd,
		tunnelAddRouteCmd,
		tunnelRemoveRouteCmd,
		tunnelListCmd,
		tunnelPauseCmd,
		tunnelResumeCmd,
	)
}
