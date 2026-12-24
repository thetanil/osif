// Package render is the OSIF reference renderer (section 11): it renders notes
// played on one instrument offline to PCM. It is a full player of version 1.0:
// it implements the core and every feature of section 4.
//
// Its audio output is informative. Interpolation, resampling, the pan law and
// the filter response are implementation-defined; this renderer uses linear
// interpolation, a balance pan law (unity at centre) and the state-variable
// filter described at MaxFilterQ.
//
// The audio is also declicked, which the control values and traces are not:
// see Declick.
package render

import (
	"errors"
	"fmt"
	"math"
	"sort"

	"github.com/thetanil/osif/v2/osif"
	"github.com/thetanil/osif/v2/osifmeta"
)

// Note is one note to render. Times are in seconds.
type Note struct {
	Key      int     `json:"key"`
	Velocity float64 `json:"velocity"`
	Start    float64 `json:"start"`
	Duration float64 `json:"duration"`
}

// Options configure a render.
type Options struct {
	// Tempo in BPM, used for every time and rate given in beats. Zero means
	// the instrument's referenceTempo, or 125 when that is absent.
	Tempo float64
	// SampleRate of the output. Zero means the file's sample rate.
	SampleRate int
	// MaxTail is how long, in seconds, voices may keep sounding after the last
	// note-off. Zero means 10 seconds.
	MaxTail float64
	// TraceRate, when above zero, records control values at this rate in Hz.
	TraceRate float64
	// NoDeclick turns off the smoothing described at Declick, so the output
	// holds exactly the frames sections 5 and 7 play, at exactly the gains of
	// the control values. A voice can then click where it starts and stops.
	NoDeclick bool
}

// Result is a rendered instrument.
type Result struct {
	SampleRate int
	// Channels holds the left and right output.
	Channels [][]float64
	// Ignored lists features that were not rendered, each as a JSON Pointer
	// into the document with a reason. The renderer implements every feature
	// of version 1.0, so it is empty; it is kept so that the test vectors
	// keep their shape.
	Ignored []Ignored
	Trace   *Trace
}

// Ignored is a feature the renderer did not apply.
type Ignored struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// DefaultTempo is used when neither the caller nor the instrument gives one.
const DefaultTempo = 125

// CutFade is how long a voice cut by the voice limit takes to fade out, in
// seconds: a linear ramp from 1 to 0 that starts at the cutting note-on
// (section 7).
const CutFade = 0.005

// Declick is the time scale, in seconds, of the smoothing the renderer adds to
// its audio so that no voice clicks, whatever the file asks for:
//
//   - The gain of each output channel follows its control value through two
//     one-pole low-pass filters in series, each with a time constant of a
//     third of Declick. A step in gain then becomes an S-shaped curve that
//     is 99% complete after about 2.2 Declick, with no corner at either
//     end. So a voice starts from silence, a jump in a volume or pan
//     envelope becomes a smooth ramp, and the corners of linear ramps such
//     as the cut fade are rounded off.
//   - A voice that would stop while it still sounds, at note-off with no
//     fadeout and no release stage, fades out over Declick instead. The
//     voice has ended (section 7): it no longer counts toward maxVoices and
//     its trace stops; only its sound is finished.
//   - A voice that reaches the end of its region with no loop, including a
//     reversed or one-shot region, fades out over the last 2 Declick of it,
//     along an S-shaped curve.
//   - Pitch moves at most an octave in Declick, so a step in a pitch LFO,
//     such as a square or random shape, bends the waveform instead of
//     putting a corner in it.
//   - A ping-pong loop slows to a stop and turns back over Declick, instead
//     of reversing at once, which would put a corner in the waveform.
//   - A filter's cutoff and resonance follow their control values through
//     a one-pole filter with the time constant GainTimeConstant.
//
// None of this changes a control value: the trace is the same with or
// without it.
const Declick = 0.002

// GainTimeConstant is the time constant of each of the two filters that
// smooth a voice's gain (Declick).
const GainTimeConstant = Declick / 3

// MaxOctaves and MaxStep are limits of this renderer, not of the format. Pitch
// modulation is held within MaxOctaves octaves either way, and a voice reads
// at most MaxStep source frames, and at least 1/MaxStep, for each output
// sample. A document can ask for more, since amounts in cents and root
// frequencies have no upper bound, and without a limit such a file could stall
// the renderer or run it out of its audio. The limits bound only the audio:
// control values and traces are not clamped.
const (
	MaxOctaves = 20
	MaxStep    = 1 << 16
)

