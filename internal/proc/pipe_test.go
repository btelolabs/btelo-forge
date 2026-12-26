package proc

import (
	"io"
	"os"
	"os/exec"
	"testing"
)

// The output of a piped program comes whole, then ends, and a program that does not exist is an error.
func TestStartPipedGivesTheWholeOutput(t *testing.T) {
	const size = 5<<20 + 3
	if os.Getenv("PROC_PIPE_WRITER") != "" {
		os.Stdout.Write(make([]byte, size))
		os.Exit(0)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestStartPipedGivesTheWholeOutput$")
	cmd.Env = append(os.Environ(), "PROC_PIPE_WRITER=1")
	out, err := StartPiped(cmd)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	n, err := io.Copy(io.Discard, out)
	if err != nil || n != size {
		t.Fatalf("%d bytes and %v, want %d", n, err, size)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	if _, err := StartPiped(exec.Command("no-such-program-here")); err == nil {
		t.Fatal("a program that does not exist started")
	}
}
