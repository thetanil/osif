package render

import (
	"math"

	"github.com/thetanil/osif/v2/osifmeta"
	"github.com/thetanil/osif/v2/rng"
)

// modulator evaluates one modulator of one voice. Every value is a pure
// function of the time since note-on and the time of note-off, so the same
// notes give the same values at any output sample rate.
type modulator interface {
	// value returns v at t seconds after note-on, in the target's range.
	value(t float64) float64
	// release tells the modulator the note was released at t.
	release(t float64)
	// finished reports whether an envelope has passed its last point at t.
	// Modulators that are not envelopes never finish.
	finished(t float64) bool
	// hasRelease reports whether note-off changes the modulator's course.
	hasRelease() bool
}

// pointsEnv is a modulator of type points (section 9.3).
type pointsEnv struct {
	times, values []float64
	// Markers, as point indices; -1 when absent.
	sus, susLoopA, susLoopB, loopA, loopB int
	released                              bool
	relT, relLT                           float64
}

func newPointsEnv(m *osifmeta.Modulator, bpm float64, oneShot bool) *pointsEnv {
	e := &pointsEnv{sus: -1, susLoopA: -1, susLoopB: -1, loopA: -1, loopB: -1}
	for _, p := range m.Points {
		e.times = append(e.times, p.Time.SecondsAt(bpm))
		e.values = append(e.values, p.Value)
	}
	// A one-shot region runs point envelopes to their end (section 5), so
	// sustain markers do not apply.
	if s := m.Sustain; s != nil && !oneShot {
		switch {
		case s.Pair != nil && s.Pair[0] == s.Pair[1]:
			e.sus = s.Pair[0]
		case s.Pair != nil:
			e.susLoopA, e.susLoopB = s.Pair[0], s.Pair[1]
		case s.Index != nil:
			e.sus = *s.Index
		}
	}
	if m.Loop != nil {
		e.loopA, e.loopB = m.Loop[0], m.Loop[1]
	}
	return e
}

func wrap(raw, a, b float64) float64 {
	return a + math.Mod(raw-a, b-a)
}

// localTime maps time since note-on to a position on the envelope's own time
// axis, applying sustain and loop markers.
func (e *pointsEnv) localTime(t float64) float64 {
	if e.released && t >= e.relT {
		raw := e.relLT + (t - e.relT)
		if e.loopA >= 0 && raw >= e.times[e.loopB] {
			return wrap(raw, e.times[e.loopA], e.times[e.loopB])
		}
		return raw
	}
	// Held: the marker whose end is reached first takes effect.
	inf := math.Inf(1)
	tSus, tSusLoop, tLoop := inf, inf, inf
	if e.sus >= 0 {
		tSus = e.times[e.sus]
	}
	if e.susLoopA >= 0 {
		tSusLoop = e.times[e.susLoopB]
	}
	if e.loopA >= 0 {
		tLoop = e.times[e.loopB]
	}
	switch first := math.Min(tSus, math.Min(tSusLoop, tLoop)); {
	case t < first:
		return t
	case first == tSus:
		return tSus
	case first == tSusLoop:
		return wrap(t, e.times[e.susLoopA], tSusLoop)
	default:
		return wrap(t, e.times[e.loopA], tLoop)
	}
}

// timeEps absorbs rounding in envelope time, so an envelope reaches its last
// point on the sample where it is due.
const timeEps = 1e-9

func (e *pointsEnv) value(t float64) float64 {
	lt := e.localTime(t)
	n := len(e.times)
	if lt >= e.times[n-1]-timeEps {
		return e.values[n-1]
	}
	for i := 1; i < n; i++ {
		if lt < e.times[i] {
			t0, t1 := e.times[i-1], e.times[i]
			v0, v1 := e.values[i-1], e.values[i]
			return v0 + (v1-v0)*(lt-t0)/(t1-t0)
		}
	}
	return e.values[n-1]
}

func (e *pointsEnv) release(t float64) {
	if e.released {
		return
	}
	e.relLT = e.localTime(t)
	e.relT = t
	e.released = true
}

func (e *pointsEnv) finished(t float64) bool {
	if e.loopA >= 0 {
		return false
	}
	if !e.released && (e.sus >= 0 || e.susLoopA >= 0) {
		return false
	}
	return e.localTime(t) >= e.times[len(e.times)-1]-timeEps
}

