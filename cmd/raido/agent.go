package main

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
	"charm.land/lipgloss/v2/table"
	"github.com/fr13n8/raido/app"
	pb "github.com/fr13n8/raido/proto/service"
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
		Use:               "agent",
		Short:             "Agent commands",
		PersistentPreRunE: connectService,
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
)

func init() {
	agentCmd.AddCommand(
		agentListCmd,
		agentCommand("inspect", "Show hostname and advertised routes", inspectAgent),
		agentCommand("remove", "Disconnect the agent and remove its tunnel", removeAgent),
	)
}

type selectedAgent struct {
	id     string
	info   *pb.Agent
	client *app.Client
}

func inspectAgent(cmd *cobra.Command, a selectedAgent) error {
	out := cmd.OutOrStdout()
	fmt.Fprintf(out, "Agent ID    %s\nHostname    %s\nAdvertised routes\n", a.id, a.info.Name)
	for _, route := range a.info.Routes {
		fmt.Fprintln(out, " ", route)
	}
	return nil
}

func removeAgent(cmd *cobra.Command, a selectedAgent) error {
	if err := a.client.AgentRemove(cmd.Context(), a.id); err != nil {
		return err
	}
	fmt.Fprintln(cmd.OutOrStdout(), "Agent removed", a.id)
	return nil
}

// Resolve against all connected agents, even for commands that only act on
// tunnels. Send the full session ID so a reconnect cannot retarget a command.
func resolveAgentID(agents map[string]*pb.Agent, prefix string) (string, error) {
	prefix = strings.ToUpper(strings.TrimSpace(prefix))
	if prefix == "" {
		return "", fmt.Errorf("agent ID is required")
	}
	if _, ok := agents[prefix]; ok {
		return prefix, nil
	}
	var match string
	for id := range agents {
		if strings.HasPrefix(id, prefix) {
			if match != "" {
				return "", fmt.Errorf("ambiguous agent ID %q, use a longer prefix", prefix)
			}
			match = id
		}
	}
	if match == "" {
		return "", fmt.Errorf("no connected agent matches %q", prefix)
	}
	return match, nil
}

func lookupAgent(cmd *cobra.Command, prefix string) (selectedAgent, error) {
	client := cmd.Context().Value(app.ClientKey{}).(*app.Client)
	agents, err := client.AgentList(cmd.Context())
	if err != nil {
		return selectedAgent{}, err
	}
	id, err := resolveAgentID(agents, prefix)
	if err != nil {
		return selectedAgent{}, err
	}
	return selectedAgent{id: id, info: agents[id], client: client}, nil
}

func agentCommand(name, short string, run func(*cobra.Command, selectedAgent) error) *cobra.Command {
	return &cobra.Command{
		Use:   name + " AGENT_ID",
		Short: short,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := lookupAgent(cmd, args[0])
			if err != nil {
				return err
			}
			return run(cmd, a)
		},
	}
}
