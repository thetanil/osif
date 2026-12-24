package osifmeta

import (
	"encoding/json"
	"errors"
	"math"
	"strings"
	"testing"
)

// TestValidateDocument checks that Validate, called on a document built in
// code, runs the docrules checks as well as its own.
func TestValidateDocument(t *testing.T) {
	doc := &Document{
		Format: "OSIF", Version: "0.1.0",
		Audio: Audio{SampleRate: 44100, Channels: 1, BitsPerSample: 16, Frames: 100},
		Regions: []Region{
			{ID: "a", Start: 0, End: 50},
			{ID: "b", Start: 50, End: 200, Pan: 2},
		},
		Instruments: []Instrument{{ID: "i", Keymap: []KeymapEntry{
			{Keys: [2]int{0, 60}, Region: "a"},
			{Keys: [2]int{60, 127}, Region: "a"},
		}}},
	}
	err := Validate(doc)
	var ve *ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("got %v, want a ValidationError", err)
	}
	for _, want := range []string{
		"/regions/1/pan",               // osif
		"/regions/1/end",               // docrules: past audio.frames
		"/instruments/0/keymap/1/keys", // docrules: overlap
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("missing %s in:\n%v", want, err)
		}
	}
	doc.Regions[1].End, doc.Regions[1].Pan = 100, 0
	doc.Instruments[0].Keymap[1].Keys[0] = 61
	if err := Validate(doc); err != nil {
		t.Fatalf("fixed document: %v", err)
	}
}

func TestRequires(t *testing.T) {
	doc := &Document{Instruments: []Instrument{{ID: "g", Requires: []string{"org.example.granular"}}}}
	if _, err := doc.Instrument("g", nil); !errors.Is(err, ErrSkipped) {
		t.Fatalf("got %v", err)
	}
	if _, err := doc.Instrument("g", map[string]bool{"org.example.granular": true}); err != nil {
		t.Fatal(err)
	}
}

func TestRootAndTime(t *testing.T) {
	if hz := KeyHz12TET(69, 0); hz != 440 {
		t.Fatal(hz)
	}
	if hz := KeyHz12TET(57, 1200); math.Abs(hz-440) > 1e-9 {
		t.Fatal(hz)
	}
	r := Region{}
	if math.Abs(r.RootHz()-261.6255653) > 1e-6 {
		t.Fatal(r.RootHz())
	}
	var tv TimeValue
	if err := json.Unmarshal([]byte(`{"beats":[1,4]}`), &tv); err != nil {
		t.Fatal(err)
	}
	if s := tv.SecondsAt(120); s != 0.125 {
		t.Fatal(s)
	}
	for _, bad := range []string{`{"ms":3}`, `{"beats":[1,0]}`, `{"beats":[1.5,4]}`, `{}`} {
		if err := json.Unmarshal([]byte(bad), &tv); err == nil {
			t.Errorf("%s: want error", bad)
		}
	}
}