// A point envelope has a release stage when it has a sustain marker: the
// points after it are played after note-off.
func (e *pointsEnv) hasRelease() bool { return e.sus >= 0 || e.susLoopA >= 0 }

// lfo is a modulator of type lfo (section 9.5).
type lfo struct {
	shape, trigger string
	phase, hz      float64
	fadeIn         float64
	unipolar       bool
	// transport is the host transport time at note-on, for free LFOs.
	transport float64
	// A random shape draws one value per cycle, in order (section 9.7).
	// randVal is the value of cycle randCycle; randCycle is -1 before the
	// first draw.
	gen       *rng.Gen
	randCycle int64
	randVal   float64
}

// maxRandomSkip is the most cycles a random LFO draws values for in one step.
// A rate far above the output sample rate passes many cycles between two
// samples, and drawing a value for each would let a file stall the renderer.
// Past this the LFO jumps ahead, so its values no longer match section 9.7,
// at rates where no two samples share a cycle anyway.
const maxRandomSkip = 1 << 12

func newLFO(m *osifmeta.Modulator, bpm float64, unipolar bool, transport float64, seed, noteIndex, modIndex uint32) *lfo {
	l := &lfo{
		shape:     m.Shape,
		trigger:   m.Trigger,
		phase:     m.Phase - math.Floor(m.Phase),
		hz:        m.Rate.HzAt(bpm),
		unipolar:  unipolar,
		transport: transport,
		randCycle: -1,
	}
	if l.trigger == "" {
		l.trigger = "retrigger"
	}
	if m.FadeIn != nil {
		l.fadeIn = m.FadeIn.SecondsAt(bpm)
	}
	if l.shape == "random" {
		if l.trigger == "free" {
			noteIndex = 0
		}
		l.gen = rng.New(seed, noteIndex, modIndex)
	}
	return l
}

// randomAt returns the random value held for cycle k, counted from 0. Cycles
// are asked for in order, as time only moves forward: an earlier cycle than
// the last one asked for gets that last value.
func (l *lfo) randomAt(k int64) float64 {
	steps := min(k-l.randCycle, maxRandomSkip)
	for ; steps > 0; steps-- {
		l.randVal = 2*l.gen.Float() - 1
	}
	l.randCycle = max(l.randCycle, k)
	return l.randVal
}

// cycleIndex is the whole number of cycles in cycles, held to a range that
// converts to an integer.
func cycleIndex(cycles float64) int64 {
	const limit = 1 << 62
	if !(cycles > 0) { // also NaN
		return 0
	}
	return int64(math.Floor(math.Min(cycles, limit)))
}

// shapeAt returns the bipolar value at phase x in [0, 1]. x = 1 gives the
// value approached at the end of a cycle.
func shapeAt(shape string, x float64) float64 {
	switch shape {
	case "sine":
		return math.Sin(2 * math.Pi * x)
	case "triangle":
		switch {
		case x < 0.25:
			return 4 * x
		case x < 0.75:
			return 2 - 4*x
		default:
			return 4*x - 4
		}
	case "square":
		if x < 0.5 {
			return 1
		}
		return -1
	case "rampUp":
		return 2*x - 1
	case "rampDown":
		return 1 - 2*x
	}
	return 0
}

func (l *lfo) value(t float64) float64 {
	var cycles float64 // cycles elapsed since the LFO's own time zero
	if l.trigger == "free" {
		cycles = (l.transport + t) * l.hz
	} else {
		cycles = t * l.hz
	}
	var b float64
	switch {
	case l.trigger == "once" && cycles >= 1:
		if l.shape == "random" {
			b = l.randomAt(0)
		} else {
			x := l.phase
			if x == 0 {
				x = 1
			}
			b = shapeAt(l.shape, x)
		}
	case l.shape == "random":
		// A new value at the start of every cycle; the first at time zero.
		b = l.randomAt(cycleIndex(cycles))
	default:
		x := l.phase + cycles
		b = shapeAt(l.shape, x-math.Floor(x))
	}
	v := b
	if l.unipolar {
		v = (b + 1) / 2
	}
	if l.fadeIn > 0 && t < l.fadeIn {
		v *= t / l.fadeIn
	}
	return v
}

