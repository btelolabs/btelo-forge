package sayaloud

import (
	"math"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"github.com/btelolabs/btelo-forge/internal/com"
)

// SAPI's classes and interfaces, and the places of the methods used in their tables (sapi.h of the Windows SDK).
var (
	clsidSpVoice               = com.MustGUID("96749377-3391-11D2-9EE3-00C04F797396")
	iidISpVoice                = com.MustGUID("6C44DF74-72B9-4992-A1EC-EF996E0422D4")
	clsidSpObjectTokenCategory = com.MustGUID("A910187F-0C7A-45AC-92CC-59EDAFB77B53")
	iidISpObjectTokenCategory  = com.MustGUID("2D3D3845-39AF-4850-BBF9-40B49780011D")
	kernel32                   = syscall.NewLazyDLL("kernel32.dll")
	lcidToLocaleName           = kernel32.NewProc("LCIDToLocaleName")
	globalSize                 = kernel32.NewProc("GlobalSize")
	globalLock                 = kernel32.NewProc("GlobalLock")
	globalUnlock               = kernel32.NewProc("GlobalUnlock")
	clsidSpStream              = com.MustGUID("715D9C59-4442-11D2-9605-00C04F8EE628")
	iidISpStream               = com.MustGUID("12E3CCA9-7518-44C5-A5E7-BA5A79CB929E")
	formatWaveEx               = com.MustGUID("C31ADBAE-527F-4FF5-A230-F62BB61FF70C") // SPDFID_WaveFormatEx
	ole32                      = syscall.NewLazyDLL("ole32.dll")
	createStreamOnGlobal       = ole32.NewProc("CreateStreamOnHGlobal")
	globalFromStream           = ole32.NewProc("GetHGlobalFromStream")
)

const (
	dataKeyGetStringValue = 6  // ISpDataKey, which ISpObjectToken and ISpObjectTokenCategory begin with
	dataKeyOpenKey        = 9  //
	categorySetID         = 15 // ISpObjectTokenCategory
	categoryEnumTokens    = 18 //
	tokenGetID            = 16 // ISpObjectToken
	enumItem              = 7  // IEnumSpObjectTokens
	enumGetCount          = 8  //
	voiceSetOutput        = 13 // ISpVoice
	voiceSetVoice         = 18 //
	voiceSpeak            = 20 //
	voiceSetRate          = 28 //
	streamSetBaseStream   = 15 // ISpStream
	streamClose           = 18 //

	speakIsNotXML = 1 << 4 // SPF_IS_NOT_XML: the text is said as it is written, not read as markup
	voicesOneCore = `HKEY_LOCAL_MACHINE\SOFTWARE\Microsoft\Speech_OneCore\Voices`
	voicesDesktop = `HKEY_LOCAL_MACHINE\SOFTWARE\Microsoft\Speech\Voices` // SPCAT_VOICES
	desktopSuffix = " Desktop"
)

// NewAdapter is the system's adapter: SAPI, on a thread of its own in the apartment it needs, one thing at a time.
func NewAdapter() Adapter {
	w := &windowsAdapter{jobs: make(chan func(*sapi)), done: make(chan struct{}), ready: make(chan struct{})}
	go w.run()
	<-w.ready
	return w
}

type windowsAdapter struct {
	jobs  chan func(*sapi)
	done  chan struct{}
	ready chan struct{}
	err   error // why SAPI could not be started; set before ready closes
	once  sync.Once
	stop  chan struct{}
}

// sapi is the voice and the voices, used only on the adapter's thread.
type sapi struct {
	voice  *com.Object
	tokens map[string]*com.Object // the voices listed, by ID, kept to be chosen
	voices []Voice
	listed bool
	chosen string // the voice set on voice
}

func (w *windowsAdapter) run() {
	defer close(w.done)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	w.stop = make(chan struct{})
	leave, err := com.Apartment()
	if err != nil {
		w.err = err
		close(w.ready)
		return
	}
	defer leave()
	voice, err := com.Create(clsidSpVoice, iidISpVoice)
	if err != nil {
		w.err = err
		close(w.ready)
		return
	}
	s := &sapi{voice: voice, tokens: map[string]*com.Object{}}
	defer s.close()
	close(w.ready)
	for {
		select {
		case <-w.stop:
			return
		case job := <-w.jobs:
			job(s)
		}
	}
}

