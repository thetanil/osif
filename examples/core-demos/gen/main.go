// Command gen builds examples/core-demos/core-demos.osif.flac from
// core-demos.json and a synthesised signal. Run it from the repository root:
//
//	go run ./examples/core-demos/gen
//
// The audio is mono 16-bit at 44.1 kHz. Its segments start at the frames the
// regions in core-demos.json name, so a change to a length here needs the same
// change there.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"

	"github.com/thetanil/osif/osif"
)

const rate = 44100

// period is the cycle length in frames of every harmonic sound, so their root
// is 44100 / 200 = 220.5 Hz and a loop of whole cycles is seamless.
const period = 200

type segment struct {
	name   string
	frames int
	make   func(n int) []float64
	peak   float64
}

var segments = []segment{
	{"pluck", 66000, pluck, 0.8},
	{"organ", 22000, organ, 0.5},
	{"sweep", 88001, sweep, 0.5},
	{"bell", 88200, bell, 0.7},
	{"kick", 17640, kick, 0.9},
	{"snare", 11025, snare, 0.7},
	{"hat", 3528, hat, 0.5},
	{"openhat", 17640, openHat, 0.5},
	{"saw", 22000, saw, 0.5},
	{"noise", 44100, whiteNoise, 0.4},
	{"string", 110000, str, 0.5},
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "gen:", err)
		os.Exit(1)
	}
}

func run() error {
	dir := filepath.Join("examples", "core-demos")
	var s []int32
	for _, seg := range segments {
		x := seg.make(seg.frames)
		normalise(x, seg.peak)
		fmt.Printf("%-8s start %6d end %6d\n", seg.name, len(s), len(s)+len(x))
		for _, v := range x {
			s = append(s, int32(math.Round(v*32767)))
		}
	}
	audio, err := osif.EncodePCM([][]int32{s}, rate, 16)
	if err != nil {
		return err
	}
	a, err := osif.StreamInfoAudio(audio)
	if err != nil {
		return err
	}
	src := filepath.Join(dir, "core-demos.json")
	raw, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return fmt.Errorf("%s: %w", src, err)
	}
	doc["audio"] = a
	enc, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	file, err := osif.Embed(audio, enc)
	if err != nil {
		return err
	}
	out := filepath.Join(dir, "core-demos.osif.flac")
	if err := os.WriteFile(out, file, 0o644); err != nil {
		return err
	}
	if _, err := osif.ReadFile(out); err != nil {
		return errors.Join(fmt.Errorf("%s does not read back", out), err)
	}
	return nil
}

func normalise(x []float64, peak float64) {
	m := 0.0
	for _, v := range x {
		m = math.Max(m, math.Abs(v))
	}
	if m > 0 {
		for i := range x {
			x[i] *= peak / m
		}
	}
}

// fade ramps the first and last frames linearly so a segment starts and ends
// at zero.
func fade(x []float64, in, out int) {
	for i := 0; i < in && i < len(x); i++ {
		x[i] *= float64(i) / float64(in)
	}
	for i := 0; i < out && i < len(x); i++ {
		x[len(x)-1-i] *= float64(i) / float64(out)
	}
}

// pluck is a plucked string: 20 harmonics of 220.5 Hz, the higher ones dying
// away faster. Twenty keep it below 20 kHz two octaves up.
func pluck(n int) []float64 {
	x := make([]float64, n)
	for i := range x {
		t := float64(i) / rate
		ph := 2 * math.Pi * float64(i) / period
		for k := 1; k <= 20; k++ {
			x[i] += math.Pow(float64(k), -1.2) * math.Exp(-t*(1.5+0.6*float64(k))) * math.Sin(float64(k)*ph)
		}
	}
	fade(x, 88, 256)
	return x
}

// organ is a steady drawbar tone of whole cycles, so it loops without a seam
// and starts and ends at zero.
func organ(n int) []float64 {
	parts := []struct{ k, a float64 }{{1, 1}, {2, 0.7}, {3, 0.5}, {4, 0.35}, {6, 0.25}, {8, 0.15}}
	x := make([]float64, n)
	for i := range x {
		ph := 2 * math.Pi * float64(i) / period
		for _, p := range parts {
			x[i] += p.a * math.Sin(p.k*ph)
		}
	}
	return x
}

