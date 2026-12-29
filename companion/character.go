package main

import (
	"encoding/json"
	"log"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	canvasSize = 1254.0 // the artwork's own coordinates
	groundX    = 627.0
	groundY    = 1166.0

	waveFrames    = 40
	waveFrameTime = 3375 * time.Millisecond / waveFrames
	dragStart     = 6                      // pixels
	clickPause    = 400 * time.Millisecond // clicks closer together belong together

)

var clickNames = []string{"click", "double_click", "triple_click", "many_clicks"}

type step struct {
	face string
	long time.Duration
}

type place struct {
	At           []float64
	Angle, Scale float64
}

type character struct {
	home, art, lines string
	settings
	window uintptr
	canvas *canvas

	layout struct {
		Face  [4]float64
		Poses map[string]place
	}
	pose    string   // the pose she is in now; settings.Pose is the one she was given
	body    *picture // her without a changed face, at the current size
	figure  *picture // her with the current face
	patches map[string]patch
	small   stream // what she is while minimised

	face     string
	breath   float64
	smallAge float64
	dirty    bool

	steps     []step
	stepEnds  time.Time
	born      time.Time
	nextBlink time.Time
	nextLook  time.Time
	lastTick  time.Time

	wave     *wave
	speech   *speech
	voice    voice
	touches  map[string]struct{ Face string }
	nextChat time.Time
	heard    map[string][]string // the lines of each kind used lately
	lastKind string              // the line she said last
	memory   memory
	next     *point    // where her window goes with the next picture
	due      time.Time // when the next picture should come
	alarm    *time.Timer

	senses       senses
	perch        perch
	music        music
	danced       bool
	dancer       *picture // her while dancing
	glow         *picture // her body with brighter hair, made when there is music
	queue        []string // sound files to play as soon as she is free
	readKeyTaken bool     // another program has the shortcut
	loading      bool     // a sound file is being unpacked

	away    bool // hidden by the user
	covered bool // hidden because another program fills the screen
	checked time.Time

	pressed, dragging bool
	grab              point
	stream            stream
	trail             follow
	clicks            int
	clicksEnd         time.Time
}

func newCharacter(home string) *character {
	c := &character{
		home: home, art: filepath.Join(home, "app", "art"), lines: filepath.Join(home, "voice-lines"),
		settings: loadSettings(home), born: time.Now(), lastTick: time.Now(),
		heard: map[string][]string{},
	}
	c.voice.home = home
	c.nextBlink = c.born.Add(2 * time.Second)
	c.planChatter()
	c.planGlitch()
	c.nextLook = c.born.Add(6 * time.Second)
	data, err := os.ReadFile(filepath.Join(c.art, "layout.json"))
	check(err)
	check(json.Unmarshal(data, &c.layout))
	if data, err := os.ReadFile(filepath.Join(c.lines, "lines.json")); err == nil {
		if err := json.Unmarshal(data, &c.touches); err != nil {
			log.Print("lines.json: ", err)
		}
	}
	return c
}

func (c *character) arrive() {
	c.returnToPerch()
	if c.Peeking {
		return
	}
	if c.Pose == "stand" {
		c.startWave()
	}
	if c.Pose != "sleep" {
		c.greet()
	}
}

// --- Looks -----------------------------------------------------------------

func (c *character) read(name string) *picture {
	p, err := readPicture(filepath.Join(c.art, name))
	if err != nil {
		log.Print(err)
		return newPicture(1, 1)
	}
	return p
}

// setPicture prepares everything that depends on her size, and puts her in her place.
func (c *character) setPicture() {
	c.pose = ""
	w, h := c.windowSize()
	if c.canvas != nil {
		c.canvas.free()
	}
	c.canvas = newCanvas(w, h)
	if c.Peeking {
		c.small = stream{}
		c.small.gather(newPicture(w, h), float64(w)*0.5, float64(h)*0.68, newDye(c.HairDye, anchor{}, 1))
		for i := range c.small.shards { // they grow out of one point
			c.small.shards[i].x, c.small.shards[i].y = c.small.middle[0], c.small.middle[1]
		}
	}
	if c.Feet == nil {
		area := workAreaAt(point{0, 0})
		c.Feet = &point{area.right - int32(c.Size/2) - 40, area.bottom - 4}
	}
	c.takePose(c.Pose)
	c.putInPlace()
}

