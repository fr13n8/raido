package main

import (
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
	"syscall"
	"time"
)

func listenControl(address string) (net.Listener, error) {
	network, path, ok := strings.Cut(address, "://")
	if !ok || path == "" {
		return nil, fmt.Errorf("invalid service address %q", address)
	}
	if network != "unix" {
		return nil, fmt.Errorf("control service requires a Unix socket")
	}
	if info, err := os.Lstat(path); err == nil {
		if info.Mode()&os.ModeSocket == 0 {
			return nil, fmt.Errorf("refusing to replace non-socket %q", path)
		}
		conn, err := net.DialTimeout(network, path, time.Second)
		if err == nil {
			conn.Close()
			return nil, fmt.Errorf("service already listening on %q", path)
		}
		if !errors.Is(err, syscall.ECONNREFUSED) {
			return nil, err
		}
		if err := os.Remove(path); err != nil {
			return nil, err
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}

	listener, err := net.Listen(network, path)
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(path, 0600); err != nil {
		listener.Close()
		return nil, err
	}
	return listener, nil
}
