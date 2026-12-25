package main

import (
	"net"
	"os"
	"os/exec"
	"time"

	"github.com/daanvdbdaan/discord-notetaker/internal/shared"
	"github.com/sirupsen/logrus"
)

const (
	logFile    = "discord-notetaker.log"
	maxLogSize = 5 << 20
)

// runClient connects this program's client to the bot, and starts the bot if needed
func runClient() {
	endpoint := shared.NewEndpoint(Token)
	conn, err := endpoint.Dial()
	if err != nil {
		if err := startBot(); err != nil {
			logrus.WithError(err).Fatal("Could not start the bot")
		}
		conn, err = waitForBot(endpoint)
	}
	if err != nil {
		logrus.WithError(err).Fatalf("The bot did not start. See %s next to the program", logFile)
	}
	logrus.Info("Connected to the bot")
	shared.Bridge(conn, os.Stdin, os.Stdout)
}

func waitForBot(endpoint shared.Endpoint) (conn net.Conn, err error) {
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		if conn, err = endpoint.Dial(); err == nil {
			return conn, nil
		}
	}
	return nil, err
}

func startBot() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if info, err := os.Stat(logFile); err == nil && info.Size() > maxLogSize {
		_ = os.Remove(logFile)
	}
	log, err := os.OpenFile(logFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = log.Close() }()

	// The bot keeps running when the client that started it stops. It ends
	// by itself when no client is left.
	start := func(breakaway bool) error {
		cmd := exec.Command(exe, append([]string{"-background"}, os.Args[1:]...)...) // #nosec G204 G702 -- this program itself
		cmd.Stdout, cmd.Stderr = log, log
		cmd.SysProcAttr = independent(breakaway)
		if err := cmd.Start(); err != nil {
			return err
		}
		return cmd.Process.Release()
	}
	if start(true) == nil {
		return nil
	}
	// Some hosts do not let a program leave their process group
	return start(false)
}
