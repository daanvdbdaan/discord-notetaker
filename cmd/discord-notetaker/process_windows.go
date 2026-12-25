package main

import "syscall"

func independent(breakaway bool) *syscall.SysProcAttr {
	const (
		createNewProcessGroup  = 0x00000200
		createBreakawayFromJob = 0x01000000
		// A hidden console, which Whisper and ffmpeg inherit. Without one,
		// each of them would flash a window.
		createNoWindow = 0x08000000
	)
	flags := uint32(createNewProcessGroup | createNoWindow)
	if breakaway {
		flags |= createBreakawayFromJob
	}
	return &syscall.SysProcAttr{CreationFlags: flags, HideWindow: true}
}