// sweep is a tone whose brightness rises from dull to bright, at roughly
// constant level, so a ping-pong loop over it is heard. It is a sum of
// cosines, so each cycle is symmetric about its first frame, and its last
// frame starts a cycle too (88000 frames is 440 cycles). A ping-pong loop
// turns around on its first and last frames, and there the reflected wave
// carries on smoothly instead of making a click.
func sweep(n int) []float64 {
	x := make([]float64, n)
	a := make([]float64, 61)
	for i := range x {
		b := float64(i) / float64(n-1)
		width := 1 + 20*b*b
		sum := 0.0
		for k := 1; k <= 60; k++ {
			a[k] = math.Exp(-float64(k)/width) / math.Sqrt(float64(k))
			sum += a[k] * a[k]
		}
		norm := 1 / math.Sqrt(sum)
		ph := 2 * math.Pi * float64(i) / period
		for k := 1; k <= 60; k++ {
			x[i] += norm * a[k] * math.Cos(float64(k)*ph)
		}
	}
	return x
}

// bell is struck at 440 Hz with inharmonic partials.
func bell(n int) []float64 {
	parts := []struct{ r, a, d float64 }{
		{1, 1, 1.2}, {2.0, 0.6, 1.8}, {2.76, 0.5, 2.5}, {4.07, 0.35, 3.5}, {5.4, 0.25, 5}, {6.9, 0.15, 7},
	}
	x := make([]float64, n)
	for i := range x {
		t := float64(i) / rate
		for _, p := range parts {
			x[i] += p.a * math.Exp(-t*p.d) * math.Sin(2*math.Pi*440*p.r*t)
		}
	}
	fade(x, 88, 256)
	return x
}

func kick(n int) []float64 {
	x := make([]float64, n)
	ph := 0.0
	for i := range x {
		t := float64(i) / rate
		ph += 2 * math.Pi * (45 + 110*math.Exp(-t*30)) / rate
		x[i] = math.Exp(-t*8) * math.Sin(ph)
	}
	fade(x, 44, 256)
	return x
}

// noise is a fixed white noise source, so the file is the same on every run.
type noise uint32

func (s *noise) next() float64 {
	x := uint32(*s)
	x ^= x << 13
	x ^= x >> 17
	x ^= x << 5
	*s = noise(x)
	return float64(x)/float64(math.MaxUint32)*2 - 1
}

func snare(n int) []float64 {
	x := make([]float64, n)
	r := noise(1)
	for i := range x {
		t := float64(i) / rate
		x[i] = 0.6*math.Exp(-t*18)*r.next() + 0.5*math.Exp(-t*25)*math.Sin(2*math.Pi*180*t)
	}
	fade(x, 22, 256)
	return x
}

func hiss(n int, decay float64, seed noise) []float64 {
	x := make([]float64, n)
	r := seed
	prev := 0.0
	for i := range x {
		t := float64(i) / rate
		v := r.next()
		x[i] = math.Exp(-t*decay) * (v - prev) // a first difference keeps the highs
		prev = v
	}
	fade(x, 22, 128)
	return x
}

func hat(n int) []float64     { return hiss(n, 60, 2) }
func openHat(n int) []float64 { return hiss(n, 9, 3) }

// saw is a bright sawtooth of 20 harmonics, in whole cycles so it loops
// without a seam, for the filter to work on.
func saw(n int) []float64 {
	x := make([]float64, n)
	for i := range x {
		ph := 2 * math.Pi * float64(i) / period
		for k := 1; k <= 20; k++ {
			x[i] += math.Sin(float64(k)*ph) / float64(k)
		}
	}
	return x
}

// whiteNoise is a second of white noise. Looped, its seam is one more random
// step, so it has none.
func whiteNoise(n int) []float64 {
	x := make([]float64, n)
	r := noise(4)
	for i := range x {
		x[i] = r.next()
	}
	return x
}

// Frames of the string's attack and of its steady part, both whole cycles.
// The steady part, frames 11000 to 55000, is where a sustain loop goes.
const (
	strAttack = 11000
	strSteady = 44000
)

// str is a bowed string: it swells in over 0.25 s, holds a steady level and
// tone for 1 s, and dies away over the rest. Its harmonics are constant, so
// any whole number of cycles of the steady part loops without a seam.
func str(n int) []float64 {
	x := make([]float64, n)
	for i := range x {
		var env float64
		switch {
		case i < strAttack:
			s := math.Sin(math.Pi / 2 * float64(i) / strAttack)
			env = s * s
		case i < strAttack+strSteady:
			env = 1
		default:
			t := float64(i-strAttack-strSteady) / rate
			env = math.Exp(-t * 4)
		}
		ph := 2 * math.Pi * float64(i) / period
		for k := 1; k <= 12; k++ {
			x[i] += env * math.Sin(float64(k)*ph+0.3*float64(k*k)) / math.Pow(float64(k), 0.9)
		}
	}
	fade(x, 0, 2000)
	return x
}
