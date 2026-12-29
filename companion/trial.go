//go:build trial

package main

import (
	"image"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Extra commands for checking her without touching the real mouse:
// go build -tags trial
func init() {
	className, logName = "DeskCompanionTrial", "desk-companion-trial.log"
	takeFocus = func(uintptr) bool { return true } // the user is working in another window
	var gaps []time.Duration
	var lastShown time.Time
	onPicture = func() {
		now := time.Now()
		if !lastShown.IsZero() {
			gaps = append(gaps, now.Sub(lastShown).Round(100*time.Microsecond))
		}
		lastShown = now
	}
	fake := point{1200, 700}
	mouseNow = func() point { return fake }
	extraCommand = func(c *character, words []string) {
		var n []int32
		for _, word := range words[1:] {
			v, _ := strconv.Atoi(word)
			n = append(n, int32(v))
		}
		switch words[0] {
		case "mouse":
			fake = point{n[0], n[1]}
		case "choose":
			c.choose(int(n[0]), soundsIn(c.lines))
		case "press":
			c.press(point{n[0], n[1]})
		case "moved":
			c.moved(point{n[0], n[1]})
		case "release":
			c.release()
		case "chat": // it is time to say something
			c.nextChat = time.Now()
		case "hour":
			clock = func() time.Time { return time.Date(2030, 1, 1, int(n[0]), 30, 0, 0, time.Local) }
		case "frames": // how evenly pictures came since the last time this was asked
			slices.Sort(gaps)
			if k := len(gaps); k > 0 {
				log.Printf("%s: shapes at %.2f, %d pictures, middle gap %v, 99%% under %v, longest %v", words[1], c.smallAge, k, gaps[k/2], gaps[k*99/100], gaps[k-1])
			}
			gaps, lastShown = nil, time.Time{}
		case "windows": // only where they are
			for _, w := range openWindows() {
				log.Printf("window %v", frameOf(w))
			}
		case "trust":
			c.Trust = int(n[0])
		case "sense": // act as if this had been noticed
			c.senses.remark(words[1])
		case "glitch":
			c.senses.glitchAt = time.Now()
		case "hot":
			c.senses.hot = !c.senses.hot
			c.senses.checked = time.Now().Add(time.Minute)
		case "beat": // pretend there is music
			danceTrial = !danceTrial
		case "tick":
			c.tick()
		case "menu": // at the place set with "mouse"
			c.openMenu()
		case "demo":
			log.Print("demo returned ", demoMenu().ask(c.window))
		case "panelscale":
			panelScale = float64(n[0]) / 100
		case "panel": // which list, which message, wParam, x, y
			window := c.window // -1 is she herself
			if n[0] >= 0 && int(n[0]) < len(asked.lists) {
				window = asked.lists[n[0]].window
			}
			if n[0] < int32(len(asked.lists)) {
				call(postMessage, window, uintptr(n[1]), uintptr(n[2]), uintptr(uint32(n[4])<<16|uint32(n[3])&0xFFFF))
			}
		case "panels":
			logPanels(words[1])
		case "panelshot": // perhaps as it is so many milliseconds after opening
			for i, p := range asked.lists {
				if len(n) > 1 {
					p.born = time.Now().Add(-time.Duration(n[1]) * time.Millisecond)
					p.draw()
				}
				savePicture(filepath.Join(c.home, "shots", words[1]+strconv.Itoa(i)+".png"), p.canvas)
			}
		case "manytimes":
			manyTimes(c)
		case "shot": // what she looks like now, on grey
			savePicture(filepath.Join(c.home, "shots", words[1]+".png"), c.canvas)
		case "state":
			r := windowRect(c.window)
			talking := ""
			if c.speech != nil {
				talking = "talking:" + c.lastKind + " for " + (time.Duration(len(c.speech.sound.samples)/c.speech.sound.channels) * time.Second / time.Duration(c.speech.sound.rate)).Round(100*time.Millisecond).String()
			}
			log.Printf("%s: perch %v falling %v small %v trust %d queue %d reminders %d; at %d,%d size %dx%d pose %s mood %s face %q feet %v stream %.2f going %v peeking %v away %v covered %v wave %v %s sound %v %d top %v waiting %d ready %v box %v",
				strings.Join(words[1:], " "), c.perch.window != 0, c.perch.falling, c.SmallAt, c.Trust, len(c.queue), len(c.Reminders), r.left, r.top, r.right-r.left, r.bottom-r.top, c.pose, c.Mood, c.face, *c.Feet,
				c.stream.amount, c.trail.going, c.Peeking, c.away, c.covered, c.wave != nil, talking,
				c.Sound, c.Volume, c.OnTop, len(c.voice.waiting), c.voice.ready, box.open)
		}
	}
}

// savePicture shows a canvas on grey.
func savePicture(file string, c *canvas) {
	img := image.NewRGBA(image.Rect(0, 0, c.w, c.h))
	for i := 0; i < len(c.pix); i += 4 {
		p := c.pix[i:][:4]
		rest := (255 - int(p[3])) * 110 / 255
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = byte(min(int(p[2])+rest, 255)), byte(min(int(p[1])+rest, 255)), byte(min(int(p[0])+rest, 255)), 255
	}
	f, _ := os.Create(file)
	png.Encode(f, img)
	f.Close()
}

// demoMenu has one of everything.
func demoMenu() menu {
	deep := newMenu()
	deep.add(31, "Deepest", true)
	long := newMenu()
	for i := range 60 {
		long.add(100+i, "Entry "+strconv.Itoa(i), i == 3)
	}
	side := newMenu()
	side.add(21, "First", false)
	side.add(22, "Second & ticked", true)
	side.sub("Deeper", deep)
	m := newMenu()
	m.title("DEMO // ONLINE")
	m.info("Level 3, 120 points")
	m.add(1, "Plain", false)
	m.add(2, "Ticked", true)
	m.locked("Locked (level 5)")
	m.line()
	m.sub("Side", side)
	m.sub("Long list", long)
	m.add(3, "A very long name of a sound file that will never fit in here, whatever happens", false)
	return m
}

func logPanels(name string) {
	objects := call(user32.NewProc("GetGuiResources"), ^uintptr(0), 0)
	windows := call(user32.NewProc("GetGuiResources"), ^uintptr(0), 1)
	log.Printf("%s: open %v, %d lists, %d drawing objects, %d windows and such", name, asked.open, len(asked.lists), objects, windows)
	for _, p := range asked.lists {
		r := windowRect(p.window)
		spot := uintptr(uint32(p.at.Y+60))<<32 | uintptr(uint32(p.at.X+60))
		inFront := call(user32.NewProc("WindowFromPoint"), spot) == p.window
		log.Printf("   %q in front %v at %d,%d to %d,%d marked %d scroll %d of %d in %d, work area %v", p.m.heading, inFront, r.left, r.top, r.right, r.bottom,
			p.row, p.scroll, p.full, p.view, workAreaAt(p.at))
	}
}

// manyTimes opens and closes the menu with a list to the side.
func manyTimes(c *character) {
	logPanels("before")
	wrong := 0
	for range 50 {
		later(func() {
			for _, key := range []uintptr{0x23, 0x26, 0x27, 0x25, 0x1B} { // end, up, right, left, escape
				call(postMessage, asked.lists[0].window, 0x0100, key, 0)
			}
		})
		if demoMenu().ask(c.window) != 0 {
			wrong++
		}
	}
	logPanels("after, wrong answers " + strconv.Itoa(wrong))
}
