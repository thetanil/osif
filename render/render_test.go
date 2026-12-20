package render

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/thetanil/osif/osif"
	"github.com/thetanil/osif/rng"
)

const rate = 1000

// rampFile returns a mono 16-bit file at 1000 Hz whose frame i holds the value
// i+1, so the frame a voice plays can be read back from the output.
func rampFile(t *testing.T, frames int, doc string) *osif.File {
	t.Helper()
	d := &osif.Document{}
	if err := json.Unmarshal([]byte(doc), d); err != nil {
		t.Fatal(err)
	}
	d.Format, d.Version = "OSIF", "0.1.0"
	d.Audio = osif.Audio{SampleRate: rate, Channels: 1, BitsPerSample: 16, Frames: uint64(frames)}
	if err := osif.Validate(d); err != nil {
		t.Fatal(err)
	}
	s := make([]int32, frames)
	for i := range s {
		s[i] = int32(i + 1)
	}
	return &osif.File{Doc: d, SampleRate: rate, Channels: 1, BitsPerSample: 16, Frames: int64(frames), Samples: [][]int32{s}}
}

// played converts output samples back to the frame numbers that produced them.
func played(ch []float64) []int {
	out := make([]int, len(ch))
	for i, v := range ch {
		out[i] = int(math.Round(v*32768)) - 1
	}
	return out
}

func render(t *testing.T, f *osif.File, notes []Note, opt Options) *Result {
	t.Helper()
	if opt.SampleRate == 0 {
		opt.SampleRate = rate
	}
	res, err := Render(f, f.Doc.Instruments[0].ID, notes, opt)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func eqInts(t *testing.T, name string, got, want []int) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: got %d frames %v, want %d %v", name, len(got), got, len(want), want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("%s: frame %d: got %v, want %v", name, i, got, want)
		}
	}
}

func seq(from, to int) []int { // inclusive, either direction
	var s []int
	step := 1
	if to < from {
		step = -1
	}
	for i := from; ; i += step {
		s = append(s, i)
		if i == to {
			return s
		}
	}
}

func cat(xs ...[]int) []int {
	var s []int
	for _, x := range xs {
		s = append(s, x...)
	}
	return s
}

const oneRegion = `{"regions":[%s],"instruments":[{"id":"i","keymap":[{"keys":[0,127],"region":"r"}],"voice":%s%s}]}`

// doc builds a document with one region mapped to every key. voice is the
// voice object, or a bare maxVoices number.
func doc(region, voice, extra string) string {
	if !strings.HasPrefix(voice, "{") {
		voice = `{"maxVoices":` + voice + `}`
	}
	return fmt.Sprintf(oneRegion, region, voice, extra)
}

// key 60 against the default root plays at ratio 1.
func note(start, dur float64) Note { return Note{Key: 60, Velocity: 1, Start: start, Duration: dur} }

func TestForwardRegion(t *testing.T) {
	f := rampFile(t, 100, doc(`{"id":"r","start":10,"end":20,"oneShot":true}`, "1", ""))
	res := render(t, f, []Note{note(0, 0.001)}, Options{})
	eqInts(t, "forward", played(res.Channels[0]), seq(10, 19))
	eqInts(t, "right channel", played(res.Channels[1]), seq(10, 19))
}

func TestReversedRegion(t *testing.T) {
	f := rampFile(t, 100, doc(`{"id":"r","start":10,"end":20,"reverse":true,"oneShot":true,"loop":{"start":0,"end":3}}`, "1", ""))
	res := render(t, f, []Note{note(0, 0)}, Options{MaxTail: 0.009})
	// Loop positions count from the first frame played (frame 19).
	eqInts(t, "reverse", played(res.Channels[0]), []int{19, 18, 17, 19, 18, 17, 19, 18, 17, 19})
}

func TestForwardLoop(t *testing.T) {
	f := rampFile(t, 100, doc(`{"id":"r","start":0,"end":10,"loop":{"start":6,"end":9}}`, "1", ""))
	res := render(t, f, []Note{note(0, 0.015)}, Options{})
	eqInts(t, "forward loop", played(res.Channels[0]), cat(seq(0, 8), seq(6, 8), []int{6, 7, 8}))
}