func (c *character) windowSize() (int, int) {
	if c.Peeking {
		w := max(c.Size*2/5, 130)
		return w, w
	}
	return c.Size, c.Size
}

func (c *character) takePose(name string) {
	if c.pose == name {
		return
	}
	c.pose, c.face = name, ""
	c.steps = nil
	c.patches = map[string]patch{}
	picture := "pose-" + name
	c.body = c.hair().style(c.read(picture+".png"), c.art, picture, c.anchorOf(picture)).resized(c.Size)
	c.figure = c.body.copy()
	c.glow, c.dirty = nil, true
}

func (c *character) takeFace(name string) {
	if c.face == name {
		return
	}
	if old, ok := c.patches[c.face]; ok {
		c.figure.restore(c.body, old)
	}
	c.face, c.dirty = name, true
	where := c.layout.Poses[c.pose]
	if name == "" || len(where.At) != 2 { // asleep there is no face to change
		return
	}
	top, ok := c.patches[name]
	if !ok {
		zoom := float64(c.Size) / canvasSize
		top = c.hair().styleFace(c.read("face-"+name+".png")).placed(where.At[0]*zoom, where.At[1]*zoom, where.Angle, where.Scale*zoom)
		c.patches[name] = top
	}
	c.figure.lay(top)
}

var onPicture = func() {} // trials count pictures here

func (c *character) paint() {
	switch {
	case c.Peeking:
		c.canvas.draw(c.small.draw(c.small.out, time.Now(), c.smallAge), 0, 0)
	case c.wave != nil && c.wave.now != nil:
		c.canvas.draw(c.wave.now, 0, 0)
	case c.stream.amount > 0:
		now := time.Now()
		c.canvas.draw(c.stream.draw(c.figure, now, now.Sub(c.born).Seconds()), 0, 0)
	default:
		fixed := groundY
		if strings.HasPrefix(c.pose, "ceiling") {
			fixed = 100
		} else if c.perch.window != 0 {
			fixed = seats[c.pose]
		}
		fixed *= float64(c.Size) / canvasSize
		if c.dances() {
			c.paintDance(fixed)
		} else {
			c.canvas.draw(c.figure, c.breath, fixed)
		}
		if c.senses.hot && c.pose != "sleep" {
			c.sweat(&picture{w: c.canvas.w, h: c.canvas.h, pix: c.canvas.pix}, time.Now())
		}
	}
	c.canvas.show(c.window, c.next)
	c.next = nil
	c.dirty = false
	onPicture()
}

// --- Being alive -----------------------------------------------------------

// tick decides what she looks like now and when to look again. In between, the
// program sleeps.
func (c *character) tick() {
	if c.window == 0 {
		return // on the way out
	}
	now := time.Now()
	passed := now.Sub(c.lastTick)
	c.lastTick = now

	mouth, talking := "", false
	if c.speech != nil {
		if mouth, talking = c.speech.mouth(now); !talking {
			c.speech = nil
		}
	}
	c.voice.mind(now)
	c.checkReminders(now)
	if len(c.queue) > 0 && c.speech == nil && !c.loading {
		c.lastKind = filepath.Base(c.queue[0])
		c.playFile(c.queue[0])
		c.queue = c.queue[1:]
	}
	c.checkFullscreen(now)
	if c.away || c.covered {
		c.wakeIn(time.Second)
		return
	}
	if c.clicks > 0 && now.After(c.clicksEnd) {
		c.clicked(c.clicks)
		c.clicks = 0
		mouth, talking = "", c.speech != nil
	}

	c.sense(now)
	if c.senses.hot != c.senses.sweats || c.senses.hot && !c.Peeking {
		c.senses.sweats, c.dirty = c.senses.hot, true
	}
	c.chatter(now, talking)
	c.changeFace(now)
	pose := c.Pose
	if talking && pose == "sleep" {
		pose = "sit-floor"
	}
	c.takePose(pose)
	c.hearMusic(now, talking)
	c.followMouse(now, passed)
	if !c.dragging && !c.Peeking {
		c.ride(now, passed)
	}
	c.moveStream(now, passed, mouth)
	c.moveWave(now)
	if c.wave == nil || c.wave.now == nil {
		c.live(now, passed, mouth, talking)
	}
	if c.dragging && !c.Peeking {
		c.stillCarried()
	}
	if c.dirty || c.next != nil {
		c.paint()
	}
	// Counted from when this picture was due, so that small delays do not add up.
	wait := c.pause(now, talking)
	if late := now.Sub(c.due); late < 0 || late > wait/2 {
		c.due = now
	}
	c.due = c.due.Add(wait)
	c.wakeIn(time.Until(c.due))
}

