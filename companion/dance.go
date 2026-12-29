package main

import (
	"log"
	"math"
	"strings"
	"time"
)

// While music plays she bobs and sways, and her hair lights up with the beat. Only the
// loudness of what the speakers play is looked at (music.go).

var danceTrial = false

func (c *character) dances() bool {
	return c.Dance && (c.music.playing() || danceTrial) && c.speech == nil && !c.Peeking && !c.dragging &&
		c.pose != "sleep" && c.wave == nil && c.stream.amount == 0 && !c.perch.falling
}

func (c *character) hearMusic(now time.Time, talking bool) {
	if !c.Dance {
		return
	}
	before := c.music.playing()
	c.music.listen(now, talking)
	playing := c.music.playing()
	if playing != before {
		c.dirty = true
	}
	if playing && !before && now.Sub(c.senses.musicTold) > 45*time.Minute {
		c.senses.musicTold = now
		c.senses.remark("music")
	}
	if dancing := c.dances(); dancing || c.danced {
		c.danced, c.dirty = dancing, true // once more after the end, to stand still again
	}
}

// beat is how strongly she bounces now, from 0 to 1, and which way she leans, -1 to 1.
func (c *character) beat() (bounce, lean float64) {
	if danceTrial {
		at := time.Since(c.born).Seconds() * 2
		return math.Exp(-math.Mod(at, 1) * 4), math.Sin(at * math.Pi)
	}
	return c.music.bounce(), c.music.lean()
}

func (c *character) paintDance(fixed float64) {
	if c.glow == nil {
		look, name := c.hair(), "pose-"+c.pose
		look.dye += brighter
		c.glow = look.style(c.read(name+".png"), c.art, name, c.anchorOf(name)).resized(c.Size)
	}
	if c.dancer == nil || c.dancer.w != c.figure.w {
		c.dancer = newPicture(c.figure.w, c.figure.h)
	}
	bounce, lean := c.beat()
	light := int(bounce * 256)
	to, face, plain, bright := c.dancer.pix, c.figure.pix, c.body.pix, c.glow.pix
	for i := range to {
		to[i] = face[i]
		if more := int(bright[i]) - int(plain[i]); more != 0 {
			to[i] = byte(min(max(int(face[i])+more*light>>8, 0), 255))
		}
	}
	for i := 0; i < len(to); i += 4 { // no colour may be stronger than how solid it is
		a := to[i+3]
		to[i], to[i+1], to[i+2] = min(to[i], a), min(to[i+1], a), min(to[i+2], a)
	}
	sway := 0.045 * lean
	if strings.HasPrefix(c.pose, "dock") {
		sway = 0
	}
	c.canvas.drawTilted(c.dancer, -0.035*bounce, sway, fixed)
}

// drawTilted is like draw, and also shifts every row by its distance from the fixed one.
func (c *canvas) drawTilted(p *picture, stretch, sway, fixed float64) {
	if p.w != c.w || p.h != c.h {
		return
	}
	row := c.w * 4
	for y := range c.h {
		from := min(max(fixed+(float64(y)-fixed)/(1+stretch), 0), float64(c.h-1))
		upper := int(from)
		lower := min(upper+1, c.h-1)
		down := int((from - float64(upper)) * 256)
		shift := sway * (fixed - from)
		left := int(math.Floor(-shift))
		right := int((-shift - math.Floor(-shift)) * 256)
		a, b, out := p.pix[upper*row:][:row], p.pix[lower*row:][:row], c.pix[y*row:][:row]
		for x := range c.w {
			sx := x + left
			if sx < 0 || sx+1 >= c.w {
				clear(out[x*4:][:4])
				continue
			}
			for k := range 4 {
				i := sx*4 + k
				top := int(a[i])*(256-right) + int(a[i+4])*right
				bottom := int(b[i])*(256-right) + int(b[i+4])*right
				out[x*4+k] = byte((top*(256-down) + bottom*down) >> 16)
			}
		}
	}
}

// readAloud reads what is selected in the program in front; a second time stops it.
func (c *character) readAloud() {
	if c.voice.speaking() || len(c.queue) > 0 {
		c.stopTalking()
		return
	}
	readSelection(c.window, func(text string) {
		if text == "" {
			log.Print("nothing was selected")
			c.play(step{"skeptical", 1500 * time.Millisecond})
			return
		}
		if c.speech == nil {
			c.react("reading")
		}
		c.voice.say(text)
		c.tick()
	})
}
