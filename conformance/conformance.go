// Package conformance holds the OSIF conformance test vectors of section 11
// and the code that produces and checks them.
//
// Each case in cases.json names an OSIF file, an instrument, a tempo, an
// output sample rate, a control rate and a list of notes. Its expected result,
// in expected/<name>.json, is the reference renderer's trace: the region and
// loop frames, key frequency and pitch ratio of every voice, and the value of
// every modulator and every target at each control tick.
//
// Regenerate the vectors with
//
//	go run ./conformance/gen
//
// and check the renderer against them with go test ./conformance.
package conformance

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/thetanil/osif/v2/osif"
	"github.com/thetanil/osif/v2/osifmeta"
	"github.com/thetanil/osif/v2/render"
)

// Manifest is the contents of cases.json.
type Manifest struct {
	Version string `json:"version"`
	Cases   []Case `json:"cases"`
}

// Case is one test vector's input.
type Case struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	// File is the OSIF file, relative to the conformance directory.
	File string `json:"file"`
	// Instrument is an instrument id; empty means the file's first instrument.
	Instrument string `json:"instrument,omitempty"`
	// Tempo in BPM; zero means the instrument's referenceTempo, else 125.
	Tempo       float64 `json:"tempo,omitempty"`
	SampleRate  int     `json:"sampleRate"`
	ControlRate float64 `json:"controlRate"`
	// NotesFile, relative to the conformance directory, holds notes in the
	// same form as Notes. Its notes come after Notes.
	NotesFile string     `json:"notesFile,omitempty"`
	Notes     []NoteSpec `json:"notes,omitempty"`
}

// NoteSpec is a note with times as time values, {"seconds": s} or
// {"beats": [n, d]}, as in the notes files of osif-render.
type NoteSpec struct {
	Key      int                 `json:"key"`
	Velocity *float64            `json:"velocity,omitempty"`
	Start    osifmeta.TimeValue  `json:"start"`
	Duration *osifmeta.TimeValue `json:"duration,omitempty"`
}

// Expected is the contents of expected/<name>.json.
type Expected struct {
	Case    string           `json:"case"`
	Ignored []render.Ignored `json:"ignored"`
	Trace   *render.Trace    `json:"trace"`
}

// LoadManifest reads cases.json from dir.
func LoadManifest(dir string) (*Manifest, error) {
	b, err := os.ReadFile(filepath.Join(dir, "cases.json"))
	if err != nil {
		return nil, err
	}
	m := &Manifest{}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(m); err != nil {
		return nil, fmt.Errorf("cases.json: %w", err)
	}
	seen := map[string]bool{}
	for _, c := range m.Cases {
		if seen[c.Name] {
			return nil, fmt.Errorf("cases.json: duplicate case %q", c.Name)
		}
		seen[c.Name] = true
	}
	return m, nil
}

// Run renders a case with the reference renderer.
func Run(dir string, c Case) (*Expected, error) {
	f, err := osif.ReadFile(filepath.Join(dir, c.File))
	if err != nil {
		return nil, err
	}
	inst := c.Instrument
	if inst == "" {
		if len(f.Doc.Instruments) == 0 {
			return nil, fmt.Errorf("%s has no instruments", c.File)
		}
		inst = f.Doc.Instruments[0].ID
	}
	bpm := c.Tempo
	if bpm == 0 {
		bpm = render.DefaultTempo
		for _, in := range f.Doc.Instruments {
			if in.ID == inst && in.ReferenceTempo != nil {
				bpm = in.ReferenceTempo.BPM
			}
		}
	}
	specs := c.Notes
	if c.NotesFile != "" {
		b, err := os.ReadFile(filepath.Join(dir, c.NotesFile))
		if err != nil {
			return nil, err
		}
		var more []NoteSpec
		if err := json.Unmarshal(b, &more); err != nil {
			return nil, fmt.Errorf("%s: %w", c.NotesFile, err)
		}
		specs = append(append([]NoteSpec{}, specs...), more...)
	}
	notes := make([]render.Note, len(specs))
	for i, n := range specs {
		vel, dur := 1.0, 60/bpm
		if n.Velocity != nil {
			vel = *n.Velocity
		}
		if n.Duration != nil {
			dur = n.Duration.SecondsAt(bpm)
		}
		notes[i] = render.Note{Key: n.Key, Velocity: vel, Start: n.Start.SecondsAt(bpm), Duration: dur}
	}
	res, err := render.Render(f, inst, notes, render.Options{
		Tempo: bpm, SampleRate: c.SampleRate, TraceRate: c.ControlRate,
	})
	if err != nil {
		return nil, err
	}
	ig := res.Ignored
	if ig == nil {
		ig = []render.Ignored{}
	}
	return &Expected{Case: c.Name, Ignored: ig, Trace: res.Trace}, nil
}

// ExpectedPath is where the expected result of a case is stored.
func ExpectedPath(dir, name string) string {
	return filepath.Join(dir, "expected", name+".json")
}

// ReadExpected reads the stored expected result of a case.
func ReadExpected(dir, name string) (*Expected, error) {
	b, err := os.ReadFile(ExpectedPath(dir, name))
	if err != nil {
		return nil, err
	}
	e := &Expected{}
	if err := json.Unmarshal(b, e); err != nil {
		return nil, fmt.Errorf("%s: %w", ExpectedPath(dir, name), err)
	}
	return e, nil
}
