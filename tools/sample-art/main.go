// Draws "Bolt", a simple stand-in character, into app/art. It exists so the program
// runs before you have artwork of your own, and it shows exactly which files are needed.
//
//	cd tools/sample-art; go run . ../../app/art
package main

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"sync"
)

const (
	canvas   = 1254 // all places are counted in these units
	bodySize = 836  // the pose pictures
	waveSize = 627  // the frames of the wave
	faceW    = 170
	faceH    = 130
)

type pt struct{ x, y float64 }

// shape is one part of the drawing; later ones cover earlier ones.
type shape struct {
	in   func(x, y float64) bool
	col  color.RGBA
	hair bool
}

var (
	shell  = color.RGBA{236, 238, 244, 255}
	shade  = color.RGBA{188, 194, 208, 255}
	dark   = color.RGBA{30, 34, 48, 255}
	screen = color.RGBA{18, 22, 34, 255}
	light  = color.RGBA{90, 230, 255, 255}
	red    = color.RGBA{255, 0, 51, 255} // the program recolours exactly this red
	deep   = color.RGBA{196, 0, 38, 255}
)

func capsule(a, b pt, r float64) func(x, y float64) bool {
	return func(x, y float64) bool {
		dx, dy := b.x-a.x, b.y-a.y
		t := 0.0
		if l := dx*dx + dy*dy; l > 0 {
			t = min(max(((x-a.x)*dx+(y-a.y)*dy)/l, 0), 1)
		}
		return math.Hypot(x-a.x-t*dx, y-a.y-t*dy) <= r
	}
}

func box(cx, cy, w, h, r float64) func(x, y float64) bool {
	return func(x, y float64) bool {
		dx, dy := max(math.Abs(x-cx)-w/2+r, 0), max(math.Abs(y-cy)-h/2+r, 0)
		return math.Hypot(dx, dy) <= r
	}
}

func polygon(q ...pt) func(x, y float64) bool {
	return func(x, y float64) (inside bool) {
		for i, a := range q {
			b := q[(i+1)%len(q)]
			if (a.y > y) != (b.y > y) && x < (b.x-a.x)*(y-a.y)/(b.y-a.y)+a.x {
				inside = !inside
			}
		}
		return inside
	}
}

// --- The face, drawn on a dark screen --------------------------------------------

// look describes one face: how far the eyes are open, where they look, and the mouth.
type look struct {
	left, right float64 // 0 closed, 1 open
	x, y        float64
	arc         bool // eyes smile
	brow        float64
	mouth       string
}

var faces = map[string]look{
	"relaxed": {1, 1, 0, 0, false, 0, "smile"}, "happy": {1, 1, 0, 0, true, 0, "grin"},
	"attentive": {1.15, 1.15, 0, -3, false, 0, "smile"}, "smirk": {.7, 1, 4, 0, false, 0, "smirk"},
	"flirty": {.5, 1, 6, 0, false, 0, "smirk"}, "excited": {1.3, 1.3, 0, 0, false, 0, "open"},
	"laughing": {1, 1, 0, 0, true, 0, "open"}, "thinking": {.9, .9, 14, -12, false, 0, "flat"},
	"focused": {.6, .6, 0, 4, false, .5, "flat"}, "skeptical": {.45, 1, 0, 0, false, 0, "flat"},
	"surprised": {1.4, 1.4, 0, 0, false, 0, "round"}, "surprised_closed": {.1, .1, 0, 0, false, 0, "round"},
	"embarrassed": {.8, .8, -12, 10, false, -.5, "wave"}, "concerned": {1, 1, 0, 0, false, -1, "frown"},
	"sad": {.7, .7, 0, 8, false, -1, "frown"}, "annoyed": {.55, .55, 0, 0, false, 1, "frown"},
	"sleepy":     {.3, .3, 0, 5, false, 0, "small"},
	"blink_half": {.45, .45, 0, 0, false, 0, "smile"}, "blink_closed": {.1, .1, 0, 0, false, 0, "smile"},
	"wink_half": {1, .45, 0, 0, false, 0, "grin"}, "wink_closed": {1, .1, 0, 0, false, 0, "grin"},
	"look_left": {1, 1, -16, 0, false, 0, "smile"}, "look_right": {1, 1, 16, 0, false, 0, "smile"},
	"look_up": {1, 1, 0, -14, false, 0, "smile"}, "look_down": {1, 1, 0, 14, false, 0, "smile"},
	"mouth_small": {1, 1, 0, 0, false, 0, "small"}, "mouth_round": {1, 1, 0, 0, false, 0, "round"},
	"mouth_wide": {1, 1, 0, 0, false, 0, "open"},
}

