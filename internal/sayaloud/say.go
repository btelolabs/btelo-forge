// Package sayaloud says words aloud with the system's own voices, through an Adapter with one implementation per
// system: SAPI on Windows, which also reaches the newer voices Windows installs with each language, and say on
// macOS.
package sayaloud

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"regexp"
	"strings"
)

// Voice is a voice of the system.
type Voice struct {
	ID   string // what Speak is given
	Name string
	Lang string // a BCP 47 tag, such as en-US
}

// Adapter makes the sound of text said aloud; playing it is the caller's, which may keep it.
type Adapter interface {
	// Voices are the voices of the system, read once.
	Voices() []Voice
	// Render is text said in voice (an ID of Voices, or "" for the system's own choice), rate times as fast as
	// usual: 16-bit samples of one channel, Rate a second, little-endian.
	Render(text, voice string, rate float64) ([]byte, error)
	// Supported reports whether this system can speak at all.
	Supported() bool
	// Close lets the system's voice go.
	Close()
}

// Rate is how many samples a second Render gives: enough for every sound of speech, a third of a sound file's
// usual size.
const Rate = 24000

// ErrUnsupported is a system without a voice.
var ErrUnsupported = errors.New("this system has no voice to speak with")

var errClosed = errors.New("sayaloud: closed")

// Speeds bound how fast a voice may be asked to speak.
const (
	MinSpeed = 0.5
	MaxSpeed = 2.0
)

// clampSpeed keeps a speed within MinSpeed and MaxSpeed; an unset one is the usual speed.
func clampSpeed(speed float64) float64 {
	if speed <= 0 || math.IsNaN(speed) {
		return 1
	}
	return min(max(speed, MinSpeed), MaxSpeed)
}

// errNoWave is a sound file that is not 16-bit PCM in a WAVE file.
var errNoWave = errors.New("the voice gave no 16-bit sound")

// waveSamples are the samples of a WAVE file of 16-bit PCM, made one channel at Rate a second if they are not.
func waveSamples(file []byte) ([]byte, error) {
	if len(file) < 12 || string(file[:4]) != "RIFF" || string(file[8:12]) != "WAVE" {
		return nil, errNoWave
	}
	var channels, bits int
	var rate int
	for at := 12; at+8 <= len(file); {
		id, size := string(file[at:at+4]), int(binary.LittleEndian.Uint32(file[at+4:at+8]))
		body := file[at+8 : min(at+8+size, len(file))]
		switch id {
		case "fmt ":
			if len(body) < 16 || binary.LittleEndian.Uint16(body[0:2]) != 1 {
				return nil, errNoWave
			}
			channels = int(binary.LittleEndian.Uint16(body[2:4]))
			rate = int(binary.LittleEndian.Uint32(body[4:8]))
			bits = int(binary.LittleEndian.Uint16(body[14:16]))
		case "data":
			if bits != 16 || channels < 1 || rate <= 0 {
				return nil, errNoWave
			}
			return Resample(Mono(body, channels), rate, Rate), nil
		}
		at += 8 + size + size%2
	}
	return nil, errNoWave
}

// Mono is 16-bit samples of channels channels, interleaved, mixed into one.
func Mono(pcm []byte, channels int) []byte {
	if channels <= 1 {
		return pcm
	}
	frame := 2 * channels
	out := make([]byte, 0, len(pcm)/channels)
	for i := 0; i+frame <= len(pcm); i += frame {
		sum := 0
		for c := range channels {
			sum += int(int16(binary.LittleEndian.Uint16(pcm[i+2*c:])))
		}
		out = binary.LittleEndian.AppendUint16(out, uint16(int16(sum/channels)))
	}
	return out
}

// Resample is 16-bit samples of one channel at from a second, at to a second, drawn straight between neighbours.
func Resample(pcm []byte, from, to int) []byte {
	n := len(pcm) / 2
	if from == to || n == 0 {
		return pcm[:2*n]
	}
	sample := func(i int) float64 { return float64(int16(binary.LittleEndian.Uint16(pcm[2*min(i, n-1):]))) }
	m := int(int64(n) * int64(to) / int64(from))
	out := make([]byte, 0, 2*m)
	for j := range m {
		x := float64(j) * float64(from) / float64(to)
		i := int(x)
		v := sample(i) + (sample(i+1)-sample(i))*(x-float64(i))
		out = binary.LittleEndian.AppendUint16(out, uint16(int16(math.Round(v))))
	}
	return out
}

// Pick is the voice for a language: the first voice whose tag is lang, else the first of the same language in
// another region (en-GB for en-US, zh-CN for zh-Hans); "" when there is none, which leaves the choice to the system.
func Pick(voices []Voice, lang string) string {
	if lang == "" {
		return ""
	}
	for _, v := range voices {
		if strings.EqualFold(v.Lang, lang) {
			return v.ID
		}
	}
	primary := Primary(lang)
	for _, v := range voices {
		if Primary(v.Lang) == primary {
			return v.ID
		}
	}
	return ""
}

// Primary is the language of a tag without its script or region, lowercase: "zh" for zh-Hans-CN.
func Primary(tag string) string {
	tag, _, _ = strings.Cut(strings.ReplaceAll(tag, "_", "-"), "-")
	return strings.ToLower(tag)
}

// Find is the voice with id, if the system has it.
func Find(voices []Voice, id string) (Voice, bool) {
	for _, v := range voices {
		if v.ID == id {
			return v, true
		}
	}
	return Voice{}, false
}

// sayVoice is a line of say -v '?': the name, which may hold spaces, the locale and a sample after #.
var sayVoice = regexp.MustCompile(`^(.+?)\s+([a-z]{2,3}[_-][A-Za-z0-9_-]+)\s+#`)

// parseSayVoices reads the voices say lists.
func parseSayVoices(out []byte) []Voice {
	var voices []Voice
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		m := sayVoice.FindStringSubmatch(sc.Text())
		if m == nil {
			continue
		}
		name := strings.TrimSpace(m[1])
		voices = append(voices, Voice{ID: name, Name: name, Lang: strings.ReplaceAll(m[2], "_", "-")})
	}
	return voices
}
