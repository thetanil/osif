// Package osifmeta holds the parts of OSIF that need no FLAC codec: the document
// model and its validation, reading a file's header, and writing a document
// into a FLAC stream that is already encoded. Importing it does not build a
// codec into the program.
//
// Package osif builds on it to decode and encode audio.
package osifmeta

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"

	"github.com/thetanil/osif/v2/docrules"
)

// The values of the document's enumerations. The fields that hold them are
// strings, so a value from a later version can be read and reported.
const (
	// Modulator.Type (section 9.1).
	TypePoints   = "points"
	TypeAHD      = "ahd"
	TypeADSR     = "adsr"
	TypeLFO      = "lfo"
	TypeTracking = "tracking"
	TypeRandom   = "random"

	// Modulator.Target (section 9.2).
	TargetVolume    = "volume"
	TargetPan       = "pan"
	TargetPitch     = "pitch"
	TargetCutoff    = "cutoff"
	TargetResonance = "resonance"
	TargetModAmount = "mod.amount"
	TargetModRate   = "mod.rate"

	// Modulator.Shape of an lfo (section 9.5).
	ShapeSine     = "sine"
	ShapeTriangle = "triangle"
	ShapeSquare   = "square"
	ShapeRampUp   = "rampUp"
	ShapeRampDown = "rampDown"
	ShapeRandom   = "random"

	// Modulator.Trigger of an lfo (section 9.5). Empty means TriggerRetrigger.
	TriggerFree      = "free"
	TriggerRetrigger = "retrigger"
	TriggerOnce      = "once"

	// Modulator.Source of a tracking modulator (section 9.6).
	SourceKey      = "key"
	SourceVelocity = "velocity"

	// Loop.Mode (section 5). Empty means LoopForward.
	LoopForward  = "forward"
	LoopPingPong = "pingpong"

	// Filter.Mode (section 8). Empty means FilterOff.
	FilterOff      = "off"
	FilterLowpass  = "lowpass"
	FilterHighpass = "highpass"
	FilterBandpass = "bandpass"
	FilterNotch    = "notch"
)

// Document is the JSON object stored in a file (section 4). Unknown fields are
// ignored, as the specification requires within a major version.
//
// The model has one form, that of version 2, whatever Version says. Version 2
// renamed two things and changed nothing else (section 4, Versioning), and
// decoding a document of version 1 or of the 0.1.0 draft applies the renames:
//
//   - voice.fadeout becomes Voice.FadeOut.
//   - A tracking source of "note" becomes SourceKey.
//
// A name of the other version is not read as its counterpart. In a version 2
// document "fadeout" is an unknown field, which a reader ignores, and "note"
// is an unknown source, which Validate rejects.
//
// Encoding a Document writes the names of version 2. Set Version to a version
// 2 number before writing out a document that was read from an older file.
type Document struct {
	Format      string                     `json:"format"`
	Version     string                     `json:"version"`
	Audio       Audio                      `json:"audio"`
	Regions     []Region                   `json:"regions"`
	Instruments []Instrument               `json:"instruments"`
	Annotations map[string]json.RawMessage `json:"annotations,omitempty"`
	Meta        json.RawMessage            `json:"meta,omitempty"`
	Extensions  map[string]json.RawMessage `json:"extensions,omitempty"`
}

// Audio describes the audio of a file: the document's audio object, and the
// same values as STREAMINFO gives them (section 3, Integrity). A reader checks
// that the two are equal.
type Audio struct {
	SampleRate    int   `json:"sampleRate"` // in Hz
	Channels      int   `json:"channels"`
	BitsPerSample int   `json:"bitsPerSample"`
	Frames        int64 `json:"frames"` // samples per channel
	// MD5 is the signature of the decoded audio, as 32 hexadecimal digits.
	MD5 string `json:"md5"`
}

