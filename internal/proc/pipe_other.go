//go:build !windows

package proc

import (
	"io"
	"os/exec"
)

// StartPiped starts the command and returns its standard output, to be closed once the command was waited for.
func StartPiped(cmd *exec.Cmd) (io.ReadCloser, error) {
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	return out, cmd.Start()
}
