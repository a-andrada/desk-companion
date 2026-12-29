package main

// The right-click menu. Windows only knows plain grey ones, so this one is drawn here:
// every list is a window of its own, and the lists that lead to each other are kept in
// asked.lists.

import (
	"math"
	"slices"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

type entryKind int

const (
	entryChoice entryKind = iota
	entryLocked           // a choice that can't be made now
	entryInfo
	entryLine
)

type entry struct {
	kind   entryKind
	id     int
	label  string
	ticked bool
	inner  menu // opens to the side
	y, h   int  // its place in the list, in pixels
}

type menuList struct {
	heading string
	entries []entry
}

type menu = *menuList

func newMenu() menu { return &menuList{} }

func (m *menuList) add(id int, label string, ticked bool) {
	m.entries = append(m.entries, entry{id: id, label: label, ticked: ticked})
}

// sub adds an entry that opens another list, with the label as its header.
func (m *menuList) sub(label string, inner menu) {
	if inner.heading == "" {
		inner.title(strings.ToUpper(label))
	}
	m.entries = append(m.entries, entry{label: label, inner: inner})
}

func (m *menuList) line()             { m.entries = append(m.entries, entry{kind: entryLine}) }
func (m *menuList) title(text string) { m.heading = text }
func (m *menuList) info(text string) {
	m.entries = append(m.entries, entry{kind: entryInfo, label: text})
}
func (m *menuList) locked(label string) {
	m.entries = append(m.entries, entry{kind: entryLocked, label: label})
}

const (
	hoverTimer = 1 + iota
	openingTimer
	outsideTimer

	hoverDelay  = 200 // milliseconds
	openingTime = 120 * time.Millisecond
)

// Blue, green, red.
var (
	neonRed  = color{51, 0, 255}
	neonCyan = color{255, 230, 0}
	dimRed   = color{34, 6, 110}
	darkness = color{15, 8, 10}
	pale     = color{236, 226, 218}
	grey     = color{146, 130, 124}
)

// panel is one list on the screen.
type panel struct {
	m                menu
	window           uintptr
	at               point
	canvas           *canvas
	frame            *picture // everything but the entries
	letters          []byte   // how much text covers each pixel: the header, then all entries
	head, view, full int      // heights: of the header, of the part of the list in sight, of the list
	scroll           int
	row              int // the marked entry, or -1
	from             int // the entry of the list before it that opened this one
	born             time.Time
}

// asked is the menu that is open now.
var asked struct {
	open, done bool
	chosen     int
	lists      []*panel
	scale      float64
	font, bold uintptr
	mouse      point
}

var panelClass uintptr

// Trials change these two.
var (
	panelScale float64 // more than 0 is used instead of the scale of the screen
	takeFocus  = func(window uintptr) bool {
		call(setForeground, window)
		return call(user32.NewProc("GetForegroundWindow")) == window
	}
)

// ask shows the menu at the mouse and returns what was chosen, or 0. Meanwhile it passes
// on all messages, so she keeps moving.
func (m *menuList) ask(window uintptr) int {
	if asked.open {
		finish(0)
		return 0
	}
	before := call(user32.NewProc("GetForegroundWindow"))
	call(user32.NewProc("ReleaseCapture")) // she is not being dragged any more
	mouse := mouseNow()
	asked.open, asked.done, asked.chosen, asked.mouse = true, false, 0, mouse
	asked.scale = scaleAt(mouse)
	asked.font, asked.bold = panelFont(15, 400), panelFont(13, 600)
	if panelClass == 0 {
		panelClass = registerClass(className+"Panel", handlePanel, 0)
	}
	first := openPanel(m, window, -1, func(w, h int32, area rect) point {
		at := mouse
		if at.X+w > area.right {
			at.X -= w
		}
		if at.Y+h > area.bottom {
			at.Y -= h
		}
		return at
	})
	if first.window == 0 {
		asked.done = true
	} else if !takeFocus(first.window) {
		// Losing the focus will not tell about a click elsewhere, so keep looking.
		call(user32.NewProc("SetTimer"), first.window, outsideTimer, 50, 0)
	}

	get, dispatch := user32.NewProc("GetMessageW"), user32.NewProc("DispatchMessageW")
	var msg message
	for !asked.done {
		if int32(call(get, uintptr(unsafe.Pointer(&msg)), 0, 0, 0)) <= 0 {
			call(user32.NewProc("PostQuitMessage"), 0) // runMessages has to hear it too
			asked.chosen = 0
			break
		}
		if msg.window == window && msg.kind > 0x0200 && msg.kind <= 0x0209 { // a click on her
			if msg.kind == 0x0202 || msg.kind == 0x0205 || msg.kind == 0x0208 {
				finish(0)
			}
			continue
		}
		call(dispatch, uintptr(unsafe.Pointer(&msg)))
	}

	asked.done = true
	if len(asked.lists) > 0 && call(user32.NewProc("GetForegroundWindow")) == asked.lists[0].window {
		if asked.chosen != 0 {
			before = window // what was chosen may want to open a window
		}
		call(setForeground, before)
	}
	closePanels(0)
	call(deleteObject, asked.font)
	call(deleteObject, asked.bold)
	asked.open = false
	return asked.chosen
}

func finish(id int) {
	if asked.done {
		return
	}
	asked.done, asked.chosen = true, id
	call(postMessage, her.window, 0, 0, 0) // wakes the loop in ask
}

// closePanels closes the lists from this one on.
func closePanels(first int) {
	for len(asked.lists) > first {
		last := asked.lists[len(asked.lists)-1]
		asked.lists = asked.lists[:len(asked.lists)-1]
		closeWindow(last.window)
		last.canvas.free()
	}
}

func scaleAt(p point) float64 {
	if panelScale > 0 {
		return panelScale
	}
	spot := rect{p.X, p.Y, p.X + 1, p.Y + 1}
	monitor := call(user32.NewProc("MonitorFromRect"), uintptr(unsafe.Pointer(&spot)), 2)
	var x, y uint32
	failed := call(syscall.NewLazyDLL("shcore.dll").NewProc("GetDpiForMonitor"), monitor, 0,
		uintptr(unsafe.Pointer(&x)), uintptr(unsafe.Pointer(&y)))
	if failed != 0 || x == 0 {
		return 1
	}
	return float64(x) / 96
}

func scaled(n float64) int { return int(math.Round(n * asked.scale)) }

func panelFont(size float64, weight uintptr) uintptr {
	const anyCharset, greyEdges = 1, 4
	for _, name := range []string{"Bahnschrift", "Segoe UI"} {
		font := call(gdi32.NewProc("CreateFontW"), uintptr(-scaled(size)), 0, 0, 0, weight, 0, 0, 0,
			anyCharset, 0, 0, greyEdges, 0, uintptr(unsafe.Pointer(text(name))))
		dc := call(gdi32.NewProc("CreateCompatibleDC"), 0)
		call(gdi32.NewProc("SelectObject"), dc, font)
		var got [64]uint16
		call(gdi32.NewProc("GetTextFaceW"), dc, uintptr(len(got)), uintptr(unsafe.Pointer(&got[0])))
		call(gdi32.NewProc("DeleteDC"), dc)
		if name == "Segoe UI" || strings.HasPrefix(syscall.UTF16ToString(got[:]), name) {
			return font
		}
		call(deleteObject, font)
	}
	return 0
}

// --- One list ----------------------------------------------------------------

// openPanel shows a list. place says where it would like to be; it is then moved to where
// there is room.
func openPanel(m menu, owner uintptr, from int, place func(w, h int32, area rect) point) *panel {
	const topmost, toolWindow, layered, noActivate = 0x8, 0x80, 0x80000, 0x8000000
	p := &panel{m: m, row: -1, from: from, born: time.Now()}
	area := workAreaAt(asked.mouse)
	w := p.measure()
	foot := scaled(16)
	p.view = max(min(p.full, int(area.bottom-area.top)-p.head-foot), 1)
	h := p.head + p.view + foot

	p.writeLetters(w)
	p.canvas = newCanvas(w, h)
	p.drawFrame(w, h)
	p.at = place(int32(w), int32(h), area)
	p.at.X = max(min(p.at.X, area.right-int32(w)), area.left)
	p.at.Y = max(min(p.at.Y, area.bottom-int32(h)), area.top)

	style := uintptr(topmost | toolWindow | layered)
	if from >= 0 {
		style |= noActivate // the first list keeps the keyboard
	}
	// A window always stays above its owner.
	p.window = call(createWindow, style, uintptr(unsafe.Pointer(text(className+"Panel"))), 0, popupStyle,
		0, 0, 0, 0, owner, 0, panelClass, 0)
	asked.lists = append(asked.lists, p)
	p.draw()
	showWindow(p.window, true)
	call(user32.NewProc("SetTimer"), p.window, openingTimer, 10, 0)
	return p
}

// measure decides where everything goes and returns the width.
func (p *panel) measure() int {
	dc := call(gdi32.NewProc("CreateCompatibleDC"), 0)
	defer call(gdi32.NewProc("DeleteDC"), dc)
	width := func(s string, font uintptr) int {
		call(gdi32.NewProc("SelectObject"), dc, font)
		letters := syscall.StringToUTF16(strings.ReplaceAll(s, "\x00", ""))
		var size point
		call(gdi32.NewProc("GetTextExtentPoint32W"), dc, uintptr(unsafe.Pointer(&letters[0])),
			uintptr(len(letters)-1), uintptr(unsafe.Pointer(&size)))
		return int(size.X)
	}
	p.head = scaled(12)
	w := scaled(150)
	if p.m.heading != "" {
		p.head = scaled(38)
		w = max(w, width(p.m.heading, asked.bold)+len([]rune(p.m.heading))*scaled(1)+scaled(80))
	}
	heights := map[entryKind]float64{entryChoice: 26, entryLocked: 26, entryInfo: 22, entryLine: 9}
	for i := range p.m.entries {
		e := &p.m.entries[i]
		e.y, e.h = p.full, scaled(heights[e.kind])
		p.full += e.h
		w = max(w, min(width(e.label, asked.font), scaled(320))+scaled(66))
	}
	return w
}

// writeLetters lets Windows write all texts, white on black. Windows knows nothing of
// transparency, so only the brightness is kept, and the colour comes later.
func (p *panel) writeLetters(w int) {
	h := p.head + p.full
	c := newCanvas(w, h)
	defer c.free()
	call(gdi32.NewProc("SetTextColor"), c.dc, 0xFFFFFF)
	call(gdi32.NewProc("SetBkMode"), c.dc, 1)
	write := func(s string, font uintptr, left, top, right, bottom int) {
		const middle, oneLine, plainAnd, dots = 0x4, 0x20, 0x800, 0x8000
		call(gdi32.NewProc("SelectObject"), c.dc, font)
		r := rect{int32(left), int32(top), int32(right), int32(bottom)}
		call(user32.NewProc("DrawTextW"), c.dc, uintptr(unsafe.Pointer(text(s))), ^uintptr(0),
			uintptr(unsafe.Pointer(&r)), middle|oneLine|plainAnd|dots)
	}
	for _, e := range p.m.entries {
		if e.label != "" {
			write(e.label, asked.font, scaled(34), p.head+e.y, w-scaled(28), p.head+e.y+e.h)
		}
	}
	if p.m.heading != "" {
		call(gdi32.NewProc("SetTextCharacterExtra"), c.dc, uintptr(scaled(1)))
		write(p.m.heading, asked.bold, scaled(18), scaled(4), w-scaled(50), scaled(30))
	}
	call(gdi32.NewProc("GdiFlush"))
	p.letters = make([]byte, w*h)
	for i := range p.letters {
		p.letters[i] = c.pix[i*4+1]
	}
}

// ink puts some rows of the letters on a picture, in one colour.
func (p *panel) ink(on *picture, from, rows, to int, paint color) {
	for y := max(0, -to); y < min(rows, on.h-to); y++ {
		for x, much := range p.letters[(from+y)*on.w:][:on.w] {
			if much == 0 {
				continue
			}
			part := float64(much) / 255
			under := on.pix[((to+y)*on.w+x)*4:][:4]
			for k := range 3 {
				under[k] = byte(paint[k]*part + float64(under[k])*(1-part))
			}
			under[3] = byte(255*part + float64(under[3])*(1-part))
		}
	}
}

// slanted is a box whose sides lean to the right.
func slanted(x, y, w, h, lean int) [][2]float64 {
	a, b, c, d, l := float64(x), float64(y), float64(x+w), float64(y+h), float64(lean)
	return [][2]float64{{a + l, b}, {c + l, b}, {c, d}, {a, d}}
}

func (p *panel) drawFrame(w, h int) {
	out := newPicture(w, h)
	p.frame = out
	thin := max(scaled(1), 1)
	// The shape with its two cut corners, some pixels in from the edge.
	shape := func(in float64) [][2]float64 {
		cut := float64(scaled(14)) - in*(2-math.Sqrt2)
		right, bottom := float64(w)-in, float64(h)-in
		return [][2]float64{{in, in}, {right - cut, in}, {right, in + cut}, {right, bottom}, {in + cut, bottom}, {in, bottom - cut}}
	}
	out.fill(shape(0), darkness)
	for i := range out.pix { // scan lines, and slightly see-through
		part := 0.95
		if i/4/w%(3*thin) < thin && i%4 != 3 {
			part = 0.6
		}
		out.pix[i] = byte(float64(out.pix[i]) * part)
	}
	if p.m.heading != "" {
		strip := scaled(26)
		out.fill([][2]float64{{0, float64(scaled(4))}, {float64(w - scaled(40)), float64(scaled(4))},
			{float64(w - scaled(40) - strip/2), float64(scaled(4) + strip)}, {0, float64(scaled(4) + strip)}}, dimRed)
		out.fill(slanted(scaled(8), scaled(11), scaled(3), scaled(12), 0), neonCyan)
		for i := range 3 {
			paint := neonCyan
			if i > 0 {
				paint = neonRed
			}
			out.fill(slanted(w-scaled(43)+i*scaled(8), scaled(19), scaled(3), scaled(11), scaled(5)), paint)
		}
		out.fill(slanted(scaled(8), scaled(33), w-scaled(16), thin, 0), dimRed)
		p.ink(out, 0, p.head, 0, pale)
	}
	outer, inner := shape(0), shape(float64(thin))
	out.fill(slices.Concat(outer, outer[:1], inner, inner[:1]), neonRed)
	// Small marks at the bottom: a bar code made from the names in the list.
	x := w - scaled(10)
	for i, e := range p.m.entries {
		wide := scaled(float64(1 + (len(e.label)+i)%3))
		if x -= wide + scaled(2); x < max(w-scaled(60), scaled(40)) {
			break
		}
		out.fill(slanted(x, h-scaled(11), wide, scaled(5), 0), dimRed)
	}
	out.fill(slanted(scaled(18), h-scaled(8), scaled(22), scaled(2), 0), neonCyan)
}

func (p *panel) draw() {
	c := p.canvas
	copy(c.pix, p.frame.pix)
	// The part of the picture between header and bottom: nothing gets drawn outside it.
	body := &picture{c.w, p.view, c.pix[p.head*c.w*4:][:p.view*c.w*4]}
	for i := range p.m.entries {
		if e := &p.m.entries[i]; e.y+e.h > p.scroll && e.y < p.scroll+p.view {
			p.drawEntry(body, e, e.y-p.scroll, i == p.row)
		}
	}
	if p.full > p.view {
		size := max(p.view*p.view/p.full, scaled(10))
		at := (p.view - size) * p.scroll / (p.full - p.view)
		body.fill(slanted(c.w-scaled(5), at, scaled(2), size, 0), neonCyan)
	}
	if age := time.Since(p.born); age < openingTime {
		p.glitch(float64(age) / float64(openingTime))
	}
	c.show(p.window, &p.at)
}

func (p *panel) drawEntry(on *picture, e *entry, y int, marked bool) {
	right := on.w - scaled(8)
	if e.kind == entryLine {
		thin := max(scaled(1), 1)
		on.fill(slanted(scaled(12), y+e.h/2, right-scaled(16), thin, 0), dimRed)
		on.fill(slanted(scaled(12), y+e.h/2, scaled(12), thin, 0), neonRed)
		return
	}
	words, sign := pale, neonCyan
	switch {
	case e.kind != entryChoice:
		words, sign = grey, grey
	case marked:
		words, sign = darkness, darkness
		lean := scaled(8)
		on.fill(slanted(scaled(12), y+scaled(1), right-scaled(12)-lean, e.h-scaled(2), lean), neonRed)
		on.fill(slanted(scaled(5), y+scaled(1), scaled(3), e.h-scaled(2), lean), neonCyan)
	case e.ticked:
		words = neonCyan
	}
	middle := y + e.h/2
	if e.ticked {
		on.fill(slanted(scaled(19), middle-scaled(4), scaled(7), scaled(8), scaled(3)), sign)
	}
	if e.kind == entryLocked {
		on.fill(slanted(scaled(20), middle-scaled(1), scaled(7), scaled(2), 0), sign)
	}
	if e.inner != nil {
		x, m, a := float64(right-scaled(17)), float64(middle), float64(scaled(4))
		t := a * 0.6
		on.fill([][2]float64{{x, m - a}, {x + t, m - a}, {x + t + a, m}, {x + t, m + a}, {x, m + a}, {x + a, m}}, sign)
	}
	p.ink(on, p.head+e.y, e.h, y, words)
}

// glitch disturbs the finished picture while the list opens: it grows downwards in strips
// that slip sideways, some of them only red or cyan.
func (p *panel) glitch(age float64) {
	c := p.canvas
	strip := scaled(9)
	step := int(age * 6)
	for y := range c.h {
		row := c.pix[y*c.w*4:][:c.w*4]
		if float64(y) > float64(c.h)*(0.25+age) {
			clear(row)
			continue
		}
		noise := math.Sin(float64(y/strip)*12.9898+float64(step)*78.233) * 43758.5453
		noise -= math.Floor(noise)
		slip := int((noise-0.5)*(1-age)*float64(scaled(50))) * 4
		if slip > 0 {
			copy(row[slip:], row)
			clear(row[:slip])
		} else if slip < 0 {
			copy(row, row[-slip:])
			clear(row[len(row)+slip:])
		}
		for x := 0; x < len(row) && noise > 0.7; x += 4 {
			if noise > 0.85 {
				row[x], row[x+1] = 0, 0
			} else {
				row[x+2] = 0
			}
		}
	}
}

// --- Mouse and keyboard ------------------------------------------------------

func handlePanel(window uintptr, kind uint32, wParam, lParam uintptr) uintptr {
	level := slices.IndexFunc(asked.lists, func(p *panel) bool { return p.window == window })
	if level < 0 || asked.done {
		return call(defWindowProc, window, uintptr(kind), wParam, lParam)
	}
	p := asked.lists[level]
	at := point{int32(int16(lParam)), int32(int16(lParam >> 16))}
	switch kind {
	case 0x0200: // mouse moved
		p.moved(level, at)
	case 0x0202, 0x0205: // left or right button up
		if row := p.rowAt(at); row >= 0 {
			p.mark(row)
			p.pick(level, false)
		}
	case 0x020A: // the wheel; here the place is one on the screen
		on := slices.IndexFunc(asked.lists, func(q *panel) bool { return q.covers(at) })
		if on < 0 {
			on = len(asked.lists) - 1
		}
		asked.lists[on].wheel(on, at, int(int16(wParam>>16)))
	case 0x0100: // a key
		pressKey(wParam)
	case 0x0113:
		p.timer(level, wParam)
	case 0x0006: // focus
		if level == 0 && wParam&0xFFFF == 0 {
			finish(0)
		}
	case 0x0104, 0x0010, 0x0002: // Alt with something, asked to close, window gone
		finish(0)
	default:
		return call(defWindowProc, window, uintptr(kind), wParam, lParam)
	}
	return 0
}

func (p *panel) timer(level int, id uintptr) {
	stop := func() { call(user32.NewProc("KillTimer"), p.window, id) }
	switch id {
	case openingTimer:
		if time.Since(p.born) >= openingTime {
			stop()
		}
		p.draw()
	case hoverTimer:
		stop()
		p.follow(level, false)
	case outsideTimer:
		mouse := mousePosition()
		pressed := (call(user32.NewProc("GetAsyncKeyState"), 1) | call(user32.NewProc("GetAsyncKeyState"), 2)) & 0x8000
		if pressed != 0 && !slices.ContainsFunc(asked.lists, func(q *panel) bool { return q.covers(mouse) }) {
			finish(0)
		}
	}
}

func (p *panel) covers(at point) bool {
	return at.X >= p.at.X && at.Y >= p.at.Y && at.X < p.at.X+int32(p.canvas.w) && at.Y < p.at.Y+int32(p.canvas.h)
}

// rowAt is the entry at a place in the window that can be chosen, or -1.
func (p *panel) rowAt(at point) int {
	y := int(at.Y) - p.head
	if y < 0 || y >= p.view || at.X < 0 || int(at.X) >= p.canvas.w {
		return -1
	}
	return slices.IndexFunc(p.m.entries, func(e entry) bool {
		return e.kind == entryChoice && y+p.scroll >= e.y && y+p.scroll < e.y+e.h
	})
}

func (p *panel) mark(row int) {
	call(user32.NewProc("KillTimer"), p.window, hoverTimer)
	if row != p.row {
		p.row = row
		p.draw()
	}
}

func (p *panel) moved(level int, at point) {
	// Windows also says "moved" when a window appears under a mouse that is at rest.
	spot := point{p.at.X + at.X, p.at.Y + at.Y}
	if spot == asked.mouse {
		return
	}
	asked.mouse = spot
	// On the way here the mouse may have touched other entries of the lists before.
	for i := range level {
		asked.lists[i].mark(asked.lists[i+1].from)
	}
	if row := p.rowAt(at); row != p.row {
		p.mark(row)
		call(user32.NewProc("SetTimer"), p.window, hoverTimer, hoverDelay, 0)
	}
}

// follow makes the lists to the side fit the marked entry: it opens the one that belongs
// to it and closes any other.
func (p *panel) follow(level int, byKey bool) {
	if len(asked.lists) <= level+1 || asked.lists[level+1].from != p.row {
		closePanels(level + 1)
		if p.row < 0 || p.m.entries[p.row].inner == nil {
			return
		}
		e := p.m.entries[p.row]
		openPanel(e.inner, p.window, p.row, func(w, h int32, area rect) point {
			over := int32(scaled(4))
			at := point{p.at.X + int32(p.canvas.w) - over, p.at.Y + int32(p.head+e.y-p.scroll)}
			if at.X+w > area.right && p.at.X-w+over >= area.left {
				at.X = p.at.X - w + over
			}
			if e.inner.heading != "" {
				at.Y -= int32(scaled(38)) // its first entry next to this one
			}
			return at
		})
	}
	if next := asked.lists[level+1]; byKey && next.row < 0 {
		next.step(1)
	}
}

// pick chooses the marked entry.
func (p *panel) pick(level int, byKey bool) {
	if p.row < 0 {
		return
	}
	if e := p.m.entries[p.row]; e.inner == nil {
		finish(e.id)
	} else {
		p.follow(level, byKey)
	}
}

func (p *panel) wheel(level int, at point, turned int) {
	to := max(min(p.scroll-turned*scaled(78)/120, p.full-p.view), 0)
	if to == p.scroll {
		return
	}
	closePanels(level + 1)
	p.scroll = to
	p.row = p.rowAt(point{at.X - p.at.X, at.Y - p.at.Y})
	p.draw()
}

// step marks the next entry up or down, going round at the ends.
func (p *panel) step(by int) {
	count := len(p.m.entries)
	row := p.row
	if row < 0 && by < 0 {
		row = count
	}
	for range count {
		row = (row + by + count) % count
		if e := p.m.entries[row]; e.kind == entryChoice {
			p.scroll = max(min(p.scroll, e.y), e.y+e.h-p.view)
			p.mark(row)
			return
		}
	}
}

// pressKey works on the last list that is open.
func pressKey(key uintptr) {
	level := len(asked.lists) - 1
	p := asked.lists[level]
	switch key {
	case 0x26: // up
		p.step(-1)
	case 0x28: // down
		p.step(1)
	case 0x24: // home
		p.row = -1
		p.step(1)
	case 0x23: // end
		p.row = -1
		p.step(-1)
	case 0x27: // right
		if p.row >= 0 && p.m.entries[p.row].inner != nil {
			p.follow(level, true)
		}
	case 0x0D, 0x20: // enter, space
		p.pick(level, true)
	case 0x25, 0x1B: // left, escape
		if level > 0 {
			closePanels(level)
			asked.lists[level-1].mark(p.from)
		} else if key == 0x1B {
			finish(0)
		}
	}
}