// Region is a range of frames with optional loops and a root pitch (section 5).
type Region struct {
	ID          string                     `json:"id"`
	Name        string                     `json:"name,omitempty"`
	Start       int64                      `json:"start"`
	End         int64                      `json:"end"`
	Gain        *float64                   `json:"gain,omitempty"`
	Pan         float64                    `json:"pan,omitempty"`
	Pitched     *bool                      `json:"pitched,omitempty"`
	OneShot     bool                       `json:"oneShot,omitempty"`
	Reverse     bool                       `json:"reverse,omitempty"`
	Root        *Root                      `json:"root,omitempty"`
	Loop        *Loop                      `json:"loop,omitempty"`
	SustainLoop *Loop                      `json:"sustainLoop,omitempty"`
	Annotations map[string]json.RawMessage `json:"annotations,omitempty"`
	Extensions  map[string]json.RawMessage `json:"extensions,omitempty"`
}

// Length is the number of frames in the region.
func (r *Region) Length() int64 { return r.End - r.Start }

// GainOrDefault returns gain, default 1.
func (r *Region) GainOrDefault() float64 {
	if r.Gain == nil {
		return 1
	}
	return *r.Gain
}

// PitchedOrDefault returns pitched, default true.
func (r *Region) PitchedOrDefault() bool { return r.Pitched == nil || *r.Pitched }

// RootHz resolves the root pitch. Key and cents are always resolved in 12-TET
// with key 69 at 440 Hz. The default is key 60.
func (r *Region) RootHz() float64 {
	if r.Root == nil {
		return KeyHz12TET(60, 0)
	}
	if r.Root.Hz != nil {
		return *r.Root.Hz
	}
	key := 60
	if r.Root.Key != nil {
		key = *r.Root.Key
	}
	return KeyHz12TET(key, r.Root.Cents)
}

// Root is either {"hz": n} or {"key": k, "cents": c}.
type Root struct {
	Hz    *float64 `json:"hz,omitempty"`
	Key   *int     `json:"key,omitempty"`
	Cents float64  `json:"cents,omitempty"`
}

// Loop is a loop inside a region, in frames relative to the region start.
type Loop struct {
	Start int64  `json:"start"`
	End   int64  `json:"end"`
	Mode  string `json:"mode,omitempty"`
}

// PingPong reports whether the loop mode is pingpong. The default is forward.
func (l *Loop) PingPong() bool { return l.Mode == LoopPingPong }

// Instrument is a keymap plus playback settings (section 6).
type Instrument struct {
	ID             string                     `json:"id"`
	Name           string                     `json:"name,omitempty"`
	ShortName      string                     `json:"shortName,omitempty"`
	Volume         *float64                   `json:"volume,omitempty"`
	Pan            float64                    `json:"pan,omitempty"`
	Keymap         []KeymapEntry              `json:"keymap"`
	Tuning         *Tuning                    `json:"tuning,omitempty"`
	Voice          *Voice                     `json:"voice,omitempty"`
	Filter         *Filter                    `json:"filter,omitempty"`
	Modulators     []Modulator                `json:"modulators,omitempty"`
	Seed           *uint32                    `json:"seed,omitempty"`
	ReferenceTempo *Tempo                     `json:"referenceTempo,omitempty"`
	Requires       []string                   `json:"requires,omitempty"`
	Annotations    map[string]json.RawMessage `json:"annotations,omitempty"`
	Extensions     map[string]json.RawMessage `json:"extensions,omitempty"`

	// later holds the whole stored object of an instrument that requires a
	// feature of a later version. See UnknownFeature.
	later json.RawMessage
}

// UnknownFeature returns the feature of a later version that the instrument
// requires, or "" when it requires none. A reader skips such an instrument
// without checking the rest of it, because it may hold values that this
// version does not define (section 4, Feature levels).
func (in *Instrument) UnknownFeature() string {
	return docrules.UnknownFeature(in.Requires)
}

// UnmarshalJSON decodes an instrument. One that requires a feature of a later
// version keeps only its id and requires, so that a value this version does
// not know cannot fail the document. Its stored object is kept and written
// back by MarshalJSON.
func (in *Instrument) UnmarshalJSON(b []byte) error {
	var head struct {
		ID       string   `json:"id"`
		Requires []string `json:"requires"`
	}
	if err := json.Unmarshal(b, &head); err == nil && docrules.UnknownFeature(head.Requires) != "" {
		*in = Instrument{ID: head.ID, Requires: head.Requires, later: bytes.Clone(b)}
		return nil
	}
	type plain Instrument
	return json.Unmarshal(b, (*plain)(in))
}

