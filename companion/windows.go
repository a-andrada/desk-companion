package main

// Everything that talks to Windows itself.

import (
	"log"
	"math"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

type point struct{ X, Y int32 }
type rect struct{ left, top, right, bottom int32 }

type message struct {
	window         uintptr
	kind           uint32
	wParam, lParam uintptr
	time           uint32
	at             point
	_              uint32
}

type windowClass struct {
	size, style                        uint32
	handler                            uintptr
	classExtra, windowExtra            int32
	instance, icon, cursor, background uintptr
	menuName, className                *uint16
	smallIcon                          uintptr
}

type bitmapHeader struct {
	size                   uint32
	width, height          int32
	planes, bits           uint16
	compression, imageSize uint32
	xPerMetre, yPerMetre   int32
	used, important        uint32
}

const (
	someWork    = 0x8000 + 1 // our own messages: work handed over by later()
	trayTouched = 0x8000 + 2 // and the icon near the clock was touched
	frameDue    = 0x8000 + 3 // time for the next picture
	keepSize    = 0x1
	takeNoFocus = 0x10
	visible     = 0x10000000
	child       = 0x40000000
	popupStyle  = 0x80000000
)

// className is how a second start finds the first one. Trial builds have their own.
var className = "DeskCompanion"

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	winmm    = syscall.NewLazyDLL("winmm.dll")
	comdlg32 = syscall.NewLazyDLL("comdlg32.dll")

	defWindowProc       = user32.NewProc("DefWindowProcW")
	setWindowPos        = user32.NewProc("SetWindowPos")
	getWindowRect       = user32.NewProc("GetWindowRect")
	getCursorPos        = user32.NewProc("GetCursorPos")
	updateLayeredWindow = user32.NewProc("UpdateLayeredWindow")
	postMessage         = user32.NewProc("PostMessageW")
	sendMessage         = user32.NewProc("SendMessageW")
	createWindow        = user32.NewProc("CreateWindowExW")
	showWindowProc      = user32.NewProc("ShowWindow")
	setForeground       = user32.NewProc("SetForegroundWindow")
	notifyIcon          = shell32.NewProc("Shell_NotifyIconW")
	notificationState   = shell32.NewProc("SHQueryUserNotificationState")
	playSoundProc       = winmm.NewProc("PlaySoundW")
	createDIB           = gdi32.NewProc("CreateDIBSection")
	deleteObject        = gdi32.NewProc("DeleteObject")
)

// call runs a Windows function. The directive keeps memory whose address is passed
// in place until the function has returned.
//
//go:uintptrescapes
func call(p *syscall.LazyProc, a ...uintptr) uintptr {
	r, _, _ := p.Call(a...)
	return r
}

func text(s string) *uint16 {
	p, err := syscall.UTF16PtrFromString(strings.ReplaceAll(s, "\x00", ""))
	if err != nil {
		p = new(uint16)
	}
	return p
}

// pointerTo turns an address that Windows gave us into something Go can read.
func pointerTo(address uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&address))
}

func showError(what string) {
	log.Print(what)
	call(user32.NewProc("MessageBoxW"), 0, uintptr(unsafe.Pointer(text(what))),
		uintptr(unsafe.Pointer(text("Desk Companion"))), 0x10)
}

// --- Her window ------------------------------------------------------------

var taskbarBack uint32 // sent when Explorer has restarted and lost our icon

func registerClass(name string, handler any, background uintptr) uintptr {
	class := windowClass{
		handler:    syscall.NewCallback(handler),
		instance:   call(kernel32.NewProc("GetModuleHandleW"), 0),
		cursor:     call(user32.NewProc("LoadCursorW"), 0, 32512),
		background: background,
		className:  text(name),
	}
	class.size = uint32(unsafe.Sizeof(class))
	call(user32.NewProc("RegisterClassExW"), uintptr(unsafe.Pointer(&class)))
	return class.instance
}

