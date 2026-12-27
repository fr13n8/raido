package main

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
	"charm.land/lipgloss/v2/table"
	"github.com/fr13n8/raido/app"
	"github.com/fr13n8/raido/config"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
)

var (
	HeaderStyle = lipgloss.NewStyle().Bold(true).Align(lipgloss.Center)
	CellStyle   = lipgloss.NewStyle().Padding(0, 1)
	RowStyle    = CellStyle
	BorderStyle = lipgloss.NewStyle()
)

var (
	agentCmd = &cobra.Command{
		Use:   "agent",
		Short: "Agent commands",
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			c := app.NewClient(cmd.Context(), &config.ServiceDialer{
				ServiceAddress: serviceAddr,
			})

			ctx := context.WithValue(cmd.Context(), app.ClientKey{}, c)
			cmd.SetContext(ctx)

			return nil
		},
	}

	agentListCmd = &cobra.Command{
		Use:   "list",
		Short: "List agents",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			c := cmd.Context().Value(app.ClientKey{}).(*app.Client)

			agents, err := c.AgentList(cmd.Context())
			if err != nil {
				return fmt.Errorf("failed to get agents: %w", err)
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
				Headers("№", "ID", "Hostname", "Routes")

			for i, id := range slices.Sorted(maps.Keys(agents)) {
				a := agents[id]
				t.Row(fmt.Sprintf("%d", i+1), id, a.Name, strings.Join(a.Routes, "\n"))
			}

			lipgloss.Println(t)
			return nil
		},
	}

	agentRemoveCmd = &cobra.Command{
		Use:   "remove",
		Short: "Remove agent",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			c := cmd.Context().Value(app.ClientKey{}).(*app.Client)

			if err := c.AgentRemove(cmd.Context(), agentId); err != nil {
				return fmt.Errorf("failed to remove agent: %w", err)
			}

			log.Info().Msg("agent successfully removed")
			return nil
		},
	}
)

func init() {
	agentRemoveCmd.Flags().StringVar(&agentId, "agent-id", "", "Agent ID to remove")
	agentRemoveCmd.MarkFlagRequired("agent-id")

	agentCmd.AddCommand(
		agentListCmd,
		agentRemoveCmd,
	)
}
