package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

var (
	proxyAddr     string
	proxyProtocol string
	serviceAddr   = "unix:///var/run/raido.sock"
	agentId       string
	routes        []string
)

var (
	defaultLogFile = "/var/log/raido/raido.log"
	dirPermMode    = os.FileMode(0700)
	filePermMode   = os.FileMode(0600)
)

func createFileWriter(path string) (io.Writer, error) {
	if err := createDirFile(path); err != nil {
		return nil, err
	}
	return os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, filePermMode)
}

func createDirFile(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), dirPermMode); err != nil {
		return fmt.Errorf("create log directory: %w", err)
	}
	return nil
}

func initLogger(logFile string) error {
	if logFile != "console" {
		logFileWriter, err := createFileWriter(logFile)
		if err != nil {
			return fmt.Errorf("failed to create log file writer: %w", err)
		}

		log.Logger = log.Output(zerolog.ConsoleWriter{
			Out:        logFileWriter,
			TimeFormat: time.DateTime,
		})
	}
	if logFile == "console" {
		log.Logger = log.Output(zerolog.ConsoleWriter{
			Out: os.Stdout,
			FormatTimestamp: func(i any) string {
				return ""
			},
		})
	}

	return nil
}
