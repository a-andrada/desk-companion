package main

import (
	"bytes"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

func TestShorten(t *testing.T) {
	for _, c := range []struct{ whole, want string }{
		{"short", "short"},
		{"One two three. Four five six", "One two three."},
		{"One two three four five six", "One two three four"},
		{"Öööööööööööööööööööööööööö", "Öööööööööööööööööööö"},
		{"First line here\nand then more", "First line here"},
	} {
		if got := shorten(c.whole, 20); got != c.want {
			t.Errorf("%q became %q", c.whole, got)
		}
	}
}

func TestKeyPressLayout(t *testing.T) {
	var k keyPress
	if unsafe.Sizeof(k) != 40 || unsafe.Offsetof(k.code) != 8 || unsafe.Offsetof(k.flags) != 12 || unsafe.Offsetof(k.extra) != 24 {
		t.Error("SendInput would not understand this")
	}
}

// The clipboard test must not touch the user's clipboard. A window station is a closed
// room of Windows with a clipboard of its own, so the test runs once more in a second
// process that moves into another one first.
func TestClipboard(t *testing.T) {
	if os.Getenv("OWN_CLIPBOARD") == "" {
		before := call(clipboardNumber)
		cmd := exec.Command(os.Args[0], "-test.run=^TestClipboard$", "-test.v", "-test.timeout=50s")
		cmd.Env = append(os.Environ(), "OWN_CLIPBOARD=1")
		out, err := cmd.CombinedOutput()
		t.Logf("%s", out)
		if err != nil {
			t.Error(err)
		}
		t.Logf("number of the user's clipboard: %d before, %d after", before, call(clipboardNumber))
		return
	}

	keysAreUp = func() bool { return true }
	askForCopy = func() bool { t.Error("nobody should press keys now"); return false }
	runtime.LockOSThread()
	desktop := enterOwnStation(t)
	mine := testWindow(desktop, "TestHer", func(window uintptr, kind uint32, w, l uintptr) uintptr {
		if kind == someWork {
			doWork()
			return 0
		}
		return call(defWindowProc, window, uintptr(kind), w, l)
	})
	her = &character{window: mine}

	// The program in front: it runs what the test asks for on its own thread, and gives
	// "late" only when somebody wants it, like many real programs do.
	jobs := make(chan func(), 1)
	program := testWindow(desktop, "TestProgram", func(window uintptr, kind uint32, w, l uintptr) uintptr {
		switch kind {
		case someWork:
			(<-jobs)()
			return 0
		case 0x0305: // asked for something it had only promised
			call(setClipboardData, w, newMemory([]byte("late")))
			return 0
		}
		return call(defWindowProc, window, uintptr(kind), w, l)
	})
	do := func(f func()) {
		finished := make(chan bool)
		jobs <- func() { f(); close(finished) }
		call(postMessage, program, someWork, 0, 0)
		<-finished
	}
	open := func(window uintptr) {
		if !takeClipboard(window) {
			t.Fatal("cannot open the clipboard")
		}
	}
	// put is the program copying something.
	put := func(what clipboard) {
		do(func() {
			open(program)
			call(emptyClipboard)
			for _, c := range what {
				if call(setClipboardData, c.format, c.data) == 0 && c.data != 0 {
					t.Errorf("format %d refused", c.format)
				}
			}
			call(closeClipboard)
		})
	}
	words := func(s string) copied {
		u := syscall.StringToUTF16(s)
		return copied{plainText, newMemory(unsafe.Slice((*byte)(unsafe.Pointer(&u[0])), len(u)*2))}
	}
	content := func(format uintptr) []byte {
		data := call(getClipboardData, format)
		if data == 0 {
			return nil
		}
		from := call(globalLock, data)
		defer call(globalUnlock, data)
		return bytes.Clone(unsafe.Slice((*byte)(pointerTo(from)), call(globalSize, data)))
	}
	// all is everything on the clipboard now, apart from her mark.
	mark := formatNamed("ExcludeClipboardContentFromMonitorProcessing")
	all := func() (map[uintptr]string, bool) {
		open(mine)
		defer call(closeClipboard)
		found, marked := map[uintptr]string{}, false
		for f := call(enumFormats, 0); f != 0; f = call(enumFormats, f) {
			switch f {
			case mark:
				marked = true
			case 2, 3, 9, drawing, 0x200:
				found[f] = "there"
			default:
				found[f] = string(content(f))
			}
		}
		return found, marked
	}
	read := func() string {
		answer := make(chan string, 1)
		start := time.Now()
		readSelection(mine, func(s string) { answer <- s })
		select {
		case s := <-answer:
			t.Logf("  answered %d letters after %v", len([]rune(s)), time.Since(start).Round(time.Millisecond))
			return s
		case <-time.After(5 * time.Second):
			t.Fatal("no answer")
		}
		return ""
	}

	header := bitmapHeader{width: 2, height: 2, planes: 1, bits: 32}
	header.size = uint32(unsafe.Sizeof(header))
	picture := append(bytes.Clone(unsafe.Slice((*byte)(unsafe.Pointer(&header)), header.size)), bytes.Repeat([]byte{1, 2, 3, 0}, 4)...)
	files := make([]byte, 20) // DROPFILES, followed by the names
	files[0], files[16] = 20, 1
	for _, u := range syscall.StringToUTF16("C:\\one.txt") {
		files = append(files, byte(u), byte(u>>8))
	}
	files = append(files, 0, 0)
	aDrawing := func() uintptr {
		dc := call(gdi32.NewProc("CreateEnhMetaFileW"), 0, 0, 0, 0)
		call(gdi32.NewProc("Rectangle"), dc, 0, 0, 10, 10)
		return call(gdi32.NewProc("CloseEnhMetaFile"), dc)
	}
	selected := func() bool { put(clipboard{words("The selected text.")}); return true }
	want := "The selected text."

	for _, c := range []struct {
		name string
		had  clipboard
		copy func() bool
		want string
	}{
		{"text", clipboard{words("old text"), {formatNamed("HTML Format"), newMemory([]byte("<b>old</b>"))}}, selected, want},
		{"picture", clipboard{{dib, newMemory(picture)}}, selected, want},
		{"bitmap handle", clipboard{{2, call(gdi32.NewProc("CreateBitmap"), 4, 4, 1, 32, 0)}}, selected, want},
		{"file list", clipboard{{fileList, newMemory(files)}, {formatNamed("Preferred DropEffect"), newMemory([]byte{2, 0, 0, 0})}}, selected, want},
		{"drawing", clipboard{{drawing, aDrawing()}}, selected, want},
		{"promised", clipboard{{formatNamed("Promise"), 0}}, selected, want},
		{"big", clipboard{{dib, newMemory(append(bytes.Clone(picture), make([]byte, 40<<20)...))}}, selected, want},
		{"nothing at all", nil, selected, want},
		{"slow, in two steps", clipboard{words("old text")}, func() bool {
			go func() {
				time.Sleep(300 * time.Millisecond)
				put(nil)
				time.Sleep(100 * time.Millisecond)
				selected()
			}()
			return true
		}, want},
		{"nothing selected", clipboard{words("old text")}, func() bool { return true }, ""},
		{"a picture selected", clipboard{words("old text")}, func() bool { put(clipboard{{dib, newMemory(picture)}}); return true }, ""},
		{"long selection", clipboard{words("old text")}, func() bool {
			put(clipboard{words(strings.Repeat("Ten words. ", 100000))})
			return true
		}, strings.TrimSpace(strings.Repeat("Ten words. ", 3000/11))},
		{"keys refused", clipboard{words("old text")}, func() bool { return false }, ""},
	} {
		t.Log(c.name)
		put(c.had)
		had, _ := all()
		number := call(clipboardNumber)
		askForCopy = c.copy
		if got := read(); got != c.want {
			t.Errorf("%s: read %.60q", c.name, got)
		}
		same := call(clipboardNumber) == number
		if untouched := c.name == "nothing selected" || c.name == "keys refused"; same != untouched {
			t.Errorf("%s: clipboard unchanged is %v", c.name, same)
		}
		has, marked := all()
		if !same && len(had) > 0 && !marked {
			t.Errorf("%s: not marked", c.name)
		}
		for f, was := range had {
			if now, there := has[f]; !there || now != was {
				t.Errorf("%s: format %d was %d bytes and is %d, there %v", c.name, f, len(was), len(now), there)
			}
		}
		if len(has) != len(had) {
			t.Errorf("%s: had %d formats, now %d", c.name, len(had), len(has))
		}
	}

	askForCopy = func() bool { t.Error("pressed keys although the clipboard could not be saved"); return true }
	t.Log("a private format")
	put(clipboard{words("old text"), {0x200, newMemory([]byte("private"))}})
	number := call(clipboardNumber)
	if got := read(); got != "" || call(clipboardNumber) != number {
		t.Errorf("touched a clipboard it cannot save, read %q", got)
	}
	t.Log("another program holds the clipboard")
	do(func() { open(program) })
	if got := read(); got != "" || call(clipboardNumber) != number {
		t.Errorf("read %q from a busy clipboard", got)
	}
	do(func() { call(closeClipboard) })
	t.Log("keys held down")
	keysAreUp = func() bool { return false }
	if got := read(); got != "" || call(clipboardNumber) != number {
		t.Errorf("read %q with keys held down", got)
	}
	put(nil) // the room can outlive this test
}

// enterOwnStation moves this process into a window station of its own, away from the user,
// and gives the desktop in it.
func enterOwnStation(t *testing.T) uintptr {
	current := user32.NewProc("GetProcessWindowStation")
	const everything = 0x37F | 0xF0000
	users, usersNumber := call(current), call(clipboardNumber)
	station, _, err := user32.NewProc("CreateWindowStationW").Call(0, 0, everything, 0)
	if station == 0 {
		t.Fatal("no window station: ", err)
	}
	if call(user32.NewProc("SetProcessWindowStation"), station) == 0 || call(current) == users {
		t.Fatal("could not move into the window station")
	}
	name := func(station uintptr) string {
		var name [200]uint16
		call(user32.NewProc("GetUserObjectInformationW"), station, 2, uintptr(unsafe.Pointer(&name[0])), 400, 0)
		return syscall.UTF16ToString(name[:])
	}
	formats := call(user32.NewProc("CountClipboardFormats"))
	t.Logf("moved from %q to %q, %d formats, number was %d and is %d", name(users), name(station), formats, usersNumber, call(clipboardNumber))
	if now := name(call(current)); now == name(users) || !strings.HasPrefix(now, "Service-") {
		t.Fatal("this may still be the user's room")
	}
	desktop, _, err := user32.NewProc("CreateDesktopW").Call(uintptr(unsafe.Pointer(text("Test"))), 0, 0, 0, 0x1FF|0xF0000, 0)
	if desktop == 0 {
		t.Fatal("no desktop: ", err)
	}
	return desktop
}

// testWindow opens an invisible window with a thread of its own.
func testWindow(desktop uintptr, name string, handler any) uintptr {
	made := make(chan uintptr)
	go func() {
		runtime.LockOSThread()
		call(user32.NewProc("SetThreadDesktop"), desktop)
		instance := registerClass(name, handler, 0)
		const messageOnly = ^uintptr(2)
		made <- call(createWindow, 0, uintptr(unsafe.Pointer(text(name))), 0, 0, 0, 0, 0, 0, messageOnly, 0, instance, 0)
		runMessages()
	}()
	return <-made
}
