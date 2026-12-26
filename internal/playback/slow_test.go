package playback

import (
	"slices"
	"testing"
	"time"
)

// slowFile is a video whose decoder gives its pictures more slowly than they play.
type slowFile struct{ File }

func (f slowFile) video(from, to float64, w, h int) ([]string, error) {
	args, err := f.File.video(from, to, w, h)
	at := slices.Index(args, "-ss")
	return slices.Insert(args, at, "-readrate", "0.7", "-readrate_initial_burst", "0.1"), err
}

// A decoder too slow for its video, as on a busy computer, leaves pictures out but never leaves the screen on one.
func TestASlowDecoderKeepsThePictureMoving(t *testing.T) {
	pl := New(func() {})
	defer pl.Wait()
	defer pl.Stop()
	pl.start(slowFile{clip(t, 30, 6, 0)}, 0, 64, 36)
	last, pictures := -1.0, 0
	var changed time.Time
	var longest time.Duration
	for begun := time.Now(); time.Since(begun) < 5*time.Second; time.Sleep(3 * time.Millisecond) {
		f, ok := pl.Frame()
		if ok && f.T != last {
			if pictures > 0 {
				longest = max(longest, time.Since(changed))
			}
			last, changed = f.T, time.Now()
			pictures++
		}
	}
	longest = max(longest, time.Since(changed))
	t.Logf("%d pictures, the longest on the screen for %v", pictures, longest)
	if pictures < 15 || longest > time.Second {
		t.Errorf("%d pictures in 5 s, one of them for %v", pictures, longest)
	}
}
