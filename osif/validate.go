package osif

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
)

var idPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

var (
	modTypes   = set("points", "ahd", "adsr", "lfo", "tracking", "random")
	modTargets = set("volume", "pan", "pitch", "cutoff", "resonance", "mod.amount", "mod.rate")
	lfoShapes  = set("sine", "triangle", "square", "rampUp", "rampDown", "random")
	lfoTrigger = set("", "free", "retrigger", "once")
	loopModes  = set("", "forward", "pingpong")
)

func set(xs ...string) map[string]bool {
	m := map[string]bool{}
	for _, x := range xs {
		m[x] = true
	}
	return m
}

// ValidationError lists every problem found in a document, each with a JSON
// Pointer to where it was found.
type ValidationError struct {
	Problems []string
}

func (e *ValidationError) Error() string {
	return "invalid document:\n  " + strings.Join(e.Problems, "\n  ")
}

type validator struct{ problems []string }

func (v *validator) addf(path, format string, args ...any) {
	v.problems = append(v.problems, path+": "+fmt.Sprintf(format, args...))
}

// Validate checks the MUST rules of sections 4 to 9 that a renderer depends on.
// It does not check the integrity fields, which need the audio (see Read).
func Validate(doc *Document) error {
	v := &validator{}
	regionIDs := map[string]bool{}
	for i := range doc.Regions {
		r := &doc.Regions[i]
		p := fmt.Sprintf("/regions/%d", i)
		v.region(p, r, doc.Audio.Frames)
		if regionIDs[r.ID] {
			v.addf(p+"/id", "duplicate region id %q", r.ID)
		}
		regionIDs[r.ID] = true
	}
	instIDs := map[string]bool{}
	for i := range doc.Instruments {
		in := &doc.Instruments[i]
		p := fmt.Sprintf("/instruments/%d", i)
		v.instrument(p, in, regionIDs)
		if instIDs[in.ID] {
			v.addf(p+"/id", "duplicate instrument id %q", in.ID)
		}
		instIDs[in.ID] = true
	}
	if len(v.problems) > 0 {
		return &ValidationError{Problems: v.problems}
	}
	return nil
}

func (v *validator) id(path, id string) {
	if !idPattern.MatchString(id) {
		v.addf(path, "id %q must be 1 to 64 characters from A-Z a-z 0-9 _ -", id)
	}
}

func (v *validator) region(p string, r *Region, frames uint64) {
	v.id(p+"/id", r.ID)
	if r.Start < 0 {
		v.addf(p+"/start", "must be non-negative")
	}
	if r.End <= r.Start {
		v.addf(p+"/end", "must be greater than start")
	}
	if uint64(max(r.End, 0)) > frames {
		v.addf(p+"/end", "must be at most audio.frames (%d)", frames)
	}
	if r.Gain != nil && (*r.Gain < 0 || !finite(*r.Gain)) {
		v.addf(p+"/gain", "must be 0 or greater")
	}
	if r.Pan < -1 || r.Pan > 1 {
		v.addf(p+"/pan", "must be -1 to +1")
	}
	if r.Root != nil {
		switch {
		case r.Root.Hz != nil && r.Root.Key != nil:
			v.addf(p+"/root", "must use either hz or key, not both")
		case r.Root.Hz != nil && (*r.Root.Hz <= 0 || !finite(*r.Root.Hz)):
			v.addf(p+"/root/hz", "must be positive")
		case r.Root.Key != nil && (*r.Root.Key < 0 || *r.Root.Key > 127):
			v.addf(p+"/root/key", "must be 0 to 127")
		}
	}
	length := r.Length()
	for name, l := range map[string]*Loop{"loop": r.Loop, "sustainLoop": r.SustainLoop} {
		if l == nil {
			continue
		}
		if !(0 <= l.Start && l.Start < l.End && l.End <= length) {
			v.addf(p+"/"+name, "0 <= start < end <= region length (%d) must hold", length)
		}
		if !loopModes[l.Mode] {
			v.addf(p+"/"+name+"/mode", "must be forward or pingpong")
		}
	}
	if r.OneShot && r.SustainLoop != nil {
		v.addf(p+"/sustainLoop", "a one-shot region must not define sustainLoop")
	}
}