func openWindow(title string) uintptr {
	const topmost, acceptFiles, toolWindow, layered, noActivate = 0x8, 0x10, 0x80, 0x80000, 0x8000000
	call(user32.NewProc("SetProcessDpiAwarenessContext"), ^uintptr(3)) // per monitor, v2
	taskbarBack = uint32(call(user32.NewProc("RegisterWindowMessageW"), uintptr(unsafe.Pointer(text("TaskbarCreated")))))
	instance := registerClass(className, handle, 0)
	window, _, err := createWindow.Call(topmost|acceptFiles|toolWindow|layered|noActivate,
		uintptr(unsafe.Pointer(text(className))), uintptr(unsafe.Pointer(text(title))), popupStyle,
		0, 0, 100, 100, 0, 0, instance, 0)
	if window == 0 {
		check(err)
	}
	showWindow(window, true)
	return window
}

func runMessages() {
	get, dispatch := user32.NewProc("GetMessageW"), user32.NewProc("DispatchMessageW")
	translate := user32.NewProc("TranslateMessage")
	isDialog := user32.NewProc("IsDialogMessageW")
	var m message
	for int32(call(get, uintptr(unsafe.Pointer(&m)), 0, 0, 0)) > 0 {
		if box.window != 0 && call(isDialog, box.window, uintptr(unsafe.Pointer(&m))) != 0 {
			continue
		}
		call(translate, uintptr(unsafe.Pointer(&m)))
		call(dispatch, uintptr(unsafe.Pointer(&m)))
	}
}

func handle(window uintptr, kind uint32, wParam, lParam uintptr) uintptr {
	at := point{int32(int16(lParam)), int32(int16(lParam >> 16))}
	switch kind {
	case frameDue:
		her.tick()
	case someWork:
		doWork()
		her.tick()
	case 0x0201: // left button down
		call(user32.NewProc("SetCapture"), window)
		her.press(at)
	case 0x0200: // mouse moved
		her.moved(at)
	case 0x0202: // left button up
		her.release()
		call(user32.NewProc("ReleaseCapture"))
	case 0x0215: // something else took the mouse
		her.pressed, her.dragging = false, false
	case 0x0205: // right button up
		her.openMenu()
	case trayTouched:
		switch lParam & 0xFFFF {
		case 0x0202:
			her.setAway(!her.away)
			her.tick()
		case 0x0205:
			her.openMenu()
		}
	case 0x0233: // files dropped on her
		if file := droppedFile(wParam); file != "" {
			her.playFile(file)
		}
	case 0x0312: // the shortcut for reading aloud
		her.readAloud()
	case 0x004A: // a second start passes its words on
		data := (*copyData)(pointerTo(lParam))
		words := ""
		if data.size > 0 {
			words = string(unsafe.Slice((*byte)(data.data), data.size))
		}
		// Not right here: the other program waits for our answer.
		later(func() { her.obey(strings.Split(words, "\n")) })
		return 1
	case 0x007E: // the screens changed
		her.putInPlace()
		her.tick()
	case 0x0010: // asked to close
		her.quit()
	case 0x0002: // window gone
		changeTray(2, trayIcon{window: window})
		call(user32.NewProc("PostQuitMessage"), 0)
	default:
		if kind == taskbarBack && kind != 0 {
			changeTray(0, tray)
		}
		return call(defWindowProc, window, uintptr(kind), wParam, lParam)
	}
	return 0
}

var work struct {
	sync.Mutex
	list []func()
}

// later runs something on her own thread.
func later(do func()) {
	work.Lock()
	work.list = append(work.list, do)
	work.Unlock()
	call(postMessage, her.window, someWork, 0, 0)
}

func doWork() {
	work.Lock()
	list := work.list
	work.list = nil
	work.Unlock()
	for _, do := range list {
		do()
	}
}

func nextFrame(window uintptr) { call(postMessage, window, frameDue, 0, 0) }

