package render

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"

	"github.com/thetanil/osif/v2/osif"
	"github.com/thetanil/osif/v2/osifmeta"
)

const dcRate = 48000

// waveFile returns a mono file at 48 kHz whose frames come from wave.
func waveFile(t *testing.T, frames int, doc string, wave func(i int) float64) *osif.File {
	t.Helper()
	d := &osifmeta.Document{}
	if err := json.Unmarshal([]byte(doc), d); err != nil {
		t.Fatal(err)
	}
	d.Format, d.Version = "OSIF", osifmeta.DraftVersion
	d.Audio = osifmeta.Audio{SampleRate: dcRate, Channels: 1, BitsPerSample: 16, Frames: int64(frames)}
	if err := osifmeta.Validate(d); err != nil {
		t.Fatal(err)
	}
	s := make([]int32, frames)
	for i := range s {
		s[i] = int32(math.Round(wave(i) * 16384))
	}
	return &osif.File{Info: osifmeta.Info{Doc: d, Audio: d.Audio}, Samples: [][]int32{s}}
}

func full(int) float64 { return 1 }

// sine is 480 Hz, 100 frames a cycle, at its steepest at every cycle start.
func sine(i int) float64 { return math.Sin(2 * math.Pi * float64(i) / 100) }

func declicked(t *testing.T, f *osif.File, notes []Note) *Result {
	t.Helper()
	res, err := Render(f, f.Doc.Instruments[0].ID, notes, Options{TraceRate: 100})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// maxStep is the largest change between two output samples of the left
// channel, as a fraction of the file's full level of 0.5.
func maxStep(ch []float64) float64 {
	m, prev := 0.0, 0.0
	for _, v := range ch {
		m = math.Max(m, math.Abs(v-prev))
		prev = v
	}
	return m / 0.5
}

// A file of constant full level shows every gain the renderer applies. The
// steepest a full step in gain can become through the two filters is 1/e of
// full level per time constant.
var dcSlew = 1 / (math.E * GainTimeConstant * dcRate)

func checkSlew(t *testing.T, name string, res *Result) {
	t.Helper()
	if got := maxStep(res.Channels[0]); got > dcSlew*1.001 {
		t.Errorf("%s: gain moved %.4f in one sample, want at most %.4f", name, got, dcSlew)
	}
	if n := len(res.Channels[0]); math.Abs(res.Channels[0][n-1]) > 0.5*dcSlew*1.001 {
		t.Errorf("%s: last sample %v, want silence", name, res.Channels[0][n-1])
	}
}

func TestDeclickStartAndNoteOff(t *testing.T) {
	// No fadeout and no release stage: the voice ends at note-off.
	f := waveFile(t, dcRate, doc(`{"id":"r","start":0,"end":48000}`, "1", ""), full)
	res := declicked(t, f, []Note{note(0, 0.1)})
	checkSlew(t, "note-off", res)
	// The sound fades within 20 time constants of note-off.
	if n, off := len(res.Channels[0]), int(0.1*dcRate); n <= off || n > off+int(20*GainTimeConstant*dcRate) {
		t.Errorf("note-off: %d samples, want a fade of under %v s after sample %d", n, 20*GainTimeConstant, off)
	}
	// The voice still ends at note-off as far as the controls go.
	v := res.Trace.Voices[0]
	if last := v.Points[len(v.Points)-1].T; last >= 0.1 {
		t.Errorf("trace runs to %v s, past note-off", last)
	}
}

func TestDeclickRegionEnd(t *testing.T) {
	for _, region := range []string{
		`{"id":"r","start":0,"end":4800,"oneShot":true}`,
		`{"id":"r","start":0,"end":4800,"oneShot":true,"reverse":true}`,
		`{"id":"r","start":0,"end":4800}`,
	} {
		f := waveFile(t, 4800, doc(region, "1", ""), full)
		checkSlew(t, region, declicked(t, f, []Note{note(0, 1)}))
	}
}

func TestDeclickEnvelopeJump(t *testing.T) {
	// A looped point envelope that jumps from 0 to 1 every 50 ms, and a pan
	// envelope that jumps from hard left to hard right.
	mods := `,"modulators":[
	 {"id":"v","type":"points","target":"volume","amount":1,"loop":[0,1],
	  "points":[{"time":{"seconds":0},"value":1},{"time":{"seconds":0.05},"value":0}]},
	 {"id":"p","type":"points","target":"pan","amount":1,"loop":[0,1],
	  "points":[{"time":{"seconds":0},"value":-1},{"time":{"seconds":0.03},"value":-1},{"time":{"seconds":0.031},"value":1}]}]`
	f := waveFile(t, dcRate, doc(`{"id":"r","start":0,"end":48000,"loop":{"start":0,"end":48000}}`, `{"fadeOut":{"seconds":0.001}}`, mods), full)
	res := declicked(t, f, []Note{note(0, 0.5)})
	checkSlew(t, "envelope jump", res)
	if got := maxStep(res.Channels[1]); got > dcSlew*1.001 {
		t.Errorf("right channel moved %.4f in one sample", got)
	}
}

func TestDeclickCut(t *testing.T) {
	f := waveFile(t, dcRate, doc(`{"id":"r","start":0,"end":48000,"oneShot":true}`, "1", ""), full)
	checkSlew(t, "cut", declicked(t, f, []Note{note(0, 0), note(0.1, 0)}))
}

func TestDeclickPingPong(t *testing.T) {
	// A ping-pong loop that turns where the sine is steepest. Reversing at
	// once would turn the slope round in one sample; the smoothed turn
	// changes it no faster than the sine's own curvature allows, give or
	// take the slowdown.
	f := waveFile(t, 4801, doc(`{"id":"r","start":0,"end":4801,"loop":{"start":0,"end":4801,"mode":"pingpong"}}`,
		`{"fadeOut":{"seconds":0.05}}`, ""), sine)
	curve := func(ch []float64, from, to int) float64 {
		m := 0.0
		for i := from + 1; i < to-1; i++ {
			m = math.Max(m, math.Abs(ch[i+1]-2*ch[i]+ch[i-1]))
		}
		return m
	}
	smooth := declicked(t, f, []Note{note(0, 0.5)}).Channels[0]
	hard := render(t, f, []Note{note(0, 0.5)}, Options{SampleRate: dcRate}).Channels[0]
	plain := curve(smooth, 200, 4600) // away from the turns
	if got := curve(smooth, 200, 20000); got > 2*plain {
		t.Errorf("smoothed turns bend the wave by %.4f, against %.4f between them", got, plain)
	}
	if got := curve(hard, 200, 20000); got < 4*plain {
		t.Errorf("without declicking the turns bend the wave by only %.4f, against %.4f; the test no longer shows the corner", got, plain)
	}
}

func TestDeclickLeavesControlsAlone(t *testing.T) {
	mods := `,"modulators":[{"id":"v","type":"points","target":"volume","amount":1,"loop":[0,1],
	  "points":[{"time":{"seconds":0},"value":1},{"time":{"seconds":0.05},"value":0}]}]`
	f := waveFile(t, 4800, doc(`{"id":"r","start":0,"end":4800,"loop":{"start":100,"end":4700,"mode":"pingpong"}}`, "1", mods), sine)
	notes := []Note{note(0, 0.3), note(0.2, 0.3)}
	a := declicked(t, f, notes)
	b, err := Render(f, "i", notes, Options{TraceRate: 100, NoDeclick: true})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a.Trace, b.Trace) {
		t.Error("declicking changed the trace")
	}
}