func (v *validator) instrument(p string, in *Instrument, regionIDs map[string]bool) {
	v.id(p+"/id", in.ID)
	if in.ShortName != "" {
		if len(in.ShortName) > 12 {
			v.addf(p+"/shortName", "must be at most 12 characters")
		}
		for _, c := range in.ShortName {
			if c < 0x20 || c > 0x7e {
				v.addf(p+"/shortName", "must be printable ASCII")
				break
			}
		}
	}
	if in.Volume != nil && (*in.Volume < 0 || *in.Volume > 1) {
		v.addf(p+"/volume", "must be 0 to 1")
	}
	if in.Pan < -1 || in.Pan > 1 {
		v.addf(p+"/pan", "must be -1 to +1")
	}
	if in.Keymap == nil {
		v.addf(p+"/keymap", "is required")
	}
	var used [128]bool
	for i, e := range in.Keymap {
		kp := fmt.Sprintf("%s/keymap/%d", p, i)
		lo, hi := e.Keys[0], e.Keys[1]
		if !(0 <= lo && lo <= hi && hi <= 127) {
			v.addf(kp+"/keys", "0 <= low <= high <= 127 must hold")
			continue
		}
		for k := lo; k <= hi; k++ {
			if used[k] {
				v.addf(kp+"/keys", "key %d is already mapped; ranges must not overlap", k)
				break
			}
			used[k] = true
		}
		if !regionIDs[e.Region] {
			v.addf(kp+"/region", "unknown region %q", e.Region)
		}
	}
	if in.Voice != nil {
		if in.Voice.MaxVoices != nil && *in.Voice.MaxVoices < 0 {
			v.addf(p+"/voice/maxVoices", "must be 0 or greater")
		}
		if a := in.Voice.VelocityAmount; a != nil && !(*a >= 0 && *a <= 1) {
			v.addf(p+"/voice/velocityAmount", "must be 0 to 1")
		}
	}
	if in.ReferenceTempo != nil && (in.ReferenceTempo.BPM <= 0 || !finite(in.ReferenceTempo.BPM)) {
		v.addf(p+"/referenceTempo/bpm", "must be positive")
	}
	ids := map[string]int{}
	for i := range in.Modulators {
		m := &in.Modulators[i]
		if _, dup := ids[m.ID]; dup {
			v.addf(fmt.Sprintf("%s/modulators/%d/id", p, i), "duplicate modulator id %q", m.ID)
		}
		ids[m.ID] = i
	}
	for i := range in.Modulators {
		v.modulator(fmt.Sprintf("%s/modulators/%d", p, i), &in.Modulators[i], in.Modulators, ids)
	}
}