func (l look) shapes() []shape {
	list := []shape{{box(0, 0, faceW-6, faceH-6, 34), screen, false}}
	add := func(in func(x, y float64) bool, c color.RGBA) { list = append(list, shape{in, c, false}) }
	for i, open := range []float64{l.left, l.right} {
		side := float64(i*2 - 1)
		x, y := side*36+l.x, -14+l.y
		if l.arc {
			add(func(u, v float64) bool {
				d := math.Hypot(u-x, v-y-8)
				return d < 19 && d > 11 && v < y+8
			}, light)
			continue
		}
		add(box(x, y, 24, max(38*open, 6), min(12, max(19*open, 3))), light)
		if l.brow != 0 { // cuts the top of the eye off at an angle
			add(polygon(pt{x - 18, y - 32}, pt{x + 18, y - 32}, pt{x + 18, y - 13 - side*l.brow*8}, pt{x - 18, y - 13 + side*l.brow*8}), screen)
		}
	}
	curve := func(bend, wide, from float64) func(x, y float64) bool {
		return func(x, y float64) bool {
			return x > from && math.Abs(x) < wide && math.Abs(y-34-bend*(1-x*x/(wide*wide))) < 3.5
		}
	}
	switch l.mouth {
	case "smile":
		add(curve(8, 20, -99), light)
	case "grin":
		add(curve(14, 30, -99), light)
	case "smirk":
		add(curve(10, 26, -6), light)
	case "frown":
		add(curve(-8, 20, -99), light)
	case "flat":
		add(box(0, 36, 34, 6, 3), light)
	case "wave":
		add(func(x, y float64) bool { return math.Abs(x) < 24 && math.Abs(y-36-4*math.Sin(x/4)) < 3 }, light)
	case "small":
		add(box(0, 37, 18, 10, 5), light)
	case "round":
		add(box(0, 38, 20, 26, 10), light)
	case "open":
		add(func(x, y float64) bool { return y > 26 && math.Hypot(x/1.25, y-26) < 23 }, light)
	}
	return list
}

// --- The body ----------------------------------------------------------------------

// pose gives every joint as seen from the middle of the face, with the head upright.
type pose struct {
	at         pt
	angle      float64
	hip        pt
	elbow      [2]pt // left, right
	hand       [2]pt
	knee       [2]pt
	foot       [2]pt
	eyesClosed bool
}

var poses = map[string]pose{
	"stand": {at: pt{627, 420}, hip: pt{0, 370}, elbow: [2]pt{{-125, 250}, {125, 250}}, hand: [2]pt{{-130, 370}, {130, 370}},
		knee: [2]pt{{-55, 540}, {55, 540}}, foot: [2]pt{{-62, 716}, {62, 716}}},
	"sit-floor": {at: pt{627, 740}, hip: pt{0, 360}, elbow: [2]pt{{-135, 250}, {135, 250}}, hand: [2]pt{{-160, 380}, {160, 380}},
		knee: [2]pt{{-150, 330}, {150, 330}}, foot: [2]pt{{-240, 396}, {240, 396}}},
	"sit-edge": {at: pt{627, 370}, hip: pt{0, 360}, elbow: [2]pt{{-130, 250}, {130, 250}}, hand: [2]pt{{-135, 375}, {135, 375}},
		knee: [2]pt{{-70, 410}, {70, 410}}, foot: [2]pt{{-70, 600}, {80, 590}}},
	"crouch": {at: pt{627, 610}, hip: pt{0, 370}, elbow: [2]pt{{-130, 230}, {130, 230}}, hand: [2]pt{{-120, 350}, {120, 350}},
		knee: [2]pt{{-150, 390}, {150, 390}}, foot: [2]pt{{-85, 526}, {85, 526}}},
	"ceiling": {at: pt{627, 420}, hip: pt{0, 370}, elbow: [2]pt{{-170, 0}, {170, 0}}, hand: [2]pt{{-110, -290}, {110, -290}},
		knee: [2]pt{{-45, 540}, {55, 530}}, foot: [2]pt{{-50, 710}, {80, 690}}},
	"ceiling-upside-down": {at: pt{627, 810}, angle: math.Pi, hip: pt{0, 370}, elbow: [2]pt{{-150, 90}, {150, 90}}, hand: [2]pt{{-190, -60}, {190, -60}},
		knee: [2]pt{{-60, 530}, {60, 530}}, foot: [2]pt{{-60, 680}, {60, 680}}},
	"dock-left": {at: pt{560, 420}, hip: pt{20, 370}, elbow: [2]pt{{-150, 120}, {-110, 260}}, hand: [2]pt{{-260, 20}, {-255, 220}},
		knee: [2]pt{{-70, 500}, {50, 540}}, foot: [2]pt{{-190, 560}, {60, 716}}},
	"dock-right": {at: pt{694, 420}, hip: pt{-20, 370}, elbow: [2]pt{{110, 260}, {150, 120}}, hand: [2]pt{{255, 220}, {260, 20}},
		knee: [2]pt{{-50, 540}, {70, 500}}, foot: [2]pt{{-60, 716}, {190, 560}}},
	// The program expects the sleeping head at this spot, lying on the floor.
	"sleep": {at: pt{394.5, 1047}, angle: -0.13, hip: pt{360, 110}, elbow: [2]pt{{190, 150}, {230, 40}}, hand: [2]pt{{90, 135}, {320, 90}},
		knee: [2]pt{{520, 110}, {530, 160}}, foot: [2]pt{{690, 175}, {700, 180}}, eyesClosed: true},
}