// MarshalJSON encodes an instrument, and writes one that requires a feature
// of a later version as it was stored.
func (in Instrument) MarshalJSON() ([]byte, error) {
	if in.later != nil {
		return in.later, nil
	}
	type plain Instrument
	return json.Marshal(plain(in))
}

// VolumeOrDefault returns volume, default 1.
func (in *Instrument) VolumeOrDefault() float64 {
	if in.Volume == nil {
		return 1
	}
	return *in.Volume
}

// SeedOrDefault returns seed, default 0.
func (in *Instrument) SeedOrDefault() uint32 {
	if in.Seed == nil {
		return 0
	}
	return *in.Seed
}

// MaxVoicesOrDefault returns voice.maxVoices, default 1.
func (in *Instrument) MaxVoicesOrDefault() int {
	if in.Voice == nil || in.Voice.MaxVoices == nil {
		return 1
	}
	return *in.Voice.MaxVoices
}

// VelocityAmountOrDefault returns voice.velocityAmount, default 1.
func (in *Instrument) VelocityAmountOrDefault() float64 {
	if in.Voice == nil || in.Voice.VelocityAmount == nil {
		return 1
	}
	return *in.Voice.VelocityAmount
}

// RegionForKey returns the region id mapped to key, or "".
func (in *Instrument) RegionForKey(key int) string {
	for _, e := range in.Keymap {
		if key >= e.Keys[0] && key <= e.Keys[1] {
			return e.Region
		}
	}
	return ""
}

// KeymapEntry assigns an inclusive key range to a region.
type KeymapEntry struct {
	Keys   [2]int `json:"keys"`
	Region string `json:"region"`
}

// Voice sets voice behaviour (section 7).
type Voice struct {
	MaxVoices      *int       `json:"maxVoices,omitempty"`
	FadeOut        *TimeValue `json:"fadeOut,omitempty"`
	VelocityAmount *float64   `json:"velocityAmount,omitempty"`

	// fadeoutV1 holds "fadeout", the name of FadeOut before version 2, until
	// ParseDocument knows the document's version.
	fadeoutV1 *TimeValue
}

// UnmarshalJSON decodes the voice object, and keeps the fadeout under its
// version 1 name aside for ParseDocument.
func (v *Voice) UnmarshalJSON(b []byte) error {
	type plain Voice
	aux := struct {
		*plain
		FadeoutV1 *TimeValue `json:"fadeout"`
	}{plain: (*plain)(v)}
	if err := json.Unmarshal(b, &aux); err != nil {
		return err
	}
	v.fadeoutV1 = aux.FadeoutV1
	return nil
}

// Tempo is {"bpm": n}.
type Tempo struct {
	BPM float64 `json:"bpm"`
}

// Modulator is one control source driving one target (section 9). Fields of
// every type are flattened into one struct.
type Modulator struct {
	ID     string  `json:"id"`
	Type   string  `json:"type"`
	Target string  `json:"target"`
	Amount float64 `json:"amount"`
	Of     string  `json:"of,omitempty"`

	// points
	Points  []Point  `json:"points,omitempty"`
	Sustain *Sustain `json:"sustain,omitempty"`
	Loop    *[2]int  `json:"loop,omitempty"`

	// ahd, adsr (sustain level for adsr is decoded into Sustain.Level)
	Attack  *TimeValue `json:"attack,omitempty"`
	Hold    *TimeValue `json:"hold,omitempty"`
	Decay   *TimeValue `json:"decay,omitempty"`
	Release *TimeValue `json:"release,omitempty"`

	// lfo
	Shape   string     `json:"shape,omitempty"`
	Rate    *RateValue `json:"rate,omitempty"`
	Phase   float64    `json:"phase,omitempty"`
	Trigger string     `json:"trigger,omitempty"`
	FadeIn  *TimeValue `json:"fadeIn,omitempty"`

	// tracking, random
	Source string      `json:"source,omitempty"`
	In     *[2]float64 `json:"in,omitempty"`
	Out    *[2]float64 `json:"out,omitempty"`

	Extensions map[string]json.RawMessage `json:"extensions,omitempty"`
}