func (v *validator) modulator(p string, m *Modulator, all []Modulator, ids map[string]int) {
	v.id(p+"/id", m.ID)
	if !modTypes[m.Type] {
		v.addf(p+"/type", "unknown modulator type %q", m.Type)
		return
	}
	if !modTargets[m.Target] {
		v.addf(p+"/target", "unknown target %q", m.Target)
	}
	if strings.HasPrefix(m.Target, "mod.") {
		j, ok := ids[m.Of]
		switch {
		case !ok:
			v.addf(p+"/of", "must name a modulator of the same instrument")
		case strings.HasPrefix(all[j].Target, "mod."):
			v.addf(p+"/of", "the modulator named in of must not itself have a mod.* target")
		case m.Target == "mod.rate" && (all[j].Type == "tracking" || all[j].Type == "random"):
			v.addf(p+"/of", "mod.rate must not be applied to a tracking or random modulator")
		}
	}
	switch m.Type {
	case "points":
		v.points(p, m)
	case "lfo":
		if !lfoShapes[m.Shape] {
			v.addf(p+"/shape", "unknown shape %q", m.Shape)
		}
		if m.Rate == nil {
			v.addf(p+"/rate", "is required")
		}
		if m.Phase < 0 || m.Phase > 1 {
			v.addf(p+"/phase", "must be 0 to 1")
		}
		if !lfoTrigger[m.Trigger] {
			v.addf(p+"/trigger", "unknown trigger %q", m.Trigger)
		}
	case "ahd":
		if m.Attack == nil || m.Hold == nil || m.Decay == nil {
			v.addf(p, "ahd needs attack, hold and decay")
		}
	case "adsr":
		if m.Attack == nil || m.Decay == nil || m.Release == nil || m.Sustain == nil {
			v.addf(p, "adsr needs attack, decay, sustain and release")
		} else if m.Sustain.Pair != nil || !(m.Sustain.Level >= 0 && m.Sustain.Level <= 1) {
			v.addf(p+"/sustain", "an adsr sustain must be a level from 0 to 1")
		}
	}
}

func (v *validator) points(p string, m *Modulator) {
	n := len(m.Points)
	if n == 0 {
		v.addf(p+"/points", "must hold at least one point")
		return
	}
	beats := m.Points[0].Time.Beats != nil
	prev := -1.0
	for i, pt := range m.Points {
		if (pt.Time.Beats != nil) != beats {
			v.addf(fmt.Sprintf("%s/points/%d/time", p, i), "all points must use the same time unit")
		}
		// Comparing at an arbitrary tempo preserves order within one unit.
		t := pt.Time.Sec(60)
		if i == 0 && t != 0 {
			v.addf(p+"/points/0/time", "the first point's time must be zero")
		}
		if i > 0 && t <= prev {
			v.addf(fmt.Sprintf("%s/points/%d/time", p, i), "times must increase strictly")
		}
		prev = t
	}
	inRange := func(i int) bool { return i >= 0 && i < n }
	if s := m.Sustain; s != nil {
		switch {
		case s.Pair != nil:
			if !inRange(s.Pair[0]) || !inRange(s.Pair[1]) || s.Pair[0] > s.Pair[1] {
				v.addf(p+"/sustain", "sustain pair must be point indices [i, j] with i <= j")
			}
		case s.Index != nil:
			if !inRange(*s.Index) {
				v.addf(p+"/sustain", "sustain index out of range")
			}
		default:
			v.addf(p+"/sustain", "must be a point index or a pair of indices")
		}
	}
	if l := m.Loop; l != nil {
		if !inRange(l[0]) || !inRange(l[1]) || l[0] >= l[1] {
			v.addf(p+"/loop", "loop must be point indices [i, j] with i < j")
		}
	}
}

func finite(f float64) bool { return !math.IsNaN(f) && !math.IsInf(f, 0) }

// ErrSkipped is returned when an instrument requires extensions the reader does
// not implement.
var ErrSkipped = errors.New("instrument requires extensions this reader does not implement")

// Instrument finds an instrument by id. It honours requires: an instrument
// listing an extension key not in supported is skipped.
func (d *Document) Instrument(id string, supported map[string]bool) (*Instrument, error) {
	for i := range d.Instruments {
		in := &d.Instruments[i]
		if in.ID != id {
			continue
		}
		for _, k := range in.Requires {
			if !supported[k] {
				return nil, fmt.Errorf("%w: %s", ErrSkipped, k)
			}
		}
		return in, nil
	}
	return nil, fmt.Errorf("no instrument with id %q", id)
}

// Region finds a region by id.
func (d *Document) Region(id string) *Region {
	for i := range d.Regions {
		if d.Regions[i].ID == id {
			return &d.Regions[i]
		}
	}
	return nil
}
