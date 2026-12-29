package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/hajimehoshi/go-mp3"
	"github.com/jfreymuth/oggvorbis"
)

const beat = 80 * time.Millisecond // how often the mouth may change

var soundTypes = []string{".wav", ".mp3", ".ogg"}

func isSound(file string) bool {
	kind := strings.ToLower(filepath.Ext(file))
	for _, one := range soundTypes {
		if kind == one {
			return true
		}
	}
	return false
}

func soundsIn(folder string) (names []string) {
	entries, _ := os.ReadDir(folder)
	for _, entry := range entries {
		if !entry.IsDir() && isSound(entry.Name()) {
			names = append(names, entry.Name())
		}
	}
	return names
}

type sound struct {
	rate, channels int
	samples        []int16
}

func loadSound(file string) (*sound, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var s *sound
	switch strings.ToLower(filepath.Ext(file)) {
	case ".wav":
		s, err = readWav(data)
	case ".mp3":
		s, err = readMP3(data)
	case ".ogg":
		s, err = readOgg(data)
	default:
		err = errors.New("not a sound file: " + file)
	}
	if err == nil && (len(s.samples) == 0 || s.rate <= 0 || s.channels <= 0) {
		err = errors.New("there is no sound in " + file)
	}
	return s, err
}

func readMP3(data []byte) (*sound, error) {
	decoder, err := mp3.NewDecoder(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	raw, err := io.ReadAll(decoder)
	if err != nil {
		return nil, err
	}
	s := &sound{rate: decoder.SampleRate(), channels: 2, samples: make([]int16, len(raw)/2)}
	for i := range s.samples {
		s.samples[i] = int16(binary.LittleEndian.Uint16(raw[i*2:]))
	}
	return s, nil
}

func readOgg(data []byte) (*sound, error) {
	values, format, err := oggvorbis.ReadAll(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	s := &sound{rate: format.SampleRate, channels: format.Channels, samples: make([]int16, len(values))}
	for i, v := range values {
		s.samples[i] = toSample(float64(v))
	}
	return s, nil
}

func toSample(v float64) int16 {
	return int16(math.Round(min(max(v, -1), 1) * 32767))
}

func readWav(wav []byte) (*sound, error) {
	little := binary.LittleEndian
	if len(wav) < 12 || string(wav[:4]) != "RIFF" || string(wav[8:12]) != "WAVE" {
		return nil, errors.New("not a wav file")
	}
	s := &sound{}
	var kind, bits int
	var data []byte
	for at := 12; at+8 <= len(wav); {
		long := int(little.Uint32(wav[at+4:]))
		body := wav[at+8 : min(at+8+long, len(wav))]
		switch string(wav[at : at+4]) {
		case "fmt ":
			if len(body) < 16 {
				return nil, errors.New("broken wav file")
			}
			kind = int(little.Uint16(body))
			s.channels = int(little.Uint16(body[2:]))
			s.rate = int(little.Uint32(body[4:]))
			bits = int(little.Uint16(body[14:]))
			if kind == 0xFFFE && len(body) >= 26 { // the real kind comes later
				kind = int(little.Uint16(body[24:]))
			}
		case "data":
			data = body
		}
		at += 8 + long + long%2
	}
	var read func(b []byte) int16
	switch {
	case kind == 1 && bits == 8:
		read = func(b []byte) int16 { return (int16(b[0]) - 128) << 8 }
	case kind == 1 && (bits == 16 || bits == 24 || bits == 32): // the two highest bytes
		read = func(b []byte) int16 { return int16(little.Uint16(b[len(b)-2:])) }
	case kind == 3 && bits == 32:
		read = func(b []byte) int16 { return toSample(float64(math.Float32frombits(little.Uint32(b)))) }
	default:
		return nil, errors.New("this kind of wav file is not supported")
	}
	wide := bits / 8
	s.samples = make([]int16, len(data)/wide)
	for i := range s.samples {
		s.samples[i] = read(data[i*wide : (i+1)*wide])
	}
	return s, nil
}

// wav packs the sound for Windows, at the given loudness from 0 to 1.
func (s *sound) wav(loudness float64) []byte {
	little := binary.LittleEndian
	size := len(s.samples) * 2
	out := make([]byte, 0, 44+size)
	out = append(out, "RIFF"...)
	out = little.AppendUint32(out, uint32(36+size))
	out = append(out, "WAVEfmt "...)
	out = little.AppendUint32(out, 16)
	out = little.AppendUint16(out, 1)
	out = little.AppendUint16(out, uint16(s.channels))
	out = little.AppendUint32(out, uint32(s.rate))
	out = little.AppendUint32(out, uint32(s.rate*s.channels*2))
	out = little.AppendUint16(out, uint16(s.channels*2))
	out = little.AppendUint16(out, 16)
	out = append(out, "data"...)
	out = little.AppendUint32(out, uint32(size))
	for _, v := range s.samples {
		out = little.AppendUint16(out, uint16(int16(float64(v)*loudness)))
	}
	return out
}

// mouthShapes opens the mouth further the louder a moment is, compared with how loud
// she has been lately.
func (s *sound) mouthShapes() []string {
	chunk := max(int(float64(s.rate)*beat.Seconds()), 1) * s.channels
	var shapes []string
	loudest := 650.0
	for at := 0; at < len(s.samples); at += chunk {
		level := 0.0
		for _, v := range s.samples[at:min(at+chunk, len(s.samples))] {
			level = max(level, math.Abs(float64(v)))
		}
		loudest = max(level, loudest*0.99, 650)
		shape := ""
		switch share := level / loudest; {
		case share >= 0.65:
			shape = "mouth_wide"
		case share >= 0.35:
			shape = "mouth_round"
		case share >= 0.1:
			shape = "mouth_small"
		}
		shapes = append(shapes, shape)
	}
	return shapes
}

// speech is a sound that is playing.
type speech struct {
	sound    *sound
	shapes   []string
	start    time.Time
	reaction bool   // an answer to a touch, so another one may replace it
	face     string // shown whenever the mouth is closed
	kind     string
	nextFace time.Time
}

// playing keeps the current sound in memory: Windows reads from it until the next
// sound starts, which may be a little after we think it has ended.
var playing []byte

func startSpeech(s *sound, loudness float64) *speech {
	data := s.wav(loudness)
	if !playSound(data) {
		return nil
	}
	playing = data
	return &speech{sound: s, shapes: s.mouthShapes(), start: time.Now()}
}

func (s *speech) mouth(now time.Time) (shape string, talking bool) {
	i := int(now.Sub(s.start) / beat)
	if i >= len(s.shapes) {
		return "", false
	}
	return s.shapes[max(i, 0)], true
}