func TestPingPongLoop(t *testing.T) {
	f := rampFile(t, 100, doc(`{"id":"r","start":0,"end":10,"loop":{"start":5,"end":8,"mode":"pingpong"}}`, "1", ""))
	res := render(t, f, []Note{note(0, 0.016)}, Options{})
	eqInts(t, "pingpong", played(res.Channels[0]), cat(seq(0, 7), []int{6, 5, 6, 7, 6, 5, 6, 7}))
}

func TestNoteOffEndsVoice(t *testing.T) {
	f := rampFile(t, 100, doc(`{"id":"r","start":0,"end":100}`, "1", ""))
	res := render(t, f, []Note{note(0, 0.005)}, Options{})
	eqInts(t, "note-off", played(res.Channels[0]), seq(0, 4))
}

func TestOneShotIgnoresNoteOff(t *testing.T) {
	f := rampFile(t, 100, doc(`{"id":"r","start":0,"end":30,"oneShot":true}`, "1", ""))
	res := render(t, f, []Note{note(0, 0.005)}, Options{})
	eqInts(t, "one-shot", played(res.Channels[0]), seq(0, 29))
}

func TestVoiceLimit(t *testing.T) {
	region := `{"id":"r","start":0,"end":20,"oneShot":true}`
	f := rampFile(t, 100, doc(region, "1", ""))
	res := render(t, f, []Note{note(0, 0), note(0.005, 0)}, Options{})
	// The second note cuts the first.
	eqInts(t, "maxVoices 1", played(res.Channels[0]), cat(seq(0, 4), seq(0, 19)))

	f = rampFile(t, 100, doc(region, "0", ""))
	res = render(t, f, []Note{note(0, 0), note(0.005, 0)}, Options{})
	got := played(res.Channels[0])
	// With no limit both voices sound: frame values add (i+1)+(i-5+1).
	if len(got) != 25 || got[10] != (11+6)-1 {
		t.Fatalf("maxVoices 0: %v", got)
	}
}

func TestUnmappedKeyIsSilentButCounted(t *testing.T) {
	f := rampFile(t, 100, `{"regions":[{"id":"r","start":0,"end":10,"oneShot":true}],
		"instruments":[{"id":"i","keymap":[{"keys":[60,60],"region":"r"}]}]}`)
	res := render(t, f, []Note{{Key: 10, Start: 0}, note(0.02, 0)}, Options{TraceRate: 1000})
	if len(res.Trace.Voices) != 1 || res.Trace.Voices[0].NoteIndex != 2 {
		t.Fatalf("voices: %+v", res.Trace.Voices)
	}
	if p := played(res.Channels[0]); p[0] != -1 || p[20] != 0 {
		t.Fatalf("output: %v", p)
	}
}

func TestPitchRatio(t *testing.T) {
	f := rampFile(t, 1000, doc(`{"id":"r","start":0,"end":1000,"oneShot":true}`, "1", ""))
	res := render(t, f, []Note{{Key: 72, Start: 0}}, Options{})
	// An octave up plays every second frame.
	if p := played(res.Channels[0]); len(p) != 500 || p[3] != 6 {
		t.Fatalf("octave up: len %d, %v", len(p), p[:5])
	}
	f = rampFile(t, 1000, doc(`{"id":"r","start":0,"end":1000,"oneShot":true,"pitched":false}`, "1", ""))
	res = render(t, f, []Note{{Key: 72, Start: 0}}, Options{})
	if p := played(res.Channels[0]); len(p) != 1000 {
		t.Fatalf("unpitched: len %d", len(p))
	}
	f = rampFile(t, 1000, doc(`{"id":"r","start":0,"end":1000,"oneShot":true,"root":{"hz":440}}`, "1", ""))
	res = render(t, f, []Note{{Key: 69, Start: 0}}, Options{SampleRate: 500, TraceRate: 10})
	// Output at half the source rate steps two source frames per sample.
	if p := len(res.Channels[0]); p != 500 || res.Trace.Voices[0].Ratio != 1 {
		t.Fatalf("resampled: len %d ratio %v", p, res.Trace.Voices[0].Ratio)
	}
}

const envMods = `,"modulators":[{"id":"env","type":"points","target":"volume","amount":1,
	"points":[{"time":{"seconds":0},"value":0},{"time":{"seconds":0.1},"value":1},{"time":{"seconds":0.3},"value":0.5},{"time":{"seconds":0.5},"value":0}],
	"sustain":2}]`