// MaxFrames is the longest output Render makes, in frames: over 12 hours at
// 48 kHz. Render returns an error for notes that need more.
const MaxFrames = math.MaxInt32

// silent is the gain below which a fading voice is finished: -120 dB.
const silent = 1e-6

type rtMod struct {
	index  int
	id     string
	target string
	amount float64
	m      modulator
	// amountBy and rateBy index the voice's modulators whose target is
	// mod.amount or mod.rate of this one (section 9.1).
	amountBy, rateBy []int
	// A modulator with mod.rate modulators runs on its own clock, tau, which
	// advances by the rate factor each second. Every other modulator runs on
	// the time since note-on.
	timed bool
	tau   float64
	val   float64 // v at the current sample
}

// localT is the modulator's time at t seconds after note-on.
func (m *rtMod) localT(t float64) float64 {
	if m.timed {
		return m.tau
	}
	return t
}

type voice struct {
	noteIndex uint32
	note      Note
	region    *osifmeta.Region
	regLen    int64
	loop      *osifmeta.Loop // the loop playing now: sustainLoop until note-off, then loop
	inSustain bool           // playing in the region's sustain loop
	start     int64          // output sample of note-on
	offAt     int64          // output sample of note-off
	keyHz     float64
	velFactor float64 // velocity scaling of volume (section 7)
	ratio     float64 // key ratio before pitch modulation
	baseStep  float64 // source frames per output sample before pitch modulation
	pos       float64
	dir       float64
	released  bool
	relT      float64
	done      bool
	cut       bool    // cut by the voice limit and fading out
	cutT      float64 // seconds after note-on when the voice was cut
	endsAtOff bool
	// Audio only, see Declick.
	fading    bool       // ended, and fading out its sound
	turned    bool       // has turned at the end of a ping-pong loop
	gain      [2]float64 // smoothed gain of the left and right outputs
	gain1     [2]float64 // the first of the two filters that smooth gain
	cents     float64    // smoothed pitch modulation
	sounding  bool       // has rendered a sample
	filter    [2]filterState
	mods      []rtMod
	trace     *VoiceTrace
	nextTrace int64
}

type renderer struct {
	f         *osif.File
	inst      *osifmeta.Instrument
	instPath  string
	bpm       float64
	outRate   float64
	fadeout   float64          // seconds; 0 means none
	declick   float64          // Declick in output samples, or 0 with Options.NoDeclick
	smooth    float64          // coefficient of each gain filter: 1 means no smoothing
	centsSlew float64          // largest change of pitch in one sample, in cents
	filter    *osifmeta.Filter // nil when the instrument has none, or it is off
	tuning    *osifmeta.Tuning
	opt       Options
}