func (p pose) shapes(face string) (list []shape) {
	add := func(in func(x, y float64) bool, c color.RGBA) { list = append(list, shape{in, c, false}) }
	hair := func(in func(x, y float64) bool, c color.RGBA) { list = append(list, shape{in, c, true}) }
	neck, shoulder := pt{p.hip.x * .28, 95 + p.hip.y*.05}, [2]pt{}
	along := pt{p.hip.x - neck.x, p.hip.y - neck.y}
	l := math.Hypot(along.x, along.y)
	for i := range shoulder {
		side := float64(i*2-1) * 78
		shoulder[i] = pt{neck.x + along.x*.2 + side*along.y/l, neck.y + along.y*.2 - side*along.x/l}
	}
	limb := func(a, b, c pt, r float64, end func(x, y float64) bool) {
		add(capsule(a, b, r+7), dark)
		add(capsule(b, c, r+7), dark)
		add(capsule(a, b, r), shade)
		add(capsule(b, c, r), shell)
		add(end, dark)
	}

	// Tufts behind the head
	hair(polygon(pt{-60, -70}, pt{-190, -190}, pt{-95, -165}, pt{-90, -270}, pt{-20, -185}, pt{40, -300}, pt{60, -185},
		pt{160, -240}, pt{125, -150}, pt{215, -140}, pt{70, -60}), deep)
	for i := range 2 {
		f := p.foot[i]
		limb(pt{p.hip.x + float64(i*2-1)*36, p.hip.y}, p.knee[i], f, 21, capsule(pt{f.x - 14, f.y}, pt{f.x + 14, f.y}, 30))
	}
	add(capsule(pt{neck.x + along.x*.32, neck.y + along.y*.32}, pt{p.hip.x - along.x*.12, p.hip.y - along.y*.12}, 87), dark)
	add(capsule(pt{neck.x + along.x*.32, neck.y + along.y*.32}, pt{p.hip.x - along.x*.12, p.hip.y - along.y*.12}, 79), shell)
	add(capsule(pt{neck.x + along.x*.4, neck.y + along.y*.4}, pt{neck.x + along.x*.4, neck.y + along.y*.4}, 24), dark)
	add(capsule(pt{neck.x + along.x*.4, neck.y + along.y*.4}, pt{neck.x + along.x*.4, neck.y + along.y*.4}, 14), light)
	for i := range 2 {
		limb(shoulder[i], p.elbow[i], p.hand[i], 17, capsule(p.hand[i], p.hand[i], 29))
	}
	add(box(0, 0, 256, 206, 76), dark)
	add(box(0, 0, 240, 190, 68), shell)
	if p.eyesClosed {
		face = "blink_closed"
	}
	list = append(list, faces[face].shapes()...)
	hair(polygon(pt{-118, -52}, pt{-125, -110}, pt{-55, -150}, pt{40, -158}, pt{118, -112}, pt{118, -52}, pt{88, -74},
		pt{62, -58}, pt{26, -78}, pt{-8, -60}, pt{-44, -80}, pt{-84, -58}), red)
	return list
}

// --- Drawing -------------------------------------------------------------------------