func windowRect(window uintptr) (r rect) {
	call(getWindowRect, window, uintptr(unsafe.Pointer(&r)))
	return r
}

func placeWindow(window uintptr, x, y int32, w, h int) {
	order := ^uintptr(0) // on top of everything
	if !her.OnTop {
		order = ^uintptr(1)
	}
	call(setWindowPos, window, order, uintptr(x), uintptr(y), uintptr(w), uintptr(h), takeNoFocus)
}

func showWindow(window uintptr, on bool) {
	how := uintptr(0)
	if on {
		how = 8 // show without taking the focus
	}
	call(showWindowProc, window, how)
}

func closeWindow(window uintptr) { call(user32.NewProc("DestroyWindow"), window) }

func mousePosition() (p point) {
	call(getCursorPos, uintptr(unsafe.Pointer(&p)))
	return p
}

// workAreaAt is the part of the nearest screen that is not taken by the taskbar.
func workAreaAt(p point) rect {
	info := struct {
		size          uint32
		monitor, work rect
		flags         uint32
	}{}
	info.size = uint32(unsafe.Sizeof(info))
	spot := rect{p.X, p.Y, p.X + 1, p.Y + 1}
	monitor := call(user32.NewProc("MonitorFromRect"), uintptr(unsafe.Pointer(&spot)), 2)
	call(user32.NewProc("GetMonitorInfoW"), monitor, uintptr(unsafe.Pointer(&info)))
	return info.work
}

// idleTime is how long ago the mouse or keyboard was last used.
func idleTime() time.Duration {
	info := struct{ size, at uint32 }{8, 0}
	call(user32.NewProc("GetLastInputInfo"), uintptr(unsafe.Pointer(&info)))
	return time.Duration(uint32(call(kernel32.NewProc("GetTickCount")))-info.at) * time.Millisecond
}

// fullscreenRunning asks Windows the same question it asks itself before showing a
// notification.
func fullscreenRunning() bool {
	var state uint32
	if call(notificationState, uintptr(unsafe.Pointer(&state))) != 0 {
		return false
	}
	return state == 2 || state == 3
}

// --- Drawing ---------------------------------------------------------------

// canvas is the picture Windows shows as her window. Where it is fully transparent,
// Windows itself passes clicks on to whatever is underneath.
type canvas struct {
	w, h       int
	dc, bitmap uintptr
	pix        []byte
}

func newBitmap(w, h int) (uintptr, []byte) {
	header := bitmapHeader{width: int32(w), height: -int32(h), planes: 1, bits: 32}
	header.size = uint32(unsafe.Sizeof(header))
	var bits unsafe.Pointer
	bitmap := call(createDIB, 0, uintptr(unsafe.Pointer(&header)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bitmap == 0 {
		showError("Windows gave no room for her picture.")
		syscall.Exit(1)
	}
	return bitmap, unsafe.Slice((*byte)(bits), w*h*4)
}

func newCanvas(w, h int) *canvas {
	c := &canvas{w: w, h: h, dc: call(gdi32.NewProc("CreateCompatibleDC"), 0)}
	c.bitmap, c.pix = newBitmap(w, h)
	call(gdi32.NewProc("SelectObject"), c.dc, c.bitmap)
	return c
}

func (c *canvas) free() {
	call(gdi32.NewProc("DeleteDC"), c.dc)
	call(deleteObject, c.bitmap)
	c.pix = nil
}

// draw copies a picture, stretched up and down away from one fixed height.
func (c *canvas) draw(p *picture, stretch, fixed float64) {
	if p.w != c.w || p.h != c.h {
		return
	}
	if stretch == 0 {
		copy(c.pix, p.pix)
		return
	}
	row := c.w * 4
	for y := 0; y < c.h; y++ {
		from := min(max(fixed+(float64(y)-fixed)/(1+stretch), 0), float64(c.h-1))
		upper := int(math.Floor(from))
		lower := min(upper+1, c.h-1)
		part := int((from - float64(upper)) * 256)
		a, b, out := p.pix[upper*row:][:row], p.pix[lower*row:][:row], c.pix[y*row:][:row]
		for i := range out {
			out[i] = byte((int(a[i])*(256-part) + int(b[i])*part) >> 8)
		}
	}
}

// show puts the picture on the screen and, in the same step, moves the window.
func (c *canvas) show(window uintptr, to *point) {
	area := point{int32(c.w), int32(c.h)}
	var from point
	blend := uint32(0xFF<<16 | 1<<24) // fully opaque overall, use each pixel's own alpha
	ok, _, err := updateLayeredWindow.Call(window, 0, uintptr(unsafe.Pointer(to)), uintptr(unsafe.Pointer(&area)), c.dc,
		uintptr(unsafe.Pointer(&from)), 0, uintptr(unsafe.Pointer(&blend)), 2)
	if ok == 0 {
		log.Print("could not show her: ", err)
	}
}

// --- Sound, files and a second start ----------------------------------------

func playSound(wav []byte) bool {
	const async, noDefault, inMemory = 0x1, 0x2, 0x4
	return call(playSoundProc, uintptr(unsafe.Pointer(&wav[0])), 0, async|noDefault|inMemory) != 0
}

func stopSound() { call(playSoundProc, 0, 0, 0) }

func droppedFile(drop uintptr) string {
	var name [1024]uint16
	call(shell32.NewProc("DragQueryFileW"), drop, 0, uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)))
	call(shell32.NewProc("DragFinish"), drop)
	return syscall.UTF16ToString(name[:])
}