// do runs f on the adapter's thread and waits for it; false if the adapter is closed or never started.
func (w *windowsAdapter) do(f func(*sapi)) bool {
	if w.err != nil {
		return false
	}
	finished := make(chan struct{})
	select {
	case w.jobs <- func(s *sapi) { f(s); close(finished) }:
	case <-w.done:
		return false
	}
	<-finished
	return true
}

func (w *windowsAdapter) Supported() bool { return w.err == nil }

func (w *windowsAdapter) Voices() []Voice {
	var voices []Voice
	w.do(func(s *sapi) { voices = s.list() })
	return voices
}

func (w *windowsAdapter) Render(text, voice string, speed float64) ([]byte, error) {
	if w.err != nil {
		return nil, w.err
	}
	var pcm []byte
	var err error
	if !w.do(func(s *sapi) { pcm, err = s.render(text, voice, speed) }) {
		return nil, errClosed
	}
	return pcm, err
}

func (w *windowsAdapter) Close() {
	w.once.Do(func() {
		if w.err == nil {
			close(w.stop)
		}
	})
	<-w.done
}

func (s *sapi) close() {
	for _, t := range s.tokens {
		t.Release()
	}
	s.voice.Release()
}

// list reads the voices once: the newer ones Windows installs with a language first, then the older desktop ones
// that are not the same voice again.
func (s *sapi) list() []Voice {
	if s.listed {
		return s.voices
	}
	s.listed = true
	names := map[string]bool{}
	for _, category := range []string{voicesOneCore, voicesDesktop} {
		for _, v := range s.category(category) {
			name := strings.TrimSuffix(v.Name, desktopSuffix)
			if names[name] {
				s.tokens[v.ID].Release()
				delete(s.tokens, v.ID)
				continue
			}
			names[name] = true
			v.Name = name
			s.voices = append(s.voices, v)
		}
	}
	return s.voices
}

// category reads the voices of one category; one that cannot be read has none.
func (s *sapi) category(id string) []Voice {
	cat, err := com.Create(clsidSpObjectTokenCategory, iidISpObjectTokenCategory)
	if err != nil {
		return nil
	}
	defer cat.Release()
	if com.HResult("SetId", cat.Call(categorySetID, uintptr(unsafe.Pointer(com.Str(id))), 0)) != nil {
		return nil
	}
	enum, err := cat.Out("EnumTokens", categoryEnumTokens, 0, 0)
	if err != nil {
		return nil
	}
	defer enum.Release()
	var n uint32
	if com.HResult("GetCount", enum.Call(enumGetCount, uintptr(unsafe.Pointer(&n)))) != nil {
		return nil
	}
	var voices []Voice
	for i := range n {
		tok, err := enum.Out("Item", enumItem, uintptr(i))
		if err != nil {
			continue
		}
		v, ok := tokenVoice(tok)
		if !ok || s.tokens[v.ID] != nil {
			tok.Release()
			continue
		}
		s.tokens[v.ID] = tok
		voices = append(voices, v)
	}
	return voices
}