// Render plays notes on the instrument with the given id, and returns the
// audio with every voice mixed to stereo.
//
// f must come from osif.Read or osif.ReadFile, which validate it. Render
// relies on that and does not check the document again. It returns
// osifmeta.ErrSkipped for an instrument that requires an extension or a feature of
// a later version, and an error for a note that is out of range.
//
// A file is untrusted input, and Render treats it so: no document that
// osif.Read accepts makes it panic, stall or allocate beyond the size of its
// output. See MaxOctaves and MaxStep. The notes and options are the caller's
// own, and Render allocates the output they ask for, up to MaxFrames.
func Render(f *osif.File, instrumentID string, notes []Note, opt Options) (*Result, error) {
	inst, err := f.Doc.Instrument(instrumentID, nil)
	if err != nil {
		return nil, err
	}
	instIdx := 0
	for i := range f.Doc.Instruments {
		if &f.Doc.Instruments[i] == inst {
			instIdx = i
		}
	}
	r := &renderer{f: f, inst: inst, instPath: fmt.Sprintf("/instruments/%d", instIdx), opt: opt}
	r.bpm = opt.Tempo
	if r.bpm == 0 && inst.ReferenceTempo != nil {
		r.bpm = inst.ReferenceTempo.BPM
	}
	if r.bpm == 0 {
		r.bpm = DefaultTempo
	}
	if !(r.bpm > 0) || math.IsInf(r.bpm, 0) {
		return nil, errors.New("tempo must be positive")
	}
	if opt.SampleRate == 0 {
		opt.SampleRate = int(f.SampleRate)
	}
	if opt.SampleRate <= 0 {
		return nil, errors.New("sample rate must be positive")
	}
	r.outRate = float64(opt.SampleRate)
	if opt.MaxTail == 0 {
		opt.MaxTail = 10
	}
	if !(opt.MaxTail >= 0) {
		return nil, errors.New("MaxTail must not be negative")
	}
	r.opt = opt
	r.declick = Declick * r.outRate
	r.smooth = 1 - math.Exp(-1/(GainTimeConstant*r.outRate))
	r.centsSlew = 1200 / r.declick
	if opt.NoDeclick {
		r.declick, r.smooth, r.centsSlew = 0, 1, math.Inf(1)
	}
	if inst.Voice != nil && inst.Voice.FadeOut != nil {
		r.fadeout = inst.Voice.FadeOut.SecondsAt(r.bpm)
	}
	for _, n := range notes {
		if n.Key < 0 || n.Key > 127 {
			return nil, fmt.Errorf("note key %d out of range 0..127", n.Key)
		}
		if n.Velocity < 0 || n.Velocity > 1 {
			return nil, fmt.Errorf("note velocity %v out of range 0..1", n.Velocity)
		}
		// Written so that NaN fails too.
		if !(n.Start >= 0) || !(n.Duration >= 0) || math.IsInf(n.Start+n.Duration, 0) {
			return nil, errors.New("note start and duration must be finite and not negative")
		}
		if frames := (n.Start + n.Duration + opt.MaxTail) * r.outRate; !(frames < MaxFrames) {
			return nil, fmt.Errorf("the render would be longer than %d frames", int64(MaxFrames))
		}
	}
	if inst.Filter.Active() {
		r.filter = inst.Filter
	}
	r.tuning = inst.Tuning
	res := &Result{SampleRate: opt.SampleRate}
	if opt.TraceRate > 0 {
		res.Trace = r.newTrace()
	}
	res.Channels = r.run(notes, res.Trace)
	return res, nil
}

func (r *renderer) run(notes []Note, tr *Trace) [][]float64 {
	type event struct {
		at   int64 // output sample of the note-on
		note int   // index into notes
	}
	sorted := make([]int, len(notes))
	for i := range sorted {
		sorted[i] = i
	}
	// Note-ons are numbered in order of start time, ties in input order.
	sort.SliceStable(sorted, func(a, b int) bool { return notes[sorted[a]].Start < notes[sorted[b]].Start })

	var last int64
	ons := make([]event, 0, len(notes))
	for _, i := range sorted {
		n := notes[i]
		on := int64(math.Round(n.Start * r.outRate))
		off := int64(math.Round((n.Start + n.Duration) * r.outRate))
		ons = append(ons, event{at: on, note: i})
		last = max(last, off)
	}
	total := last + int64(math.Ceil(r.opt.MaxTail*r.outRate)) + 1
	out := [][]float64{make([]float64, total), make([]float64, total)}

	var active []*voice
	var noteIndex uint32
	next := 0
	end := int64(0)
	for i := int64(0); i < total; i++ {
		for next < len(ons) && ons[next].at == i {
			noteIndex++
			n := notes[ons[next].note]
			off := int64(math.Round((n.Start + n.Duration) * r.outRate))
			if v := r.newVoice(n, noteIndex, i, off); v != nil {
				if limit := r.inst.MaxVoicesOrDefault(); limit > 0 {
					live := active[:0]
					n := 0 // voices that count toward the limit
					for _, a := range active {
						if !a.done {
							live = append(live, a)
							if !a.cut && !a.fading {
								n++
							}
						}
					}
					active = live
					for _, a := range active { // cut the oldest voices
						if n < limit {
							break
						}
						if !a.cut && !a.fading {
							a.cut = true
							a.cutT = float64(i-a.start) / r.outRate
							n--
						}
					}
				}
				active = append(active, v)
				if tr != nil {
					tr.Voices = append(tr.Voices, v.trace)
				}
			}
			next++
		}
		any := false
		for _, v := range active {
			if v.done {
				continue
			}
			if i == v.offAt {
				r.noteOff(v, i)
			}
			if v.done {
				continue
			}
			if r.step(v, i, out) {
				any = true
			}
		}
		if any {
			end = i + 1
		}
		if next >= len(ons) && !any && i >= last {
			break
		}
	}
	return [][]float64{out[0][:end], out[1][:end]}
}