func openFolder(folder string) {
	call(shell32.NewProc("ShellExecuteW"), 0, uintptr(unsafe.Pointer(text("open"))),
		uintptr(unsafe.Pointer(text(folder))), 0, 0, 1)
}

func askForSound(owner uintptr, folder string) string {
	type dialog struct {
		size                  uint32
		owner, instance       uintptr
		filter, custom        *uint16
		customMax, filterAt   uint32
		file                  *uint16
		fileMax               uint32
		title                 *uint16
		titleMax              uint32
		folder, caption       *uint16
		flags                 uint32
		nameAt, typeAt        uint16
		defaultType           *uint16
		data, hook            uintptr
		template              *uint16
		reserved              uintptr
		reserved2, extraFlags uint32
	}
	filter := syscall.StringToUTF16("Sound files|*.wav;*.mp3;*.ogg||")
	for i := range filter {
		if filter[i] == '|' {
			filter[i] = 0
		}
	}
	var name [1024]uint16
	d := dialog{owner: owner, filter: &filter[0], file: &name[0], fileMax: uint32(len(name)),
		folder: text(folder), caption: text("Choose a sound"), flags: 0x1000 | 0x8 | 0x4 | 0x80000}
	d.size = uint32(unsafe.Sizeof(d))
	if call(comdlg32.NewProc("GetOpenFileNameW"), uintptr(unsafe.Pointer(&d))) == 0 {
		return ""
	}
	return syscall.UTF16ToString(name[:])
}

type copyData struct {
	kind uintptr
	size uint32
	data unsafe.Pointer
}

// tellRunningCopy passes the words on if she is already on the desktop. A named lock
// makes sure of it even when two are started at the same moment: only one can hold it,
// and Windows lets go of it when that one ends.
func tellRunningCopy(words []string) bool {
	lock := call(kernel32.NewProc("CreateMutexW"), 0, 0, uintptr(unsafe.Pointer(text(className+"Lock"))))
	var other uintptr
	for tries := 0; ; tries++ {
		const free, leftBehind = 0, 0x80
		if state := call(kernel32.NewProc("WaitForSingleObject"), lock, 0); state == free || state == leftBehind {
			return false // this is the only one now
		}
		other = call(user32.NewProc("FindWindowW"), uintptr(unsafe.Pointer(text(className))), 0)
		if other != 0 {
			break
		}
		if tries == 100 {
			return true // the other one is stuck; still not a second one
		}
		time.Sleep(50 * time.Millisecond) // it is just starting or just leaving
	}
	if len(words) == 0 {
		words = []string{"show"}
	}
	joined := []byte(strings.Join(words, "\n"))
	data := copyData{size: uint32(len(joined)), data: unsafe.Pointer(unsafe.SliceData(joined))}
	call(sendMessage, other, 0x004A, 0, uintptr(unsafe.Pointer(&data)))
	return true
}