// moveStream turns her into data while she is on the move, and back.
func (c *character) moveStream(now time.Time, passed time.Duration, mouth string) {
	stays := c.Follow && c.StayShapes && c.pose != "sleep"
	on := !c.Peeking && (c.dragging || c.trail.going || stays || c.glitching(now))
	if !on && c.stream.amount == 0 {
		return
	}
	if c.stream.amount == 0 {
		c.stopWave()
		x, y := float64(c.Size)/2, float64(c.Size)/2
		if c.dragging {
			x, y = float64(c.grab.X), float64(c.grab.Y)
		}
		c.stream.gather(c.body, x, y, newDye(c.HairDye, anchor{}, 1))
	}
	r := c.where()
	c.stream.passes(now, r.left, r.top)
	c.stream.talk(mouth)
	c.stream.change(on, passed)
	c.dirty = true
}

func (c *character) live(now time.Time, passed time.Duration, mouth string, talking bool) {
	for len(c.steps) > 0 && !now.Before(c.stepEnds) {
		c.steps = c.steps[1:]
		if len(c.steps) > 0 {
			c.stepEnds = c.stepEnds.Add(c.steps[0].long)
		}
	}
	if len(c.steps) == 0 && c.pose != "sleep" {
		if now.After(c.nextBlink) {
			c.nextBlink = now.Add(between(2.5, 6.5))
			if c.Mood == "surprised" && !talking {
				c.play(step{"surprised_closed", 120 * time.Millisecond})
			} else if c.Mood != "laughing" || talking {
				c.play(step{"blink_half", 40 * time.Millisecond},
					step{"blink_closed", 90 * time.Millisecond}, step{"blink_half", 40 * time.Millisecond})
			}
		} else if now.After(c.nextLook) && !talking {
			c.nextLook = now.Add(between(5, 14))
			if c.Mood == "relaxed" && !c.Follow {
				looks := []string{"look_left", "look_right", "look_up", "look_down"}
				c.play(step{looks[rand.IntN(4)], between(0.7, 1.8)})
			}
		}
	}

	// Every pose comes with a relaxed face of its own, so "" means nothing to add.
	face := c.Mood
	switch {
	case c.dragging && !talking:
		face = "surprised"
	case len(c.steps) > 0:
		face = c.steps[0].face
	case talking && mouth != "":
		face = mouth
	case talking:
		face = c.speech.face
	case c.voice.speaking():
		face = "thinking"
	case face == "relaxed" && c.senses.low:
		face = "sleepy"
	case face == "relaxed" && c.senses.hot:
		face = "concerned"
	case c.Follow && c.gaze() != "":
		face = c.gaze()
	case face == "relaxed":
		face = ""
	}
	c.takeFace(face)

	if c.Peeking {
		c.shift(now, passed, mouth)
		return
	}
	depth, pace := 0.005, 1.7
	if c.pose == "sleep" {
		depth, pace = 0.018, 1.1
	} else if strings.HasPrefix(c.pose, "dock") {
		depth = 0
	}
	// Half-pixel steps: only redraw when an edge has visibly moved.
	size := float64(c.Size)
	breath := (math.Sin(now.Sub(c.born).Seconds()*pace) + 1) / 2 * depth
	if breath = math.Round(breath*size*2) / 2 / size; breath != c.breath {
		c.breath, c.dirty = breath, true
	}
}

