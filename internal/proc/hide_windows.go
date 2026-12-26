// Package proc starts helper programs without flashing a console window.
package proc

import (
	"os/exec"
	"syscall"
)

// Hide keeps the command's console window from appearing.
func Hide(cmd *exec.Cmd) {
	const createNoWindow = 0x08000000
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}

// Prompt has the command, hidden before, run ahead of ordinary programs, for one that must keep up with a clock, as a
// playing video's decoder: a computer busy with other work would leave it waiting while the sound goes on.
func Prompt(cmd *exec.Cmd) {
	const aboveNormalPriority = 0x00008000
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CreationFlags |= aboveNormalPriority
}
