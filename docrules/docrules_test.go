package docrules

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// validDir holds the documents the schema tests accept. Every one must also
// pass these rules.
const validDir = "../schema/tests/1.0.1/valid"

func TestValidDocuments(t *testing.T) {
	paths, _ := filepath.Glob(filepath.Join(validDir, "*.json"))
	examples, _ := filepath.Glob("../examples/*/*.json")
	for _, p := range examples {
		// Each example's document is named after its folder; the other JSON
		// files there hold notes for the renderer.
		if filepath.Base(p) == filepath.Base(filepath.Dir(p))+".json" {
			paths = append(paths, p)
		}
	}
	if len(paths) == 0 {
		t.Fatal("no valid documents found")
	}
	for _, p := range paths {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if probs := Check(raw, Options{}); len(probs) > 0 {
			t.Errorf("%s: want no problems, got %v", p, probs)
		}
	}
}

type invalidCase struct {
	Description string           `json:"description"`
	Base        string           `json:"base"`
	Want        string           `json:"want"`
	Patch       []map[string]any `json:"patch"`
}

// TestInvalidDocuments patches a valid document to break one rule, and checks
// that the file is rejected for that rule alone.
func TestInvalidDocuments(t *testing.T) {
	raw, err := os.ReadFile("testdata/invalid.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []invalidCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for _, tc := range cases {
		t.Run(tc.Description, func(t *testing.T) {
			base, err := os.ReadFile(filepath.Join(validDir, tc.Base))
			if err != nil {
				t.Fatal(err)
			}
			var doc any
			if err := json.Unmarshal(base, &doc); err != nil {
				t.Fatal(err)
			}
			for _, op := range tc.Patch {
				doc = applyPatch(t, doc, op)
			}
			patched, err := json.Marshal(doc)
			if err != nil {
				t.Fatal(err)
			}
			probs := Check(patched, Options{})
			if len(probs) == 0 {
				t.Fatalf("want a problem at %s, got none", tc.Want)
			}
			for _, p := range probs {
				if p.Path != tc.Want {
					t.Errorf("want problems only at %s, got %s", tc.Want, p)
				}
			}
		})
	}
}

// applyPatch applies one JSON Patch (RFC 6902) add, replace or remove.
func applyPatch(t *testing.T, doc any, op map[string]any) any {
	t.Helper()
	path, _ := op["path"].(string)
	parts := strings.Split(path, "/")[1:]
	var walk func(node any, parts []string) any
	walk = func(node any, parts []string) any {
		key := parts[0]
		last := len(parts) == 1
		switch n := node.(type) {
		case map[string]any:
			if !last {
				n[key] = walk(n[key], parts[1:])
				return n
			}
			if op["op"] == "remove" {
				delete(n, key)
			} else {
				n[key] = op["value"]
			}
			return n
		case []any:
			i := len(n)
			if key != "-" {
				var err error
				if i, err = strconv.Atoi(key); err != nil {
					t.Fatalf("bad index %q in %s", key, path)
				}
			}
			if !last {
				n[i] = walk(n[i], parts[1:])
				return n
			}
			switch op["op"] {
			case "add":
				return append(n[:i], append([]any{op["value"]}, n[i:]...)...)
			case "replace":
				n[i] = op["value"]
			case "remove":
				return append(n[:i], n[i+1:]...)
			}
			return n
		}
		t.Fatalf("cannot patch %s", path)
		return nil
	}
	return walk(doc, parts)
}

func TestImplements(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(validDir, "dusty-kit.json"))
	if err != nil {
		t.Fatal(err)
	}
	full := map[string]bool{"org.example.granular": true}
	for _, f := range Features {
		full[f] = true
	}
	if probs := Check(raw, Options{Implements: full}); len(probs) > 0 {
		t.Errorf("want no problems, got %v", probs)
	}
	delete(full, "org.example.granular")
	probs := Check(raw, Options{Implements: full})
	if len(probs) != 1 || probs[0].Path != "/instruments/1/requires/4" {
		t.Errorf("want one problem at /instruments/1/requires/4, got %v", probs)
	}
	// A core player implements no feature: both instruments need one.
	probs = Check(raw, Options{Implements: map[string]bool{"org.example.granular": true}})
	if len(probs) != 5 {
		t.Errorf("a core reader: want 5 problems, one per feature listed, got %v", probs)
	}
}

