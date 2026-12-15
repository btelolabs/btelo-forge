package screentext

import (
	"image"
	"strings"
	"unicode"
	"unsafe"

	"github.com/btelolabs/btelo-forge/internal/com"
)

var (
	clsidCUIAutomation8   = com.MustGUID("e22ad333-b25f-460c-83d0-0581107395c9")
	clsidCUIAutomation    = com.MustGUID("ff48dba4-60ef-4201-aa87-54103eef594e")
	iidIUIAutomation2     = com.MustGUID("34723aff-0c9d-49d0-9896-7ab52df8cd8a")
	iidIUIAutomation      = com.MustGUID("30cbe57d-d9d0-452a-ab13-7ac5ac4825ee")
	iidIUIAutomationTextP = com.MustGUID("32eba289-3583-42c9-9c59-3b6d9a1e9b6a")
)

// Method places in the interfaces' tables, from UIAutomationClient.h.
const (
	uiaElementFromPoint    = 7  // IUIAutomation
	uiaControlViewWalker   = 14 // IUIAutomation
	uiaPutConnectTimeout   = 61 // IUIAutomation2
	uiaPutTransactTimeout  = 63 // IUIAutomation2
	walkerParent           = 3  // IUIAutomationTreeWalker
	elementPatternAs       = 14 // IUIAutomationElement.GetCurrentPatternAs
	textRangeFromPoint     = 3  // IUIAutomationTextPattern
	rangeClone             = 3  // IUIAutomationTextRange
	rangeExpand            = 6
	rangeBoundingRects     = 10
	rangeGetText           = 12
	rangeMoveEndpointRange = 15

	uiaTextPatternID = 10014
	textUnitWord     = 2
	textUnitLine     = 3
	endpointStart    = 0
	endpointEnd      = 1

	// patternLevels is how far up from the element under the pointer a text pattern is looked for: a browser's
	// page has it on the document, not on the run of text under the pointer.
	patternLevels = 12
)

// automation is UI Automation, made once for the reading thread.
type automation struct {
	uia    *com.Object
	walker *com.Object
}

func newAutomation() (*automation, error) {
	uia, err := com.Create(clsidCUIAutomation8, iidIUIAutomation2)
	if err == nil {
		// A program that does not answer would hold the reading for the default of 20 seconds or more.
		uia.Call(uiaPutConnectTimeout, 600)
		uia.Call(uiaPutTransactTimeout, 1200)
	} else if uia, err = com.Create(clsidCUIAutomation, iidIUIAutomation); err != nil {
		return nil, err
	}
	walker, err := uia.Out("ControlViewWalker", uiaControlViewWalker)
	if err != nil {
		uia.Release()
		return nil, err
	}
	return &automation{uia: uia, walker: walker}, nil
}

func (a *automation) close() {
	a.walker.Release()
	a.uia.Release()
}

// wordAt asks the program under pt for the word there; false when it has no text there to give, or what it gives
// is not a word under pt, as some programs answer with the nearest text or the whole of a box.
func (a *automation) wordAt(pt image.Point) (Word, bool) {
	el, err := a.uia.Out("ElementFromPoint", uiaElementFromPoint, pointArgs(pt)...)
	if err != nil {
		return Word{}, false
	}
	var pattern *com.Object
	for range patternLevels {
		pattern, _ = el.Out("GetCurrentPatternAs", elementPatternAs, uiaTextPatternID, uintptr(unsafe.Pointer(&iidIUIAutomationTextP)))
		if pattern != nil {
			break
		}
		parent, err := a.walker.Out("GetParentElement", walkerParent, uintptr(unsafe.Pointer(el)))
		el.Release()
		if err != nil {
			return Word{}, false
		}
		el = parent
	}
	el.Release()
	if pattern == nil {
		return Word{}, false
	}
	defer pattern.Release()
	word, err := pattern.Out("RangeFromPoint", textRangeFromPoint, pointArgs(pt)...)
	if err != nil {
		return Word{}, false
	}
	defer word.Release()
	if com.HResult("ExpandToEnclosingUnit", word.Call(rangeExpand, textUnitWord)) != nil {
		return Word{}, false
	}
	box, ok := boxAt(rangeRects(word), pt)
	if !ok {
		return Word{}, false
	}
	raw := rangeText(word, 256)
	text, off := cleanWord(raw)
	if text == "" || strings.ContainsFunc(text, unicode.IsSpace) {
		return Word{}, false // a unit wider than a word; recognising the picture finds the word itself
	}
	w := Word{Text: text, Line: text, Box: box, Source: Accessibility}
	if line, err := word.Out("Clone", rangeClone); err == nil {
		defer line.Release()
		if com.HResult("ExpandToEnclosingUnit", line.Call(rangeExpand, textUnitLine)) == nil {
			full := rangeText(line, 4*maxLine)
			// What comes before the word: the line with its end moved to where the word starts.
			if com.HResult("MoveEndpointByRange", line.Call(rangeMoveEndpointRange, endpointEnd, uintptr(unsafe.Pointer(word)), endpointStart)) == nil {
				before := len(rangeText(line, 4*maxLine))
				if at := before + off; at+len(text) <= len(full) && full[at:at+len(text)] == text {
					w.Line, w.Index = clampLine(full, at, len(text))
				}
			}
		}
	}
	return w, true
}

// rangeText is a range's text, at most max UTF-16 units.
func rangeText(r *com.Object, max int) string {
	var p *uint16
	if com.HResult("GetText", r.Call(rangeGetText, uintptr(max), uintptr(unsafe.Pointer(&p)))) != nil {
		return ""
	}
	return bstr(p)
}

func rangeRects(r *com.Object) []image.Rectangle {
	var sa uintptr
	if com.HResult("GetBoundingRectangles", r.Call(rangeBoundingRects, uintptr(unsafe.Pointer(&sa)))) != nil {
		return nil
	}
	return rectsOf(sa)
}

// boxAt is the one of a word's rectangles (more than one where it is broken across lines) that pt is on.
func boxAt(rects []image.Rectangle, pt image.Point) (image.Rectangle, bool) {
	for _, r := range rects {
		if near(r, pt) {
			return r, true
		}
	}
	return image.Rectangle{}, false
}