func (r *renderer) newVoice(n Note, noteIndex uint32, at, off int64) *voice {
	regID := r.inst.RegionForKey(n.Key)
	if regID == "" {
		return nil // keys with no entry are silent
	}
	reg := r.f.Doc.Region(regID)
	v := &voice{
		noteIndex: noteIndex,
		note:      n,
		region:    reg,
		regLen:    reg.Length(),
		loop:      reg.Loop,
		start:     at,
		offAt:     off,
		dir:       1,
		keyHz:     r.tuning.KeyHz(n.Key),
	}
	if reg.SustainLoop != nil && !reg.OneShot {
		v.loop, v.inSustain = reg.SustainLoop, true
	}
	a := r.inst.VelocityAmountOrDefault()
	v.velFactor = 1 - a + a*n.Velocity
	if reg.OneShot {
		v.offAt = -1 // one-shot regions ignore note-off
	}
	v.ratio = 1
	if reg.PitchedOrDefault() {
		v.ratio = v.keyHz / reg.RootHz()
	}
	v.baseStep = v.ratio * float64(r.f.SampleRate) / r.outRate
	transport := float64(at) / r.outRate
	hasRelease := false
	seed := r.inst.SeedOrDefault()
	byID := map[string]int{}
	for mi := range r.inst.Modulators {
		m := &r.inst.Modulators[mi]
		var rt modulator
		switch m.Type {
		case "points":
			rt = newPointsEnv(m, r.bpm, reg.OneShot)
		case "ahd":
			rt = newAHD(m, r.bpm)
		case "adsr":
			rt = newADSR(m, r.bpm, reg.OneShot)
		case "lfo":
			rt = newLFO(m, r.bpm, osifmeta.UnipolarTarget(m.Target), transport, seed, noteIndex, uint32(mi))
		case "tracking":
			rt = newTracking(m, n)
		case "random":
			rt = newRandom(m, seed, noteIndex, uint32(mi))
		}
		if m.Target == "volume" && rt.hasRelease() {
			hasRelease = true
		}
		byID[m.ID] = len(v.mods)
		v.mods = append(v.mods, rtMod{index: mi, id: m.ID, target: m.Target, amount: m.Amount, m: rt})
	}
	for i, m := range v.mods {
		of, ok := byID[r.inst.Modulators[m.index].Of]
		switch {
		case !ok:
		case m.target == "mod.amount":
			v.mods[of].amountBy = append(v.mods[of].amountBy, i)
		case m.target == "mod.rate":
			v.mods[of].rateBy = append(v.mods[of].rateBy, i)
			v.mods[of].timed = true
		}
	}
	v.endsAtOff = !reg.OneShot && r.fadeout == 0 && !hasRelease
	if r.opt.TraceRate > 0 {
		v.trace = r.newVoiceTrace(v)
	}
	return v
}

func (r *renderer) noteOff(v *voice, i int64) {
	if v.released {
		return
	}
	v.released = true
	v.relT = float64(i-v.start) / r.outRate
	for k := range v.mods {
		m := &v.mods[k]
		m.m.release(m.localT(v.relT))
	}
	if v.inSustain {
		r.leaveSustainLoop(v)
	}
	if v.trace != nil {
		rt := v.relT
		v.trace.NoteOff = &rt
	}
	if v.endsAtOff {
		v.fading = true // the voice ends here; its sound fades over Declick
	}
}

// ctl holds the targets of a voice after combination (section 9.2).
type ctl struct {
	vol, pan, cents float64
	cutoff, res     float64 // filter cutoff in Hz and resonance; 0 without a filter
	envDone         bool    // a volume envelope finished at zero
}

// controls evaluates every target at t seconds after note-on. It is called
// once for each output sample of the voice, in order, since it also advances
// the clocks of modulators whose rate is modulated.
func (r *renderer) controls(v *voice, t float64) (c ctl) {
	c.vol = r.inst.VolumeOrDefault() * v.region.GainOrDefault() * v.velFactor
	c.pan = r.inst.Pan + v.region.Pan
	var cutCents float64
	if r.filter != nil {
		c.res = r.filter.Resonance
	}
	// The modulators of complex modulators first. Their own targets are
	// never modulated (section 9.1).
	for k := range v.mods {
		if m := &v.mods[k]; isModTarget(m.target) {
			m.val = m.m.value(t)
		}
	}
	for k := range v.mods {
		m := &v.mods[k]
		if isModTarget(m.target) {
			continue
		}
		a, rate := m.amount, 1.0
		for _, j := range m.amountBy {
			b := &v.mods[j]
			a *= 1 - b.amount + b.amount*b.val
		}
		for _, j := range m.rateBy {
			b := &v.mods[j]
			rate *= 1 + (b.amount-1)*b.val
		}
		lt := m.localT(t)
		x := m.m.value(lt)
		m.val = x
		switch m.target {
		case "volume":
			f := 1 - a + a*x
			c.vol *= f
			if f == 0 && m.m.finished(lt) {
				c.envDone = true // a volume envelope finished at zero
			}
		case "pan":
			c.pan += a * x
		case "pitch":
			c.cents += a * x
		case "cutoff":
			cutCents += a * x
		case "resonance":
			c.res += a * x
		}
		if m.timed {
			m.tau += rate / r.outRate
		}
	}
	c.pan = math.Max(-1, math.Min(1, c.pan))
	if r.filter != nil {
		c.cutoff = r.filter.Cutoff.Hz * math.Exp2(cutCents/1200)
		c.res = math.Max(0, math.Min(1, c.res))
	} else {
		c.res = 0
	}
	if v.released && r.fadeout > 0 {
		c.vol *= math.Max(0, 1-(t-v.relT)/r.fadeout)
	}
	if v.cut {
		c.vol *= math.Max(0, 1-(t-v.cutT)/CutFade)
	}
	return
}