// TestValidateRenderedFields checks the fields the renderer reads from the
// filter, the tuning map and tracking and random modulators.
func TestValidateRenderedFields(t *testing.T) {
	base := func() *Document {
		return &Document{
			Format: "OSIF", Version: "0.1.0",
			Audio:       Audio{SampleRate: 44100, Channels: 1, BitsPerSample: 16, Frames: 100},
			Regions:     []Region{{ID: "a", Start: 0, End: 100}},
			Instruments: []Instrument{{ID: "i", Keymap: []KeymapEntry{{Keys: [2]int{0, 127}, Region: "a"}}}},
		}
	}
	for _, c := range []struct {
		edit func(in *Instrument)
		want string // "" means valid
	}{
		{func(in *Instrument) {
			in.Filter = mustFilter(`{"mode":"lowpass","cutoff":{"hz":800},"resonance":0.5,"slope":24}`)
		}, ""},
		{func(in *Instrument) { in.Filter = mustFilter(`{"mode":"off"}`) }, ""},
		{func(in *Instrument) { in.Filter = mustFilter(`{"mode":"lowpass"}`) }, "/filter/cutoff"},
		// A filter that is off has no effect, and its fields must still be valid.
		{func(in *Instrument) { in.Filter = mustFilter(`{"mode":"off","cutoff":{"hz":800},"slope":24}`) }, ""},
		{func(in *Instrument) { in.Filter = mustFilter(`{"mode":"off","slope":18}`) }, "/filter/slope"},
		{func(in *Instrument) { in.Filter = mustFilter(`{"resonance":2}`) }, "/filter/resonance"},
		{func(in *Instrument) { in.Filter = mustFilter(`{"mode":"off","cutoff":{"hz":0}}`) }, "/filter/cutoff"},
		{func(in *Instrument) { in.Filter = mustFilter(`{"mode":"comb","cutoff":{"hz":800}}`) }, "/filter/mode"},
		{func(in *Instrument) {
			in.Filter = mustFilter(`{"mode":"notch","cutoff":{"hz":800},"slope":18}`)
		}, "/filter/slope"},
		{func(in *Instrument) {
			in.Filter = mustFilter(`{"mode":"notch","cutoff":{"hz":800},"resonance":2}`)
		}, "/filter/resonance"},
		{func(in *Instrument) {
			in.Tuning = mustTuning(`{"referenceHz":432,"frequencies":[{"key":60,"hz":256}]}`)
		}, ""},
		{func(in *Instrument) { in.Tuning = mustTuning(`{"referenceHz":0}`) }, "/tuning/referenceHz"},
		{func(in *Instrument) { in.Tuning = mustTuning(`{"frequencies":[{"key":128,"hz":256}]}`) }, "/tuning/frequencies/0/key"},
		{func(in *Instrument) {
			in.Modulators = []Modulator{{ID: "m", Type: "random", Target: "volume", Amount: 1, Out: &[2]float64{-1, 1}}}
		}, "/modulators/0/out/0"},
		{func(in *Instrument) {
			in.Modulators = []Modulator{{ID: "m", Type: "random", Target: "pan", Amount: 1, Out: &[2]float64{-1, 1}}}
		}, ""},
		{func(in *Instrument) {
			in.Modulators = []Modulator{{ID: "m", Type: "tracking", Target: "pitch", Amount: 1, Out: &[2]float64{0, 1}}}
		}, "/modulators/0/source"},
		// The range of amount and of point values follows the target.
		{func(in *Instrument) {
			in.Modulators = []Modulator{{ID: "m", Type: "random", Target: "volume", Amount: 1.5, Out: &[2]float64{0, 1}}}
		}, "/modulators/0/amount"},
		{func(in *Instrument) {
			in.Modulators = []Modulator{{ID: "m", Type: "random", Target: "pitch", Amount: -1200, Out: &[2]float64{0, 1}}}
		}, ""},
		{func(in *Instrument) {
			in.Modulators = []Modulator{
				{ID: "m", Type: "random", Target: "pan", Amount: 1, Out: &[2]float64{0, 1}},
				{ID: "r", Type: "random", Target: "mod.rate", Of: "m", Amount: 0, Out: &[2]float64{0, 1}},
			}
		}, "/modulators/1/amount"},
		{func(in *Instrument) {
			zero := 0.0
			in.Modulators = []Modulator{{ID: "m", Type: "points", Target: "volume", Amount: 1,
				Points: []Point{{Time: TimeValue{Seconds: &zero}, Value: -0.5}}}}
		}, "/modulators/0/points/0/value"},
	} {
		doc := base()
		c.edit(&doc.Instruments[0])
		err := Validate(doc)
		switch {
		case c.want == "" && err != nil:
			t.Errorf("want valid, got %v", err)
		case c.want != "" && (err == nil || !strings.Contains(err.Error(), "/instruments/0"+c.want)):
			t.Errorf("want an error at %s, got %v", c.want, err)
		}
	}
}

