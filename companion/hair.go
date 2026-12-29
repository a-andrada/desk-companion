package main

import (
	"math"
	"math/rand/v2"
	"path/filepath"
	"strings"
)

// Her hair can have another cut and another colour. The pictures only exist with the
// original red hair; app/art/hair/ says which pixels are hair. A cut keeps the part
// inside an outline and draws new shapes behind her, all still in red. Then everything
// that is hair gets its colour.

var cuts = []choice{{"wild", "Default"}, {"long", "Long and flowing"}, {"ponytail", "Ponytail"}, {"bob", "Bob"}}

var dyes = []choice{{"red", "Red (original)"}, {"blue", "Electric blue"}, {"green", "Toxic green"},
	{"violet", "Violet"}, {"pink", "Hot pink"}, {"gold", "Gold"}, {"ice", "Ice"},
	{"neon", "Neon: cyan to magenta"}, {"sunset", "Sunset: orange to violet"}, {"acid", "Acid: yellow to green"},
	{"chrome", "Chrome"}, {"ghost", "Ghost"}, {"inferno", "Inferno"}, {"hologram", "Hologram"}}

type color [3]float64 // blue, green, red from 0 to 255

var originalRed = color{51, 0, 255}

// Colour near her face and at the tips.
var dyeColors = map[string][2]color{
	"blue":   {{255, 110, 0}, {255, 110, 0}},
	"green":  {{70, 235, 40}, {70, 235, 40}},
	"violet": {{255, 40, 135}, {255, 40, 135}},
	"pink":   {{190, 50, 255}, {190, 50, 255}},
	"gold":   {{0, 180, 255}, {0, 180, 255}},
	"ice":    {{255, 225, 165}, {255, 225, 165}},
	"neon":   {{255, 220, 0}, {200, 0, 255}},
	"sunset": {{20, 130, 255}, {215, 20, 120}},
	"acid":   {{0, 235, 255}, {60, 210, 0}},

	"chrome":   {{240, 228, 218}, {125, 105, 95}},
	"ghost":    {{240, 255, 225}, {190, 140, 90}},
	"inferno":  {{40, 235, 255}, {0, 0, 235}},
	"hologram": {{200, 255, 130}, {255, 90, 225}},
}

type outline [][2]float64

// Places are counted from the middle of her face, in the artwork's own size.
type cut struct {
	keep  outline   // nil keeps all of it
	cap   []outline // fills the head behind that part
	dark  []outline // behind everything
	light []outline
	ties  []outline
	root  float64 // the height the dark and light shapes fall down from
}

var cutShapes = map[string]cut{
	"bob": {
		keep: outline{{-150, -120}, {-95, -205}, {20, -240}, {120, -215}, {175, -130}, {150, -60}, {195, 10},
			{140, 25}, {165, 95}, {100, 60}, {75, 115}, {60, 62}, {-60, 62}, {-80, 120}, {-105, 55}, {-165, 90}, {-150, 10}, {-195, 0}},
		cap: []outline{{{-175, -105}, {-115, -215}, {-10, -255}, {135, -230}, {195, -130}, {180, 20}, {215, 130},
			{145, 90}, {120, 165}, {75, 95}, {-75, 95}, {-115, 170}, {-135, 95}, {-205, 135}, {-175, 10}}},
	},
	"ponytail": {
		keep: outline{{-135, -100}, {-90, -205}, {20, -235}, {115, -205}, {140, -100}, {95, -30}, {82, 62}, {-82, 62}, {-95, -20}},
		cap:  []outline{{{-145, -90}, {-100, -215}, {0, -250}, {125, -218}, {155, -90}, {100, -10}, {-100, -10}}},
		dark: []outline{
			strand(135, 75, -205, 150, -245, 260, -235, 335, -120, 315, 30, 385, 180, 360, 350),
			strand(60, 90, -215, 200, -235, 330, -170, 390, -40, 375, 80, 440, 190)},
		light: []outline{
			strand(90, 85, -215, 160, -242, 245, -218, 300, -105, 275, 50, 335, 190, 315, 310),
			strand(40, 85, -200, 170, -215, 230, -120, 215, 20, 255, 150)},
		root: -215,
		ties: []outline{{{58, -222}, {92, -262}, {142, -232}, {112, -182}}},
	},
	"long": {
		keep: outline{{-150, -120}, {-95, -205}, {20, -240}, {120, -215}, {175, -130}, {190, -20}, {165, 85},
			{110, 62}, {-60, 62}, {-105, 75}, {-165, 95}, {-185, 0}},
		cap: []outline{{{-175, -105}, {-115, -215}, {-10, -255}, {135, -230}, {195, -130}, {205, 40}, {150, 130}, {-150, 130}, {-200, 40}}},
		dark: []outline{
			strand(130, -120, -110, -200, 20, -185, 170, -260, 320, -235, 480, -310, 600),
			strand(140, 120, -120, 205, 20, 195, 180, 290, 330, 275, 470, 375, 570),
			strand(210, 0, 0, 10, 200, 80, 370, 70, 520, 165, 640)},
		light: []outline{
			strand(85, -105, -40, -165, 70, -140, 210, -205, 350, -175, 480, -235, 590),
			strand(95, 100, -40, 165, 70, 150, 220, 235, 360, 225, 480, 315, 590),
			strand(80, -30, 60, -50, 220, 15, 380, -10, 510, 50, 620),
			strand(60, 55, 60, 60, 220, 130, 370, 115, 490, 195, 600)},
	},
}

