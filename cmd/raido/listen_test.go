package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestControlAddress(t *testing.T) {
	path := filepath.Join(t.TempDir(), "control")
	if err := os.WriteFile(path, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, addr := range []string{"bad", "tcp://0.0.0.0:123", "unix://" + path} {
		if l, err := listenControl(addr); err == nil {
			l.Close()
			t.Fatalf("accepted %q", addr)
		}
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "keep" {
		t.Fatal("removed existing file")
	}
}
