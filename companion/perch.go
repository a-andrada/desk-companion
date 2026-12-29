package main

import (
	"math/rand/v2"
	"os"
	"syscall"
	"time"
	"unsafe"
)

// Dropped on the upper edge of a window she stays there, moves along with it, and falls
// when it goes away.

type perch struct {
	window  uintptr // 0 when she is not on one
	dx      int32   // from its left side to the middle of her
	at      rect
	moved   time.Time
	falling bool
	speed   float64
	y       float64
	pose    string // what she was in when she took her place
	size    int
}

// Where a pose touches what it is on, in the artwork's size.
var seats = map[string]float64{"sit-edge": 783, "stand": groundY, "sit-floor": groundY, "crouch": groundY, "sleep": groundY}

// frameOf is the visible edge of a window, without its shadow.
func frameOf(window uintptr) rect {
	var r rect
	if call(dwmGetAttribute, window, 9, uintptr(unsafe.Pointer(&r)), unsafe.Sizeof(r)) != 0 {
		return windowRect(window)
	}
	return r
}

var (
	dwmGetAttribute = syscall.NewLazyDLL("dwmapi.dll").NewProc("DwmGetWindowAttribute")
	isWindow        = user32.NewProc("IsWindow")
	isVisible       = user32.NewProc("IsWindowVisible")
	isMinimised     = user32.NewProc("IsIconic")
	isMaximised     = user32.NewProc("IsZoomed")
	nextWindow      = user32.NewProc("GetWindow")
	windowProcess   = user32.NewProc("GetWindowThreadProcessId")
	windowStyle     = user32.NewProc("GetWindowLongPtrW")
	windowClassName = user32.NewProc("GetClassNameW")
)

// openWindows lists the windows of other programs, from front to back.
func openWindows() (list []uintptr) {
	for w := call(user32.NewProc("GetTopWindow"), 0); w != 0; w = call(nextWindow, w, 2) {
		if call(isVisible, w) == 0 || call(isMinimised, w) != 0 {
			continue
		}
		var process, cloaked uint32
		call(windowProcess, w, uintptr(unsafe.Pointer(&process)))
		call(dwmGetAttribute, w, 14, uintptr(unsafe.Pointer(&cloaked)), 4)
		if int(process) == os.Getpid() || cloaked != 0 {
			continue
		}
		const clickThrough, toolWindow, neverActive = 0x20, 0x80, 0x8000000 // overlays and the like
		if call(windowStyle, w, ^uintptr(19))&(clickThrough|toolWindow|neverActive) != 0 {
			continue
		}
		var name [64]uint16
		call(windowClassName, w, uintptr(unsafe.Pointer(&name[0])), 64)
		switch syscall.UTF16ToString(name[:]) {
		case "Progman", "WorkerW", "Shell_TrayWnd", "Shell_SecondaryTrayWnd", "DeskCompanion":
			continue
		}
		if r := frameOf(w); r.right-r.left >= 150 && r.bottom-r.top >= 60 {
			list = append(list, w)
		}
	}
	return list
}

// ledge finds the window edge she was dropped on: near her feet, her seat or the mouse.
func (c *character) ledge(mouse point) uintptr {
	r := c.where()
	zoom := float64(c.Size) / canvasSize
	middle := (r.left + r.right) / 2
	windows := openWindows()
	best, nearest := uintptr(0), int32(0)
	for i, w := range windows {
		at := frameOf(w)
		if middle < at.left+10 || middle > at.right-10 || !c.roomAbove(at) || call(isMaximised, w) != 0 {
			continue
		}
		far := min(apart(at.top, r.top+int32(groundY*zoom)), apart(at.top, r.top+int32(seats["sit-edge"]*zoom)), apart(at.top, mouse.Y)*2)
		if far > int32(c.Size/6) || best != 0 && far >= nearest {
			continue
		}
		hidden := false // by a window in front of it
		for _, front := range windows[:i] {
			f := frameOf(front)
			hidden = hidden || middle > f.left && middle < f.right && at.top+4 > f.top && at.top+4 < f.bottom
		}
		if !hidden {
			best, nearest = w, far
		}
	}
	return best
}

func apart(a, b int32) int32 { return max(a-b, b-a) }

func (c *character) roomAbove(at rect) bool {
	area := workAreaAt(point{(at.left + at.right) / 2, at.top + 1})
	return at.top-area.top > int32(c.Size/2) && at.top < area.bottom-20
}

// climb puts her on a window. The pose must be one that can sit or stand there.
func (c *character) climb(window uintptr) {
	r := c.where()
	at := frameOf(window)
	c.perch = perch{window: window, at: at, dx: (r.left+r.right)/2 - at.left, moved: time.Now()}
	c.OnWindow = true
	c.sitDown()
}

func (c *character) perchPose() string {
	fitting := []string{"sit-edge", "stand", "sit-floor", "crouch"}
	if c.Pose != "sit-edge" && rand.IntN(3) > 0 {
		return "sit-edge"
	}
	for {
		if p := fitting[rand.IntN(len(fitting))]; p != c.Pose {
			return p
		}
	}
}

// sitDown moves her to her place on the window.
func (c *character) sitDown() {
	p := &c.perch
	p.pose, p.size = c.pose, c.Size
	p.dx = min(max(p.dx, 20), max(p.at.right-p.at.left-20, 20))
	seat := int32(seats[c.pose] / canvasSize * float64(c.Size))
	c.next = &point{p.at.left + p.dx - int32(c.Size/2), p.at.top - seat}
	c.Feet = &point{c.next.X + int32(groundX/canvasSize*float64(c.Size)), c.next.Y + int32(groundY/canvasSize*float64(c.Size))}
}

func (c *character) leavePerch() { c.perch, c.OnWindow = perch{}, false }

// returnToPerch finds the window she sat on when she was closed, or something else.
func (c *character) returnToPerch() {
	if !c.OnWindow || c.Peeking {
		return
	}
	if window := c.ledge(point{}); window != 0 {
		c.climb(window)
	} else {
		c.fall()
	}
}

// ride follows the window she is on, or the law of gravity.
func (c *character) ride(now time.Time, passed time.Duration) {
	p := &c.perch
	if p.falling {
		seconds := min(passed.Seconds(), 0.05)
		p.speed += 3800 * seconds
		p.y += p.speed * seconds
		r := c.where()
		floor := float64(workAreaAt(point{(r.left + r.right) / 2, r.top + int32(c.Size/2)}).bottom-4) - groundY/canvasSize*float64(c.Size)
		landed := p.y >= floor
		c.next = &point{r.left, int32(min(p.y, floor))}
		if landed {
			c.leavePerch()
			c.keepOnScreen()
			c.save(c.home)
			c.react("window_fell")
		}
		return
	}
	if p.window == 0 {
		return
	}
	if _, fits := seats[c.pose]; !fits {
		c.leavePerch()
		return
	}
	if call(isWindow, p.window) == 0 || call(isVisible, p.window) == 0 || call(isMinimised, p.window) != 0 || call(isMaximised, p.window) != 0 {
		c.fall()
		return
	}
	if at := frameOf(p.window); at != p.at || p.pose != c.pose || p.size != c.Size {
		p.at, p.moved = at, now
		if !c.roomAbove(at) {
			c.fall()
			return
		}
		c.sitDown()
	}
}

func (c *character) fall() {
	c.OnWindow = false
	c.perch = perch{falling: true, y: float64(c.where().top)}
	if c.Pose != "sleep" {
		c.Pose = "crouch"
	}
	c.play(step{"surprised", time.Second})
}