// tokenVoice reads a voice's ID, name and language from its token.
func tokenVoice(tok *com.Object) (Voice, bool) {
	id, err := tok.OutString("GetId", tokenGetID)
	if err != nil || id == "" {
		return Voice{}, false
	}
	// The short name of its attributes, such as "Microsoft Huihui"; the token's own says the language as well.
	v := Voice{ID: id}
	if attrs, err := tok.Out("OpenKey", dataKeyOpenKey, uintptr(unsafe.Pointer(com.Str("Attributes")))); err == nil {
		v.Name, _ = attrs.OutString("GetStringValue", dataKeyGetStringValue, uintptr(unsafe.Pointer(com.Str("Name"))))
		if lang, err := attrs.OutString("GetStringValue", dataKeyGetStringValue, uintptr(unsafe.Pointer(com.Str("Language")))); err == nil {
			v.Lang = localeOf(lang)
		}
		attrs.Release()
	}
	if v.Name == "" {
		v.Name, _ = tok.OutString("GetStringValue", dataKeyGetStringValue, 0)
	}
	if v.Name == "" {
		v.Name = id[strings.LastIndexAny(id, `\`)+1:]
	}
	return v, true
}

// localeOf is the tag of a voice's Language attribute, Windows' language numbers in hexadecimal separated by
// semicolons, of which the first is the voice's own: 409 is en-US.
func localeOf(attr string) string {
	first, _, _ := strings.Cut(attr, ";")
	lcid, err := strconv.ParseUint(strings.TrimSpace(first), 16, 32)
	if err != nil {
		return ""
	}
	var buf [85]uint16 // LOCALE_NAME_MAX_LENGTH
	n, _, _ := lcidToLocaleName.Call(uintptr(lcid), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0)
	if n == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:])
}

// waveFormat is WAVEFORMATEX, laid out as Windows has it.
type waveFormat struct {
	tag, channels        uint16
	rate, bytesPerSecond uint32
	blockAlign, bitDepth uint16
	extra                uint16
}

// render says text in voice at speed into memory, as Render gives it.
func (s *sapi) render(text, voice string, speed float64) ([]byte, error) {
	s.list()
	if voice != s.chosen {
		var token uintptr
		if t := s.tokens[voice]; t != nil {
			token = uintptr(unsafe.Pointer(t))
		}
		// An unknown voice, or none, is the system's own choice.
		if err := com.HResult("SetVoice", s.voice.Call(voiceSetVoice, token)); err != nil {
			return nil, err
		}
		s.chosen = voice
	}
	if err := com.HResult("SetRate", s.voice.Call(voiceSetRate, uintptr(int32(sapiRate(speed))))); err != nil {
		return nil, err
	}
	var mem *com.Object
	if err := com.HResult("CreateStreamOnHGlobal", must(createStreamOnGlobal.Call(0, 1, uintptr(unsafe.Pointer(&mem))))); err != nil {
		return nil, err
	}
	defer mem.Release()
	stream, err := com.Create(clsidSpStream, iidISpStream)
	if err != nil {
		return nil, err
	}
	defer stream.Release()
	f := waveFormat{tag: 1, channels: 1, rate: Rate, bytesPerSecond: Rate * 2, blockAlign: 2, bitDepth: 16}
	if err := com.HResult("SetBaseStream", stream.Call(streamSetBaseStream, uintptr(unsafe.Pointer(mem)), uintptr(unsafe.Pointer(&formatWaveEx)), uintptr(unsafe.Pointer(&f)))); err != nil {
		return nil, err
	}
	if err := com.HResult("SetOutput", s.voice.Call(voiceSetOutput, uintptr(unsafe.Pointer(stream)), 1)); err != nil {
		return nil, err
	}
	err = com.HResult("Speak", s.voice.Call(voiceSpeak, uintptr(unsafe.Pointer(com.Str(text))), speakIsNotXML, 0))
	stream.Call(streamClose)
	s.voice.Call(voiceSetOutput, 0, 1) // let go of the stream
	if err != nil {
		return nil, err
	}
	var h uintptr
	if err := com.HResult("GetHGlobalFromStream", must(globalFromStream.Call(uintptr(unsafe.Pointer(mem)), uintptr(unsafe.Pointer(&h))))); err != nil {
		return nil, err
	}
	// The stream's memory may be larger than what was written; the stream's end is where the sound ends.
	end, err := streamEnd(mem)
	if err != nil {
		return nil, err
	}
	n, _, _ := globalSize.Call(h)
	p, _, _ := globalLock.Call(h)
	if p == 0 {
		return nil, errNoWave
	}
	defer globalUnlock.Call(h)
	size := min(int(n), end) &^ 1
	return append([]byte(nil), unsafe.Slice(*(**byte)(unsafe.Pointer(&p)), size)...), nil
}

// streamEnd is where a stream's position is, which after writing is how much was written.
func streamEnd(stream *com.Object) (int, error) {
	const seek, fromCurrent = 5, 1 // IStream::Seek, STREAM_SEEK_CUR
	var at uint64
	if err := com.HResult("Seek", stream.Call(seek, 0, fromCurrent, uintptr(unsafe.Pointer(&at)))); err != nil {
		return 0, err
	}
	return int(at), nil
}

func must(r, _ uintptr, _ error) uintptr { return r }

// sapiRate is SAPI's rate for a speed: from -10, a third of the usual, to 10, three times it.
func sapiRate(speed float64) int {
	return int(math.Round(min(max(10*math.Log(clampSpeed(speed))/math.Log(3), -10), 10)))
}