func isModTarget(target string) bool { return target == "mod.amount" || target == "mod.rate" }

// leaveSustainLoop is note-off on a voice in its region's sustain loop:
// playback leaves the loop where it is and continues forward, into the
// region's loop if it has one, or else to the region's end (section 5).
// Playback that is already past the end of the loop jumps to its start, as in
// Impulse Tracker.
func (r *renderer) leaveSustainLoop(v *voice) {
	v.pos = r.readPos(v) // where the voice reads now, so the audio stays continuous
	v.dir, v.turned, v.inSustain = 1, false, false
	v.loop = v.region.Loop
	if l := v.loop; l != nil {
		last := float64(l.End)
		if l.PingPong() {
			last = float64(l.End - 1)
		}
		if v.pos >= last {
			v.pos = float64(l.Start)
		}
	}
}

// frame returns the stored frame for playback index i of the voice's region.
func (r *renderer) frame(v *voice, i int64) int64 {
	if v.region.Reverse {
		return v.region.End - 1 - i
	}
	return v.region.Start + i
}

func (r *renderer) read(v *voice, pos float64, ch int) float64 {
	i0 := int64(math.Floor(pos))
	frac := pos - float64(i0)
	i1 := i0 + 1
	if v.loop != nil && !v.loop.PingPong() && i1 == v.loop.End {
		i1 = v.loop.Start
	}
	if i1 >= v.regLen {
		i1 = v.regLen - 1
	}
	s0 := r.f.Sample(ch, r.frame(v, i0))
	s1 := r.f.Sample(ch, r.frame(v, i1))
	return s0 + (s1-s0)*frac
}

// readPos is where the voice reads its region. It is v.pos, except near the
// turning points of a ping-pong loop: there the reading position slows to a
// stop and turns back smoothly over Declick, rather than reversing at once.
// Over the last w frames before a turning point at distance d, the position
// is moved to (d² + w²) / 2w from it, which meets d with the same slope at
// d = w and stops w/2 short of the turning point.
func (r *renderer) readPos(v *voice) float64 {
	l := v.loop
	if l == nil || !l.PingPong() {
		return v.pos
	}
	lo, hi := float64(l.Start), float64(l.End-1)
	w := math.Min(r.declick*v.baseStep, (hi-lo)/4)
	if w <= 0 {
		return v.pos
	}
	ease := func(d float64) float64 { return (d*d + w*w) / (2 * w) }
	switch {
	case v.pos > hi-w && v.pos <= hi:
		return hi - ease(hi-v.pos)
	case v.turned && v.pos >= lo && v.pos < lo+w:
		return lo + ease(v.pos-lo)
	}
	return v.pos
}

