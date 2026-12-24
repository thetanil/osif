package osifmeta

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"

	"github.com/thetanil/osif/docrules"
)

var idPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

var (
	modTypes    = set("points", "ahd", "adsr", "lfo", "tracking", "random")
	modTargets  = set("volume", "pan", "pitch", "cutoff", "resonance", "mod.amount", "mod.rate")
	lfoShapes   = set("sine", "triangle", "square", "rampUp", "rampDown", "random")
	lfoTrigger  = set("", "free", "retrigger", "once")
	loopModes   = set("", "forward", "pingpong")
	filterModes = set("lowpass", "highpass", "bandpass", "notch")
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

// Error lists every problem, one to a line.
func (e *ValidationError) Error() string {
	return "invalid document:\n  " + strings.Join(e.Problems, "\n  ")
}

type validator struct{ problems []string }

func (v *validator) addf(path, format string, args ...any) {
	v.problems = append(v.problems, path+": "+fmt.Sprintf(format, args...))
}

// Validate checks the MUST rules of sections 4 to 9 that a renderer depends on.
// Any problem rejects the whole document. It does not compare the audio object
// with STREAMINFO, which needs the file (ReadInfo does that).
//
// The checks come in two parts. The rules that compare values across objects
// or within arrays (unique ids, references, bounds, keymap overlaps, point
// order and indices, tuning keys, meta) are those of package docrules, run on
// the document as this reader decoded it. Validate adds the checks a renderer
// needs that docrules leaves to the JSON Schema, since the reader does not run
// the schema: id grammar, ranges, enumerations and required fields.
func Validate(doc *Document) error {
	return validate(doc, nil)
}

// validate runs both parts. docrules sees the document re-encoded from doc,
// not the stored bytes, so that it checks exactly the values the renderer
// will use.
func validate(doc *Document, si *docrules.StreamInfo) error {
	v := &validator{}
	for i := range doc.Regions {
		v.region(fmt.Sprintf("/regions/%d", i), &doc.Regions[i])
	}
	for i := range doc.Instruments {
		in := &doc.Instruments[i]
		p := fmt.Sprintf("/instruments/%d", i)
		if in.UnknownFeature() != "" {
			// Skipped for a feature of a later version: only its id is
			// checked (section 4).
			v.id(p+"/id", in.ID)
			continue
		}
		v.instrument(p, in)
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		v.addf("", "cannot encode the document for checking: %v", err)
	} else {
		for _, p := range docrules.Check(raw, docrules.Options{StreamInfo: si}) {
			v.problems = append(v.problems, p.String())
		}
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

func (v *validator) region(p string, r *Region) {
	v.id(p+"/id", r.ID)
	if r.Start < 0 {
		v.addf(p+"/start", "must be non-negative")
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
	for name, l := range map[string]*Loop{"loop": r.Loop, "sustainLoop": r.SustainLoop} {
		if l == nil {
			continue
		}
		if l.Start < 0 {
			v.addf(p+"/"+name+"/start", "must be non-negative")
		}
		if !loopModes[l.Mode] {
			v.addf(p+"/"+name+"/mode", "must be forward or pingpong")
		}
	}
	if r.OneShot && r.SustainLoop != nil {
		v.addf(p+"/sustainLoop", "a one-shot region must not define sustainLoop")
	}
}

func (v *validator) instrument(p string, in *Instrument) {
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
	for i, e := range in.Keymap {
		for j, k := range e.Keys {
			if k < 0 || k > 127 {
				v.addf(fmt.Sprintf("%s/keymap/%d/keys/%d", p, i, j), "must be 0 to 127")
			}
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
	if f, err := in.storedFilter(); err != nil {
		v.addf(p+"/filter", "%v", err)
	} else if f != nil {
		// The fields of a filter that is off have no effect, and must still
		// be valid (section 8). Only cutoff may then be absent.
		off := f.Mode == "" || f.Mode == "off"
		if !off && !filterModes[f.Mode] {
			v.addf(p+"/filter/mode", "unknown filter mode %q", f.Mode)
		}
		if off && f.Cutoff == nil {
			// Nothing to check.
		} else if f.Cutoff == nil || !(f.Cutoff.Hz > 0) || !finite(f.Cutoff.Hz) {
			v.addf(p+"/filter/cutoff", "is required, as a positive frequency in hz")
		}
		if !(f.Resonance >= 0 && f.Resonance <= 1) {
			v.addf(p+"/filter/resonance", "must be 0 to 1")
		}
		if f.Slope != 12 && f.Slope != 24 {
			v.addf(p+"/filter/slope", "must be 12 or 24")
		}
	}
	if t, err := in.TuningSettings(); err != nil {
		v.addf(p+"/tuning", "%v", err)
	} else if t != nil {
		if t.ReferenceHz != nil && !(*t.ReferenceHz > 0 && finite(*t.ReferenceHz)) {
			v.addf(p+"/tuning/referenceHz", "must be positive")
		}
		if len(t.Frequencies) > 128 {
			v.addf(p+"/tuning/frequencies", "must hold at most 128 entries")
		}
		for i, e := range t.Frequencies {
			if e.Key < 0 || e.Key > 127 {
				v.addf(fmt.Sprintf("%s/tuning/frequencies/%d/key", p, i), "must be 0 to 127")
			}
			if !(e.Hz > 0 && finite(e.Hz)) {
				v.addf(fmt.Sprintf("%s/tuning/frequencies/%d/hz", p, i), "must be positive")
			}
		}
	}
	for i := range in.Modulators {
		v.modulator(fmt.Sprintf("%s/modulators/%d", p, i), &in.Modulators[i])
	}
}

func (v *validator) modulator(p string, m *Modulator) {
	v.id(p+"/id", m.ID)
	if !modTypes[m.Type] {
		v.addf(p+"/type", "unknown modulator type %q", m.Type)
		return
	}
	if !modTargets[m.Target] {
		v.addf(p+"/target", "unknown target %q", m.Target)
	}
	// The range of amount depends on the target (section 9.2).
	switch m.Target {
	case "volume", "mod.amount":
		if !(m.Amount >= 0 && m.Amount <= 1) {
			v.addf(p+"/amount", "must be 0 to 1 for target %s", m.Target)
		}
	case "mod.rate":
		if !(m.Amount > 0) {
			v.addf(p+"/amount", "must be above 0 for target mod.rate")
		}
	}
	if strings.HasPrefix(m.Target, "mod.") && m.Of == "" {
		v.addf(p+"/of", "is required for a %s target", m.Target)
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
	case "tracking", "random":
		if m.Type == "tracking" {
			if m.Source != "note" && m.Source != "velocity" {
				v.addf(p+"/source", "must be note or velocity")
			}
			if m.In == nil {
				v.addf(p+"/in", "is required")
			}
		}
		if m.Out == nil {
			v.addf(p+"/out", "is required")
		} else {
			lo, hi := -1.0, 1.0
			if UnipolarTarget(m.Target) {
				lo = 0
			}
			for j, x := range m.Out {
				if !(x >= lo && x <= hi) {
					v.addf(fmt.Sprintf("%s/out/%d", p, j), "must lie within %v to %v, the range of v for target %s", lo, hi, m.Target)
				}
			}
		}
	case "adsr":
		if m.Attack == nil || m.Decay == nil || m.Release == nil || m.Sustain == nil {
			v.addf(p, "adsr needs attack, decay, sustain and release")
		} else if m.Sustain.Pair != nil || !(m.Sustain.Level >= 0 && m.Sustain.Level <= 1) {
			v.addf(p+"/sustain", "an adsr sustain must be a level from 0 to 1")
		}
	}
}

// points checks the shape of a point envelope. Time order and the range of the
// sustain and loop indices are docrules checks.
func (v *validator) points(p string, m *Modulator) {
	if len(m.Points) == 0 {
		v.addf(p+"/points", "must hold at least one point")
		return
	}
	beats := m.Points[0].Time.Beats != nil
	lo, hi := -1.0, 1.0
	if UnipolarTarget(m.Target) {
		lo = 0
	}
	for i, pt := range m.Points {
		if (pt.Time.Beats != nil) != beats {
			v.addf(fmt.Sprintf("%s/points/%d/time", p, i), "all points must use the same time unit")
		}
		if !(pt.Value >= lo && pt.Value <= hi) {
			v.addf(fmt.Sprintf("%s/points/%d/value", p, i), "must lie within %v to %v, the range of v for target %s", lo, hi, m.Target)
		}
	}
	if m.Points[0].Time.Sec(60) != 0 {
		v.addf(p+"/points/0/time", "the first point's time must be zero")
	}
	if s := m.Sustain; s != nil {
		switch {
		case s.Pair != nil:
			if s.Pair[0] > s.Pair[1] {
				v.addf(p+"/sustain", "sustain pair must be point indices [i, j] with i <= j")
			}
		case s.Index == nil:
			v.addf(p+"/sustain", "must be a point index or a pair of indices")
		}
	}
}

func finite(f float64) bool { return !math.IsNaN(f) && !math.IsInf(f, 0) }

// ErrSkipped is returned when an instrument requires an extension or a feature
// the reader does not implement.
var ErrSkipped = errors.New("instrument requires an extension or feature this reader does not implement")

// Instrument finds an instrument by id. It honours requires: an instrument
// listing an extension key not in supported is skipped. This package is a full
// player, so every feature of this version counts as implemented, and only a
// feature name from a later version makes it skip the instrument, whatever
// supported holds.
func (d *Document) Instrument(id string, supported map[string]bool) (*Instrument, error) {
	for i := range d.Instruments {
		in := &d.Instruments[i]
		if in.ID != id {
			continue
		}
		if k := in.UnknownFeature(); k != "" {
			return nil, fmt.Errorf("%w: %s", ErrSkipped, k)
		}
		for _, k := range in.Requires {
			if docrules.IsFeature(k) {
				continue
			}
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