func TestPointEnvelope(t *testing.T) {
	f := rampFile(t, 2000, doc(`{"id":"r","start":0,"end":2000}`, "1", envMods))
	res := render(t, f, []Note{note(0, 1)}, Options{TraceRate: 100})
	v := res.Trace.Voices[0]
	at := func(sec float64) float64 { return v.Points[int(math.Round(sec*100))].Volume }
	checks := map[float64]float64{0: 0, 0.05: 0.5, 0.1: 1, 0.2: 0.75, 0.3: 0.5, 0.9: 0.5, 1.1: 0.25}
	for sec, want := range checks {
		if got := at(sec); math.Abs(got-want) > 1e-9 {
			t.Errorf("volume at %vs: got %v, want %v", sec, got, want)
		}
	}
	// The envelope finishes at zero 0.2 s after note-off, which ends the voice.
	if n := len(res.Channels[0]); n != 1200 {
		t.Errorf("voice length %d samples, want 1200", n)
	}
}

func TestPointEnvelopeLoops(t *testing.T) {
	mods := `,"modulators":[{"id":"env","type":"points","target":"pan","amount":1,
	"points":[{"time":{"beats":[0,1]},"value":0},{"time":{"beats":[1,1]},"value":1},{"time":{"beats":[2,1]},"value":-1},{"time":{"beats":[3,1]},"value":0}],
	"sustain":[1,2],"loop":[2,3]}]`
	f := rampFile(t, 20000, doc(`{"id":"r","start":0,"end":20000}`, `{"fadeout":{"seconds":10}}`, mods))
	// 60 BPM: one beat is one second. The note is released at 4.5 s.
	res := render(t, f, []Note{note(0, 4.5)}, Options{Tempo: 60, TraceRate: 4, MaxTail: 3})
	v := res.Trace.Voices[0]
	want := []float64{
		0, 0.25, 0.5, 0.75, // 0..1 s: rise
		1, 0.5, 0, -0.5, // 1..2 s: sustain loop 1..2
		1, 0.5, 0, -0.5, // 2..3 s
		1, 0.5, 0, -0.5, // 3..4 s
		1, 0.5, // released at 4.5 s, local time 1.5: continue to 2, then loop 2..3
		0, -0.5, -1, -0.75, -0.5, -0.25, -1, -0.75, -0.5, -0.25, -1,
	}
	for i, w := range want {
		if i >= len(v.Points) {
			t.Fatalf("trace too short: %d points", len(v.Points))
		}
		if got := v.Points[i].Pan; math.Abs(got-w) > 1e-9 {
			t.Errorf("pan at %vs: got %v, want %v", v.Points[i].T, got, w)
		}
	}
}

func TestOneShotRunsEnvelopeToEnd(t *testing.T) {
	f := rampFile(t, 2000, doc(`{"id":"r","start":0,"end":2000,"oneShot":true}`, "1", envMods))
	res := render(t, f, []Note{note(0, 2)}, Options{})
	// The sustain marker is ignored, so the envelope reaches zero at 0.5 s.
	if n := len(res.Channels[0]); n != 500 {
		t.Fatalf("one-shot with envelope: %d samples, want 500", n)
	}
}

func TestFadeout(t *testing.T) {
	f := rampFile(t, 2000, doc(`{"id":"r","start":0,"end":2000}`, `{"fadeout":{"seconds":0.1}}`, ""))
	res := render(t, f, []Note{note(0, 0.2)}, Options{TraceRate: 100})
	v := res.Trace.Voices[0]
	if got := v.Points[25].Volume; math.Abs(got-0.5) > 1e-9 {
		t.Fatalf("fadeout halfway: %v", got)
	}
	if n := len(res.Channels[0]); n != 300 {
		t.Fatalf("fadeout length %d, want 300", n)
	}
}

func TestLFOShapes(t *testing.T) {
	for _, c := range []struct {
		shape string
		x     float64
		want  float64
	}{
		{"sine", 0.25, 1}, {"triangle", 0.125, 0.5}, {"triangle", 0.5, 0}, {"triangle", 0.875, -0.5},
		{"square", 0.49, 1}, {"square", 0.5, -1}, {"rampUp", 0.75, 0.5}, {"rampDown", 0.75, -0.5},
		{"triangle", 1, 0}, {"rampUp", 1, 1},
	} {
		if got := shapeAt(c.shape, c.x); math.Abs(got-c.want) > 1e-12 {
			t.Errorf("%s(%v) = %v, want %v", c.shape, c.x, got, c.want)
		}
	}
}