func TestStreamInfo(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(validDir, "dusty-kit.json"))
	if err != nil {
		t.Fatal(err)
	}
	match := StreamInfo{SampleRate: 44100, Channels: 2, BitsPerSample: 24, Frames: 529200, MD5: "9e107d9d372bb6826bd81d3542a419d6"}
	if probs := Check(raw, Options{StreamInfo: &match}); len(probs) > 0 {
		t.Errorf("want no problems, got %v", probs)
	}
	differ := StreamInfo{SampleRate: 48000, Channels: 1, BitsPerSample: 16, Frames: 1, MD5: "00112233445566778899aabbccddeeff"}
	probs := Check(raw, Options{StreamInfo: &differ})
	got := map[string]bool{}
	for _, p := range probs {
		got[p.Path] = true
	}
	for _, f := range []string{"sampleRate", "channels", "bitsPerSample", "frames", "md5"} {
		if !got["/audio/"+f] {
			t.Errorf("want a problem at /audio/%s, got %v", f, probs)
		}
	}
}

func TestDocumentLevel(t *testing.T) {
	for _, tc := range []struct {
		name string
		raw  string
	}{
		{"not JSON", `{"format":`},
		{"not an object", `[]`},
		{"trailing data", `{} {}`},
		{"byte order mark", "\uFEFF{}"},
		{"invalid UTF-8", "{\"a\":\"\xff\"}"},
	} {
		if probs := Check([]byte(tc.raw), Options{}); len(probs) == 0 {
			t.Errorf("%s: want a problem, got none", tc.name)
		}
	}
}

// TestWrongShapes checks that values of the wrong type are left to the schema
// rather than crashing the checker.
func TestWrongShapes(t *testing.T) {
	raw := `{"audio":"x","regions":[1,{"id":3,"start":"a","end":null,"loop":[]}],
		"instruments":[{"keymap":{"a":1},"tuning":[],"modulators":[{"of":1},{"type":"points","points":[{"time":{"beats":[1,0]}},{"time":"x"}],"sustain":"a","loop":[1]}]},"x"],
		"meta":{"license":3,"tags":"x","url":[]}}`
	if probs := Check([]byte(raw), Options{StreamInfo: &StreamInfo{}, Implements: map[string]bool{}}); len(probs) != 0 {
		t.Errorf("want no problems from shape errors, got %v", probs)
	}
}

func TestValidSPDX(t *testing.T) {
	for _, s := range []string{
		"MIT",
		"mit",
		"CC0-1.0",
		"GPL-2.0-or-later WITH Classpath-exception-2.0",
		"Apache-2.0 OR MIT",
		"(MIT OR Apache-2.0) AND CC-BY-4.0",
		"mit or apache-2.0",
		"LicenseRef-My-Own.1",
		"DocumentRef-spdx-tool-1.2:LicenseRef-MIT-Style-2",
		"LGPL-2.1+",
		"GPL-2.0", // deprecated, still valid
		"GPL-3.0-only WITH AdditionRef-my-exception",
		"((MIT))",
	} {
		if err := ValidSPDX(s); err != nil {
			t.Errorf("%q: want valid, got %v", s, err)
		}
	}
	for _, s := range []string{
		"",
		"   ",
		"Public Domain",
		"MIT OR",
		"AND MIT",
		"MIT Apache-2.0",
		"(MIT",
		"MIT)",
		"MIT WITH",
		"MIT WITH MIT",
		"MIT And Apache-2.0",
		"LicenseRef-",
		"LicenseRef-a_b",
		"MIT/X11",
		"MIT\u00a0OR Apache-2.0",
		"()",
	} {
		if err := ValidSPDX(s); err == nil {
			t.Errorf("%q: want invalid, got valid", s)
		}
	}
}

