package render

import "encoding/json"

func jsonUnmarshal(b []byte, v any) error { return json.Unmarshal(b, v) }

// Trace holds control values sampled at a fixed rate, for comparison with
// other implementations (section 11, What is normative). Times are seconds
// after note-on.
type Trace struct {
	Instrument string        `json:"instrument"`
	Tempo      float64       `json:"tempo"`
	ControlHz  float64       `json:"controlRate"`
	Voices     []*VoiceTrace `json:"voices"`
}

// VoiceTrace describes one voice and its control values over time.
type VoiceTrace struct {
	NoteIndex uint32    `json:"noteIndex"`
	Key       int       `json:"key"`
	Velocity  float64   `json:"velocity"`
	Start     float64   `json:"start"`
	NoteOff   *float64  `json:"noteOff,omitempty"`
	Region    string    `json:"region"`
	Frames    [2]int64  `json:"frames"`
	Loop      *[2]int64 `json:"loop,omitempty"`
	// SustainLoop is the region's sustainLoop, which plays until note-off.
	SustainLoop *[2]int64 `json:"sustainLoop,omitempty"`
	Reverse     bool      `json:"reverse,omitempty"`
	KeyHz       float64   `json:"keyHz"`
	RootHz      float64   `json:"rootHz"`
	Ratio       float64   `json:"ratio"`
	Modulators  []string  `json:"modulators"`
	Points      []TracePt `json:"points"`
}

// TracePt is one sample of control values.
type TracePt struct {
	T float64 `json:"t"`
	// Mods holds v for each modulator listed in VoiceTrace.Modulators.
	Mods   []float64 `json:"mods"`
	Volume float64   `json:"volume"`
	Pan    float64   `json:"pan"`
	Pitch  float64   `json:"pitch"`
	// Cutoff, in Hz, and Resonance are present when the instrument has a
	// filter that is not off.
	Cutoff    *float64 `json:"cutoff,omitempty"`
	Resonance *float64 `json:"resonance,omitempty"`
}

func (r *renderer) newTrace() *Trace {
	return &Trace{Instrument: r.inst.ID, Tempo: r.bpm, ControlHz: r.opt.TraceRate, Voices: []*VoiceTrace{}}
}

func (r *renderer) newVoiceTrace(v *voice) *VoiceTrace {
	vt := &VoiceTrace{
		NoteIndex:  v.noteIndex,
		Key:        v.note.Key,
		Velocity:   v.note.Velocity,
		Start:      float64(v.start) / r.outRate,
		Region:     v.region.ID,
		Frames:     [2]int64{v.region.Start, v.region.End},
		Reverse:    v.region.Reverse,
		KeyHz:      v.keyHz,
		RootHz:     v.region.RootHz(),
		Ratio:      v.ratio,
		Modulators: []string{},
		Points:     []TracePt{},
	}
	if l := v.region.Loop; l != nil {
		vt.Loop = &[2]int64{l.Start, l.End}
	}
	if l := v.region.SustainLoop; l != nil && !v.region.OneShot {
		vt.SustainLoop = &[2]int64{l.Start, l.End}
	}
	for _, m := range v.mods {
		vt.Modulators = append(vt.Modulators, m.id)
	}
	return vt
}

func (vt *VoiceTrace) add(t float64, v *voice, c ctl, filter bool) {
	p := TracePt{T: t, Volume: c.vol, Pan: c.pan, Pitch: c.cents, Mods: make([]float64, len(v.mods))}
	for i, m := range v.mods {
		p.Mods[i] = m.val
	}
	if filter {
		p.Cutoff, p.Resonance = &c.cutoff, &c.res
	}
	vt.Points = append(vt.Points, p)
}
