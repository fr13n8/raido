package main

import (
	"context"
	"fmt"
	"net/netip"
	"strings"

	"charm.land/lipgloss/v2"
	"charm.land/lipgloss/v2/table"
	"github.com/fr13n8/raido/app"
	pb "github.com/fr13n8/raido/proto/service"
	"github.com/spf13/cobra"
)

var (
	tunnelCmd = &cobra.Command{
		Use:               "tunnel",
		Short:             "Tunnel commands",
		PersistentPreRunE: connectService,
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
				t.Row(fmt.Sprintf("%d", id+1), tunnel.AgentId, tunnel.Interface, strings.Join(tunnel.Routes, "\n"), tunnel.Loopback, tunnelStatus(tunnel.Status))
			}

			lipgloss.Println(t)
			return nil
		},
	}
)

func init() {
	start := agentCommand("start", "Create a tunnel or resume a stopped tunnel", startTunnel)
	start.Flags().StringSlice("routes", nil, "Initial CIDRs for a new tunnel (defaults to advertised routes excluding the agent connection)")
	route := &cobra.Command{Use: "route", Short: "Manage tunnel routes"}
	route.AddCommand(
		agentCommand("list", "List tunnel routes", listRoutes),
		routeEditCommand("add", "Add routes to a tunnel", (*app.Client).TunnelAddRoute),
		routeEditCommand("remove", "Remove routes from a tunnel", (*app.Client).TunnelRemoveRoute),
	)

	tunnelCmd.AddCommand(
		tunnelListCmd,
		agentCommand("inspect", "Show tunnel details", inspectTunnel),
		start,
		agentCommand("stop", "Stop forwarding and keep the tunnel configuration", tunnelAction((*app.Client).TunnelStop, "stopped")),
		agentCommand("restart", "Restart the tunnel with its configured routes", tunnelAction((*app.Client).TunnelRestart, "restarted")),
		agentCommand("remove", "Destroy the tunnel and its routes", tunnelAction((*app.Client).TunnelRemove, "removed")),
		route,
	)
}

func startTunnel(cmd *cobra.Command, a selectedAgent) error {
	routes, err := cmd.Flags().GetStringSlice("routes")
	if err != nil {
		return err
	}
	if cmd.Flags().Changed("routes") && len(routes) == 0 {
		return fmt.Errorf("--routes requires at least one CIDR")
	}
	if err := a.client.TunnelStart(cmd.Context(), a.id, routes); err != nil {
		return err
	}
	fmt.Fprintln(cmd.OutOrStdout(), "Tunnel started", a.id)
	return nil
}

func tunnelAction(action func(*app.Client, context.Context, string) error, result string) func(*cobra.Command, selectedAgent) error {
	return func(cmd *cobra.Command, a selectedAgent) error {
		if err := action(a.client, cmd.Context(), a.id); err != nil {
			return err
		}
		fmt.Fprintln(cmd.OutOrStdout(), "Tunnel", result, a.id)
		return nil
	}
}

func (a selectedAgent) tunnel(ctx context.Context) (*pb.Tunnel, error) {
	tunnels, err := a.client.TunnelList(ctx)
	if err != nil {
		return nil, err
	}
	for _, t := range tunnels {
		if t.AgentId == a.id {
			return t, nil
		}
	}
	return nil, fmt.Errorf("agent %s has no tunnel", a.id)
}

func tunnelStatus(status string) string {
	switch status {
	case "up":
		return "running"
	case "down":
		return "stopped"
	default:
		return status
	}
}

func inspectTunnel(cmd *cobra.Command, a selectedAgent) error {
	t, err := a.tunnel(cmd.Context())
	if err != nil {
		return err
	}
	out := cmd.OutOrStdout()
	fmt.Fprintf(out, "Agent ID    %s\nHostname    %s\nInterface   %s\nStatus      %s\nLoopback    %s\nRoutes\n", a.id, a.info.Name, t.Interface, tunnelStatus(t.Status), t.Loopback)
	for _, route := range t.Routes {
		fmt.Fprintln(out, " ", route)
	}
	return nil
}

func listRoutes(cmd *cobra.Command, a selectedAgent) error {
	t, err := a.tunnel(cmd.Context())
	if err != nil {
		return err
	}
	for _, route := range t.Routes {
		fmt.Fprintln(cmd.OutOrStdout(), route)
	}
	return nil
}

func routeEditCommand(name, short string, edit func(*app.Client, context.Context, string, []string) error) *cobra.Command {
	return &cobra.Command{
		Use:   name + " AGENT_ID CIDR [CIDR...]",
		Short: short,
		Args:  cobra.MinimumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			prefix, routes := args[0], args[1:]
			for _, route := range routes {
				if _, err := netip.ParsePrefix(route); err != nil {
					return err
				}
			}
			a, err := lookupAgent(cmd, prefix)
			if err != nil {
				return err
			}
			if err := edit(a.client, cmd.Context(), a.id, routes); err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), "Tunnel routes updated", a.id)
			return nil
		},
	}
}
