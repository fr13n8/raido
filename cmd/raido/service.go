package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/fr13n8/raido/app"
	"github.com/fr13n8/raido/config"
	"github.com/kardianos/service"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
)

var (
	serviceName = "raido"
	serviceCmd  = &cobra.Command{
		Use:   "service",
		Short: "Service commands",
	}
)

func init() {
	serviceCmd.AddCommand(
		serviceStartCmd,
		serviceInstallCmd,
		serviceUninstallCmd,
		serviceRunCmd,
		serviceStopCmd,
		serviceRestartCmd,
		serviceStatusCmd,
	)
}

func newSVCConfig() *service.Config {
	return &service.Config{
		Name:        serviceName,
		DisplayName: "Raido",
		Description: "A “VPN-like” reverse proxy server with tunneling traffic through QUIC to access private network routes",
		Option:      make(service.KeyValue),
	}
}

func newSVC(prg *program, conf *service.Config) (service.Service, error) {
	s, err := service.New(prg, conf)
	if err != nil {
		return nil, fmt.Errorf("failed to create service: %w", err)
	}
	return s, nil
}

type program struct {
	ctx    context.Context
	cancel context.CancelFunc
	done   chan struct{}
}

func newProgram(ctx context.Context, cancel context.CancelFunc) *program {
	return &program{ctx: ctx, cancel: cancel, done: make(chan struct{})}
}

func (p *program) Start(svc service.Service) error {
	log.Info().Msg("starting Raido service")

	listen, err := listenControl(serviceAddr)
	if errors.Is(err, os.ErrPermission) && os.Geteuid() != 0 {
		return fmt.Errorf("open service control socket (run `sudo raido service run` for the system service): %w", err)
	}
	if err != nil {
		return err
	}
	go func() {
		defer close(p.done)
		defer listen.Close()
		s := app.NewServer(p.ctx, &config.ServiceServer{})

		log.Info().Msgf("starting service at %s ...", serviceAddr)
		if err := s.Run(listen); err != nil {
			log.Error().Err(err).Msg("failed to start service")
			return
		}

		log.Info().Msg("service stopped gracefully")
	}()

	return nil
}

func (p *program) Stop(srv service.Service) error {
	p.cancel()

	select {
	case <-p.done:
	case <-time.After(config.ShutdownTimeout):
		return fmt.Errorf("service shutdown timed out")
	}
	log.Info().Msg("service stopped")
	return nil
}
