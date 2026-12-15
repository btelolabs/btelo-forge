//go:build windows || darwin

package keyboard

import (
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// errorTail is how much of what a script wrote as errors its failure quotes, in bytes.
const errorTail = 400

// runScript runs code with no input, its output thrown away and the home folder as its working folder, and returns
// when it has ended: nil for an exit code of 0, otherwise the code and the end of what it wrote as errors.
func runScript(s Script, code string) error {
	cmd, err := scriptCommand(s, code)
	if err != nil {
		return err
	}
	if home, err := os.UserHomeDir(); err == nil {
		cmd.Dir = home
	}
	stderr := &tailBuffer{max: errorTail}
	cmd.Stderr = stderr // Stdin and Stdout stay nil: the null device, so a command that waits for input ends
	err = cmd.Run()
	if err == nil {
		return nil
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		return fmt.Errorf("%s: %w", s, err)
	}
	if msg := stderr.text(); msg != "" {
		return fmt.Errorf("%s ended with exit code %d: %s", s, exit.ExitCode(), msg)
	}
	return fmt.Errorf("%s ended with exit code %d", s, exit.ExitCode())
}

// powerShellArgs run a script as written: encoded, so no quote or character of it meets the command line's rules.
// Progress is turned off, as PowerShell otherwise writes progress records into the errors when they are redirected.
func powerShellArgs(code string) []string {
	units := utf16.Encode([]rune("$ProgressPreference = 'SilentlyContinue'\n" + code))
	raw := make([]byte, 2*len(units))
	for i, u := range units {
		raw[2*i], raw[2*i+1] = byte(u), byte(u>>8)
	}
	return []string{"-NoLogo", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass",
		"-EncodedCommand", base64.StdEncoding.EncodeToString(raw)}
}

// tailBuffer keeps the last max bytes written to it.
type tailBuffer struct {
	max int
	buf []byte
	cut bool // bytes before buf were dropped
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.buf = append(t.buf, p...)
	if over := len(t.buf) - t.max; over > 0 {
		t.buf = append(t.buf[:0], t.buf[over:]...)
		t.cut = true
	}
	return len(p), nil
}

// text is what was kept on one line, starting at a whole character, with … where the start was dropped.
func (t *tailBuffer) text() string {
	b := t.buf
	if t.cut {
		for len(b) > 0 && !utf8.RuneStart(b[0]) {
			b = b[1:]
		}
	}
	s := strings.Join(strings.Fields(strings.ToValidUTF8(string(b), "�")), " ")
	if t.cut && s != "" {
		return "…" + s
	}
	return s
}
