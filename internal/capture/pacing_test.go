package capture

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/btelolabs/btelo-forge/internal/media"
)

// TestJitteryCaptureProducesUniformCFRWithoutDuplicates feeds synthetic video with ddagrab-like
// timestamp jitter (+18ms on some frames, 60ms stalls on others, +200ms initial audio-video offset)
// through the same settb/setpts/fps filter chain, low-latency encoder settings, Matroska segment
// muxer, and join pipeline, verifying that the final MP4 has zero duplicate PTS values, zero frame
// gaps, and preserves the initial start offset for A/V sync.
func TestJitteryCaptureProducesUniformCFRWithoutDuplicates(t *testing.T) {
	if err := media.Available(); err != nil {
		t.Skip(err)
	}
	dir := t.TempDir()
	part := filepath.Join(dir, "rec.part1.mkv")
	out := filepath.Join(dir, "rec.mp4")

	const fps = 30
	vf := "[0:v]settb=1/1000000,setpts='PTS-STARTPTS+200000+if(eq(mod(N,4),1),18000,if(gt(N,0)*eq(mod(N,11),0),60000,0))',fps=fps=30:round=near[v]"
	args := []string{
		"-hide_banner", "-loglevel", "error", "-nostdin", "-y",
		"-f", "lavfi", "-i", "testsrc2=size=640x360:rate=30:duration=3",
		"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=3",
		"-filter_complex", vf, "-map", "[v]", "-map", "1:a", "-c:a", "flac",
		"-fps_mode", "passthrough",
	}
	args = append(args, encodeArgs(Encoder{Codec: "libx264"}, fps)...)
	args = append(args, "-flush_packets", "1", "-cluster_time_limit", "1000", "-f", "matroska", part)

	cmd, err := media.Command(context.Background(), "ffmpeg", args...)
	if err != nil {
		t.Fatal(err)
	}
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("segment encode failed: %v: %s", err, string(output))
	}

	sp, ok := segmentSpan(context.Background(), part)
	if !ok {
		t.Fatal("segmentSpan returned false")
	}
	if sp.start < 0.15 || sp.start > 0.25 {
		t.Errorf("segment start = %.3fs, want ~0.200s (preserved for A/V sync)", sp.start)
	}

	if err := join(context.Background(), []string{part}, out); err != nil {
		t.Fatalf("join failed: %v", err)
	}

	probeCmd, err := media.Command(context.Background(), "ffprobe", "-v", "error",
		"-select_streams", "v:0", "-show_entries", "packet=pts_time,dts_time", "-of", "csv=p=0", out)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := probeCmd.Output()
	if err != nil {
		t.Fatalf("ffprobe failed: %v", err)
	}
	var pts []float64
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		f := strings.Split(strings.TrimSpace(line), ",")
		if len(f) < 2 {
			continue
		}
		p, err1 := strconv.ParseFloat(f[0], 64)
		d, err2 := strconv.ParseFloat(f[1], 64)
		if err1 != nil || err2 != nil {
			continue
		}
		if p != d {
			t.Errorf("packet pts=%.6f != dts=%.6f (unexpected B-frame reordering)", p, d)
		}
		pts = append(pts, p)
	}
	if len(pts) < 75 {
		t.Fatalf("got only %d frames for ~2.8s at 30fps", len(pts))
	}
	slices.Sort(pts)
	for i := 1; i < len(pts); i++ {
		dt := pts[i] - pts[i-1]
		if dt < 0.025 || dt > 0.042 {
			t.Errorf("frame %d gap = %.4fs (pts %.4f -> %.4f), want ~0.0333s", i, dt, pts[i-1], pts[i])
		}
	}
}

func TestBoostCaptureProcessIsSafeAndIdempotent(t *testing.T) {
	release := boostCaptureProcess(os.Getpid())
	release()
	release() // calling twice must be a safe no-op
}
