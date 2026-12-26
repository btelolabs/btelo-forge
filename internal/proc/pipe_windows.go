package proc

import (
	"io"
	"os"
	"os/exec"
	"syscall"
)

// StartPiped starts the command and returns its standard output, to be closed once the command was waited for. It is for
// a program that writes hundreds of megabytes a second, as a video's decoder does: the pipe cmd.StdoutPipe makes holds
// some 4 KB, so the two programs take turns thousands of times for one picture, which halves what gets through.
func StartPiped(cmd *exec.Cmd) (io.ReadCloser, error) {
	const held = 1 << 20
	var r, w syscall.Handle
	if err := syscall.CreatePipe(&r, &w, nil, held); err != nil {
		return nil, os.NewSyscallError("CreatePipe", err)
	}
	out, in := os.NewFile(uintptr(r), "|0"), os.NewFile(uintptr(w), "|1")
	cmd.Stdout = in
	err := cmd.Start()
	in.Close() // the program has its own; with this one open the output would never end
	if err != nil {
		out.Close()
		return nil, err
	}
	return out, nil
}