// TestSkipsLaterFeatureUnchecked reads a document from a later minor version.
// One instrument requires a feature this version does not define and holds
// values it does not define either. The reader skips that instrument without
// checking it, loads the rest, and keeps the instrument as stored (section 4).
func TestSkipsLaterFeatureUnchecked(t *testing.T) {
	later := `{"id":"new","requires":["osif.grain"],"keymap":"all","volume":7,` +
		`"modulators":[{"id":"m","type":"grain","target":"position","rate":"fast"}]}`
	raw := `{"format":"OSIF","version":"1.1.0",` +
		`"audio":{"sampleRate":44100,"channels":1,"bitsPerSample":16,"frames":100,"md5":"9e107d9d372bb6826bd81d3542a419d6"},` +
		`"regions":[{"id":"a","start":0,"end":100}],` +
		`"instruments":[{"id":"old","keymap":[{"keys":[0,127],"region":"a"}]},` + later + `]}`
	doc, err := ParseDocument([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if err := Validate(doc); err != nil {
		t.Fatalf("want the file to load, got %v", err)
	}
	if _, err := doc.Instrument("old", nil); err != nil {
		t.Fatal(err)
	}
	// Even a caller that claims the name cannot load it: the reader does not
	// know what the feature means.
	if _, err := doc.Instrument("new", map[string]bool{"osif.grain": true}); !errors.Is(err, ErrSkipped) {
		t.Fatalf("want the instrument skipped, got %v", err)
	}
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), later) {
		t.Errorf("the skipped instrument was not kept as stored:\n%s", out)
	}

	// The same values without the later feature are errors, as before.
	bad := strings.Replace(raw, `"requires":["osif.grain"],`, "", 1)
	if doc, err := ParseDocument([]byte(bad)); err == nil {
		if err := Validate(doc); err == nil {
			t.Error("want the unknown values rejected when no later feature is required")
		}
	}
	// An extension does not switch the checks off: its data lives under
	// extensions, and every other field follows this version.
	ext := strings.Replace(raw, "osif.grain", "org.example.grain", 1)
	if doc, err := ParseDocument([]byte(ext)); err == nil {
		if err := Validate(doc); err == nil {
			t.Error("want the unknown values rejected in an instrument that requires only an extension")
		}
	}
	// A skipped instrument still needs a valid, unique id, and regions are
	// always checked.
	dup := strings.Replace(raw, `"id":"new"`, `"id":"old"`, 1)
	if doc, err := ParseDocument([]byte(dup)); err == nil {
		if err := Validate(doc); err == nil || !strings.Contains(err.Error(), "duplicate instrument id") {
			t.Errorf("want a duplicate id reported, got %v", err)
		}
	}
	region := strings.Replace(raw, `"end":100}]`, `"end":100,"loop":{"start":5,"end":2}}]`, 1)
	if doc, err := ParseDocument([]byte(region)); err == nil {
		if err := Validate(doc); err == nil {
			t.Error("want a bad region rejected")
		}
	}
}

func mustFilter(s string) *Filter {
	f := &Filter{}
	if err := json.Unmarshal([]byte(s), f); err != nil {
		panic(err)
	}
	return f
}

func mustTuning(s string) *Tuning {
	t := &Tuning{}
	if err := json.Unmarshal([]byte(s), t); err != nil {
		panic(err)
	}
	return t
}

// TestNamesOfEachVersion reads the two names that version 2 changed, from
// documents of each version. All arrive in the one form of the model, and a
// name of the wrong version is not read as its counterpart.
func TestNamesOfEachVersion(t *testing.T) {
	doc := func(version, fade, source string) string {
		return `{"format":"OSIF","version":"` + version + `",
			"audio":{"sampleRate":44100,"channels":1,"bitsPerSample":16,"frames":100,"md5":"9e107d9d372bb6826bd81d3542a419d6"},
			"regions":[{"id":"a","start":0,"end":100}],
			"instruments":[{"id":"i","keymap":[{"keys":[0,127],"region":"a"}],
				"requires":["osif.modulation"],"voice":{"` + fade + `":{"seconds":0.5}},
				"modulators":[{"id":"m","type":"tracking","target":"pan","amount":1,"source":"` + source + `","in":[0,127],"out":[-1,1]}]}]}`
	}
	for _, c := range []struct {
		version, fade, source string
		wantFade              bool   // the fadeout is read
		wantErr               string // "" means the document is valid
	}{
		{"0.1.0", "fadeout", "note", true, ""},
		{"1.0.4", "fadeout", "note", true, ""},
		{"2.0.0", "fadeOut", "key", true, ""},
		// The other version's name for the fadeout is an unknown field.
		{"1.0.4", "fadeOut", "note", false, ""},
		{"2.0.0", "fadeout", "key", false, ""},
		// The other version's name for the source is an unknown value.
		{"1.0.4", "fadeout", "key", true, "/modulators/0/source"},
		{"2.0.0", "fadeOut", "note", true, "/modulators/0/source"},
	} {
		name := c.version + " " + c.fade + " " + c.source
		d, err := ParseDocument([]byte(doc(c.version, c.fade, c.source)))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		in := &d.Instruments[0]
		if got := in.Voice.FadeOut != nil; got != c.wantFade {
			t.Errorf("%s: fadeout read = %v, want %v", name, got, c.wantFade)
		}
		err = Validate(d)
		switch {
		case c.wantErr == "" && err != nil:
			t.Errorf("%s: want valid, got %v", name, err)
		case c.wantErr == "" && in.Modulators[0].Source != SourceKey:
			t.Errorf("%s: source is %q, want %q", name, in.Modulators[0].Source, SourceKey)
		case c.wantErr != "" && (err == nil || !strings.Contains(err.Error(), c.wantErr)):
			t.Errorf("%s: want an error at %s, got %v", name, c.wantErr, err)
		}
	}
}