// frame is the time for one picture while she moves.
func (c *character) frame() time.Duration { return time.Second / time.Duration(c.FPS) }

// pause is how long nothing will need to happen.
func (c *character) pause(now time.Time, talking bool) time.Duration {
	if c.Peeking { // always the rate from the settings, whatever happens around her
		if c.SmallFPS > 0 {
			return time.Second / time.Duration(c.SmallFPS)
		}
		return c.frame()
	}
	wait := 200 * time.Millisecond // often enough for breathing
	if talking || c.wave != nil {
		wait = 33 * time.Millisecond
	}
	if c.Follow {
		wait = min(wait, 33*time.Millisecond) // looking where the mouse is
	}
	if c.dances() {
		wait = min(wait, 33*time.Millisecond)
	}
	if c.senses.hot {
		wait = min(wait, 66*time.Millisecond)
	}
	if c.perch.window != 0 {
		wait = min(wait, 40*time.Millisecond)
		if now.Sub(c.perch.moved) < time.Second {
			wait = c.frame()
		}
	}
	switch {
	case c.perch.falling:
		wait = c.frame()
	case c.dragging || c.trail.going || c.stream.amount > 0 && c.stream.amount < 1:
		wait = c.frame()
	case c.stream.amount == 1:
		wait = 2 * c.frame() // resting as shapes
	}
	if len(c.steps) > 0 {
		wait = min(wait, c.stepEnds.Sub(now))
	}
	if c.clicks > 0 {
		wait = min(wait, c.clicksEnd.Sub(now)+time.Millisecond)
	}
	return wait
}

// wakeIn calls tick again after a while. The timers of Windows itself are only good
// for about 30 even pictures a second; Go's are much finer.
func (c *character) wakeIn(wait time.Duration) {
	if c.alarm != nil {
		c.alarm.Stop()
	}
	window := c.window
	c.alarm = time.AfterFunc(max(wait, time.Millisecond), func() { nextFrame(window) })
}

// where is her window, or where it is about to go.
func (c *character) where() rect {
	r := windowRect(c.window)
	if c.next != nil {
		r = rect{c.next.X, c.next.Y, c.next.X + r.right - r.left, c.next.Y + r.bottom - r.top}
	}
	return r
}

// arriveNow puts the window there without waiting for the next picture.
func (c *character) arriveNow() {
	if c.next != nil {
		w, h := c.windowSize()
		placeWindow(c.window, c.next.X, c.next.Y, w, h)
		c.next = nil
	}
}

func (c *character) play(steps ...step) {
	c.steps = steps
	c.stepEnds = time.Now().Add(steps[0].long)
	c.dirty = true
}

// mouseNow is where the mouse is; trials can put another answer here.
var mouseNow = mousePosition

func between(low, high float64) time.Duration {
	return time.Duration((low + rand.Float64()*(high-low)) * float64(time.Second))
}

// shift keeps the shapes she is while minimised changing, always at the same pace. They
// swell while she talks.
func (c *character) shift(now time.Time, passed time.Duration, mouth string) {
	r := c.where()
	c.smallAge += min(passed.Seconds(), 0.2) * float64(c.SmallPace) / 100
	c.small.talk(mouth)
	c.small.passes(now, r.left, r.top)
	c.small.change(true, passed)
	c.dirty = true
}

// checkFullscreen hides her while a game or video fills the screen.
func (c *character) checkFullscreen(now time.Time) {
	if now.Sub(c.checked) < 2*time.Second {
		return
	}
	c.checked = now
	covered := c.HideInGames && fullscreenRunning()
	if covered != c.covered {
		c.covered = covered
		if covered && !c.away {
			c.stopTalking()
			c.stopWave()
		}
		c.dirty = true
		showWindow(c.window, !c.away && !c.covered)
	}
}

// --- Waving ----------------------------------------------------------------

