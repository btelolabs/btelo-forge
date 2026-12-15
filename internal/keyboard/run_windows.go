package keyboard

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

// errNoPowerShell says neither PowerShell 7 nor Windows PowerShell can be found.
var errNoPowerShell = errors.New("PowerShell is not installed")

// scriptCommand is the command that runs code. It has no console window: a console of its own would show over the
// program in front, and Windows Terminal, where it hosts consoles, would open and take the focus.
func scriptCommand(s Script, code string) (*exec.Cmd, error) {
	const createNoWindow = 0x08000000
	attr := &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	var cmd *exec.Cmd
	switch s {
	case PowerShell:
		prog, err := powerShell()
		if err != nil {
			return nil, err
		}
		cmd = exec.Command(prog, powerShellArgs(code)...)
	default:
		shell := os.Getenv("ComSpec")
		if shell == "" {
			shell = `C:\Windows\System32\cmd.exe`
		}
		cmd = exec.Command(shell)
		// cmd reads its own command line, not the arguments Go would quote: /s takes the outer quotes away and
		// leaves the command as written, its quotes included. /d skips the AutoRun commands of the registry.
		attr.CmdLine = `"` + shell + `" /d /s /c "` + code + `"`
	}
	cmd.SysProcAttr = attr
	return cmd, nil
}

// powerShell is PowerShell 7 where it is installed, and Windows PowerShell otherwise.
func powerShell() (string, error) {
	for _, name := range []string{"pwsh.exe", "powershell.exe"} {
		if path, err := exec.LookPath(name); err == nil {
			return path, nil
		}
	}
	return "", errNoPowerShell
}
