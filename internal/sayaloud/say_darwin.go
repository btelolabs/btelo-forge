package sayaloud

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

// sayRate is how many words a minute say speaks at the usual speed.
const sayRate = 180

// NewAdapter is the system's adapter: the say command every Mac has.
func NewAdapter() Adapter { return &macAdapter{} }

type macAdapter struct {
	mu     sync.Mutex
	voices []Voice
	listed bool
	closed bool
}

func (m *macAdapter) Supported() bool {
	_, err := exec.LookPath("say")
	return err == nil
}

func (m *macAdapter) Voices() []Voice {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.listed && !m.closed {
		m.listed = true
		if out, err := exec.Command("say", "-v", "?").Output(); err == nil {
			m.voices = parseSayVoices(out)
		}
	}
	return m.voices
}

func (m *macAdapter) Render(text, voice string, speed float64) ([]byte, error) {
	m.mu.Lock()
	closed := m.closed
	m.mu.Unlock()
	if closed {
		return nil, errClosed
	}
	dir, err := os.MkdirTemp("", "sayaloud")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	out := filepath.Join(dir, "said.wav")
	args := []string{"-r", strconv.Itoa(int(sayRate * clampSpeed(speed))), "-o", out, "--file-format=WAVE", "--data-format=LEI16@" + strconv.Itoa(Rate), "-f", "-"}
	if voice != "" {
		args = append([]string{"-v", voice}, args...)
	}
	cmd := exec.Command("say", args...)
	cmd.Stdin = strings.NewReader(text) // through its input, so no text is read as an option
	if err := cmd.Run(); err != nil {
		return nil, err
	}
	file, err := os.ReadFile(out)
	if err != nil {
		return nil, err
	}
	return waveSamples(file)
}

func (m *macAdapter) Close() {
	m.mu.Lock()
	m.closed = true
	m.mu.Unlock()
}