// wave is loaded a few frames ahead of what is shown, so it needs little memory.
type wave struct {
	frames chan *picture
	quit   chan struct{}
	now    *picture
	next   time.Time
}

func (c *character) startWave() {
	if c.wave != nil {
		return
	}
	c.setPeeking(false)
	w := &wave{frames: make(chan *picture, 4), quit: make(chan struct{})}
	c.wave = w
	size, art, hair, face := c.Size, c.art, c.hair(), c.anchorOf("wave")
	go func() {
		defer close(w.frames)
		for i := 1; i <= waveFrames; i++ {
			frame, err := readPicture(filepath.Join(art, "wave", twoDigits(i)+".png"))
			if err != nil {
				log.Print(err)
				return
			}
			frame = hair.style(frame, art, "wave/"+twoDigits(i), face).resized(size)
			select {
			case w.frames <- frame:
			case <-w.quit:
				return
			}
		}
	}()
}

func twoDigits(i int) string { return string([]byte{'0' + byte(i/10), '0' + byte(i%10)}) }

func (c *character) moveWave(now time.Time) {
	w := c.wave
	if w == nil || now.Before(w.next) {
		return
	}
	select {
	case frame, more := <-w.frames:
		if !more {
			c.stopWave()
			return
		}
		if w.now == nil || now.Sub(w.next) > waveFrameTime {
			w.next = now
		}
		w.now, w.next, c.dirty = frame, w.next.Add(waveFrameTime), true
	default: // not loaded yet
	}
}

func (c *character) stopWave() {
	if c.wave != nil {
		close(c.wave.quit)
		c.wave, c.dirty = nil, true
		go debug.FreeOSMemory()
	}
}

// --- Sound -----------------------------------------------------------------

func (c *character) loudness() float64 {
	if !c.Sound {
		return 0
	}
	return float64(c.Volume) / 100
}

// speak plays a sound and moves her mouth with it. Silent or not, the mouth moves.
func (c *character) speak(s *sound, err error) bool {
	if err == nil {
		c.speech = startSpeech(s, c.loudness())
	}
	if err != nil || c.speech == nil {
		log.Print("could not play a sound: ", err)
		c.play(step{"skeptical", 1500 * time.Millisecond})
		return false
	}
	return true
}

func (c *character) playFile(file string) {
	c.loading = true
	go func() { // a long song takes a moment to unpack
		s, err := loadSound(file)
		if c.madeByVoice(file) {
			os.Remove(file)
		}
		later(func() {
			c.loading = false
			c.speak(s, err)
		})
	}()
}

func (c *character) linesFor(kind string) string { return filepath.Join(c.lines, kind) }

// react answers a touch with a face and one of its voice lines, if there are any.
func (c *character) react(kind string) {
	if c.speech != nil && !c.speech.reaction {
		return // she is saying something the user picked
	}
	look := c.touches[kind].Face
	if find(moods, look) < 0 || look == "relaxed" {
		look = ""
	}
	folder := c.linesFor(kind)
	files := soundsIn(folder)
	// Every line gets its turn before one comes back, and never twice in a row.
	fresh := slices.DeleteFunc(slices.Clone(files), func(f string) bool { return slices.Contains(c.heard[kind], f) })
	if len(fresh) > 0 {
		files = fresh
	} else if used := c.heard[kind]; len(files) > 1 {
		last := used[len(used)-1]
		c.heard[kind] = []string{last}
		files = slices.DeleteFunc(files, func(f string) bool { return f == last })
	}
	long := 1300 * time.Millisecond
	if len(files) > 0 {
		file := files[rand.IntN(len(files))]
		c.heard[kind] = append(c.heard[kind], file)
		c.lastKind = kind + "/" + file
		if !c.speak(loadSound(filepath.Join(folder, file))) {
			return
		}
		c.speech.reaction, c.speech.face, c.speech.kind = true, look, kind
		long = 500 * time.Millisecond
	}
	if look != "" {
		c.play(step{look, long})
	}
}