// Point is one point of a point envelope.
type Point struct {
	Time  TimeValue `json:"time"`
	Value float64   `json:"value"`
}

// Sustain is the polymorphic "sustain" field: an index or an [i, j] pair on a
// points modulator, or a level from 0 to 1 on an adsr.
type Sustain struct {
	Index  *int    // points: hold at this point
	Pair   *[2]int // points: loop between these points until note-off
	Level  float64 // adsr: sustain level
	isPair bool
}

// IsPair reports whether the sustain is a sustain loop.
func (s *Sustain) IsPair() bool { return s.isPair }

// UnmarshalJSON decodes a number as both Index and Level, since the modulator
// type decides which applies, and an array as Pair.
func (s *Sustain) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) > 0 && b[0] == '[' {
		var p [2]int
		if err := json.Unmarshal(b, &p); err != nil {
			return fmt.Errorf("sustain pair: %w", err)
		}
		s.Pair, s.isPair = &p, true
		return nil
	}
	var f float64
	if err := json.Unmarshal(b, &f); err != nil {
		return fmt.Errorf("sustain: %w", err)
	}
	s.Level = f
	if f == float64(int(f)) {
		i := int(f)
		s.Index = &i
	}
	return nil
}

// MarshalJSON encodes the pair, the index or the level, whichever is set, in
// that order.
func (s Sustain) MarshalJSON() ([]byte, error) {
	if s.Pair != nil {
		return json.Marshal(s.Pair)
	}
	if s.Index != nil {
		return json.Marshal(*s.Index)
	}
	return json.Marshal(s.Level)
}

// Filter is an instrument's filter (section 8).
type Filter struct {
	// Mode is one of the Filter constants. Empty means FilterOff.
	Mode   string     `json:"mode,omitempty"`
	Cutoff *Frequency `json:"cutoff,omitempty"`
	// Resonance runs from 0 to 1.
	Resonance float64 `json:"resonance,omitempty"`
	// Slope is 12 or 24 dB per octave. See SlopeOrDefault.
	Slope *int `json:"slope,omitempty"`
}

// Frequency is {"hz": n}.
type Frequency struct {
	Hz float64 `json:"hz"`
}

// Active reports whether the filter does anything: it is present and its mode
// is not off. The fields of a filter that is not active have no effect.
func (f *Filter) Active() bool { return f != nil && f.Mode != "" && f.Mode != FilterOff }

// SlopeOrDefault returns slope, default 12.
func (f *Filter) SlopeOrDefault() int {
	if f.Slope == nil {
		return 12
	}
	return *f.Slope
}

// Tuning is an instrument's key frequency map (section 6).
type Tuning struct {
	// ReferenceHz is the frequency of key 69 for keys not in Frequencies.
	// The default is 440.
	ReferenceHz *float64      `json:"referenceHz,omitempty"`
	Frequencies []TuningEntry `json:"frequencies,omitempty"`
}

// TuningEntry gives one key its frequency.
type TuningEntry struct {
	Key int     `json:"key"`
	Hz  float64 `json:"hz"`
}

// KeyHz is the frequency of key under the tuning map: its entry in
// frequencies, or else referenceHz (default 440) times 2^((key - 69)/12).
// A nil map is 12-tone equal temperament with key 69 at 440 Hz.
func (t *Tuning) KeyHz(key int) float64 {
	if t == nil {
		return KeyHz12TET(key, 0)
	}
	for _, f := range t.Frequencies {
		if f.Key == key {
			return f.Hz
		}
	}
	ref := 440.0
	if t.ReferenceHz != nil {
		ref = *t.ReferenceHz
	}
	return ref * math.Exp2(float64(key-69)/12)
}

// UnipolarTarget reports whether modulators on target produce values from 0
// to 1 (section 9.2). The others, pan and pitch, are bipolar.
func UnipolarTarget(target string) bool { return target != "pan" && target != "pitch" }
