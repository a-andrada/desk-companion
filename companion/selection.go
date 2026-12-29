package main

// Reads the text that is selected in the program in front. Windows has no direct way
// to ask for it, so she lets that program copy it and then puts back what the user
// had on the clipboard.

import (
	"log"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unicode"
	"unsafe"
)

const (
	hotkeyPressed = 0x0312 // the message Windows sends for a global shortcut
	readKey       = 1      // and the number of ours, in wParam
	mostLetters   = 3000

	plainText = 13 // clipboard formats
	dib       = 8
	dibV5     = 17
	fileList  = 15
	drawing   = 14
)

var (
	openClipboard    = user32.NewProc("OpenClipboard")
	closeClipboard   = user32.NewProc("CloseClipboard")
	emptyClipboard   = user32.NewProc("EmptyClipboard")
	getClipboardData = user32.NewProc("GetClipboardData")
	setClipboardData = user32.NewProc("SetClipboardData")
	enumFormats      = user32.NewProc("EnumClipboardFormats")
	clipboardNumber  = user32.NewProc("GetClipboardSequenceNumber")
	registerFormat   = user32.NewProc("RegisterClipboardFormatW")
	globalAlloc      = kernel32.NewProc("GlobalAlloc")
	globalFree       = kernel32.NewProc("GlobalFree")
	globalLock       = kernel32.NewProc("GlobalLock")
	globalUnlock     = kernel32.NewProc("GlobalUnlock")
	globalSize       = kernel32.NewProc("GlobalSize")
	copyDrawing      = gdi32.NewProc("CopyEnhMetaFileW")
	deleteDrawing    = gdi32.NewProc("DeleteEnhMetaFile")
)

// registerReadKey asks for Ctrl+Alt+R. False if another program has it already.
func registerReadKey(window uintptr) bool {
	const alt, ctrl, noRepeat = 0x1, 0x2, 0x4000
	return call(user32.NewProc("RegisterHotKey"), window, readKey, alt|ctrl|noRepeat, 'R') != 0
}

func unregisterReadKey(window uintptr) {
	call(user32.NewProc("UnregisterHotKey"), window, readKey)
}

// Tests put something else here, so that they never touch the real keyboard.
var keysAreUp, askForCopy = shortcutLetGo, pressCopy

var reading atomic.Bool

// readSelection hands over the selected text, or "" if there is none or if it could
// not be had without harming the clipboard.
func readSelection(window uintptr, done func(text string)) {
	if !reading.CompareAndSwap(false, true) {
		later(func() { done("") }) // still busy with the last one
		return
	}
	go func() {
		runtime.LockOSThread() // the clipboard belongs to the thread that opened it
		found := copySelection(window)
		reading.Store(false)
		later(func() { done(found) })
	}()
}

func copySelection(window uintptr) string {
	if !waitFor(1500*time.Millisecond, keysAreUp) {
		return ""
	}
	kept, before, ok := saveClipboard(window)
	if !ok {
		log.Print("the clipboard is busy or holds something that cannot be put back, so the selection was not read")
		return ""
	}
	if !askForCopy() {
		kept.free()
		return ""
	}
	// Some programs fill the clipboard in several steps, so wait until it has been
	// still for a moment, and look again if there is no text yet.
	found, seen, end := "", before, time.Now().Add(700*time.Millisecond)
	for found == "" && time.Now().Before(end) {
		time.Sleep(40 * time.Millisecond)
		number := call(clipboardNumber)
		if number == before || number != seen {
			seen = number
			continue
		}
		if tryClipboard(window) {
			if found = clipboardText(); found != "" {
				kept.putBack() // in the same go, so that nobody gets in between
			}
			call(closeClipboard)
		}
	}
	switch {
	case found != "":
	case call(clipboardNumber) == before:
		kept.free() // nothing was copied, so the clipboard is as it was
	case takeClipboard(window):
		found = clipboardText()
		kept.putBack()
		call(closeClipboard)
	default:
		kept.free()
		log.Print("another program held on to the clipboard; it could not be put back")
	}
	return shorten(found, mostLetters)
}

func waitFor(long time.Duration, ready func() bool) bool {
	for end := time.Now().Add(long); !ready(); time.Sleep(15 * time.Millisecond) {
		if time.Now().After(end) {
			return false
		}
	}
	return true
}

// --- Keys --------------------------------------------------------------------

func shortcutLetGo() bool {
	const shift, ctrl, alt, leftWin, rightWin = 0x10, 0x11, 0x12, 0x5B, 0x5C
	for _, key := range []uintptr{shift, ctrl, alt, leftWin, rightWin, 'R'} {
		if call(user32.NewProc("GetAsyncKeyState"), key)&0x8000 != 0 {
			return false
		}
	}
	return true
}

// keyPress is laid out the way SendInput wants it.
type keyPress struct {
	kind        uint32
	_           uint32
	code, scan  uint16
	flags, time uint32
	extra       uintptr
	_           [8]byte
}

// pressCopy presses Ctrl+Insert. Ctrl+C would stop a program running in a terminal.
func pressCopy() bool {
	const keyboard, extended, up = 1, 1, 2
	keys := []keyPress{
		{kind: keyboard, code: 0x11, scan: 0x1D},
		{kind: keyboard, code: 0x2D, scan: 0x52, flags: extended},
		{kind: keyboard, code: 0x2D, scan: 0x52, flags: extended | up},
		{kind: keyboard, code: 0x11, scan: 0x1D, flags: up},
	}
	return call(user32.NewProc("SendInput"), uintptr(len(keys)), uintptr(unsafe.Pointer(&keys[0])), unsafe.Sizeof(keys[0])) != 0
}