func (c *character) stopTalking() {
	stopSound()
	c.speech = nil
	for _, file := range c.queue {
		if c.madeByVoice(file) {
			os.Remove(file)
		}
	}
	c.queue = nil
	c.voice.forget()
}

// --- Mouse and window ------------------------------------------------------

func (c *character) putInPlace() {
	c.next = nil
	w, h := c.windowSize()
	var x, y int32
	if c.Peeking {
		if c.SmallAt == nil { // the first time: at the bottom, below where she was
			area := workAreaAt(point{c.Feet.X, c.Feet.Y - 20})
			c.SmallAt = &point{c.Feet.X, area.bottom - int32(h/2)}
		}
		area := workAreaAt(*c.SmallAt)
		x = min(max(c.SmallAt.X-int32(w/2), area.left), area.right-int32(w))
		y = min(max(c.SmallAt.Y-int32(h/2), area.top), area.bottom-int32(h))
	} else {
		x = c.Feet.X - int32(groundX/canvasSize*float64(c.Size))
		y = c.Feet.Y - int32(groundY/canvasSize*float64(c.Size))
	}
	placeWindow(c.window, x, y, w, h)
	if !c.Peeking {
		c.keepOnScreen()
	}
	c.dirty = true
}

// keepOnScreen pulls her back if she was dropped where nobody could reach her, and
// remembers where she stands.
func (c *character) keepOnScreen() {
	c.arriveNow()
	r := c.where()
	half := int32(c.Size / 2)
	middle := point{r.left + half, r.top + half}
	area := workAreaAt(middle)
	x := min(max(middle.X, area.left+40), area.right-40) - half
	y := min(max(middle.Y, area.top+40), area.bottom-40) - half
	if x != r.left || y != r.top {
		placeWindow(c.window, x, y, c.Size, c.Size)
	}
	c.Feet = &point{x + int32(groundX/canvasSize*float64(c.Size)), y + int32(groundY/canvasSize*float64(c.Size))}
}

func (c *character) press(at point) {
	c.pressed, c.dragging, c.grab = true, false, at
}

// moved gets the mouse position relative to her window.
func (c *character) moved(at point) {
	if !c.pressed {
		return
	}
	dx, dy := at.X-c.grab.X, at.Y-c.grab.Y
	if !c.dragging {
		if dx*dx+dy*dy <= dragStart*dragStart {
			return
		}
		c.dragging, c.clicks = true, 0
		c.leavePerch()
		if !c.Peeking {
			c.startCarry(c.where().left)
			c.react("pick_up")
		}
		c.tick()
	}
	r := windowRect(c.window) // where she really is: the mouse position counts from there
	c.next = &point{r.left + dx, r.top + dy}
	if !c.Peeking {
		c.carriedTo(r.left + dx)
	}
}

func (c *character) release() {
	if !c.pressed {
		return
	}
	dragged := c.dragging
	c.arriveNow()
	c.pressed, c.dragging = false, false
	switch {
	case dragged && c.Peeking:
		r := windowRect(c.window)
		c.SmallAt = &point{(r.left + r.right) / 2, (r.top + r.bottom) / 2}
		c.putInPlace()
		c.standAt(*c.SmallAt)
		c.save(c.home)
	case dragged:
		high := c.where().top < workAreaAt(point{c.where().left + int32(c.Size/2), c.where().top + int32(c.Size/2)}).top+int32(c.Size/8)
		c.keepOnScreen()
		if c.SitOnWindows && !c.Follow {
			if window := c.ledge(mouseNow()); window != 0 {
				if _, fits := seats[c.Pose]; c.DropPose || !fits {
					c.Pose = c.perchPose()
					c.takePose(c.Pose)
					c.stream.settle(c.body)
				}
				c.climb(window)
				c.save(c.home)
				if c.speech == nil {
					c.react("window_sit")
				}
				break
			}
		}
		if c.DropPose {
			c.Pose = c.otherPose()
			c.takePose(c.Pose)
			c.stream.settle(c.body)
			c.holdOn()
		}
		c.save(c.home)
		if !(high && rand.IntN(2) == 0 && c.special("hang")) && c.speech == nil {
			c.react("put_down")
		}
	case c.Peeking:
		c.setPeeking(false)
		if c.Pose != "sleep" {
			c.greet()
		}
	case c.Pose == "sleep":
		c.setPose("sit-floor")
		c.woken()
	default:
		c.wasTouched()
		c.clicks++
		c.clicksEnd = time.Now().Add(clickPause)
	}
	c.tick()
}

