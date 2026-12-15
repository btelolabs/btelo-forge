package screentext

import (
	"image"
	"unsafe"
)

var (
	getAsyncKeyState = user32.NewProc("GetAsyncKeyState")
	getCursorPos     = user32.NewProc("GetCursorPos")
)

// Virtual-key codes.
const (
	vkShift, vkControl, vkMenu = 0x10, 0x11, 0x12
	vkEscape                   = 0x1b
	vkLWin, vkRWin             = 0x5b, 0x5c
)

// notOthers are the keys that do not count as another key held with a modifier: the mouse buttons (counted apart),
// the modifiers themselves, left and right, and the keys an input method holds on its own.
var notOthers = func() (set [256]bool) {
	for _, vk := range []int{0x01, 0x02, 0x04, 0x05, 0x06, vkShift, vkControl, vkMenu, vkLWin, vkRWin, 0xa0, 0xa1, 0xa2, 0xa3, 0xa4, 0xa5,
		0x15, 0x16, 0x17, 0x18, 0x19, 0x1a, 0xe5, 0xff} {
		set[vk] = true
	}
	return
}()

func down(vk int) bool {
	r, _, _ := getAsyncKeyState.Call(uintptr(vk))
	return r&0x8000 != 0
}

func (*windowsAdapter) Keys() Keys {
	var k Keys
	if down(vkControl) {
		k.Mods |= Ctrl
	}
	if down(vkMenu) {
		k.Mods |= Alt
	}
	if down(vkShift) {
		k.Mods |= Shift
	}
	if down(vkLWin) || down(vkRWin) {
		k.Mods |= Meta
	}
	k.Escape = down(vkEscape)
	for _, vk := range []int{0x01, 0x02, 0x04, 0x05, 0x06} {
		if down(vk) {
			k.Buttons = true
			break
		}
	}
	for vk := 0x08; vk < 0xff; vk++ {
		if !notOthers[vk] && down(vk) {
			k.Others = true
			break
		}
	}
	return k
}

func (*windowsAdapter) Pointer() image.Point {
	var p struct{ X, Y int32 }
	getCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	return image.Pt(int(p.X), int(p.Y))
}