// step renders one output sample of a voice. It reports whether the voice
// still sounded at this sample.
func (r *renderer) step(v *voice, i int64, out [][]float64) bool {
	t := float64(i-v.start) / r.outRate
	c := r.controls(v, t)
	vol, pan, cents, envDone := c.vol, c.pan, c.cents, c.envDone
	if !v.fading {
		if v.trace != nil && i >= v.nextTrace {
			v.trace.add(t, v, c, r.filter != nil)
			v.nextTrace = v.start + int64(math.Round(float64(len(v.trace.Points))*r.outRate/r.opt.TraceRate))
		}
		if envDone || (v.released && r.fadeout > 0 && t-v.relT >= r.fadeout-timeEps) ||
			(v.cut && t-v.cutT >= CutFade-timeEps) {
			// The voice has ended. Its gain is at or near 0, and any rest
			// fades over Declick.
			v.fading = true
		}
	}

	// Each output gain follows its target through two one-pole filters.
	target := [2]float64{vol * math.Min(1, 1-pan), vol * math.Min(1, 1+pan)}
	if v.fading {
		target = [2]float64{}
	}
	for c := range v.gain {
		v.gain1[c] += r.smooth * (target[c] - v.gain1[c])
		v.gain[c] += r.smooth * (v.gain1[c] - v.gain[c])
	}
	if v.fading && max(v.gain[0], v.gain[1], v.gain1[0], v.gain1[1]) < silent {
		v.done = true
		return false
	}

	// Pitch follows its target at a limited rate too, so a step in pitch
	// bends the waveform instead of putting a corner in it.
	cents = limitCents(cents)
	if v.sounding {
		cents = v.cents + math.Max(-r.centsSlew, math.Min(r.centsSlew, cents-v.cents))
	}
	v.cents, v.sounding = cents, true
	speed := limitStep(v.baseStep * math.Exp2(cents/1200))
	end := 1.0
	if v.loop == nil && r.declick > 0 {
		// Fade over the last 2 Declick before the region runs out.
		left := (float64(v.regLen-1) - v.pos) / speed
		x := math.Max(0, math.Min(1, left/(2*r.declick)))
		end = x * x * (3 - 2*x)
	}
	pos := r.readPos(v)
	l := r.read(v, pos, 0)
	rr := l
	if r.f.Channels == 2 {
		rr = r.read(v, pos, 1)
	}
	if r.filter != nil {
		g, k1, k2 := r.filterCoefs(v, c.cutoff, c.res)
		l = v.filter[0].process(l, g, k1, k2, r.filter)
		if r.f.Channels == 2 {
			rr = v.filter[1].process(rr, g, k1, k2, r.filter)
		} else {
			rr = l
		}
	}
	out[0][i] += l * v.gain[0] * end
	out[1][i] += rr * v.gain[1] * end

	v.pos += v.dir * speed
	r.advanceLoop(v)
	return true
}

// limitCents holds pitch modulation within MaxOctaves. NaN, which sums of
// very large amounts can produce, counts as no modulation.
func limitCents(cents float64) float64 {
	const limit = MaxOctaves * 1200
	if math.IsNaN(cents) {
		return 0
	}
	return math.Max(-limit, math.Min(limit, cents))
}

// limitStep holds the frames read per output sample within MaxStep.
func limitStep(step float64) float64 {
	if !(step >= 1.0/MaxStep) { // also NaN
		return 1.0 / MaxStep
	}
	return math.Min(step, MaxStep)
}

// advanceLoop applies the voice's loop after its position has moved: it wraps
// a forward loop, turns a ping-pong loop round, and ends a voice that has run
// off a region with no loop.
func (r *renderer) advanceLoop(v *voice) {
	l := v.loop
	if l == nil {
		if v.pos >= float64(v.regLen) {
			v.done = true
		}
		return
	}
	ls, le := float64(l.Start), float64(l.End)
	if !l.PingPong() {
		if v.pos >= le {
			v.pos = wrap(v.pos, ls, le)
		}
		return
	}
	lo, hi := ls, le-1
	if hi <= lo {
		if v.pos >= lo {
			v.pos = lo
		}
		return
	}
	// A step can be many times longer than a short loop, so the turns are
	// counted by division instead of made one at a time. over is how far the
	// position has run past the end it was heading for; each whole span in it
	// is one more turn.
	span := hi - lo
	switch {
	case v.dir > 0 && v.pos > hi:
		over := v.pos - hi
		turns := math.Floor(over / span)
		v.turned = true
		switch {
		case turns == 0:
			v.pos, v.dir = 2*hi-v.pos, -1
		case math.Mod(turns, 2) == 0:
			v.pos, v.dir = hi-(over-turns*span), -1
		default:
			v.pos, v.dir = lo+(over-turns*span), 1
		}
	case v.dir < 0 && v.pos < lo:
		over := lo - v.pos
		turns := math.Floor(over / span)
		switch {
		case turns == 0:
			v.pos, v.dir = 2*lo-v.pos, 1
		case math.Mod(turns, 2) == 0:
			v.pos, v.dir = lo+(over-turns*span), 1
		default:
			v.pos, v.dir, v.turned = hi-(over-turns*span), -1, true
		}
	}
}
