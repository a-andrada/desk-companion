package main

import "testing"

func TestWavSurvivesPacking(t *testing.T) {
	s := &sound{rate: 24000, channels: 1, samples: make([]int16, 24000)}
	for i := 12000; i < 24000; i++ {
		s.samples[i] = int16(i % 2 * 20000)
	}
	back, err := readWav(s.wav(0.5))
	if err != nil || back.rate != 24000 || len(back.samples) != 24000 || back.samples[12001] != 10000 {
		t.Fatal(back, err)
	}
	shapes := s.mouthShapes()
	if shapes[1] != "" || shapes[len(shapes)-1] != "mouth_wide" {
		t.Error("mouth does not follow the sound: ", shapes)
	}
}

func TestBrokenSoundsAreRefused(t *testing.T) {
	good := (&sound{rate: 8000, channels: 1, samples: make([]int16, 100)}).wav(1)
	for end := 0; end < len(good); end++ {
		readWav(good[:end]) // must not crash
	}
	for _, bad := range []string{"", "RIFF", "hello there, not a sound file"} {
		if _, err := readWav([]byte(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
		if _, err := readOgg([]byte(bad)); err == nil {
			t.Errorf("ogg accepted %q", bad)
		}
	}
}

func TestResizedKeepsBrightness(t *testing.T) {
	p := newPicture(100, 100)
	for i := range p.pix {
		p.pix[i] = 200
	}
	for _, size := range []int{30, 100, 170} {
		q := p.resized(size)
		if v := q.pix[(size/2*size+size/2)*4]; v < 199 || v > 201 {
			t.Errorf("size %d: %d", size, v)
		}
	}
}
