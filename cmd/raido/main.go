package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/fr13n8/raido/app"
	"github.com/fr13n8/raido/config"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
)

var (
	rootCmd = &cobra.Command{
		Use:          "raido",
		SilenceUsage: true,
	}
)

func init() {
	rootCmd.AddCommand(
		serviceCmd,
		agentCmd,
		tunnelCmd,
		proxyCmd,
	)
}

func connectService(cmd *cobra.Command, _ []string) error {
	client := app.NewClient(cmd.Context(), &config.ServiceDialer{ServiceAddress: serviceAddr})
	cmd.SetContext(context.WithValue(cmd.Context(), app.ClientKey{}, client))
	return nil
}

func main() {
	log.Logger = log.Output(zerolog.ConsoleWriter{
		Out: os.Stderr,
		FormatTimestamp: func(i any) string {
			return ""
		},
	})

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := rootCmd.ExecuteContext(ctx); err != nil {
		os.Exit(1)
	}
}
