package media

import (
	"context"
	"encoding/binary"
	"math"
	"testing"
)

func TestAWordKeptAsOpusComesBackAsItWasSaid(t *testing.T) {
	if Available() != nil {
		t.Skip("ffmpeg is not here")
	}
	// Half a second of a 440 Hz tone at 24000 samples a second.
	const rate = 24000
	var pcm []byte
	for i := range rate / 2 {
		pcm = binary.LittleEndian.AppendUint16(pcm, uint16(int16(8000*math.Sin(2*math.Pi*440*float64(i)/rate))))
	}
	ctx := context.Background()
	opus, err := OpusFromPCM(ctx, pcm, rate)
	if err != nil {
		t.Fatal(err)
	}
	if len(opus) > len(pcm)/5 || string(opus[:4]) != "OggS" {
		t.Fatalf("%d bytes of Opus for %d of samples, starting %q", len(opus), len(pcm), opus[:4])
	}
	back, err := DecodePCM(ctx, opus, 48000, 2)
	if err != nil {
		t.Fatal(err)
	}
	// Twice the samples, two channels: four times the bytes, give or take the codec's frames.
	if want := 4 * len(pcm); len(back) < want*9/10 || len(back) > want*12/10 {
		t.Fatalf("%d bytes back, want about %d", len(back), want)
	}
	energy := 0.0
	for i := 0; i+1 < len(back); i += 2 {
		v := float64(int16(binary.LittleEndian.Uint16(back[i:])))
		energy += v * v
	}
	if rms := math.Sqrt(energy / float64(len(back)/2)); rms < 3000 {
		t.Fatalf("the tone came back at %.0f, not about 5600", rms)
	}
	if _, err := OpusFromPCM(ctx, nil, rate); err == nil {
		t.Fatal("compressed nothing")
	}
	if _, err := DecodePCM(ctx, []byte("not a sound"), 48000, 2); err == nil {
		t.Fatal("decoded something that is no sound")
	}
}