// strand is a lock of hair along a line of places, given as x, y, x, y and so on. It
// bends softly and runs out into a tip.
func strand(wide float64, line ...float64) (out outline) {
	at := func(i, k int) float64 {
		return line[min(max(i, 0), len(line)/2-1)*2+k]
	}
	const fine = 4 // pieces between two places
	var middle outline
	for i := 0; i < len(line)/2-1; i++ {
		for piece := range fine {
			f := float64(piece) / fine
			var q [2]float64
			for k := range q { // a curve through all the places
				a, b, c, d := at(i-1, k), at(i, k), at(i+1, k), at(i+2, k)
				q[k] = b + f/2*(c-a+f*(2*a-5*b+4*c-d+f*(3*(b-c)+d-a)))
			}
			middle = append(middle, q)
		}
	}
	middle = append(middle, [2]float64{at(len(line), 0), at(len(line), 1)})
	var other outline
	for i, q := range middle {
		before, after := middle[max(i-1, 0)], middle[min(i+1, len(middle)-1)]
		dx, dy := after[0]-before[0], after[1]-before[1]
		part := float64(i) / float64(len(middle)-1)
		half := wide / 2 * (1 - part*part) * (0.8 + 0.5*part) / max(math.Hypot(dx, dy), 1)
		out = append(out, [2]float64{q[0] - dy*half, q[1] + dx*half})
		other = append(other, [2]float64{q[0] + dy*half, q[1] - dx*half})
	}
	for i := len(other) - 1; i >= 0; i-- {
		out = append(out, other[i])
	}
	return out
}

// hair says how one picture is to be changed.
type hair struct{ cut, dye string }

func (h hair) original() bool { return h.cut == "wild" && h.dye == "red" }

func (c *character) hair() hair { return hair{c.Haircut, c.HairDye} }

// anchor is where her face is in a picture, and how it is turned.
type anchor struct{ x, y, angle, scale float64 }

func (c *character) anchorOf(name string) anchor {
	pose := "stand" // the wave is drawn standing
	if after, ok := strings.CutPrefix(name, "pose-"); ok {
		pose = after
	}
	if pose == "sleep" { // no face of its own there, the same values as in find_hair.py
		return anchor{394.5, 1047, -0.13, 1}
	}
	where := c.layout.Poses[pose]
	return anchor{where.At[0], where.At[1], where.Angle, where.Scale}
}

func (a anchor) place(points outline, zoom float64) outline {
	sin, cos := math.Sincos(a.angle)
	out := make(outline, len(points))
	for i, q := range points {
		x, y := q[0]*a.scale, q[1]*a.scale
		out[i] = [2]float64{(a.x + x*cos - y*sin) * zoom, (a.y + x*sin + y*cos) * zoom}
	}
	return out
}

// style gives a picture of her another cut and colour. It may run beside her own
// thread, so it only uses what it is given.
func (h hair) style(p *picture, art, name string, a anchor) *picture {
	if h.original() {
		return p
	}
	mask, err := readPicture(filepath.Join(art, "hair", name+".png"))
	if err != nil || mask.w != p.w {
		return p
	}
	zoom := float64(p.w) / canvasSize
	paint := newDye(h.dye, a, zoom)
	shape, changed := cutShapes[h.cut]

	var keep *picture
	if changed && shape.keep != nil {
		keep = newPicture(p.w, p.h)
		keep.fill(a.place(shape.keep, zoom), color{})
	}
	for i := 0; i < len(p.pix); i += 4 {
		kind := mask.pix[i]
		if kind == 0 {
			continue
		}
		px := p.pix[i:][:4]
		if keep != nil && keep.pix[i+3] < 255 {
			stays := float64(keep.pix[i+3]) / 255
			if kind == 200 { // mixed with something that is not hair: only take the red out
				white := float64(min(px[0], px[1], px[2]))
				red := max(float64(px[2])-white, 0) / 255
				gone := 1 - stays
				for k := range 3 {
					px[k] = clampByte(float64(px[k]) - (red*originalRed[k]+white)*gone)
				}
				px[3] = clampByte(float64(px[3]) - (red*255+white)*gone)
				px[3] = max(px[0], px[1], px[2], px[3])
			} else {
				for k := range px {
					px[k] = byte(float64(px[k]) * stays)
				}
			}
		}
		paint.change(px, i/4%p.w, i/4/p.w)
	}
	if !changed {
		return p
	}

	back := shape.behind(p.w, name, a, zoom)
	for i := 0; i < len(back.pix); i += 4 {
		if back.pix[i+3] > 0 {
			paint.change(back.pix[i:][:4], i/4%p.w, i/4/p.w)
		}
	}
	back.lay(patch{p, 0, 0})
	return back
}

