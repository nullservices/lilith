package game

import "sync"

type HID struct {
	gr *MemoryReader
	gi *MemoryInjector

	// inputMu keeps input that depends on a modifier key (Shift held for
	// stand-still attacks, the GetKeyState override) from overlapping with
	// key presses from other goroutines: a belt potion pressed while the
	// attack holds Shift is given to the mercenary instead of drunk.
	inputMu sync.Mutex
}

func NewHID(gr *MemoryReader, gi *MemoryInjector) *HID {
	return &HID{
		gr: gr,
		gi: gi,
	}
}

// WithInputLock runs fn while no modifier-dependent input is in progress.
// fn must not call PressKeyWithModifier or ClickWithModifier.
func (hid *HID) WithInputLock(fn func()) {
	hid.inputMu.Lock()
	defer hid.inputMu.Unlock()
	fn()
}
