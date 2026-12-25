//go:build !windows

package main

import "syscall"

func independent(bool) *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setsid: true}
}
