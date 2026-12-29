package main

import (
	"math"
	"math/rand/v2"
	"slices"
	"time"
)

// Dragged, or on her way after the cursor, she falls apart into a stream of red shapes
// and comes back together at the end.

const (
	dissolveTime = 0.22 // seconds
	formTime     = 0.4
	cell         = 8 // she falls apart in blocks of this many pixels
)

// shard is one of the sharp shapes she turns into. It never keeps its shape for long.
type shard struct {
	x, y  float64 // where on her it comes from
	lag   float64 // seconds it trails behind
	size  float64
	pace  float64 // changes per second
	seed  uint32
	color color
	ring  bool // hollow
}

type trace struct {
	at   time.Time
	x, y float64
}

type stream struct {
	swell  float64 // more than 0 makes the shapes bigger
	amount float64 // 0 is herself, 1 is all shapes
	shards []shard
	order  []float64 // when each block of her goes
	seen   []trace   // where her window has been lately
	middle [2]float64
	out    *picture
}

// gather takes the shards from the places where there is something of her.
func (s *stream) gather(from *picture, x, y float64, paint dye) {
	s.shards, s.seen = s.shards[:0], nil
	s.middle = [2]float64{x, y}
	s.out = newPicture(from.w, from.h)
	const count = 34
	for len(s.shards) < count {
		// From big and dark at the back to small and bright in front.
		front := float64(len(s.shards)) / count
		one := shard{
			lag:  rand.Float64() * (0.1 + 0.3*front),
			size: float64(from.w) * (0.17 - 0.12*front) * (0.7 + 0.6*rand.Float64()),
			pace: 2 + rand.Float64()*4, seed: rand.Uint32(), ring: len(s.shards)%5 == 4,
		}
		switch kind := len(s.shards) % 9; {
		case kind == 2 || kind == 6:
			one.color = color{14, 6, 18}
			one.size *= 0.65 // she should look red
		case kind == 8 && front > 0.4:
			one.color = color{215, 205, 255}
		case kind%2 == 0:
			one.color = paint.at(front)
			for k := range one.color {
				one.color[k] *= 0.82
			}
		default:
			one.color = paint.at(front)
		}
		s.shards = append(s.shards, one)
	}
	s.settle(from)
	s.order = make([]float64, (from.w/cell+1)*(from.h/cell+1))
	for i := range s.order {
		s.order[i] = rand.Float64()*0.8 + 0.1
	}
}

// settle gives every shard a place on her to come from or go to.
func (s *stream) settle(on *picture) {
	for i := range s.shards {
		for range 500 {
			x, y := rand.IntN(on.w), rand.IntN(on.h)
			if on.pix[(y*on.w+x)*4+3] >= 128 {
				s.shards[i].x, s.shards[i].y = float64(x), float64(y)
				break
			}
		}
	}
}

// talk makes the shapes swell with her voice.
func (s *stream) talk(mouth string) {
	goal := map[string]float64{"mouth_small": 0.15, "mouth_round": 0.3, "mouth_wide": 0.5}[mouth]
	s.swell += (goal - s.swell) * 0.5
}

func (s *stream) change(on bool, passed time.Duration) {
	seconds := min(passed.Seconds(), 0.1)
	if on {
		s.amount = min(s.amount+seconds/dissolveTime, 1)
	} else {
		s.amount = max(s.amount-seconds/formTime, 0)
	}
}

func (s *stream) passes(now time.Time, x, y int32) {
	s.seen = append(s.seen, trace{now, float64(x), float64(y)})
	for len(s.seen) > 2 && now.Sub(s.seen[1].at) > 500*time.Millisecond {
		s.seen = s.seen[1:]
	}
}

// behind is how far from here her window was some seconds ago.
func (s *stream) behind(now time.Time, seconds float64) (float64, float64) {
	here := s.seen[len(s.seen)-1]
	then := now.Add(-time.Duration(seconds * float64(time.Second)))
	for i := len(s.seen) - 1; i > 0; i-- {
		a, b := s.seen[i-1], s.seen[i]
		if !a.at.After(then) {
			part := 0.0
			if span := b.at.Sub(a.at); span > 0 {
				part = min(float64(then.Sub(a.at))/float64(span), 1)
			}
			return a.x + (b.x-a.x)*part - here.x, a.y + (b.y-a.y)*part - here.y
		}
	}
	return s.seen[0].x - here.x, s.seen[0].y - here.y
}