// standAt decides where she will be when she stops being minimised: around that place,
// with all of her on the screen.
func (c *character) standAt(middle point) {
	area, half := workAreaAt(middle), int32(c.Size/2)
	x := min(max(middle.X-half, area.left), max(area.right-int32(c.Size), area.left))
	y := min(max(middle.Y-half, area.top), max(area.bottom-int32(c.Size), area.top))
	c.Feet = &point{x + int32(groundX/canvasSize*float64(c.Size)), y + int32(groundY/canvasSize*float64(c.Size))}
}

// otherPose picks one that suits the spot she was dropped at, never the one she had.
func (c *character) otherPose() string {
	r := c.where()
	area := workAreaAt(point{(r.left + r.right) / 2, (r.top + r.bottom) / 2})
	near := int32(c.Size / 8)
	var fitting []string
	switch {
	case r.top < area.top+near:
		fitting = []string{"ceiling", "ceiling-upside-down"}
	case r.left < area.left+near:
		fitting = []string{"dock-left", "sit-floor", "crouch"}
	case r.right > area.right-near:
		fitting = []string{"dock-right", "sit-floor", "crouch"}
	default:
		fitting = []string{"stand", "sit-floor", "sit-edge", "crouch"}
	}
	fitting = slices.DeleteFunc(fitting, func(p string) bool { return p == c.Pose })
	return fitting[rand.IntN(len(fitting))]
}

// holdOn moves her so that her hands or feet touch the edge she is hanging from.
func (c *character) holdOn() {
	r := c.where()
	area := workAreaAt(point{(r.left + r.right) / 2, (r.top + r.bottom) / 2})
	her := c.body.filled()
	x, y := r.left, r.top
	switch c.pose {
	case "ceiling", "ceiling-upside-down":
		y = area.top - her.top
	case "dock-left":
		x = area.left - her.left
	case "dock-right":
		x = area.right - her.right
	default:
		return
	}
	placeWindow(c.window, x, y, c.Size, c.Size)
	c.keepOnScreen()
}

// --- What the menu and commands change --------------------------------------

func (c *character) setMood(name string) {
	if find(moods, name) < 0 {
		return
	}
	c.Mood = name
	c.setPeeking(false)
	if c.Pose == "sleep" {
		c.Pose = "stand" // asleep, no mood would show
	}
	c.save(c.home)
}

func (c *character) setPose(name string) {
	if find(poses, name) < 0 {
		return
	}
	c.Pose = name
	c.setPeeking(false)
	c.stopWave()
	c.save(c.home)
}

func (c *character) setSize(pixels int) {
	if find(sizes, strconv.Itoa(pixels)) < 0 {
		return
	}
	c.stopWave()
	c.Size = pixels
	c.stream.amount, c.trail.going = 0, false
	c.setPicture()
	c.save(c.home)
}

func (c *character) setPeeking(on bool) {
	if on == c.Peeking {
		return
	}
	c.stopWave()
	c.Peeking = on
	c.stream.amount, c.trail.going = 0, false
	c.pressed, c.dragging, c.clicks = false, false, 0
	c.setPicture()
	c.save(c.home)
}

func (c *character) setAway(on bool) {
	c.away = on
	c.pressed, c.dragging, c.clicks = false, false, 0
	if on {
		c.stopTalking()
		c.stopWave()
		c.stopFollowing()
		c.stream.amount = 0
	}
	c.dirty = true
	showWindow(c.window, !c.away && !c.covered)
	setTrayTip(c.window, on)
}

func (c *character) quit() {
	c.voice.stop()
	c.music.close()
	unregisterReadKey(c.window)
	c.save(c.home)
	window := c.window
	c.window = 0
	closeWindow(window)
}