// --- The icon near the clock ------------------------------------------------

type trayIcon struct {
	size                uint32
	window              uintptr
	id, flags, callback uint32
	icon                uintptr
	tip                 [128]uint16
	state, stateMask    uint32
	info                [256]uint16
	version             uint32
	infoTitle           [64]uint16
	infoFlags           uint32
	guid                [16]byte
	balloon             uintptr
}

var tray trayIcon

func changeTray(what uintptr, icon trayIcon) {
	icon.size, icon.id = uint32(unsafe.Sizeof(icon)), 1
	if call(notifyIcon, what, uintptr(unsafe.Pointer(&icon))) == 0 {
		log.Print("the icon near the clock did not change: ", what)
	}
}

func addTrayIcon(window uintptr, file string) {
	tray = trayIcon{window: window, flags: 1 | 2 | 4, callback: trayTouched}
	copy(tray.tip[:], syscall.StringToUTF16("Desk Companion"))
	if whole, err := readPicture(file); err == nil {
		head := newPicture(190, 190)
		for y := range 190 {
			copy(head.pix[y*190*4:(y+1)*190*4], whole.pix[((y+190)*whole.w+330)*4:])
		}
		tray.icon = makeIcon(head.resized(32))
	}
	changeTray(0, tray)
}

// showNote shows a notification of Windows, which also reaches somebody who is not
// looking at her.
func showNote(title, what string) {
	note := tray
	note.flags |= 0x10
	copy(note.infoTitle[:len(note.infoTitle)-1], syscall.StringToUTF16(title))
	copy(note.info[:len(note.info)-1], syscall.StringToUTF16(what))
	changeTray(1, note)
}

func makeIcon(p *picture) uintptr {
	color, bits := newBitmap(p.w, p.h)
	copy(bits, p.pix)
	mask := call(gdi32.NewProc("CreateBitmap"), uintptr(p.w), uintptr(p.h), 1, 1, 0)
	info := struct {
		icon        int32
		x, y        uint32
		mask, color uintptr
	}{1, 0, 0, mask, color}
	icon := call(user32.NewProc("CreateIconIndirect"), uintptr(unsafe.Pointer(&info)))
	call(deleteObject, color)
	call(deleteObject, mask)
	return icon
}

func setTrayTip(window uintptr, away bool) {
	tip := "Desk Companion"
	if away {
		tip = "Desk Companion (hidden, click to show)"
	}
	tray.tip = [128]uint16{}
	copy(tray.tip[:], syscall.StringToUTF16(tip))
	changeTray(1, tray)
}

// --- The box for typed text --------------------------------------------------

var box struct {
	window, line, note uintptr
	button             uintptr
	open               bool
	reminder           bool // the text is a reminder, not something to say now
	said               string
}

func typeBoxOpen() bool { return box.open }

func setTypeNote(note string) {
	if box.window != 0 && note != box.said {
		box.said = note
		call(user32.NewProc("SetWindowTextW"), box.note, uintptr(unsafe.Pointer(text(note))))
	}
}