func (l *lfo) release(float64)       {}
func (l *lfo) finished(float64) bool { return false }
func (l *lfo) hasRelease() bool      { return false }

// ahdEnv is a modulator of type ahd (section 9.4). Note-off has no effect.
type ahdEnv struct {
	attack, hold, decay float64
}

func newAHD(m *osifmeta.Modulator, bpm float64) *ahdEnv {
	return &ahdEnv{attack: m.Attack.SecondsAt(bpm), hold: m.Hold.SecondsAt(bpm), decay: m.Decay.SecondsAt(bpm)}
}

func (e *ahdEnv) value(t float64) float64 {
	switch {
	case t < e.attack:
		return t / e.attack
	case t < e.attack+e.hold:
		return 1
	case t < e.attack+e.hold+e.decay-timeEps:
		return 1 - (t-e.attack-e.hold)/e.decay
	}
	return 0
}

func (e *ahdEnv) release(float64) {}
func (e *ahdEnv) finished(t float64) bool {
	return t >= e.attack+e.hold+e.decay-timeEps
}
func (e *ahdEnv) hasRelease() bool { return false }

// adsrEnv is a modulator of type adsr (section 9.4). At note-off it falls
// from its current value, whatever the stage, to 0 over the release time.
type adsrEnv struct {
	attack, decay, sustain, rel float64
	// oneShot regions never release, so the envelope holds at its sustain
	// level (section 5).
	oneShot  bool
	released bool
	relT     float64
	relLevel float64
}

func newADSR(m *osifmeta.Modulator, bpm float64, oneShot bool) *adsrEnv {
	return &adsrEnv{
		attack:  m.Attack.SecondsAt(bpm),
		decay:   m.Decay.SecondsAt(bpm),
		sustain: m.Sustain.Level,
		rel:     m.Release.SecondsAt(bpm),
		oneShot: oneShot,
	}
}

// held returns the value at t for a key that is still held.
func (e *adsrEnv) held(t float64) float64 {
	switch {
	case t < e.attack:
		return t / e.attack
	case t < e.attack+e.decay-timeEps:
		return 1 - (1-e.sustain)*(t-e.attack)/e.decay
	}
	return e.sustain
}

func (e *adsrEnv) value(t float64) float64 {
	if !e.released || t < e.relT {
		return e.held(t)
	}
	dt := t - e.relT
	if dt >= e.rel-timeEps {
		return 0
	}
	return e.relLevel * (1 - dt/e.rel)
}

func (e *adsrEnv) release(t float64) {
	if e.released || e.oneShot {
		return
	}
	e.relLevel = e.held(t)
	e.relT = t
	e.released = true
}

func (e *adsrEnv) finished(t float64) bool {
	return e.released && t-e.relT >= e.rel-timeEps
}

// An adsr always has a release stage, except on a one-shot region, where
// note-off never reaches it.
func (e *adsrEnv) hasRelease() bool { return !e.oneShot }

// constMod is a modulator whose value is fixed at note-on: tracking and
// random (section 9.6).
type constMod struct{ v float64 }

func (c constMod) value(float64) float64 { return c.v }
func (constMod) release(float64)         {}
func (constMod) finished(float64) bool   { return false }
func (constMod) hasRelease() bool        { return false }

// newTracking maps the note's key or velocity linearly from the in range to
// the out range, clamped to the out range. An in range of zero width is a
// step: out[0] below it, out[1] at or above it.
func newTracking(m *osifmeta.Modulator, n Note) constMod {
	src := n.Velocity
	if m.Source == osifmeta.SourceKey {
		src = float64(n.Key)
	}
	in, out := *m.In, *m.Out
	var x float64
	switch {
	case in[0] == in[1] && src < in[0]:
		x = 0
	case in[0] == in[1]:
		x = 1
	default:
		x = (src - in[0]) / (in[1] - in[0])
	}
	x = math.Max(0, math.Min(1, x))
	return constMod{out[0] + x*(out[1]-out[0])}
}

// newRandom takes the first output of the modulator's own generator and maps
// it to the out range (section 9.7).
func newRandom(m *osifmeta.Modulator, seed, noteIndex, modIndex uint32) constMod {
	u := rng.New(seed, noteIndex, modIndex).Float()
	return constMod{m.Out[0] + u*(m.Out[1]-m.Out[0])}
}
