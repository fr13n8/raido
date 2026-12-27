package main

import (
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"
)

func TestControlCommandFailure(t *testing.T) {
	previous := serviceAddr
	t.Cleanup(func() { serviceAddr = previous })
	serviceAddr = "unix://" + filepath.Join(t.TempDir(), "missing.sock")
	for _, cmd := range []*cobra.Command{agentListCmd, proxyStopCmd, tunnelListCmd} {
		previousCtx := cmd.Context()
		t.Cleanup(func() { cmd.SetContext(previousCtx) })
		cmd.SetContext(t.Context())
		if err := cmd.Parent().PersistentPreRunE(cmd, nil); err != nil {
			t.Fatal(err)
		}
		if err := cmd.RunE(cmd, nil); err == nil {
			t.Errorf("%s reported success without the service", cmd.CommandPath())
		}
	}
}

func TestServiceLogDefaults(t *testing.T) {
	run := serviceRunCmd.Flags().Lookup("log-file")
	install := serviceInstallCmd.Flags().Lookup("log-file")
	if run.Value.String() != "console" || install.Value.String() != defaultLogFile {
		t.Fatalf("unexpected log destinations: run %q, install %q", run.Value, install.Value)
	}
	t.Cleanup(func() { run.Value.Set(run.DefValue) })
	if err := run.Value.Set(filepath.Join(t.TempDir(), "custom.log")); err != nil {
		t.Fatal(err)
	}
	if install.Value.String() != defaultLogFile {
		t.Fatal("run and install share the log-file setting")
	}
}
