package main

// Notices music. All she ever learns is one number from Windows, how loud the
// speakers are at this moment; she never hears or keeps the sound itself.

import (
	"log"
	"math"
	"syscall"
	"time"
	"unsafe"
)

const (
	surelyMusic = 5 * time.Second         // this much nearly unbroken sound is music
	endsWithin  = 2500 * time.Millisecond // silence that ends it
	bounceTime  = 250 * time.Millisecond
	beatGap     = 180 * time.Millisecond // two beats are at least this far apart
	lookAgain   = 10 * time.Second       // for another playback device
)

type music struct {
	meter meter
	ear   ear
}

// listen takes one look at the loudness. Cheap enough for every tick.
func (m *music) listen(now time.Time, ownVoice bool) {
	peak := 0.0
	if !ownVoice {
		peak = m.meter.read(now)
	}
	m.ear.hear(now, peak, ownVoice)
}

func (m *music) playing() bool   { return m.ear.playing }
func (m *music) bounce() float64 { return m.ear.bounce }
func (m *music) lean() float64   { return m.ear.lean }
func (m *music) close()          { m.meter.close() }

// --- What the loudness means -------------------------------------------------

type ear struct {
	last     time.Time
	loudest  float64       // of the last few seconds
	steady   time.Duration // grows with sound, shrinks faster with silence
	playing  bool
	usual    float64 // the average level lately,
	spread   float64 // and how far from it the level usually is
	before   float64
	beat     time.Time
	side     float64 // where she leans until the next beat
	bounce   float64
	lean     float64
	hasHeard bool
}

// hear takes in the level, 0 to 1. While she talks herself it says nothing about music.
func (e *ear) hear(now time.Time, level float64, ownVoice bool) {
	if e.last.IsZero() {
		e.last = now
	}
	passed := min(max(now.Sub(e.last), 0), 400*time.Millisecond) // the PC may have slept
	e.last = now
	if !ownVoice {
		e.judge(level, passed)
		e.findBeat(now, level, passed)
	}
	e.move(now, passed)
}

// judge decides whether this is music. Speech stops for breath every few seconds,
// and that costs more than the words in between bring in.
func (e *ear) judge(level float64, passed time.Duration) {
	e.loudest = max(level, e.loudest*(1-part(passed, 5*time.Second)))
	sound := level > max(0.002, 0.02*e.loudest)
	switch {
	case sound && e.playing:
		e.steady += passed / 2
	case sound:
		e.steady += passed
	case e.playing:
		e.steady -= passed * time.Duration(surelyMusic/time.Millisecond) / time.Duration(endsWithin/time.Millisecond)
	default:
		e.steady -= passed * 4
	}
	e.steady = min(max(e.steady, 0), surelyMusic)
	if e.steady == surelyMusic {
		e.playing = true
	} else if e.steady == 0 {
		e.playing = false
	}
}

func (e *ear) findBeat(now time.Time, level float64, passed time.Duration) {
	if !e.hasHeard {
		e.hasHeard, e.usual = true, level
	}
	if e.playing && level > e.before && level > e.usual*1.1+e.spread && level > 0.002 && now.Sub(e.beat) >= beatGap {
		e.beat = now
		if e.side == 0 {
			e.side = 1
		}
		e.side = -e.side
	}
	e.before = level
	share := part(passed, 700*time.Millisecond)
	e.spread += (math.Abs(level-e.usual) - e.spread) * share
	e.usual += (level - e.usual) * share
}

func (e *ear) move(now time.Time, passed time.Duration) {
	since := now.Sub(e.beat)
	left := max(1-since.Seconds()/bounceTime.Seconds(), 0)
	e.bounce = left * left
	to := e.side
	if !e.playing || since > 1500*time.Millisecond {
		to = 0 // nothing to dance to: stand straight
	}
	e.lean += (to - e.lean) * part(passed, 120*time.Millisecond)
}

// part is how much of the way something goes in this time if it slows down smoothly.
func part(passed, pace time.Duration) float64 {
	return 1 - math.Exp(-passed.Seconds()/pace.Seconds())
}

// --- How loud the speakers are -------------------------------------------------

type guid struct {
	a    uint32
	b, c uint16
	d    [8]byte
}

var (
	ole32 = syscall.NewLazyDLL("ole32.dll")

	deviceList  = guid{0xBCDE0395, 0xE52F, 0x467C, [8]byte{0x8E, 0x3D, 0xC4, 0x57, 0x92, 0x91, 0x69, 0x2E}}
	aDeviceList = guid{0xA95664D2, 0x9614, 0x4F35, [8]byte{0xA7, 0x46, 0xDE, 0x8D, 0xB6, 0x36, 0x17, 0xE6}}
	aLevelMeter = guid{0xC02216F6, 0x8C67, 0x4B5B, [8]byte{0x9D, 0x00, 0xD0, 0x08, 0xE7, 0x3E, 0x00, 0x64}}
)

// object is something Windows lent us. Its first field leads to a list of functions,
// which are called by their number.
type object struct{ functions *[16]uintptr }

//go:uintptrescapes
func (o *object) call(number int, a ...uintptr) uintptr {
	r, _, _ := syscall.SyscallN(o.functions[number], append([]uintptr{uintptr(unsafe.Pointer(o))}, a...)...)
	return r
}

func release(o **object) {
	if *o != nil {
		(*o).call(2)
		*o = nil
	}
}

func failed(result uintptr) bool { return int32(result) < 0 }

type meter struct {
	ready, started bool
	level          *object // nil while there is no device
	next           time.Time
	complained     bool
}

// read gives the loudest moment of the last few milliseconds, 0 to 1.
func (m *meter) read(now time.Time) float64 {
	if !now.Before(m.next) {
		m.open()
		m.next = now.Add(lookAgain)
	}
	if m.level == nil {
		return 0
	}
	var peak float32
	if failed(m.level.call(3, uintptr(unsafe.Pointer(&peak)))) {
		release(&m.level) // the device is gone; look again in a while
		return 0
	}
	return float64(peak)
}

// open finds the device that plays sound now. The user may have changed it.
func (m *meter) open() {
	if !m.ready {
		m.ready = true
		// Refused if this thread already uses COM in another way, which is fine too.
		m.started = !failed(call(ole32.NewProc("CoInitializeEx"), 0, 2))
	}
	release(&m.level)
	var list, device *object
	defer release(&list)
	defer release(&device)
	result := call(ole32.NewProc("CoCreateInstance"), uintptr(unsafe.Pointer(&deviceList)), 0, 1,
		uintptr(unsafe.Pointer(&aDeviceList)), uintptr(unsafe.Pointer(&list)))
	if !failed(result) && list != nil {
		result = list.call(4, 0, 1, uintptr(unsafe.Pointer(&device))) // the default for playing music
	}
	if !failed(result) && device != nil {
		result = device.call(3, uintptr(unsafe.Pointer(&aLevelMeter)), 1, 0, uintptr(unsafe.Pointer(&m.level)))
	}
	if failed(result) {
		m.level = nil
		if !m.complained {
			log.Printf("cannot see how loud the speakers are: %#x", uint32(result))
		}
	}
	m.complained = failed(result) // say it once, not every 10 seconds
}

func (m *meter) close() {
	release(&m.level)
	if m.started {
		call(ole32.NewProc("CoUninitialize"))
	}
	*m = meter{}
}
