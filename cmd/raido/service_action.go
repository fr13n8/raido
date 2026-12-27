package main

import (
	"context"
	"fmt"

	"github.com/kardianos/service"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
)

var (
	runLogFile      string
	serviceStartCmd = &cobra.Command{
		Use:   "start",
		Short: "Start service",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := initLogger("console"); err != nil {
				return fmt.Errorf("failed to initialize logger: %w", err)
			}

			ctx, cancel := context.WithCancel(cmd.Context())
			defer cancel()
			s, err := newSVC(newProgram(ctx, cancel), newSVCConfig())
			if err != nil {
				return fmt.Errorf("failed to create service: %w", err)
			}

			if err := s.Start(); err != nil {
				return fmt.Errorf("failed to start service: %w", err)
			}

			log.Info().Msg("service started")
			return nil
		},
	}

	serviceRunCmd = &cobra.Command{
		Use:   "run",
		Short: "Run service in foreground mode",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := initLogger(runLogFile); err != nil {
				return fmt.Errorf("failed to initialize logger: %w", err)
			}

			ctx, cancel := context.WithCancel(cmd.Context())
			defer cancel()
			s, err := newSVC(newProgram(ctx, cancel), newSVCConfig())
			if err != nil {
				return fmt.Errorf("failed to create service: %w", err)
			}

			if err := s.Run(); err != nil {
				return fmt.Errorf("failed to run service: %w", err)
			}
			return nil
		},
	}

	serviceStopCmd = &cobra.Command{
		Use:   "stop",
		Short: "Stop service",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := initLogger("console"); err != nil {
				return fmt.Errorf("failed to initialize logger: %w", err)
			}

			ctx, cancel := context.WithCancel(cmd.Context())
			defer cancel()
			s, err := newSVC(newProgram(ctx, cancel), newSVCConfig())
			if err != nil {
				return fmt.Errorf("failed to create service: %w", err)
			}

			if err := s.Stop(); err != nil {
				return fmt.Errorf("failed to stop service: %w", err)
			}

			log.Info().Msg("service stopped")
			return nil
		},
	}

	serviceRestartCmd = &cobra.Command{
		Use:   "restart",
		Short: "Restart service",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := initLogger("console"); err != nil {
				return fmt.Errorf("failed to initialize logger: %w", err)
			}

			ctx, cancel := context.WithCancel(cmd.Context())
			defer cancel()
			s, err := newSVC(newProgram(ctx, cancel), newSVCConfig())
			if err != nil {
				return fmt.Errorf("failed to create service: %w", err)
			}

			if err := s.Restart(); err != nil {
				return fmt.Errorf("failed to restart service: %w", err)
			}

			log.Info().Msg("service restarted")
			return nil
		},
	}

	serviceStatusCmd = &cobra.Command{
		Use:   "status",
		Short: "Service status",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := initLogger("console"); err != nil {
				return fmt.Errorf("failed to initialize logger: %w", err)
			}

			ctx, cancel := context.WithCancel(cmd.Context())
			defer cancel()
			s, err := newSVC(newProgram(ctx, cancel), newSVCConfig())
			if err != nil {
				return fmt.Errorf("failed to create service: %w", err)
			}

			status, err := s.Status()
			if err != nil {
				return fmt.Errorf("failed to get service status: %w", err)
			}

			if status == service.StatusRunning {
				log.Info().Msg("service is running")
				return nil
			}
			if status == service.StatusStopped {
				log.Info().Msg("service is stopped")
				return nil
			}

			return fmt.Errorf("unknown service status %d", status)
		},
	}
)

func init() {
	serviceRunCmd.Flags().StringVar(&runLogFile, "log-file", "console", "Foreground log destination (console or a file path)")
}
