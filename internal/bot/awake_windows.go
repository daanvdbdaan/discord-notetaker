package bot

import "syscall"

var setThreadExecutionState = syscall.NewLazyDLL("kernel32.dll").NewProc("SetThreadExecutionState")

// keepAwake postpones sleep, so a long call without keyboard or mouse goes on
func keepAwake() {
	const systemRequired = 0x1
	_, _, _ = setThreadExecutionState.Call(systemRequired)
}
