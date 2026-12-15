//go:build windows || darwin

package keyboard

import (
	"strings"
	"testing"
)

func TestTailBufferKeepsTheEndOnOneLine(t *testing.T) {
	b := &tailBuffer{max: 40}
	b.Write([]byte("short\r\n  error\n"))
	if got := b.text(); got != "short error" {
		t.Errorf("%q", got)
	}
	b = &tailBuffer{max: 10}
	b.Write([]byte("0123456789"))
	b.Write([]byte("错误 at end"))
	got := b.text()
	if !strings.HasPrefix(got, "…") || !strings.HasSuffix(got, "at end") || strings.Contains(got, "�") {
		t.Errorf("%q", got)
	}
}
