package media

import (
	"context"
	"errors"
	"strconv"
)

// voiceBitrate is enough for a voice saying a word to sound as it was said: a word is a few kilobytes.
const voiceBitrate = "32k"

// OpusFromPCM compresses 16-bit samples of one channel, rate a second, into Opus in an Ogg file, as a word said
// aloud is kept.
func OpusFromPCM(ctx context.Context, pcm []byte, rate int) ([]byte, error) {
	if len(pcm) < 2 {
		return nil, errors.New("no sound to compress")
	}
	return runInput(ctx, pcm, "ffmpeg", "-v", "error", "-f", "s16le", "-ar", strconv.Itoa(rate), "-ac", "1", "-i", "pipe:0",
		"-c:a", "libopus", "-b:a", voiceBitrate, "-application", "voip", "-f", "ogg", "pipe:1")
}

// DecodePCM is a sound file held in memory as 16-bit samples, rate a second, of channels channels, interleaved.
func DecodePCM(ctx context.Context, file []byte, rate, channels int) ([]byte, error) {
	if len(file) == 0 {
		return nil, errors.New("no sound to decode")
	}
	return runInput(ctx, file, "ffmpeg", "-v", "error", "-i", "pipe:0", "-vn",
		"-f", "s16le", "-ar", strconv.Itoa(rate), "-ac", strconv.Itoa(channels), "pipe:1")
}
