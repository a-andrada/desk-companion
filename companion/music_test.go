package main

import (
	"math"
	"os"
	"runtime"
	"testing"
	"time"
)

// play lets her hear a made-up sound and reports how it went.
type heard struct {
	started, stopped time.Duration // 0 if never
	bounces          int
	left, right      float64
	biggestStep      float64 // of lean between two looks
}

func play(e *ear, every, long time.Duration, sound func(at float64) float64) (h heard) {
	start := time.Unix(1000, 0)
	if !e.last.IsZero() {
		start = e.last
	}
	was, wasBounce, wasLean := e.playing, e.bounce, e.lean
	for at := every; at <= long; at += every {
		e.hear(start.Add(at), sound(at.Seconds()), false)
		if e.playing && !was {
			h.started = at
		} else if !e.playing && was {
			h.stopped = at
		}
		if e.bounce > wasBounce {
			h.bounces++
		}
		h.left, h.right = min(h.left, e.lean), max(h.right, e.lean)
		h.biggestStep = max(h.biggestStep, math.Abs(e.lean-wasLean))
		was, wasBounce, wasLean = e.playing, e.bounce, e.lean
	}
	return h
}

func silence(float64) float64 { return 0 }

// beat120 is a drum twice a second over something softer.
func beat120(loud float64) func(float64) float64 {
	return func(at float64) float64 {
		return loud * (0.25 + 0.05*math.Sin(at*7) + 0.7*math.Exp(-math.Mod(at, 0.5)/0.09))
	}
}

// speaking has syllables, short gaps between words and a breath after each sentence.
func speaking(at float64) float64 {
	if math.Mod(at, 3.1) > 2.4 || math.Mod(at, 0.9) > 0.82 {
		return 0.0005
	}
	return 0.1 + 0.3*math.Abs(math.Sin(at*13))
}

func TestHearsMusic(t *testing.T) {
	for _, every := range []time.Duration{33 * time.Millisecond, 200 * time.Millisecond} {
		for _, loud := range []float64{1, 0.02} {
			e := &ear{}
			h := play(e, every, 8*time.Second, beat120(loud))
			if h.started < 4500*time.Millisecond || h.started > 6*time.Second {
				t.Errorf("every %v, loudness %v: noticed after %v", every, loud, h.started)
			}
			h = play(e, every, 10*time.Second, beat120(loud))
			if every < 100*time.Millisecond {
				if h.bounces < 19 || h.bounces > 21 {
					t.Errorf("loudness %v: %d bounces for 20 beats", loud, h.bounces)
				}
				if h.left > -0.9 || h.right < 0.9 || h.biggestStep > 0.6 {
					t.Errorf("does not swing well: %+v", h)
				}
			}
			h = play(e, every, 5*time.Second, silence)
			if h.stopped < 2*time.Second || h.stopped > 3*time.Second {
				t.Errorf("every %v: stopped after %v", every, h.stopped)
			}
			if e.bounce != 0 || math.Abs(e.lean) > 0.01 {
				t.Error("still moving in silence: ", e.bounce, e.lean)
			}
		}
	}
}

func TestSpeechAndSilenceAreNotMusic(t *testing.T) {
	for _, every := range []time.Duration{33 * time.Millisecond, 200 * time.Millisecond} {
		if h := play(&ear{}, every, time.Minute, speaking); h.started != 0 {
			t.Errorf("every %v: took speech for music after %v", every, h.started)
		}
		if h := play(&ear{}, every, time.Minute, silence); h.started != 0 || h.bounces != 0 {
			t.Errorf("silence: %+v", h)
		}
		ding := func(at float64) float64 { return math.Exp(-at * 2) }
		if h := play(&ear{}, every, time.Minute, ding); h.started != 0 {
			t.Errorf("a single sound: %+v", h)
		}
	}
}

func TestOwnVoiceChangesNothing(t *testing.T) {
	e := &ear{}
	talk := func() {
		for range 300 {
			e.hear(e.last.Add(33*time.Millisecond), 1, true)
		}
	}
	e.last = time.Unix(1000, 0)
	if talk(); e.playing {
		t.Error("took herself for music")
	}
	play(e, 33*time.Millisecond, 8*time.Second, beat120(1))
	if talk(); !e.playing || e.bounce != 0 {
		t.Error("lost the music while talking")
	}
}

func TestBounceFallsOff(t *testing.T) {
	e := &ear{playing: true, last: time.Unix(1000, 0), steady: surelyMusic}
	e.beat = e.last
	was := 1.0
	for range 25 {
		e.hear(e.last.Add(10*time.Millisecond), 0.1, true)
		if e.bounce >= was || was-e.bounce > 0.1 {
			t.Fatal("jumps: ", was, e.bounce)
		}
		was = e.bounce
	}
	if e.bounce != 0 {
		t.Error("still bouncing: ", e.bounce)
	}
}

// Looks at the real speakers for a few seconds, only when asked to:
// METER=1 go test -run RealMeter -v .
func TestRealMeter(t *testing.T) {
	if os.Getenv("METER") == "" {
		t.Skip("set METER=1 to try it")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var m music
	var opening, longest, all time.Duration
	loudest, looks := 0.0, 0
	for start := time.Now(); time.Since(start) < 12*time.Second; time.Sleep(33 * time.Millisecond) {
		opens := !time.Now().Before(m.meter.next)
		before := time.Now()
		m.listen(before, false)
		took := time.Since(before)
		if opens {
			opening = max(opening, took)
			t.Log("opening took ", took)
		} else {
			longest, all, looks = max(longest, took), all+took, looks+1
		}
		loudest = max(loudest, m.ear.before)
	}
	t.Logf("device found %v, loudest %.4f, playing %v, one look %v on average, %v at most",
		m.meter.level != nil, loudest, m.playing(), all/time.Duration(looks), longest)
	if m.meter.level == nil {
		t.Error("no device")
	}
	// A broken device must only mean silence.
	release(&m.meter.level)
	m.listen(time.Now(), false)
	m.close()
	m.close()
	m.listen(time.Now(), false)
	m.close()
}
