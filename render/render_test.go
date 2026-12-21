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

// render renders with no declicking, so tests can read back the frames that
// play and their gains exactly. Tests of the declicking call Render.
func render(t *testing.T, f *osif.File, notes []Note, opt Options) *Result {
	t.Helper()
	opt.NoDeclick = true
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
	// The second note cuts the first, which fades out over CutFade (5 samples
	// at 1000 Hz) while the second plays from its start.
	got := res.Channels[0]
	if len(got) != 25 {
		t.Fatalf("maxVoices 1: got %d samples, want 25", len(got))
	}
	for i := range got {
		want := 0.0
		if i < 5 {
			want = float64(i + 1)
		} else {
			want = float64(i - 4) // the second voice
			if k := i - 5; k < 5 {
				want += float64(i+1) * (1 - float64(k)/5) // the first, fading
			}
		}
		if g := got[i] * 32768; math.Abs(g-want) > 1e-6 {
			t.Fatalf("maxVoices 1: sample %d: got %v, want %v", i, g, want)
		}
	}

	f = rampFile(t, 100, doc(region, "0", ""))
	res = render(t, f, []Note{note(0, 0), note(0.005, 0)}, Options{})
	got2 := played(res.Channels[0])
	// With no limit both voices sound: frame values add (i+1)+(i-5+1).
	if len(got2) != 25 || got2[10] != (11+6)-1 {
		t.Fatalf("maxVoices 0: %v", got2)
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
	res := render(t, f, []Note{{Key: 72, Velocity: 1, Start: 0}}, Options{})
	// An octave up plays every second frame.
	if p := played(res.Channels[0]); len(p) != 500 || p[3] != 6 {
		t.Fatalf("octave up: len %d, %v", len(p), p[:5])
	}
	f = rampFile(t, 1000, doc(`{"id":"r","start":0,"end":1000,"oneShot":true,"pitched":false}`, "1", ""))
	res = render(t, f, []Note{{Key: 72, Velocity: 1, Start: 0}}, Options{})
	if p := played(res.Channels[0]); len(p) != 1000 {
		t.Fatalf("unpitched: len %d", len(p))
	}
	f = rampFile(t, 1000, doc(`{"id":"r","start":0,"end":1000,"oneShot":true,"root":{"hz":440}}`, "1", ""))
	res = render(t, f, []Note{{Key: 69, Velocity: 1, Start: 0}}, Options{SampleRate: 500, TraceRate: 10})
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

// traceAt returns the control values of voice v at sec, for a 100 Hz trace.
func traceAt(v *VoiceTrace, sec float64) TracePt { return v.Points[int(math.Round(sec*100))] }

func near(t *testing.T, name string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-9 {
		t.Errorf("%s: got %v, want %v", name, got, want)
	}
}

func TestRegionPan(t *testing.T) {
	f := rampFile(t, 100, `{"regions":[{"id":"r","start":0,"end":100,"oneShot":true,"pan":0.5}],
		"instruments":[{"id":"i","pan":-0.25,"keymap":[{"keys":[0,127],"region":"r"}]}]}`)
	res := render(t, f, []Note{note(0, 0)}, Options{TraceRate: 100})
	// Region pan adds to the instrument's pan: -0.25 + 0.5 = 0.25.
	near(t, "pan", res.Trace.Voices[0].Points[0].Pan, 0.25)
	near(t, "left", res.Channels[0][10], 11.0/32768*0.75)
	near(t, "right", res.Channels[1][10], 11.0/32768)

	// The sum is clamped to -1..+1.
	f = rampFile(t, 100, `{"regions":[{"id":"r","start":0,"end":100,"oneShot":true,"pan":0.5}],
		"instruments":[{"id":"i","pan":0.8,"keymap":[{"keys":[0,127],"region":"r"}]}]}`)
	res = render(t, f, []Note{note(0, 0)}, Options{TraceRate: 100})
	near(t, "clamped pan", res.Trace.Voices[0].Points[0].Pan, 1)
	near(t, "clamped left", res.Channels[0][10], 0)
}

func TestVelocityScaling(t *testing.T) {
	for _, c := range []struct {
		voice string
		want  float64
	}{
		{`{}`, 0.5}, // default velocityAmount is 1: volume follows velocity
		{`{"velocityAmount":1}`, 0.5},
		{`{"velocityAmount":0.5}`, 0.75},
		{`{"velocityAmount":0}`, 1},
	} {
		f := rampFile(t, 100, doc(`{"id":"r","start":0,"end":100,"oneShot":true,"gain":0.5}`, c.voice, ""))
		res := render(t, f, []Note{{Key: 60, Velocity: 0.5}}, Options{TraceRate: 100})
		// Region gain 0.5 times the velocity factor.
		near(t, c.voice, res.Trace.Voices[0].Points[0].Volume, 0.5*c.want)
		near(t, c.voice+" output", res.Channels[0][10], 11.0/32768*0.5*c.want)
	}
}

const ahdMods = `,"modulators":[{"id":"env","type":"ahd","target":"volume","amount":1,
	"attack":{"seconds":0.1},"hold":{"seconds":0.2},"decay":{"seconds":0.2}}]`

func TestAHD(t *testing.T) {
	f := rampFile(t, 2000, doc(`{"id":"r","start":0,"end":2000}`, "1", ahdMods))
	res := render(t, f, []Note{note(0, 1)}, Options{TraceRate: 100})
	if len(res.Ignored) != 0 {
		t.Fatalf("ignored: %+v", res.Ignored)
	}
	v := res.Trace.Voices[0]
	for sec, want := range map[float64]float64{0: 0, 0.05: 0.5, 0.1: 1, 0.2: 1, 0.3: 1, 0.4: 0.5} {
		near(t, fmt.Sprintf("ahd at %v", sec), traceAt(v, sec).Volume, want)
	}
	// The voice ends when the envelope finishes at zero.
	if n := len(res.Channels[0]); n != 500 {
		t.Fatalf("ahd length %d, want 500", n)
	}
	// An ahd has no release stage, so with no fadeout note-off ends the voice.
	res = render(t, f, []Note{note(0, 0.2)}, Options{})
	if n := len(res.Channels[0]); n != 200 {
		t.Fatalf("ahd note-off length %d, want 200", n)
	}
	// On a one-shot region it runs to its end.
	f = rampFile(t, 2000, doc(`{"id":"r","start":0,"end":2000,"oneShot":true}`, "1", ahdMods))
	res = render(t, f, []Note{note(0, 0.01)}, Options{})
	if n := len(res.Channels[0]); n != 500 {
		t.Fatalf("ahd one-shot length %d, want 500", n)
	}
}

const adsrMods = `,"modulators":[{"id":"env","type":"adsr","target":"volume","amount":1,
	"attack":{"seconds":0.1},"decay":{"seconds":0.1},"sustain":0.5,"release":{"seconds":0.2}}]`

func TestADSR(t *testing.T) {
	f := rampFile(t, 2000, doc(`{"id":"r","start":0,"end":2000}`, "1", adsrMods))
	res := render(t, f, []Note{note(0, 0.5)}, Options{TraceRate: 100})
	if len(res.Ignored) != 0 {
		t.Fatalf("ignored: %+v", res.Ignored)
	}
	v := res.Trace.Voices[0]
	for sec, want := range map[float64]float64{0: 0, 0.05: 0.5, 0.1: 1, 0.15: 0.75, 0.2: 0.5, 0.45: 0.5, 0.6: 0.25} {
		near(t, fmt.Sprintf("adsr at %v", sec), traceAt(v, sec).Volume, want)
	}
	if n := len(res.Channels[0]); n != 700 {
		t.Fatalf("adsr length %d, want 700", n)
	}

	// Released during the attack, it falls from its current value.
	res = render(t, f, []Note{note(0, 0.05)}, Options{TraceRate: 100})
	near(t, "early release", traceAt(res.Trace.Voices[0], 0.15).Volume, 0.25)
	if n := len(res.Channels[0]); n != 250 {
		t.Fatalf("early release length %d, want 250", n)
	}

	// On a one-shot region it holds at its sustain level to the region's end.
	f = rampFile(t, 1000, doc(`{"id":"r","start":0,"end":1000,"oneShot":true}`, "1", adsrMods))
	res = render(t, f, []Note{note(0, 0.05)}, Options{TraceRate: 100})
	near(t, "one-shot sustain", traceAt(res.Trace.Voices[0], 0.9).Volume, 0.5)
	if n := len(res.Channels[0]); n != 1000 {
		t.Fatalf("one-shot adsr length %d, want 1000", n)
	}
}

func TestEnvelopeOnPan(t *testing.T) {
	mods := `,"modulators":[{"id":"p","type":"adsr","target":"pan","amount":-0.5,
		"attack":{"seconds":0.1},"decay":{"seconds":0},"sustain":1,"release":{"seconds":0}},
		{"id":"x","type":"ahd","target":"pitch","amount":100,
		"attack":{"seconds":0},"hold":{"seconds":0},"decay":{"seconds":1}}]`
	f := rampFile(t, 2000, `{"regions":[{"id":"r","start":0,"end":2000,"pan":0.2}],
		"instruments":[{"id":"i","keymap":[{"keys":[0,127],"region":"r"}],"voice":{"fadeout":{"seconds":0.1}}`+mods+`}]}`)
	res := render(t, f, []Note{note(0, 0.5)}, Options{TraceRate: 100})
	// Envelopes on pitch are above the core.
	if len(res.Ignored) != 1 || res.Ignored[0].Path != "/instruments/0/modulators/1" {
		t.Fatalf("ignored: %+v", res.Ignored)
	}
	v := res.Trace.Voices[0]
	near(t, "pan at 0", traceAt(v, 0).Pan, 0.2)
	near(t, "pan at 0.05", traceAt(v, 0.05).Pan, -0.05)
	near(t, "pan at 0.3", traceAt(v, 0.3).Pan, -0.3)
	near(t, "pan after release", traceAt(v, 0.55).Pan, 0.2)
	near(t, "pitch", traceAt(v, 0.3).Pitch, 0)
}
