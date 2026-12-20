// Command gen regenerates the OSIF conformance test vectors: it builds the
// synthetic source files, renders every case in cases.json with the reference
// renderer, and writes the expected traces and the generator vectors.
//
//	go run ./conformance/gen
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"

	"github.com/thetanil/osif/conformance"
	"github.com/thetanil/osif/osif"
)

func main() {
	dir := flag.String("dir", "conformance", "the conformance directory")
	flag.Parse()
	if err := run(*dir); err != nil {
		fmt.Fprintln(os.Stderr, "gen:", err)
		os.Exit(1)
	}
}

func run(dir string) error {
	if err := buildSynth(dir); err != nil {
		return err
	}
	m, err := conformance.LoadManifest(dir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(dir, "expected"), 0o755); err != nil {
		return err
	}
	keep := map[string]bool{}
	for _, c := range m.Cases {
		e, err := conformance.Run(dir, c)
		if err != nil {
			return fmt.Errorf("case %s: %w", c.Name, err)
		}
		if err := write(conformance.ExpectedPath(dir, c.Name), e); err != nil {
			return err
		}
		keep[c.Name+".json"] = true
		n := 0
		for _, v := range e.Trace.Voices {
			n += len(v.Points)
		}
		fmt.Fprintf(os.Stderr, "%-22s %2d voices, %5d control points\n", c.Name, len(e.Trace.Voices), n)
	}
	// Remove vectors of cases that no longer exist.
	old, _ := filepath.Glob(filepath.Join(dir, "expected", "*.json"))
	for _, p := range old {
		if !keep[filepath.Base(p)] {
			if err := os.Remove(p); err != nil {
				return err
			}
		}
	}
	var vecs []conformance.RNGVector
	for _, in := range conformance.RNGInputs {
		vecs = append(vecs, conformance.MakeRNGVector(in[0], in[1], in[2], conformance.RNGOutputs))
	}
	return write(filepath.Join(dir, "rng.json"), map[string]any{"vectors": vecs})
}

func write(path string, v any) error {
	b, err := conformance.Format(v, 100)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

// buildSynth makes sources/synth.osif.flac from sources/synth.json and a
// generated signal: 2 seconds of mono 16-bit audio at 8 kHz, a 250 Hz sine for
// the first second and a 500 Hz sine for the second. The traces do not depend
// on the audio, only on its length and rate.
func buildSynth(dir string) error {
	const rate, frames = 8000, 16000
	s := make([]int32, frames)
	for i := range s {
		hz := 250.0
		if i >= frames/2 {
			hz = 500
		}
		s[i] = int32(math.Round(16384 * math.Sin(2*math.Pi*hz*float64(i)/rate)))
	}
	audio, err := osif.EncodePCM([][]int32{s}, rate, 16)
	if err != nil {
		return err
	}
	a, err := osif.StreamInfoAudio(audio)
	if err != nil {
		return err
	}
	src := filepath.Join(dir, "sources", "synth.json")
	raw, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return fmt.Errorf("%s: %w", src, err)
	}
	doc["audio"] = a
	enc, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	file, err := osif.Embed(audio, enc)
	if err != nil {
		return err
	}
	out := filepath.Join(dir, "sources", "synth.osif.flac")
	if err := os.WriteFile(out, file, 0o644); err != nil {
		return err
	}
	if _, err := osif.ReadFile(out); err != nil {
		return errors.Join(fmt.Errorf("%s does not read back", out), err)
	}
	return nil
}
