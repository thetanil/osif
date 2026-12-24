package conformance

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/thetanil/osif/v2/osif"
	"github.com/thetanil/osif/v2/osifmeta"
	"github.com/thetanil/osif/v2/rng"
)

// tolerance is the largest absolute difference allowed between a rendered
// control value and its vector. The vectors are written with every digit, so
// the reference renderer matches them exactly on most platforms; the margin
// allows for fused multiply-add on others.
const tolerance = 1e-9

// TestVectors renders every case and compares it with its expected trace.
func TestVectors(t *testing.T) {
	m, err := LoadManifest(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range m.Cases {
		t.Run(c.Name, func(t *testing.T) {
			got, err := Run(".", c)
			if err != nil {
				t.Fatal(err)
			}
			want, err := ReadExpected(".", c.Name)
			if err != nil {
				t.Fatal(err)
			}
			for _, d := range diff(generic(t, want), generic(t, got), "") {
				t.Error(d)
			}
		})
	}
}

// TestNoStaleVectors checks that every expected file belongs to a case.
func TestNoStaleVectors(t *testing.T) {
	m, err := LoadManifest(".")
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, c := range m.Cases {
		names[c.Name+".json"] = true
	}
	files, _ := filepath.Glob(filepath.Join("expected", "*.json"))
	for _, f := range files {
		if !names[filepath.Base(f)] {
			t.Errorf("%s has no case in cases.json; run go run ./conformance/gen", f)
		}
	}
}

// TestSynthSource checks that the packed synthetic file holds the document in
// sources/synth.json, so an edit to the JSON is not left unpacked.
func TestSynthSource(t *testing.T) {
	f, err := osif.ReadFile(filepath.Join("sources", "synth.osif.flac"))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join("sources", "synth.json"))
	if err != nil {
		t.Fatal(err)
	}
	want := &osifmeta.Document{}
	if err := json.Unmarshal(raw, want); err != nil {
		t.Fatal(err)
	}
	want.Audio = f.Doc.Audio
	if !reflect.DeepEqual(generic(t, want), generic(t, f.Doc)) {
		t.Error("sources/synth.osif.flac does not match sources/synth.json; run go run ./conformance/gen")
	}
}

// TestRNGVectors checks rng.json against the generator of section 9.7.
func TestRNGVectors(t *testing.T) {
	b, err := os.ReadFile("rng.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Vectors []RNGVector `json:"vectors"`
	}
	if err := json.Unmarshal(b, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Vectors) != len(RNGInputs) {
		t.Fatalf("rng.json has %d vectors, want %d", len(file.Vectors), len(RNGInputs))
	}
	for _, v := range file.Vectors {
		g := rng.New(v.Seed, v.NoteIndex, v.ModulatorIndex)
		for i, s := range v.Outputs {
			want, err := ParseOutput(s)
			if err != nil {
				t.Fatal(err)
			}
			if got := g.Next(); got != want {
				t.Errorf("seed=%d noteIndex=%d modulatorIndex=%d output %d: got %#08x, want %s",
					v.Seed, v.NoteIndex, v.ModulatorIndex, i, got, s)
			}
			if rng.Unit(want) != v.Unit[i] {
				t.Errorf("seed=%d output %d: unit %v, want %v", v.Seed, i, v.Unit[i], rng.Unit(want))
			}
		}
	}
}

// generic round-trips v through JSON, so comparisons see exactly what a
// vector file holds.
func generic(t *testing.T, v any) any {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var g any
	if err := json.Unmarshal(b, &g); err != nil {
		t.Fatal(err)
	}
	return g
}

// diff lists the differences between two decoded JSON values, at most 20.
func diff(want, got any, path string) []string {
	var out []string
	var walk func(w, g any, p string)
	walk = func(w, g any, p string) {
		if len(out) >= 20 {
			return
		}
		switch w := w.(type) {
		case map[string]any:
			g, ok := g.(map[string]any)
			if !ok {
				out = append(out, fmt.Sprintf("%s: got %v, want an object", p, g))
				return
			}
			for k := range w {
				if _, ok := g[k]; !ok {
					out = append(out, fmt.Sprintf("%s/%s: missing", p, k))
				}
			}
			for k := range g {
				if _, ok := w[k]; !ok {
					out = append(out, fmt.Sprintf("%s/%s: unexpected", p, k))
				}
			}
			for k, wv := range w {
				if gv, ok := g[k]; ok {
					walk(wv, gv, p+"/"+k)
				}
			}
		case []any:
			g, ok := g.([]any)
			if !ok || len(g) != len(w) {
				out = append(out, fmt.Sprintf("%s: got %d items, want %d", p, lenOf(g), len(w)))
				return
			}
			for i := range w {
				walk(w[i], g[i], fmt.Sprintf("%s/%d", p, i))
			}
		case float64:
			g, ok := g.(float64)
			if !ok || math.Abs(g-w) > tolerance {
				out = append(out, fmt.Sprintf("%s: got %v, want %v", p, g, w))
			}
		default:
			if !reflect.DeepEqual(w, g) {
				out = append(out, fmt.Sprintf("%s: got %v, want %v", p, g, w))
			}
		}
	}
	walk(want, got, path)
	return out
}

func lenOf(v any) int {
	if a, ok := v.([]any); ok {
		return len(a)
	}
	return -1
}