func clampByte(v float64) byte { return byte(min(max(v, 0), 255)) }

// behind draws the new shapes, in the original red.
func (s cut) behind(size int, name string, a anchor, zoom float64) *picture {
	out := newPicture(size, size)
	fall := func(points outline) outline {
		turned := make(outline, len(points))
		for i, q := range points {
			switch {
			case name == "pose-ceiling-upside-down": // the other way, as seen from her
				q[1] = s.root - (q[1]-s.root)*0.8
			case name == "pose-sleep" && s.root == 0: // along the floor
				q[0], q[1] = q[1]*0.9, 25-q[0]*0.4
			}
			turned[i] = q
		}
		return a.place(turned, zoom)
	}
	for _, one := range s.cap {
		out.fill(a.place(one, zoom), color{38, 0, 196})
	}
	for _, one := range s.dark {
		out.fill(fall(one), color{38, 0, 196})
	}
	dots := rand.New(rand.NewPCG(7, 7)) // the same ones every time
	for _, one := range s.light {
		points := fall(one)
		out.fill(points, originalRed)
		out.sprinkle(points, zoom, dots)
	}
	for _, one := range s.ties {
		out.fill(a.place(one, zoom), color{8, 4, 5})
	}
	if !strings.HasPrefix(name, "pose-ceiling") { // nothing goes through the floor
		clear(out.pix[int(groundY*zoom)*size*4:])
	}
	return out
}

// sprinkle puts white dots inside an outline, like those in the original hair.
func (p *picture) sprinkle(points outline, zoom float64, dots *rand.Rand) {
	inside := newPicture(p.w, p.h)
	inside.fill(points, color{})
	left, top, right, bottom := math.Inf(1), math.Inf(1), 0.0, 0.0
	for _, q := range points {
		left, right = min(left, q[0]), max(right, q[0])
		top, bottom = min(top, q[1]), max(bottom, q[1])
	}
	for range int((right - left) * (bottom - top) / (zoom * zoom) / 420) {
		x, y := left+dots.Float64()*(right-left), top+dots.Float64()*(bottom-top)
		r := (0.8 + 4*math.Pow(dots.Float64(), 6)) * zoom
		at := (int(y)*p.w + int(x)) * 4
		if x < r+1 || y < r+1 || x > float64(p.w)-r-1 || y > float64(p.h)-r-1 || inside.pix[at+3] < 255 {
			continue
		}
		var dot outline
		for i := range 8 {
			sin, cos := math.Sincos(float64(i) * math.Pi / 4)
			dot = append(dot, [2]float64{x + r*cos, y + r*sin})
		}
		p.fill(dot, color{255, 255, 255})
	}
}

// dye turns the original red into another colour.
type dye struct {
	near, tip color
	on        bool
	x, y      float64
	zoom      float64
}

const brighter = "+" // after the name of a colour: the same one, much lighter

func newDye(name string, a anchor, zoom float64) dye {
	name, bright := strings.CutSuffix(name, brighter)
	colors, on := dyeColors[name]
	if bright {
		if !on {
			colors, on = [2]color{originalRed, originalRed}, true
		}
		for i := range colors {
			for k := range colors[i] {
				colors[i][k] += (255 - colors[i][k]) * 0.6
			}
		}
	}
	return dye{colors[0], colors[1], on, a.x * zoom, a.y * zoom, zoom * a.scale}
}

// at is the colour for a part from 0, at her face, to 1, at the tips.
func (d dye) at(part float64) (out color) {
	if !d.on {
		return originalRed
	}
	for k := range out {
		out[k] = d.near[k] + (d.tip[k]-d.near[k])*part
	}
	return out
}

func (d dye) change(px []byte, x, y int) {
	if !d.on {
		return
	}
	red := (float64(px[2]) - float64(min(px[0], px[1], px[2]))) / 255
	if red <= 0 {
		return
	}
	part := 0.0
	if d.near != d.tip {
		far := math.Hypot(float64(x)-d.x, float64(y)-d.y) / d.zoom
		part = min(max((far-110)/260, 0), 1)
	}
	to := d.at(part)
	for k := range 3 {
		px[k] = min(clampByte(float64(px[k])+red*(to[k]-originalRed[k])+0.5), px[3])
	}
}

// styleFace colours the bits of hair in a picture of only her face.
func (h hair) styleFace(p *picture) *picture {
	paint := newDye(h.dye, anchor{float64(p.w) / 2, float64(p.h) / 2, 0, 1}, 1)
	for i := 0; i < len(p.pix); i += 4 {
		paint.change(p.pix[i:][:4], i/4%p.w, i/4/p.w)
	}
	return p
}

func (c *character) setHair(h hair) {
	if find(cuts, h.cut) < 0 || find(dyes, h.dye) < 0 || earned[h.dye] > c.trustLevel() {
		return
	}
	c.Haircut, c.HairDye = h.cut, h.dye
	c.stopWave()
	c.setPicture()
	c.save(c.home)
	c.showHair()
}
