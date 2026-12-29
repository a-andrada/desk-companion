package main

import (
	"fmt"
	"math"
	"math/rand/v2"
	"strings"
	"time"
	"unsafe"
)

// She notices what is going on: long work, late hours, coming back, a hot processor and
// a low battery. Only times and percentages are looked at, never what you do.

type senses struct {
	checked     time.Time
	activeSince time.Time
	lastActive  time.Time
	longTold    int
	lateTold    string // the date
	want        string // something to say as soon as she may
	wantUntil   time.Time

	cpuBusy, cpuAll uint64
	hotFor          int
	hot, low        bool
	sweats          bool // drawn with drops
	hotTold         time.Time
	lowTold         bool

	glitchAt, glitchEnd time.Time
	glitchTold          bool
	musicTold           time.Time
	company             time.Time // for trust
	touched             time.Time
}

// mayTalk says whether speaking up by herself would be all right now.
func (c *character) mayTalk() bool {
	return c.Sound && !c.away && !c.covered && !c.Peeking && c.Pose != "sleep" && !c.busy() && idleTime() < nobodyThere
}

func (c *character) busy() bool {
	return c.speech != nil || c.loading || len(c.queue) > 0 || c.dragging || c.clicks > 0 || c.wave != nil ||
		c.trail.going || c.perch.falling || c.voice.speaking() || typeBoxOpen()
}

// remark is said soon, or not at all if there is no good moment.
func (s *senses) remark(kind string) {
	s.want, s.wantUntil = kind, time.Now().Add(3*time.Minute)
}

func (c *character) sense(now time.Time) {
	s := &c.senses
	if s.want != "" {
		if now.After(s.wantUntil) {
			s.want = ""
		} else if c.mayTalk() || c.Peeking && strings.HasPrefix(s.want, "pc_") && c.speech == nil && c.Sound {
			c.react(s.want) // warnings also come while she is minimised
			s.want = ""
		}
	}
	if now.Sub(s.checked) < 5*time.Second {
		return
	}
	s.checked = now
	if c.Aware {
		c.notice(now, idleTime())
		c.feelMachine(now)
	} else {
		s.hot, s.low = false, false
	}
	c.keepCompany(now)
}

func (c *character) notice(now time.Time, idle time.Duration) {
	s := &c.senses
	if idle >= nobodyThere {
		s.activeSince = time.Time{}
		return
	}
	gone := now.Sub(s.lastActive)
	returned := !s.lastActive.IsZero() && gone > 15*time.Minute
	s.lastActive = now
	if s.activeSince.IsZero() {
		s.activeSince, s.longTold = now, 0
	}
	hour, today := clock().Hour(), clock().Format(time.DateOnly)
	switch {
	case hour >= 5 && hour < 11 && c.Morning != today:
		c.Morning = today
		c.save(c.home)
		s.remark("aware_morning")
	case returned:
		s.remark("aware_back")
	case hour >= 1 && hour < 5 && s.lateTold != today:
		s.lateTold = today
		s.remark("aware_late")
	case int(now.Sub(s.activeSince)/(2*time.Hour)) > s.longTold:
		s.longTold++
		s.remark("aware_long")
	}
}

// feelMachine watches how busy the processor is and how full the battery.
func (c *character) feelMachine(now time.Time) {
	s := &c.senses
	var idle, kernel, user uint64 // kernel includes idle
	call(kernel32.NewProc("GetSystemTimes"), uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kernel)), uintptr(unsafe.Pointer(&user)))
	all, busy := kernel+user, kernel+user-idle
	part := 0.0
	if s.cpuAll != 0 && all > s.cpuAll {
		part = float64(busy-s.cpuBusy) / float64(all-s.cpuAll)
	}
	s.cpuAll, s.cpuBusy = all, busy
	if part > 0.85 && !c.voice.working() { // her own voice is heavy work too
		s.hotFor++
	} else if part < 0.7 {
		s.hotFor = 0
	}
	s.hot = s.hotFor >= 4
	if s.hot && now.Sub(s.hotTold) > 30*time.Minute {
		s.hotTold = now
		s.remark("pc_hot")
	}

	power := struct {
		plugged, battery, percent, saver byte
		left, full                       uint32
	}{}
	call(kernel32.NewProc("GetSystemPowerStatus"), uintptr(unsafe.Pointer(&power)))
	s.low = power.plugged == 0 && power.battery&128 == 0 && power.percent <= 20
	if !s.low {
		s.lowTold = false
	} else if !s.lowTold {
		s.lowTold = true
		s.remark("pc_low_battery")
	}
}

