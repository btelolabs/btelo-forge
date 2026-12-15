// Package screentext reads the word under the mouse pointer anywhere on the screen, and says which keys are held,
// so that a word can be looked up by pointing at it.
//
// A word is read the way that knows it best: first from what the program under the pointer tells assistive
// technology (UI Automation on Windows), which gives the exact text, then by recognising the letters in a small
// picture of the screen around the pointer, which works over any program, a picture or a video included.
//
// Everything that depends on the system is behind Adapter, one implementation per system; NewAdapter is this
// system's.
package screentext

import (
	"context"
	"errors"
	"image"
)

// Adapter is what looking up words on the screen needs from a system. Its methods may be called from any goroutine.
type Adapter interface {
	// WordAt reads the word at pt, on the desktop in physical pixels: ErrNoText when there is none there, and
	// ErrUnsupported on a system where words on the screen cannot be read. It returns when ctx ends.
	WordAt(ctx context.Context, pt image.Point) (Word, error)
	// Keys is what the keyboard and mouse buttons are doing now, whichever program is in front.
	Keys() Keys
	// Pointer is where the mouse pointer is on the desktop, in physical pixels.
	Pointer() image.Point
	// Supported reports whether words on the screen can be read on this system.
	Supported() bool
	// Close ends what the adapter started; WordAt is errClosed after it.
	Close()
}

// Source says how a word was read.
type Source int

const (
	Accessibility Source = iota // the program under the pointer gave its text
	Recognized                  // the letters were recognised in a picture of the screen
)

func (s Source) String() string {
	if s == Recognized {
		return "recognized"
	}
	return "accessibility"
}

// Word is the word under the pointer, with the line it is in, which says what it means there.
type Word struct {
	Text   string          // the word, without the punctuation around it
	Line   string          // the line of text it is in, at most maxLine runes around it; holds Text at Index
	Index  int             // where Text starts in Line, in bytes
	Box    image.Rectangle // where the word is on the desktop, in physical pixels
	Source Source
}

// ErrNoText means there is no word under the pointer.
var ErrNoText = errors.New("no text under the pointer")

// errClosed is WordAt's answer once the adapter is closed.
var errClosed = errors.New("the adapter is closed")

// ErrUnsupported means words on the screen cannot be read on this system.
var ErrUnsupported = errors.New("reading text on the screen is not supported on this system")

// Mods are modifier keys held down.
type Mods uint8

const (
	Ctrl Mods = 1 << iota
	Alt
	Shift
	Meta // the Windows key, or Command on macOS
)

// Keys is what the keyboard and mouse buttons are doing at one moment.
type Keys struct {
	Mods    Mods // the modifiers held down
	Others  bool // a key that is not a modifier is held down
	Buttons bool // a mouse button is held down
	Escape  bool // Esc is held down
}

// Only reports whether exactly the modifiers m are held and nothing else: the modifier held on its own, as for a
// lookup, not as part of a shortcut such as Ctrl+C or a Ctrl+click.
func (k Keys) Only(m Mods) bool {
	return m != 0 && k.Mods == m && !k.Others && !k.Buttons
}
