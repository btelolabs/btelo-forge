package ui

import (
	"bytes"
	"context"
	"encoding/binary"
	"strconv"
	"sync"

	"github.com/btelolabs/btelo-forge/internal/media"
	"github.com/btelolabs/btelo-forge/internal/sayaloud"
	"github.com/btelolabs/btelo-forge/internal/translate"
	"github.com/btelolabs/btelo-forge/internal/wave"
)

// Saying words aloud: a voice of the system (sayaloud.Adapter) makes the sound of a word, which is played here and
// kept in the lookup store, compressed, so that a word said again is not made again.

// lookupSay is the voice of translating on the screen.
type lookupSay struct {
	mu      sync.Mutex
	adapter sayaloud.Adapter // made when first needed
	voices  []sayaloud.Voice // read in the background when the tab first needs them
	listing bool
	listed  bool
	stop    chan struct{} // ends the word being played; nil when none is
}

// lookupPlay plays 16-bit stereo samples at wave.Rate until they end or stop is closed; tests give one of their own.
var lookupPlay = func(pcm []byte, stop <-chan struct{}) error {
	out, err := wave.Open()
	if err != nil {
		return err
	}
	defer out.Close()
	return out.Play(bytes.NewReader(pcm), stop)
}

// voice is the adapter, made when first needed; the caller holds mu.
func (s *lookupSay) voice() sayaloud.Adapter {
	if s.adapter == nil {
		s.adapter = newSayAdapter()
	}
	return s.adapter
}

// lookupVoices are the system's voices, read in the background the first time they are asked for, nil until then.
func (a *App) lookupVoices() []sayaloud.Voice {
	s := &a.look.say
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.listed && !s.listing {
		s.listing = true
		ad := s.voice()
		a.background(func(context.Context) {
			voices := ad.Voices()
			s.mu.Lock()
			s.voices, s.listed, s.listing = voices, true, false
			s.mu.Unlock()
			a.requestFrame()
		})
	}
	return s.voices
}

// lookupCanSay reports whether this system has a voice at all.
func (a *App) lookupCanSay() bool {
	s := &a.look.say
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.voice().Supported()
}

// lookupSayWord says a word looked up, in the voice and at the speed chosen, or one of the word's language.
func (a *App) lookupSayWord(word string) {
	l := a.settings.Lookup
	a.lookupSayIn(word, l.Voice, translate.Spoken(l.from(), word).Code, l.Rate)
}

// lookupSayShown says the word whose answer is shown, or else the last word looked up.
func (a *App) lookupSayShown() {
	s := &a.look
	switch {
	case s.shown != nil && s.shown.note == "" && s.shown.word.Text != "":
		a.lookupSayWord(s.shown.word.Text)
	case len(s.history) > 0:
		a.lookupSayWord(s.history[0].Word)
	}
}

// lookupSayIn says text in voice, or when that is "" or gone, in a voice of lang, speed times as fast as usual. The
// word said before stops. The sound comes from the store when it was made before, and is kept there when it is new.
func (a *App) lookupSayIn(text, voice, lang string, speed float64) {
	s := &a.look.say
	s.mu.Lock()
	if s.stop != nil {
		close(s.stop)
	}
	stop := make(chan struct{})
	s.stop = stop
	ad := s.voice()
	s.mu.Unlock()
	store := a.lookupStore()
	a.background(func(ctx context.Context) {
		defer func() {
			s.mu.Lock()
			if s.stop == stop {
				s.stop = nil
			}
			s.mu.Unlock()
		}()
		voices := ad.Voices()
		if _, ok := sayaloud.Find(voices, voice); !ok {
			voice = sayaloud.Pick(voices, lang)
		}
		key := lookupSoundKey(text, voice, speed)
		var pcm []byte
		if kept, ok := store.sound(key); ok {
			if decoded, err := media.DecodePCM(ctx, kept, wave.Rate, 2); err == nil {
				pcm = decoded
			}
		}
		var made []byte
		if pcm == nil {
			var err error
			if made, err = ad.Render(text, voice, speed); err != nil {
				a.logError("lookup", "a word could not be said", err)
				return
			}
			pcm = toWave(made)
		}
		if err := lookupPlay(pcm, stop); err != nil && err != wave.ErrStopped {
			a.logError("lookup", "a word could not be played", err)
		}
		if made != nil {
			if opus, err := media.OpusFromPCM(ctx, made, sayaloud.Rate); err == nil {
				store.putSound(key, opus)
			} else {
				a.logError("lookup", "a word said could not be kept", err)
			}
		}
	})
}

// lookupSoundKey is what the sound of text said in voice at speed is kept under.
func lookupSoundKey(text, voice string, speed float64) string {
	if speed <= 0 {
		speed = 1
	}
	return voice + "\x00" + strconv.FormatFloat(speed, 'f', 2, 64) + "\x00" + text
}

// toWave is one channel of 16-bit samples at sayaloud.Rate as wave plays them: two channels at wave.Rate.
func toWave(pcm []byte) []byte {
	up := sayaloud.Resample(pcm, sayaloud.Rate, wave.Rate)
	out := make([]byte, 0, 2*len(up))
	for i := 0; i+1 < len(up); i += 2 {
		v := binary.LittleEndian.Uint16(up[i:])
		out = binary.LittleEndian.AppendUint16(binary.LittleEndian.AppendUint16(out, v), v)
	}
	return out
}

// lookupSayStop stops the word being said.
func (a *App) lookupSayStop() {
	s := &a.look.say
	s.mu.Lock()
	if s.stop != nil {
		close(s.stop)
		s.stop = nil
	}
	s.mu.Unlock()
}

// close stops what is said and lets the voice go, with the app.
func (s *lookupSay) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stop != nil {
		close(s.stop)
		s.stop = nil
	}
	if s.adapter != nil {
		s.adapter.Close()
		s.adapter = nil
	}
}