// sweat draws drops beside her head while the processor is hot.
func (c *character) sweat(on *picture, now time.Time) {
	a := c.anchorOf("pose-" + c.pose)
	zoom := float64(c.Size) / canvasSize
	for i, side := range []float64{-1, 1} {
		part := math.Mod(now.Sub(c.born).Seconds()/1.5+float64(i)*0.45, 1)
		size := 26 * min(part*5, (1-part)*3, 1)
		x, y := side*118, -70+part*130
		drop := outline{{x, y - size}, {x + size*0.45, y + size*0.3}, {x, y + size*0.75}, {x - size*0.45, y + size*0.3}}
		on.fill(a.place(drop, zoom), color{255, 215, 90})
	}
}

// --- Glitches ----------------------------------------------------------------

func (c *character) planGlitch() {
	c.senses.glitchAt = time.Now().Add(between(25*60, 70*60))
}

// glitching says whether she is falling apart for a moment right now.
func (c *character) glitching(now time.Time) bool {
	s := &c.senses
	if c.Glitches && now.After(s.glitchAt) {
		c.planGlitch()
		if !c.busy() && !c.Peeking && c.Pose != "sleep" {
			s.glitchEnd, s.glitchTold = now.Add(900*time.Millisecond), false
		}
	}
	if now.Before(s.glitchEnd) {
		return s.glitchEnd.Sub(now).Milliseconds()/110%3 != 0
	}
	if !s.glitchTold && !s.glitchEnd.IsZero() && now.Sub(s.glitchEnd) > 700*time.Millisecond {
		s.glitchTold = true
		if rand.IntN(3) > 0 && c.mayTalk() {
			c.react("glitch")
		}
	}
	return false
}

// --- Trust ---------------------------------------------------------------------

var trustLevels = []struct {
	from int
	name string
}{{0, "Stranger"}, {40, "Contact"}, {150, "Choom"}, {400, "Crew"}, {900, "Family"}}

// Hair colours that have to be earned, with the level they need.
var earned = map[string]int{"chrome": 1, "ghost": 2, "inferno": 3, "hologram": 4}

func (c *character) trustLevel() int {
	level := 0
	for i, one := range trustLevels {
		if c.Trust >= one.from {
			level = i
		}
	}
	return level
}

// keepCompany adds a little trust for time spent together, and tells about a new level.
func (c *character) keepCompany(now time.Time) {
	s := &c.senses
	if now.Sub(s.company) > 10*time.Minute {
		if !s.company.IsZero() && idleTime() < nobodyThere && !c.away {
			c.Trust++
		}
		s.company = now
	}
	if level := c.trustLevel(); level > c.TrustTold && s.want == "" && c.mayTalk() {
		c.TrustTold++
		c.react("trust_" + string(rune('0'+c.TrustTold)))
		c.save(c.home)
	}
}

// wasTouched adds trust, but not for clicking like mad.
func (c *character) wasTouched() {
	if now := time.Now(); now.Sub(c.senses.touched) > 15*time.Second {
		c.senses.touched = now
		c.Trust++
	}
}

// greet is warmer once she trusts you.
func (c *character) greet() {
	kind := "greet"
	if c.trustLevel() >= 2 && rand.IntN(5) < 2 && len(soundsIn(c.linesFor("greet_close"))) > 0 {
		kind = "greet_close"
	}
	c.react(kind)
}

// trustLeft says how far the next level is.
func (c *character) trustLeft() string {
	if level := c.trustLevel(); level+1 < len(trustLevels) {
		return fmt.Sprintf("  %d/%d", c.Trust, trustLevels[level+1].from)
	}
	return ""
}
