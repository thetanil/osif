package render

import (
	"fmt"
	"math"
	"testing"
)

// holdEnv is a volume envelope that stays at 1 and has a release stage, so a
// voice keeps playing after note-off at full gain.
const holdEnv = `,"modulators":[{"id":"hold","type":"points","target":"volume","amount":1,
	"points":[{"time":{"seconds":0},"value":1},{"time":{"seconds":100},"value":1}],"sustain":0}]`

func TestTuning(t *testing.T) {
	f := rampFile(t, 100, `{"regions":[{"id":"r","start":0,"end":100,"oneShot":true}],
		"instruments":[{"id":"i","keymap":[{"keys":[0,127],"region":"r"}],
		"tuning":{"referenceHz":432,"frequencies":[{"key":61,"hz":275}]}}]}`)
	res := render(t, f, []Note{{Key: 69, Velocity: 1}, {Key: 81, Velocity: 1, Start: 0.2}, {Key: 61, Velocity: 1, Start: 0.4}}, Options{TraceRate: 100})
	for i, want := range []float64{432, 864, 275} {
		v := res.Trace.Voices[i]
		near(t, fmt.Sprintf("key %d", v.Key), v.KeyHz, want)
		near(t, fmt.Sprintf("key %d ratio", v.Key), v.Ratio, want/v.RootHz)
	}
}

func TestSustainLoop(t *testing.T) {
	// While held, the voice cycles in the sustain loop, frames 5 to 9. At
	// note-off it carries on forward from where it is, into the loop, frames
	// 12 to 14.
	f := rampFile(t, 100, doc(`{"id":"r","start":0,"end":20,
		"sustainLoop":{"start":5,"end":10},"loop":{"start":12,"end":15}}`, "1", holdEnv))
	res := render(t, f, []Note{note(0, 0.017)}, Options{MaxTail: 0.02})
	want := cat(seq(0, 9), seq(5, 9), seq(5, 6), seq(7, 14))
	for len(want) < len(res.Channels[0]) {
		want = append(want, seq(12, 14)...)
	}
	want = want[:len(res.Channels[0])] // cut off by MaxTail
	eqInts(t, "sustain loop", played(res.Channels[0]), want)

	// Without a loop it plays on to the region's end.
	f = rampFile(t, 100, doc(`{"id":"r","start":0,"end":20,"sustainLoop":{"start":5,"end":10}}`, "1", holdEnv))
	res = render(t, f, []Note{note(0, 0.012)}, Options{})
	eqInts(t, "to the end", played(res.Channels[0]), cat(seq(0, 9), seq(5, 6), seq(7, 19)))

	// Released while a ping-pong sustain loop runs backwards, it turns and
	// carries on forward.
	f = rampFile(t, 100, doc(`{"id":"r","start":0,"end":20,
		"sustainLoop":{"start":5,"end":10,"mode":"pingpong"}}`, "1", holdEnv))
	res = render(t, f, []Note{note(0, 0.012)}, Options{})
	eqInts(t, "ping-pong", played(res.Channels[0]), cat(seq(0, 9), seq(8, 7), seq(6, 19)))

	// The trace names both loops.
	res = render(t, f, []Note{note(0, 0.012)}, Options{TraceRate: 100})
	if l := res.Trace.Voices[0].SustainLoop; l == nil || *l != [2]int64{5, 10} {
		t.Fatalf("trace sustainLoop %v", l)
	}
}

// filtered renders a 480 Hz sine (or a constant level) through a filter and
// returns the largest output level over the last half of a 0.2 s note, as a
// fraction of the input level.
func filtered(t *testing.T, filter string, wave func(int) float64) float64 {
	t.Helper()
	f := waveFile(t, dcRate, doc(`{"id":"r","start":0,"end":48000}`, "1",
		`,"filter":`+filter), wave)
	res := declicked(t, f, []Note{note(0, 0.2)})
	peak := 0.0
	for _, v := range res.Channels[0][int(0.1*dcRate):int(0.2*dcRate)] {
		peak = math.Max(peak, math.Abs(v))
	}
	return peak / 0.5
}

func TestFilterModes(t *testing.T) {
	for _, c := range []struct {
		filter   string
		wave     func(int) float64
		min, max float64
	}{
		// Low-pass passes a constant level, and high-pass removes it.
		{`{"mode":"lowpass","cutoff":{"hz":1000}}`, full, 0.999, 1.001},
		{`{"mode":"lowpass","cutoff":{"hz":1000},"slope":24}`, full, 0.999, 1.001},
		{`{"mode":"highpass","cutoff":{"hz":1000}}`, full, 0, 0.001},
		{`{"mode":"highpass","cutoff":{"hz":1000},"slope":24}`, full, 0, 0.001},
		// An octave below its cutoff, a 12 dB low-pass cuts nothing much,
		// and three octaves above, it cuts about 36 dB.
		{`{"mode":"lowpass","cutoff":{"hz":960}}`, sine, 0.9, 1.05},
		{`{"mode":"lowpass","cutoff":{"hz":60}}`, sine, 0.01, 0.02},
		// 24 dB cuts about twice as much.
		{`{"mode":"lowpass","cutoff":{"hz":60},"slope":24}`, sine, 0.0001, 0.0005},
		// Resonance lifts the level at the cutoff, to the Q of MaxFilterQ.
		{`{"mode":"lowpass","cutoff":{"hz":480},"resonance":1}`, sine, 7.9, 8.1},
		// Band-pass has unity gain at its centre, and notch removes it.
		{`{"mode":"bandpass","cutoff":{"hz":480}}`, sine, 0.999, 1.001},
		{`{"mode":"bandpass","cutoff":{"hz":480},"slope":24,"resonance":0.5}`, sine, 0.999, 1.001},
		{`{"mode":"notch","cutoff":{"hz":480}}`, sine, 0, 0.001},
		{`{"mode":"off"}`, sine, 0.999, 1.001},
	} {
		if got := filtered(t, c.filter, c.wave); got < c.min || got > c.max {
			t.Errorf("%s: level %v, want %v to %v", c.filter, got, c.min, c.max)
		}
	}
}