func TestInstrumentFeatures(t *testing.T) {
	raw := []byte(`{"format":"OSIF","version":"0.1.0","regions":[{"id":"r","start":0,"end":10,"sustainLoop":{"start":0,"end":5}}],
	"instruments":[
	  {"id":"core","keymap":[],"voice":{"maxVoices":1},"filter":{"mode":"off"},"modulators":[
	    {"id":"a","type":"adsr","target":"volume"},{"id":"p","type":"ahd","target":"pan"},
	    {"id":"v","type":"lfo","target":"pitch","shape":"rampDown","trigger":"retrigger","phase":0}]},
	  {"id":"all","keymap":[{"keys":[0,1],"region":"r"}],"voice":{"maxVoices":4},"modulators":[
	    {"id":"c","type":"lfo","target":"cutoff","shape":"sine"},{"id":"t","type":"tracking","target":"pan"}]},
	  {"id":"vib","keymap":[],"modulators":[{"id":"v","type":"lfo","target":"pitch","shape":"sine","phase":0.25}]}]}`)
	got, err := InstrumentFeatures(raw)
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{{}, {FeatureFilter, FeatureModulation, FeaturePolyphony, FeatureSustainLoop}, {FeatureModulation}}
	for i := range want {
		if strings.Join(got[i], ",") != strings.Join(want[i], ",") {
			t.Errorf("instrument %d: got %v, want %v", i, got[i], want[i])
		}
	}
	// A 0.1.0 document declares no features, so Check does not ask for them.
	if probs := Check(raw, Options{}); len(probs) > 0 {
		t.Errorf("0.1.0 document: want no problems, got %v", probs)
	}
}

// TestLaterFeatureUnchecked checks that an instrument requiring a feature of a
// later version is not looked into, apart from its id and requires.
func TestLaterFeatureUnchecked(t *testing.T) {
	doc := func(inst string) []byte {
		return []byte(`{"format":"OSIF","version":"1.1.0",
			"audio":{"sampleRate":44100,"channels":1,"bitsPerSample":16,"frames":10,"md5":"9e107d9d372bb6826bd81d3542a419d6"},
			"regions":[{"id":"a","start":0,"end":10}],"instruments":[` + inst + `]}`)
	}
	// Overlapping keys, a missing region and an undeclared filter: all errors
	// in an instrument of this version.
	body := `"keymap":[{"keys":[0,60],"region":"a"},{"keys":[50,70],"region":"nope"}],"filter":{"mode":"lowpass","cutoff":{"hz":500}}`
	if probs := Check(doc(`{"id":"i","requires":["osif.grain"],`+body+`}`), Options{}); len(probs) > 0 {
		t.Errorf("want the instrument left unchecked, got %v", probs)
	}
	if probs := Check(doc(`{"id":"i",`+body+`}`), Options{}); len(probs) < 3 {
		t.Errorf("want three problems without the later feature, got %v", probs)
	}
	// A reader that says what it implements is told the instrument is skipped.
	probs := Check(doc(`{"id":"i","requires":["osif.grain"],`+body+`}`), Options{Implements: map[string]bool{}})
	if len(probs) != 1 || probs[0].Path != "/instruments/0/requires/0" {
		t.Errorf("want one problem at /instruments/0/requires/0, got %v", probs)
	}
	feats, err := InstrumentFeatures(doc(`{"id":"i","requires":["osif.grain"],` + body + `}`))
	if err != nil || len(feats) != 1 || len(feats[0]) != 0 {
		t.Errorf("want no features worked out for a skipped instrument, got %v, %v", feats, err)
	}
	if UnknownFeature([]string{"osif.filter", "org.example.x"}) != "" || UnknownFeature([]string{"osif.filter", "osif.grain"}) != "osif.grain" {
		t.Error("UnknownFeature")
	}
}
