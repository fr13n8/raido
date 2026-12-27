package main

import (
	"context"
	"fmt"
	"runtime"

	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
)

var (
	installLogFile    string
	serviceInstallCmd = &cobra.Command{
		Use:   "install",
		Short: "Install service",
		RunE: func(cmd *cobra.Command, args []string) error {
			log.Info().Msg("installing service")
			svcConfig := newSVCConfig()

			svcConfig.Arguments = []string{"service", "run", "--log-file", installLogFile}
			if installLogFile != "console" {
				if err := createDirFile(installLogFile); err != nil {
					return fmt.Errorf("failed to prepare log directory: %w", err)
				}
			}

			if runtime.GOOS == "linux" {
				// Respected only by systemd systems
				svcConfig.Dependencies = []string{"After=network.target syslog.target"}
			}
			if runtime.GOOS == "windows" {
				svcConfig.Option["OnFailure"] = "restart"
			}

			ctx, cancel := context.WithCancel(cmd.Context())
			defer cancel()
			s, err := newSVC(newProgram(ctx, cancel), svcConfig)
			if err != nil {
				return fmt.Errorf("failed to create service: %w", err)
			}

			if err := s.Install(); err != nil {
				return fmt.Errorf("failed to install service: %w", err)
			}

			log.Info().Msg("service successfully installed")
			return nil
		},
	}
)

func init() {
	serviceInstallCmd.Flags().StringVar(&installLogFile, "log-file", defaultLogFile, "Installed service log destination (console or a file path)")
}