func (s *stream) draw(from *picture, now time.Time, age float64) *picture {
	out := s.out
	clear(out.pix)
	// What is left of her, in blocks that slip sideways as she goes.
	columns := from.w/cell + 1
	for y := 0; y < from.h && s.amount < 1; y++ {
		slip := 0
		if s.amount > 0.05 {
			row := float64(y/cell)*12.9898 + math.Floor(age*18)*78.233
			slip = int(math.Sin(row) * s.amount * 14)
		}
		for x := 0; x < from.w; x++ {
			sx := x - slip
			if sx < 0 || sx >= from.w || s.order[y/cell*columns+sx/cell] < s.amount {
				continue
			}
			copy(out.pix[(y*out.w+x)*4:][:4], from.pix[(y*from.w+sx)*4:][:4])
		}
	}

	size := float64(from.w)
	part := s.amount * s.amount * (3 - 2*s.amount)
	for i := range s.shards {
		one := &s.shards[i]
		at := age * one.pace
		// It wanders around the middle; what trails behind is smaller and closer to
		// the line she came along.
		near := 1 - one.lag*1.6
		dx := (one.random(at*0.6, 20) - 0.5) * size * 0.3 * near
		dy := (one.random(at*0.6, 21) - 0.5) * size * 0.42 * near
		tx, ty := s.behind(now, one.lag)
		dx, dy = dx+tx, dy+ty
		// The further out, the denser: nothing may reach the edge of the window.
		wide := one.size * near * min(s.amount*1.5, 1) * (1 + s.swell)
		reach := size * 0.36
		if far := math.Hypot(dx, dy); far > 0 {
			dx, dy = dx*reach/(reach+far*0.4), dy*reach/(reach+far*0.4)
		}
		inside := func(v float64) float64 { return min(max(v, wide), size-wide) }
		// On the way there and back each one travels to its own place on her.
		x := one.x + (inside(s.middle[0]+dx)-one.x)*part
		y := one.y + (inside(s.middle[1]+dy)-one.y)*part
		out.fill(one.outline(x, y, wide, at), one.color)
	}
	return out
}

// random is a value from 0 to 1 that jumps to a new one with every step of time, moving
// quickly and then resting for a moment.
func (o *shard) random(at float64, which uint32) float64 {
	step := math.Floor(at)
	part := min((at-step)*1.6, 1)
	part = part * part * (3 - 2*part)
	value := func(n uint32) float64 {
		h := (o.seed ^ which*0x9E3779B1) + n*0x85EBCA6B
		h = (h ^ h>>15) * 0x2C1B3C6D
		h = (h ^ h>>12) * 0x297A2D39
		return float64(h^h>>15) / (1 << 32)
	}
	a, b := value(uint32(step)), value(uint32(step)+1)
	return a + (b-a)*part
}

// outline is its shape at this moment: a few corners, some pulled out into spikes.
func (o *shard) outline(x, y, wide, at float64) [][2]float64 {
	corners := 4 + o.seed%4
	turn := o.random(at*0.5, 30) * 2 * math.Pi
	slim := 0.3 + 0.7*o.random(at, 31)
	lean := o.random(at*0.5, 32) * math.Pi
	sin, cos := math.Sincos(lean)
	var points [][2]float64
	add := func(i uint32, part float64) {
		far := o.random(at+float64(i)*0.13, i)
		far = (0.2 + 0.8*far*far) * wide * part
		dy, dx := math.Sincos(turn + 2*math.Pi*float64(i)/float64(corners))
		dx, dy = dx*far, dy*far*slim
		points = append(points, [2]float64{x + dx*cos - dy*sin, y + dx*sin + dy*cos})
	}
	for i := range corners {
		add(i, 1)
	}
	if o.ring { // go round again further in: what lies inside both is left open
		add(0, 1)
		for i := range corners + 1 {
			add(i%corners, 0.6)
		}
	}
	return points
}

// fill paints the inside of an outline with smooth edges.
func (p *picture) fill(points [][2]float64, paint color) {
	const fine = 4 // lines per pixel
	low, high := math.Inf(1), math.Inf(-1)
	for _, q := range points {
		low, high = min(low, q[1]), max(high, q[1])
	}
	cover := make([]float64, p.w)
	var cuts []float64
	for y := max(int(low), 0); y <= min(int(high), p.h-1); y++ {
		first, last := p.w, 0 // the part of this row that is touched
		for line := range fine {
			at := float64(y) + (float64(line)+0.5)/fine
			cuts = cuts[:0]
			for i, a := range points {
				b := points[(i+1)%len(points)]
				if (a[1] <= at) != (b[1] <= at) {
					cuts = append(cuts, a[0]+(at-a[1])/(b[1]-a[1])*(b[0]-a[0]))
				}
			}
			slices.Sort(cuts)
			for i := 0; i+1 < len(cuts); i += 2 {
				from, to := max(cuts[i], 0), min(cuts[i+1], float64(p.w))
				if from >= to {
					continue
				}
				first, last = min(first, int(from)), max(last, min(int(to)+1, p.w))
				for x := int(from); x < p.w && float64(x) < to; x++ {
					cover[x] += (min(to, float64(x+1)) - max(from, float64(x))) / fine
				}
			}
		}
		for x := first; x < last; x++ {
			much := cover[x]
			cover[x] = 0
			if much <= 0 {
				continue
			}
			much = min(much, 1)
			under := p.pix[(y*p.w+x)*4:][:4]
			for k := range 3 {
				under[k] = byte(paint[k]*much + float64(under[k])*(1-much))
			}
			under[3] = byte(255*much + float64(under[3])*(1-much))
		}
	}
}

