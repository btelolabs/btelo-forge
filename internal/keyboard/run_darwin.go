package keyboard

import (
	"errors"
	"os"
	"os/exec"
)

// errNoPowerShell says pwsh cannot be found.
var errNoPowerShell = errors.New("PowerShell is not installed; install it with Homebrew (brew install powershell)")

// pwshPlaces are where PowerShell is installed, for an app started from the Finder, whose PATH has none of them.
var pwshPlaces = []string{"/opt/homebrew/bin/pwsh", "/usr/local/bin/pwsh", "/usr/local/microsoft/powershell/7/pwsh"}

// scriptCommand is the command that runs code.
func scriptCommand(s Script, code string) (*exec.Cmd, error) {
	if s != PowerShell {
		return exec.Command("/bin/sh", "-c", code), nil
	}
	prog, err := exec.LookPath("pwsh")
	if err != nil {
		prog = ""
		for _, place := range pwshPlaces {
			if info, serr := os.Stat(place); serr == nil && !info.IsDir() {
				prog = place
				break
			}
		}
	}
	if prog == "" {
		return nil, errNoPowerShell
	}
	return exec.Command(prog, powerShellArgs(code)...), nil
}