// --- The clipboard ---------------------------------------------------------------

func tryClipboard(window uintptr) bool { return call(openClipboard, window) != 0 }

// takeClipboard waits a little if another program is using it.
func takeClipboard(window uintptr) bool {
	return waitFor(500*time.Millisecond, func() bool { return tryClipboard(window) })
}

type copied struct{ format, data uintptr }
type clipboard []copied

// saveClipboard copies all that is on the clipboard and tells its number at that
// moment. Not ok if anything would be lost.
func saveClipboard(window uintptr) (kept clipboard, number uintptr, ok bool) {
	if !takeClipboard(window) {
		return nil, 0, false
	}
	defer call(closeClipboard)
	var formats []uintptr
	has := map[uintptr]bool{}
	for f := call(enumFormats, 0); f != 0; f = call(enumFormats, f) {
		formats = append(formats, f)
		has[f] = true
	}
	for _, f := range formats {
		if madeAgain(f, has) {
			continue
		}
		data := copyOf(f)
		if data == 0 {
			kept.free()
			return nil, 0, false
		}
		kept = append(kept, copied{f, data})
	}
	return kept, call(clipboardNumber), true
}

// madeAgain is true for what does not need a copy, because Windows makes it from
// another format or because it only means something to the program that put it there.
func madeAgain(format uintptr, has map[uintptr]bool) bool {
	const bitmap, oldDrawing, palette = 2, 3, 9
	switch format {
	case bitmap, palette:
		return has[dib] || has[dibV5]
	case oldDrawing:
		return has[drawing]
	case formatNamed("DataObject"): // the address of a window of that program
		return true
	case formatNamed("FileContents"): // the files themselves; the list of them is enough
		return has[fileList]
	}
	return false
}

func formatNamed(name string) uintptr {
	return call(registerFormat, uintptr(unsafe.Pointer(text(name))))
}

// copyOf copies one format, or gives 0 if it is not something that can be copied.
func copyOf(format uintptr) uintptr {
	const ownerDraws, privateFirst, privateLast = 0x80, 0x81, 0x3FF
	if format == ownerDraws || format >= privateFirst && format <= privateLast || format == 2 || format == 3 || format == 9 {
		return 0
	}
	data := call(getClipboardData, format)
	if data == 0 {
		return 0
	}
	if format == drawing {
		return call(copyDrawing, data, 0)
	}
	size := call(globalSize, data)
	from := call(globalLock, data)
	if size == 0 || from == 0 {
		return 0
	}
	defer call(globalUnlock, data)
	return newMemory(unsafe.Slice((*byte)(pointerTo(from)), size))
}

// newMemory puts bytes where the clipboard can take them over.
func newMemory(bytes []byte) uintptr {
	const movable = 0x2
	data := call(globalAlloc, movable, uintptr(len(bytes)))
	if data == 0 {
		return 0
	}
	copy(unsafe.Slice((*byte)(pointerTo(call(globalLock, data))), len(bytes)), bytes)
	call(globalUnlock, data)
	return data
}

func (c copied) free() {
	if c.format == drawing {
		call(deleteDrawing, c.data)
	} else {
		call(globalFree, c.data)
	}
}

func (kept clipboard) free() {
	for _, c := range kept {
		c.free()
	}
}

// putBack replaces what is on the opened clipboard. The clipboard history has seen all
// this before, so it is asked not to keep it again.
func (kept clipboard) putBack() {
	if call(emptyClipboard) == 0 {
		kept.free()
		log.Print("the clipboard could not be put back")
		return
	}
	if len(kept) == 0 {
		return
	}
	mark := copied{formatNamed("ExcludeClipboardContentFromMonitorProcessing"), newMemory(make([]byte, 4))}
	lost := 0
	for _, c := range append(clipboard{mark}, kept...) {
		if call(setClipboardData, c.format, c.data) == 0 { // from here on it belongs to Windows
			c.free()
			lost++
		}
	}
	if lost > 0 {
		log.Printf("%d parts of the clipboard could not be put back", lost)
	}
}

// clipboardText reads the text on the opened clipboard, or at least its beginning.
func clipboardText() string {
	data := call(getClipboardData, plainText)
	if data == 0 {
		return ""
	}
	letters := min(call(globalSize, data)/2, 10*mostLetters)
	from := call(globalLock, data)
	if from == 0 {
		return ""
	}
	defer call(globalUnlock, data)
	return strings.TrimSpace(syscall.UTF16ToString(unsafe.Slice((*uint16)(pointerTo(from)), letters)))
}

// shorten cuts a text after its last whole sentence that fits, or else its last word.
func shorten(s string, most int) string {
	letters := []rune(s)
	if len(letters) <= most {
		return s
	}
	word := 0
	for i := most; i > most/2; i-- {
		if !unicode.IsSpace(letters[i]) {
			continue
		}
		if strings.ContainsRune(".!?…", letters[i-1]) || letters[i] == '\n' {
			return strings.TrimSpace(string(letters[:i]))
		}
		if word == 0 {
			word = i
		}
	}
	if word == 0 {
		word = most
	}
	return strings.TrimSpace(string(letters[:word]))
}
