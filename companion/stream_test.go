package main

import (
	"testing"
	"time"
)

func BenchmarkShapes(b *testing.B) {
	body := newPicture(440, 440)
	for i := range body.pix {
		body.pix[i] = 255
	}
	var s stream
	s.gather(body, 220, 220, newDye("red", anchor{}, 1))
	for _, amount := range []float64{0.5, 1} {
		s.amount = amount
		b.Run(map[bool]string{true: "all", false: "half"}[amount == 1], func(b *testing.B) {
			now := time.Now()
			s.passes(now, 0, 0)
			for i := range b.N {
				s.draw(body, now, float64(i)/60)
			}
		})
	}
}
