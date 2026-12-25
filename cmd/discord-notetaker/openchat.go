package main

import (
	"net/url"
	"os/exec"
	"runtime"
	"strings"

	"github.com/sirupsen/logrus"
)

// openClaudeChat opens a new chat in Claude Desktop with the prompt filled in.
// The user still presses Enter, because Claude never sends such a prompt itself.
func openClaudeChat(prompt string) {
	link := "claude://claude.ai/new?q=" + strings.ReplaceAll(url.QueryEscape(prompt), "+", "%20")

	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", link)
	case "darwin":
		cmd = exec.Command("open", link)
	default:
		cmd = exec.Command("xdg-open", link)
	}
	if err := cmd.Run(); err != nil {
		logrus.WithError(err).Error("Could not open a new Claude chat")
	}
}