func TestPitchLFO(t *testing.T) {
	mods := `,"seed":42,"modulators":[
	  {"id":"skip","type":"points","target":"volume","amount":0,"points":[{"time":{"seconds":0},"value":1}]},
	  {"id":"vib","type":"lfo","target":"pitch","amount":100,"shape":"random","rate":{"hz":10}},
	  {"id":"vib2","type":"lfo","target":"pitch","amount":100,"shape":"sine","rate":{"hz":10}},
	  {"id":"rnd","type":"random","target":"pan","amount":1,"out":[-1,1]}]`
	f := rampFile(t, 2000, doc(`{"id":"r","start":0,"end":2000}`, "1", mods))
	res := render(t, f, []Note{note(0, 0.35), note(0.5, 0.1)}, Options{TraceRate: 100})
	if len(res.Ignored) != 2 || !strings.Contains(res.Ignored[0].Path, "/modulators/2") || !strings.Contains(res.Ignored[1].Path, "/modulators/3") {
		t.Fatalf("ignored: %+v", res.Ignored)
	}
	for vi, v := range res.Trace.Voices {
		// The random LFO is modulator 1; its generator uses the note index.
		g := rng.New(42, uint32(vi+1), 1)
		for cycle := 0; cycle < 3; cycle++ {
			want := 100 * (2*g.Float() - 1)
			if vi == 1 && cycle > 0 {
				break
			}
			got := v.Points[cycle*10+5].Pitch
			if math.Abs(got-want) > 1e-9 {
				t.Errorf("voice %d cycle %d: pitch %v, want %v", vi, cycle, got, want)
			}
		}
	}
}

func TestOnceAndFreeLFO(t *testing.T) {
	mods := `,"modulators":[{"id":"l","type":"lfo","target":"pitch","amount":1,"shape":"rampUp","rate":{"hz":1},"trigger":"once","phase":0.5}]`
	f := rampFile(t, 5000, doc(`{"id":"r","start":0,"end":5000}`, "1", mods))
	res := render(t, f, []Note{note(0, 3)}, Options{TraceRate: 4})
	p := res.Trace.Voices[0].Points
	// Starts at phase 0.5 (value 0), wraps, and holds the value reached at the
	// end of its cycle, rampUp(0.5) = 0.
	for i, want := range []float64{0, 0.5, -1, -0.5, 0, 0, 0} {
		if math.Abs(p[i].Pitch-want) > 1e-9 {
			t.Errorf("once at %vs: %v, want %v", p[i].T, p[i].Pitch, want)
		}
	}
	mods = `,"modulators":[{"id":"l","type":"lfo","target":"pitch","amount":1,"shape":"rampUp","rate":{"hz":1},"trigger":"free"}]`
	f = rampFile(t, 5000, doc(`{"id":"r","start":0,"end":5000}`, "0", mods))
	res = render(t, f, []Note{note(0, 1), note(0.25, 1)}, Options{TraceRate: 4})
	// Both voices follow the transport, so the second starts mid-cycle.
	if a, b := res.Trace.Voices[0].Points[1].Pitch, res.Trace.Voices[1].Points[0].Pitch; a != b || a != -0.5 {
		t.Fatalf("free LFO: %v vs %v", a, b)
	}
}

func TestIgnoredFeatures(t *testing.T) {
	f := rampFile(t, 100, `{"regions":[{"id":"r","start":0,"end":100,"sustainLoop":{"start":0,"end":10}}],
		"instruments":[{"id":"i","keymap":[{"keys":[0,127],"region":"r"}],
		"tuning":{"referenceHz":432},"filter":{"mode":"lowpass","cutoff":{"hz":1000}}}]}`)
	res := render(t, f, []Note{note(0, 0.01)}, Options{})
	var paths []string
	for _, ig := range res.Ignored {
		paths = append(paths, ig.Path)
	}
	want := "/instruments/0/tuning /instruments/0/filter /regions/0/sustainLoop"
	if strings.Join(paths, " ") != want {
		t.Fatalf("ignored %v, want %s", paths, want)
	}
}
