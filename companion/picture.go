package main

import (
	"image"
	"image/draw"
	"image/png"
	"math"
	"os"
)

// picture holds pixels the way Windows wants them: blue, green, red, alpha, with the
// colours already multiplied by alpha.
type picture struct {
	w, h int
	pix  []byte
}

func newPicture(w, h int) *picture {
	return &picture{w, h, make([]byte, w*h*4)}
}

func readPicture(file string) (*picture, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	source, err := png.Decode(f)
	if err != nil {
		return nil, err
	}
	b := source.Bounds()
	rgba := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy())) // multiplied by alpha
	draw.Draw(rgba, rgba.Bounds(), source, b.Min, draw.Src)
	for i := 0; i < len(rgba.Pix); i += 4 {
		rgba.Pix[i], rgba.Pix[i+2] = rgba.Pix[i+2], rgba.Pix[i]
	}
	return &picture{b.Dx(), b.Dy(), rgba.Pix}, nil
}

func (p *picture) copy() *picture {
	return &picture{p.w, p.h, append([]byte(nil), p.pix...)}
}

// at returns the colour between pixels; everything outside the picture is empty.
func (p *picture) at(x, y float64) (out [4]float64) {
	x, y = x-0.5, y-0.5
	left, top := math.Floor(x), math.Floor(y)
	fx, fy := x-left, y-top
	for i := 0; i < 4; i++ {
		sx, sy := int(left)+i%2, int(top)+i/2
		if sx < 0 || sy < 0 || sx >= p.w || sy >= p.h {
			continue
		}
		part := (1 - fx)
		if i%2 == 1 {
			part = fx
		}
		if i/2 == 1 {
			part *= fy
		} else {
			part *= 1 - fy
		}
		from := p.pix[(sy*p.w+sx)*4:]
		for k := range out {
			out[k] += part * float64(from[k])
		}
	}
	return out
}

// resized makes a square version. Shrinking averages all the pixels a new one covers.
func (p *picture) resized(size int) *picture {
	step := float64(p.w) / float64(size)
	if step == 1 {
		return p
	}
	out := newPicture(size, size)
	if step < 1 {
		for i := 0; i < size*size; i++ {
			c := p.at((float64(i%size)+0.5)*step, (float64(i/size)+0.5)*step)
			for k := range c {
				out.pix[i*4+k] = byte(c[k] + 0.5)
			}
		}
		return out
	}
	for y := 0; y < size; y++ {
		y0, y1 := float64(y)*step, float64(y+1)*step
		for x := 0; x < size; x++ {
			x0, x1 := float64(x)*step, float64(x+1)*step
			var sum [4]float64
			for sy := int(y0); sy < min(int(math.Ceil(y1)), p.h); sy++ {
				high := math.Min(y1, float64(sy+1)) - math.Max(y0, float64(sy))
				for sx := int(x0); sx < min(int(math.Ceil(x1)), p.w); sx++ {
					part := high * (math.Min(x1, float64(sx+1)) - math.Max(x0, float64(sx)))
					from := p.pix[(sy*p.w+sx)*4:]
					for k := range sum {
						sum[k] += part * float64(from[k])
					}
				}
			}
			for k := range sum {
				out.pix[(y*size+x)*4+k] = byte(sum[k]/(step*step) + 0.5)
			}
		}
	}
	return out
}

// filled is the smallest area that holds everything visible.
func (p *picture) filled() rect {
	r := rect{int32(p.w), int32(p.h), 0, 0}
	for i := 3; i < len(p.pix); i += 4 {
		if p.pix[i] >= 128 {
			x, y := int32(i/4%p.w), int32(i/4/p.w)
			r = rect{min(r.left, x), min(r.top, y), max(r.right, x+1), max(r.bottom, y+1)}
		}
	}
	return r
}

// patch is a small picture with its place on a bigger one.
type patch struct {
	*picture
	x, y int
}

// placed turns and scales a picture and puts its middle at (x, y).
func (p *picture) placed(x, y, angle, scale float64) patch {
	reach := math.Hypot(float64(p.w), float64(p.h)) / 2 * scale
	left, top := int(math.Floor(x-reach)), int(math.Floor(y-reach))
	side := int(math.Ceil(2*reach)) + 1
	sin, cos := math.Sincos(angle)
	return patch{sampled(side, side, func(dx, dy float64) (float64, float64) {
		dx, dy = (dx+float64(left)-x)/scale, (dy+float64(top)-y)/scale
		return dx*cos + dy*sin + float64(p.w)/2, dy*cos - dx*sin + float64(p.h)/2
	}, p), left, top}
}

// sampled fills a new picture by asking, for 16 spots in every pixel, which place in
// the source belongs there.
func sampled(w, h int, where func(x, y float64) (float64, float64), source *picture) *picture {
	const fine = 4
	out := newPicture(w, h)
	for i := 0; i < w*h; i++ {
		var sum [4]float64
		for s := 0; s < fine*fine; s++ {
			c := source.at(where(float64(i%w)+(float64(s%fine)+0.5)/fine, float64(i/w)+(float64(s/fine)+0.5)/fine))
			for k := range sum {
				sum[k] += c[k]
			}
		}
		for k := range sum {
			out.pix[i*4+k] = byte(sum[k]/(fine*fine) + 0.5)
		}
	}
	return out
}

// lay puts a patch on top.
func (p *picture) lay(top patch) {
	p.each(top, func(under, over []byte) {
		rest := 255 - int(over[3])
		for k := range 4 {
			under[k] = byte(min(int(over[k])+(int(under[k])*rest+127)/255, 255))
		}
	})
}

// restore brings back what was under a patch.
func (p *picture) restore(from *picture, area patch) {
	for y := max(area.y, 0); y < min(area.y+area.h, p.h); y++ {
		left, right := max(area.x, 0), min(area.x+area.w, p.w)
		if left < right {
			copy(p.pix[(y*p.w+left)*4:(y*p.w+right)*4], from.pix[(y*p.w+left)*4:])
		}
	}
}

func (p *picture) each(top patch, do func(under, over []byte)) {
	for y := 0; y < top.h; y++ {
		for x := 0; x < top.w; x++ {
			tx, ty := x+top.x, y+top.y
			if tx < 0 || ty < 0 || tx >= p.w || ty >= p.h {
				continue
			}
			do(p.pix[(ty*p.w+tx)*4:][:4], top.pix[(y*top.w+x)*4:][:4])
		}
	}
}