// draw paints shapes given around a middle. The second picture says what is hair: 255
// hair only, 200 hair mixed with something else, 0 the rest.
func draw(w, h int, zoom float64, at pt, angle float64, list []shape) (*image.NRGBA, *image.Gray) {
	const fine = 4
	out, mask := image.NewNRGBA(image.Rect(0, 0, w, h)), image.NewGray(image.Rect(0, 0, w, h))
	sin, cos := math.Sincos(angle)
	for py := range h {
		for px := range w {
			var sum [3]float64
			var seen, hair float64
			for s := range fine * fine {
				x := (float64(px)+(float64(s%fine)+.5)/fine)/zoom - at.x
				y := (float64(py)+(float64(s/fine)+.5)/fine)/zoom - at.y
				x, y = x*cos+y*sin, y*cos-x*sin
				for i := len(list) - 1; i >= 0; i-- {
					if one := list[i]; one.in(x, y) {
						sum[0] += float64(one.col.R)
						sum[1] += float64(one.col.G)
						sum[2] += float64(one.col.B)
						seen++
						if one.hair {
							hair++
						}
						break
					}
				}
			}
			if seen == 0 {
				continue
			}
			out.SetNRGBA(px, py, color.NRGBA{uint8(sum[0]/seen + .5), uint8(sum[1]/seen + .5), uint8(sum[2]/seen + .5), uint8(255*seen/(fine*fine) + .5)})
			if hair == seen {
				mask.SetGray(px, py, color.Gray{Y: 255})
			} else if hair > 0 {
				mask.SetGray(px, py, color.Gray{Y: 200})
			}
		}
	}
	return out, mask
}

func main() {
	folder := "../../app/art"
	if len(os.Args) > 1 {
		folder = os.Args[1]
	}
	check(os.MkdirAll(filepath.Join(folder, "wave"), 0o755))
	check(os.MkdirAll(filepath.Join(folder, "hair", "wave"), 0o755))
	var all sync.WaitGroup
	busy := make(chan bool, 4)
	do := func(work func()) {
		all.Add(1)
		go func() {
			busy <- true
			work()
			<-busy
			all.Done()
		}()
	}

	type place struct {
		At    []float64 `json:"at,omitempty"`
		Angle float64   `json:"angle"`
		Scale float64   `json:"scale"`
	}
	places := map[string]place{}
	for name, p := range poses {
		places[name] = place{[]float64{p.at.x, p.at.y}, p.angle, 1}
		do(func() {
			body, mask := draw(bodySize, bodySize, bodySize/float64(canvas), p.at, p.angle, p.shapes("relaxed"))
			save(body, folder, "pose-"+name+".png")
			save(mask, folder, "hair", "pose-"+name+".png")
		})
	}
	places["sleep"] = place{} // asleep the face never changes
	for name, l := range faces {
		do(func() {
			// The fringe hangs over the screen, so it belongs to the patch as well.
			list := l.shapes()
			whole := poses["stand"].shapes(name)
			list = append(list, whole[len(whole)-1])
			picture, _ := draw(faceW, faceH, 1, pt{faceW / 2, faceH / 2}, 0, list)
			save(picture, folder, "face-"+name+".png")
		})
	}
	for i := 1; i <= 40; i++ {
		do(func() {
			p := poses["stand"]
			part := float64(i-1) / 39
			up := math.Sin(min(min(part, 1-part)*5, 1) * math.Pi / 2)
			swing := math.Sin(part*math.Pi*8) * 55 * up
			p.elbow[1] = pt{125 + 45*up, 250 - 130*up}
			p.hand[1] = pt{130 + 90*up + swing, 370 - 420*up}
			frame, mask := draw(waveSize, waveSize, waveSize/float64(canvas), p.at, 0, p.shapes("happy"))
			save(frame, folder, "wave", fmt.Sprintf("%02d.png", i))
			save(mask, folder, "hair", "wave", fmt.Sprintf("%02d.png", i))
		})
	}
	all.Wait()

	stand := poses["stand"].at
	data, err := json.MarshalIndent(map[string]any{
		"canvas": canvas, "face": []float64{stand.x - faceW/2, stand.y - faceH/2, faceW, faceH}, "poses": places,
	}, "", "  ")
	check(err)
	check(os.WriteFile(filepath.Join(folder, "layout.json"), append(data, '\n'), 0o644))
}

func save(picture image.Image, where ...string) {
	file, err := os.Create(filepath.Join(where...))
	check(err)
	check((&png.Encoder{CompressionLevel: png.BestCompression}).Encode(file, picture))
	check(file.Close())
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