func TestClickScore(t *testing.T) {
	steep := waveFile(t, 4801, doc(`{"id":"r","start":0,"end":4801,"loop":{"start":0,"end":4801,"mode":"pingpong"}}`,
		`{"fadeOut":{"seconds":0.05}}`, ""), sine)
	held := waveFile(t, 4800, doc(`{"id":"r","start":0,"end":4800,"loop":{"start":0,"end":4800}}`, "1", ""), sine)
	gateMods := `,"modulators":[{"id":"v","type":"points","target":"volume","amount":1,"loop":[0,1],
	  "points":[{"time":{"seconds":0},"value":1},{"time":{"seconds":0.1},"value":0.2}]}]`
	gate := waveFile(t, 4800, doc(`{"id":"r","start":0,"end":4800,"loop":{"start":0,"end":4800}}`, `{"fadeOut":{"seconds":0.05}}`, gateMods), sine)
	for _, c := range []struct {
		name  string
		f     *osif.File
		notes []Note
	}{
		{"ping-pong turn", steep, []Note{note(0, 0.5)}},
		{"note-off with no fadeout", held, []Note{note(0, 0.2025)}},
		{"envelope jump", gate, []Note{note(0, 0.5)}},
	} {
		hard, err := Render(c.f, "i", c.notes, Options{NoDeclick: true})
		if err != nil {
			t.Fatal(err)
		}
		if s, at := ClickScore(hard.Channels, dcRate); s < 3*ClickThreshold {
			t.Errorf("%s without declicking: score %.1f at %.3f s, want a click", c.name, s, at)
		}
		soft := declicked(t, c.f, c.notes)
		if s, at := ClickScore(soft.Channels, dcRate); s > ClickThreshold {
			t.Errorf("%s declicked: score %.1f at %.3f s, want no click", c.name, s, at)
		}
	}
}