func openTypeBox(reminder bool) {
	const caption, systemMenu, topmost, clientEdge, tabStop = 0xC00000, 0x80000, 0x8, 0x200, 0x10000
	if box.window == 0 {
		dpi := int(call(user32.NewProc("GetDpiForWindow"), her.window))
		if dpi == 0 {
			dpi = 96
		}
		px := func(n int) uintptr { return uintptr(n * dpi / 96) }
		call(syscall.NewLazyDLL("comctl32.dll").NewProc("InitCommonControls"))
		instance := registerClass(className+"Type", handleTypeBox, 16)
		box.window = call(createWindow, topmost, uintptr(unsafe.Pointer(text(className+"Type"))),
			uintptr(unsafe.Pointer(text("What should she say?"))), popupStyle|caption|systemMenu,
			0, 0, px(456), px(118), 0, 0, instance, 0)
		font := call(gdi32.NewProc("CreateFontW"), ^uintptr(0)-px(16)+1, 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0,
			uintptr(unsafe.Pointer(text("Segoe UI"))))
		part := func(kind, label string, id, style, extra uintptr, x, y, w, h int) uintptr {
			made := call(createWindow, extra, uintptr(unsafe.Pointer(text(kind))), uintptr(unsafe.Pointer(text(label))),
				child|visible|style, px(x), px(y), px(w), px(h), box.window, id, instance, 0)
			call(sendMessage, made, 0x30, font, 1)
			return made
		}
		box.line = part("EDIT", "", 10, tabStop|0x80, clientEdge, 12, 12, 330, 27)
		box.button = part("BUTTON", "Say it", 1, tabStop|0x1, 0, 350, 11, 80, 29)
		box.note = part("STATIC", "", 11, 0, 0, 13, 48, 417, 22)
		call(sendMessage, box.line, 0xC5, 500, 0) // at most 500 letters
	}
	heading, button, note := "What should she say?", "Say it", ""
	if reminder {
		heading, button, note = "What should she remind you of?", "Set", "Minutes or a time first: 20 stretch, or 18:30 call home"
	}
	box.reminder = reminder
	call(user32.NewProc("SetWindowTextW"), box.window, uintptr(unsafe.Pointer(text(heading))))
	call(user32.NewProc("SetWindowTextW"), box.button, uintptr(unsafe.Pointer(text(button))))
	setTypeNote(note)
	size := windowRect(box.window)
	w, h := size.right-size.left, size.bottom-size.top
	at := windowRect(her.window)
	area := workAreaAt(point{(at.left + at.right) / 2, (at.top + at.bottom) / 2})
	x := min(max((at.left+at.right-w)/2, area.left+8), area.right-w-8)
	y := min(max(at.top-h-8, area.top+8), area.bottom-h-8)
	call(setWindowPos, box.window, ^uintptr(0), uintptr(x), uintptr(y), 0, 0, keepSize)
	call(showWindowProc, box.window, 5)
	call(setForeground, box.window)
	call(user32.NewProc("SetFocus"), box.line)
	box.open = true
	if !reminder {
		her.voice.start() // loading takes a while, so begin while the user is typing
	}
}

func handleTypeBox(window uintptr, kind uint32, wParam, lParam uintptr) uintptr {
	hide := func() {
		box.open = false
		showWindow(window, false)
	}
	switch kind {
	case 0x0111: // a button, or Enter and Escape
		switch wParam & 0xFFFF {
		case 1:
			var typed [512]uint16
			call(user32.NewProc("GetWindowTextW"), box.line, uintptr(unsafe.Pointer(&typed[0])), uintptr(len(typed)))
			what := syscall.UTF16ToString(typed[:])
			if box.reminder {
				at, note, ok := readReminder(what, time.Now())
				if !ok {
					setTypeNote("Start with minutes or a time, like: 20 stretch, or 18:30 call home")
					return 0
				}
				hide()
				her.remind(at, note)
			} else {
				her.voice.say(what)
			}
			call(user32.NewProc("SetWindowTextW"), box.line, uintptr(unsafe.Pointer(text(""))))
			call(user32.NewProc("SetFocus"), box.line)
			her.tick()
		case 2:
			hide()
		}
		return 0
	case 0x0010:
		hide()
		return 0
	}
	return call(defWindowProc, window, uintptr(kind), wParam, lParam)
}