// --- Following the cursor ----------------------------------------------------

const (
	followFar   = 1.5 // times her size: further away than this she sets off
	followStill = 350 * time.Millisecond
)

type follow struct {
	going   bool
	x, y    float64 // the corner of her window, finer than whole pixels
	mouse   point
	changed time.Time // when the mouse last moved
}

// followMouse moves her towards the cursor. Near it she stays put.
func (c *character) followMouse(now time.Time, passed time.Duration) {
	f := &c.trail
	if !c.Follow || c.pressed || typeBoxOpen() || c.pose == "sleep" && !c.Peeking {
		c.stopFollowing()
		return
	}
	mouse := mouseNow()
	if mouse != f.mouse {
		f.mouse, f.changed = mouse, now
	}
	r := c.where()
	w, h := float64(r.right-r.left), float64(r.bottom-r.top)
	mx, my := float64(mouse.X), float64(mouse.Y)
	dx, dy := float64(r.left)+w/2-mx, float64(r.top)+h/2-my
	far := math.Hypot(dx, dy)

	// Where her middle should end up: next to the cursor, never on top of it.
	area := workAreaAt(mouse)
	var goalX, goalY float64
	if c.Peeking {
		if far < w*1.2 && !f.going {
			return
		}
		goalX, goalY = mx+dx/max(far, 1)*w*0.8, my+dy/max(far, 1)*w*0.8
	} else {
		if far < w*followFar && !f.going {
			return
		}
		side := 1.0
		if dx < 0 {
			side = -1
		}
		if edge := mx + side*w*1.1; edge > float64(area.right) || edge < float64(area.left) {
			side = -side
		}
		goalX, goalY = mx+side*w*0.62, my
	}
	goalX = min(max(goalX, float64(area.left)+w/2), float64(area.right)-w/2) - w/2
	goalY = min(max(goalY, float64(area.top)+h/2), float64(area.bottom)-h/2) - h/2

	if !f.going {
		f.going, f.x, f.y = true, float64(r.left), float64(r.top)
		c.stopWave()
		c.leavePerch()
	}
	seconds := min(passed.Seconds(), 0.1)
	part := 1 - math.Exp(-6*seconds)
	moveX, moveY := (goalX-f.x)*part, (goalY-f.y)*part
	if most := 2600 * seconds; math.Hypot(moveX, moveY) > most {
		part = most / math.Hypot(moveX, moveY)
		moveX, moveY = moveX*part, moveY*part
	}
	f.x, f.y = f.x+moveX, f.y+moveY
	c.next = &point{int32(math.Round(f.x)), int32(math.Round(f.y))}
	if math.Hypot(goalX-f.x, goalY-f.y) < 4 && now.Sub(f.changed) > followStill {
		c.stopFollowing()
	}
}

func (c *character) stopFollowing() {
	if !c.trail.going {
		return
	}
	c.trail.going = false
	c.arriveNow()
	if !c.Peeking {
		c.keepOnScreen()
		c.save(c.home)
	}
}

// gaze is the face that looks towards the cursor, while it is near.
func (c *character) gaze() string {
	r := c.where()
	mouse := mouseNow()
	where := c.layout.Poses[c.pose]
	if len(where.At) != 2 {
		return ""
	}
	size := float64(c.Size)
	dx := float64(mouse.X-r.left) - where.At[0]/canvasSize*size
	dy := float64(mouse.Y-r.top) - where.At[1]/canvasSize*size
	if math.Hypot(dx, dy) < size*0.12 {
		return "" // looking straight at it
	}
	if math.Cos(where.Angle) < 0 { // upside down
		dx, dy = -dx, -dy
	}
	switch {
	case math.Abs(dx) > math.Abs(dy) && dx < 0:
		return "look_left"
	case math.Abs(dx) > math.Abs(dy):
		return "look_right"
	case dy < 0:
		return "look_up"
	}
	return "look_down"
}