func TestFilterModulation(t *testing.T) {
	mods := `,"filter":{"mode":"lowpass","cutoff":{"hz":1000},"resonance":0.2},"modulators":[
		{"id":"c","type":"ahd","target":"cutoff","amount":1200,"attack":{"seconds":0.1},"hold":{"seconds":0},"decay":{"seconds":0.1}},
		{"id":"q","type":"tracking","target":"resonance","amount":1,"source":"velocity","in":[0,1],"out":[0,1]}]`
	f := rampFile(t, 2000, doc(`{"id":"r","start":0,"end":2000}`, "1", mods))
	res := render(t, f, []Note{{Key: 60, Velocity: 0.5, Duration: 0.5}}, Options{TraceRate: 100})
	v := res.Trace.Voices[0]
	for sec, want := range map[float64]float64{0: 1000, 0.05: 1000 * math.Sqrt2, 0.1: 2000, 0.2: 1000} {
		near(t, fmt.Sprintf("cutoff at %v", sec), *traceAt(v, sec).Cutoff, want)
	}
	// 0.2 plus half of 1, the tracked velocity.
	near(t, "resonance", *traceAt(v, 0.1).Resonance, 0.7)

	// Without a filter, the trace has no cutoff.
	f = rampFile(t, 2000, doc(`{"id":"r","start":0,"end":2000}`, "1", ""))
	res = render(t, f, []Note{note(0, 0.1)}, Options{TraceRate: 100})
	if p := res.Trace.Voices[0].Points[0]; p.Cutoff != nil || p.Resonance != nil {
		t.Fatalf("cutoff %v, resonance %v without a filter", p.Cutoff, p.Resonance)
	}
}

func TestVolumeLFO(t *testing.T) {
	// On volume an LFO is unipolar: a square at depth 0.5 moves the volume
	// between 1 and 0.5.
	mods := `,"modulators":[{"id":"l","type":"lfo","target":"volume","amount":0.5,"shape":"square","rate":{"hz":10}}]`
	f := rampFile(t, 2000, doc(`{"id":"r","start":0,"end":2000}`, "1", mods))
	res := render(t, f, []Note{note(0, 0.5)}, Options{TraceRate: 100})
	v := res.Trace.Voices[0]
	near(t, "high", traceAt(v, 0.02).Volume, 1)
	near(t, "low", traceAt(v, 0.07).Volume, 0.5)
}

func TestComplexModulators(t *testing.T) {
	// mod.amount: velocity scales the depth of a vibrato.
	mods := `,"modulators":[
		{"id":"vib","type":"lfo","target":"pitch","amount":100,"shape":"sine","rate":{"hz":10}},
		{"id":"depth","type":"tracking","target":"mod.amount","of":"vib","amount":1,"source":"velocity","in":[0,1],"out":[0,1]}]`
	f := rampFile(t, 2000, doc(`{"id":"r","start":0,"end":2000}`, "1", mods))
	res := render(t, f, []Note{{Key: 60, Velocity: 0.25, Duration: 0.5}}, Options{TraceRate: 400})
	near(t, "vibrato depth", res.Trace.Voices[0].Points[10].Pitch, 25) // t = 0.025, the sine's peak

	// mod.rate: a key-tracked rate factor of 2 runs an attack in half the
	// time, and an LFO on mod.rate speeds it while it is high.
	mods = `,"modulators":[
		{"id":"env","type":"ahd","target":"pitch","amount":100,"attack":{"seconds":1},"hold":{"seconds":1},"decay":{"seconds":0}},
		{"id":"fast","type":"tracking","target":"mod.rate","of":"env","amount":2,"source":"note","in":[0,127],"out":[1,1]}]`
	f = rampFile(t, 2000, doc(`{"id":"r","start":0,"end":2000}`, "1", mods))
	res = render(t, f, []Note{note(0, 0.6)}, Options{TraceRate: 100})
	v := res.Trace.Voices[0]
	near(t, "rate x2 at 0.25 s", traceAt(v, 0.25).Pitch, 50)
	near(t, "rate x2 at 0.5 s", traceAt(v, 0.5).Pitch, 100)

	// The rate factor at v = 0 is 1, so a ramp on mod.rate from 0 to 1 at
	// amount 3 gives a local time of t + t², and the attack reaches 0.75 at
	// 0.5 s.
	mods = `,"modulators":[
		{"id":"env","type":"ahd","target":"pitch","amount":100,"attack":{"seconds":1},"hold":{"seconds":1},"decay":{"seconds":0}},
		{"id":"ramp","type":"points","target":"mod.rate","of":"env","amount":3,
		 "points":[{"time":{"seconds":0},"value":0},{"time":{"seconds":1},"value":1}]}]`
	f = rampFile(t, 2000, doc(`{"id":"r","start":0,"end":2000}`, "1", mods))
	res = render(t, f, []Note{note(0, 0.6)}, Options{TraceRate: 100, SampleRate: 48000})
	if got := traceAt(res.Trace.Voices[0], 0.5).Pitch; math.Abs(got-75) > 0.01 {
		t.Errorf("ramped rate at 0.5 s: %v, want 75", got)
	}
}
