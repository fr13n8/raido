package main

import (
	"context"
	"fmt"

	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
)

var (
	serviceUninstallCmd = &cobra.Command{
		Use:   "uninstall",
		Short: "Uninstall service",
		RunE: func(cmd *cobra.Command, args []string) error {
			log.Info().Msg("uninstalling service")

			ctx, cancel := context.WithCancel(cmd.Context())
			defer cancel()
			s, err := newSVC(newProgram(ctx, cancel), newSVCConfig())
			if err != nil {
				return fmt.Errorf("failed to create service: %w", err)
			}

			if err := s.Uninstall(); err != nil {
				return fmt.Errorf("failed to uninstall service: %w", err)
			}

			log.Info().Msg("service successfully uninstalled")
			return nil
		},
	}
)
