package main

import (
	"slices"
	"time"
)

// Rare reactions to very particular things. Each has a folder in voice-lines/ whose
// name starts with egg_. Without one, the ordinary reaction happens.

const eggPause = 6 * time.Second // touches further apart do not belong together

type memory struct {
	touches   []string // the last few, for patterns
	lastTouch time.Time
	wakes     []time.Time
	night     string // the last date she remarked on the late hour
	hair      time.Time

	picked  time.Time // when the current drag began
	turns   []time.Time
	turnX   int32
	right   bool
	carried bool // already said something special during this drag
}

var clock = time.Now // trials can put another time here

// special plays a rare reaction, if she has lines for it.
func (c *character) special(kind string) bool {
	if len(soundsIn(c.linesFor("egg_"+kind))) == 0 {
		return false
	}
	c.react("egg_" + kind)
	return true
}

// clicked answers a number of clicks in quick succession.
func (c *character) clicked(count int) {
	m, now := &c.memory, time.Now()
	kind := clickNames[min(count, len(clickNames))-1]
	if now.Sub(m.lastTouch) > eggPause {
		m.touches = nil
	}
	m.lastTouch = now
	m.touches = append(m.touches, kind)
	ends := func(pattern ...string) bool {
		n := len(m.touches) - len(pattern)
		return n >= 0 && slices.Equal(m.touches[n:], pattern)
	}
	rare := ""
	switch today := clock().Format(time.DateOnly); {
	case count >= 10:
		rare = "ten_clicks"
	case ends("click", "double_click", "triple_click"):
		rare = "one_two_three"
	case ends("click", "click", "click", "click", "click"):
		rare = "five_singles"
	case clock().Hour() < 5 && m.night != today:
		m.night, rare = today, "late_night"
	}
	if rare != "" && c.special(rare) {
		if rare != "late_night" {
			m.touches = nil
		}
		return
	}
	c.react(kind)
}

// woken answers being woken; the third time in five minutes she has had enough.
func (c *character) woken() {
	m, now := &c.memory, time.Now()
	m.wakes = slices.DeleteFunc(m.wakes, func(t time.Time) bool { return now.Sub(t) > 5*time.Minute })
	m.wakes = append(m.wakes, now)
	if len(m.wakes) >= 3 && c.special("woken_again") {
		m.wakes = nil
		return
	}
	c.react("wake")
}

func (c *character) startCarry(x int32) {
	m := &c.memory
	m.picked, m.turns, m.turnX, m.carried = time.Now(), nil, x, false
}

// carriedTo notices being shaken: five quick turns between left and right.
func (c *character) carriedTo(x int32) {
	m, now := &c.memory, time.Now()
	ahead := x - m.turnX
	if !m.right {
		ahead = -ahead
	}
	if ahead > 0 {
		m.turnX = x
	} else if ahead < -40 {
		m.right, m.turnX = !m.right, x
		m.turns = append(m.turns, now)
	}
	if n := len(m.turns); !m.carried && n >= 5 && now.Sub(m.turns[n-5]) < 1500*time.Millisecond {
		m.carried = c.special("shaken")
	}
}

// stillCarried complains when it takes long.
func (c *character) stillCarried() {
	if m := &c.memory; !m.carried && time.Since(m.picked) > 9*time.Second {
		m.carried = c.special("long_hold")
	}
}

// showHair is said about a new look, but not at every try in the menu.
func (c *character) showHair() {
	if time.Since(c.memory.hair) > 2*time.Minute && c.special("new_hair") {
		c.memory.hair = time.Now()
	}
}
