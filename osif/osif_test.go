package osif

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/thetanil/osif/internal/flacfile"
)

func sine(n int, rate, hz float64, amp float64) []int32 {
	s := make([]int32, n)
	for i := range s {
		s[i] = int32(math.Round(amp * 32767 * math.Sin(2*math.Pi*hz*float64(i)/rate)))
	}
	return s
}

const testDoc = `{"format":"OSIF","version":"0.1.0",
 "regions":[{"id":"a","start":0,"end":1000,"loop":{"start":100,"end":900,"mode":"pingpong"}}],
 "instruments":[{"id":"i","keymap":[{"keys":[0,127],"region":"a"}],"unknownField":1}],
 "annotations":{"org.example.x":{"version":"1"}}}`

// build returns a FLAC stream of the samples with doc embedded, after filling
// in the audio object from STREAMINFO.
func build(t *testing.T, samples [][]int32, doc string, edit func(map[string]any)) []byte {
	t.Helper()
	flac, err := EncodePCM(samples, 44100, 16)
	if err != nil {
		t.Fatal(err)
	}
	a, err := StreamInfoAudio(flac)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(doc), &m); err != nil {
		t.Fatal(err)
	}
	m["audio"] = a
	if edit != nil {
		edit(m)
	}
	b, _ := json.Marshal(m)
	out, err := Embed(flac, b)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestRoundTrip(t *testing.T) {
	left, right := sine(10000, 44100, 440, 0.5), sine(10000, 44100, 220, 0.25)
	data := build(t, [][]int32{left, right}, testDoc, nil)
	f, err := Read(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if f.Channels != 2 || f.Frames != 10000 || f.SampleRate != 44100 || f.BitsPerSample != 16 {
		t.Fatalf("stream info: %+v", f)
	}
	for i := range left {
		if f.Samples[0][i] != left[i] || f.Samples[1][i] != right[i] {
			t.Fatalf("sample %d differs", i)
		}
	}
	if f.Doc.Regions[0].Loop.Mode != "pingpong" || f.Doc.Instruments[0].ID != "i" {
		t.Fatalf("document: %+v", f.Doc)
	}
	// Embedding again replaces the OSIF block rather than adding one.
	again, err := Embed(data, f.RawDoc)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Read(bytes.NewReader(again)); err != nil {
		t.Fatal(err)
	}
}

func TestEightAndTwentyFourBit(t *testing.T) {
	for _, bits := range []int{8, 24} {
		s := make([]int32, 500)
		full := int32(1) << (bits - 1)
		for i := range s {
			s[i] = int32(i%200)*full/100 - full
		}
		flac, err := EncodePCM([][]int32{s}, 22050, bits)
		if err != nil {
			t.Fatal(err)
		}
		a, err := StreamInfoAudio(flac)
		if err != nil {
			t.Fatal(err)
		}
		doc := map[string]any{"format": "OSIF", "version": "0.1.0", "audio": a, "regions": []any{}, "instruments": []any{}}
		b, _ := json.Marshal(doc)
		data, _ := Embed(flac, b)
		f, err := Read(bytes.NewReader(data))
		if err != nil {
			t.Fatalf("%d-bit: %v", bits, err)
		}
		if f.Samples[0][123] != s[123] || f.Sample(0, 0) != -1 {
			t.Fatalf("%d-bit samples differ", bits)
		}
	}
}

// TestShortLastBlock encodes lengths around the block size, including ones that
// leave a last block, or a whole stream, of fewer than 16 frames.
func TestShortLastBlock(t *testing.T) {
	doc := `{"format":"OSIF","version":"1.0.0","regions":[],"instruments":[]}`
	var lengths []int
	for i := 1; i <= 17; i++ {
		lengths = append(lengths, i, 4096+i, 8192+i)
	}
	lengths = append(lengths, 4095, 4096, 4120, 8192)
	for _, n := range lengths {
		left, right := sine(n, 44100, 440, 0.5), sine(n, 44100, 220, 0.25)
		for _, samples := range [][][]int32{{left}, {left, right}} {
			data := build(t, samples, doc, nil)
			// The last block does not count, so both sizes are the same.
			// libFLAC cannot seek in the stream otherwise.
			if lo, hi := binary.BigEndian.Uint16(data[8:]), binary.BigEndian.Uint16(data[10:]); lo != 4096 || hi != 4096 {
				t.Errorf("%d frames: STREAMINFO block sizes %d to %d", n, lo, hi)
			}
			f, err := Read(bytes.NewReader(data))
			if err != nil {
				t.Errorf("%d frames, %d channels: %v", n, len(samples), err)
				continue
			}
			for ch := range samples {
				if !slices.Equal(f.Samples[ch], samples[ch]) {
					t.Errorf("%d frames, %d channels: channel %d differs", n, len(samples), ch)
				}
			}
		}
	}
}

// TestReadInfo checks that ReadInfo needs only the header, and agrees with
// Read on what the header says.
func TestReadInfo(t *testing.T) {
	data := build(t, [][]int32{sine(100000, 44100, 440, 0.5)}, testDoc, nil)
	f, err := Read(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	_, audio, err := flacfile.Split(data)
	if err != nil {
		t.Fatal(err)
	}
	header := data[:len(data)-len(audio)]

	// A stream cut right after the header has all ReadInfo needs, and Read
	// rejects it.
	info, err := ReadInfo(bytes.NewReader(header))
	if err != nil {
		t.Fatal(err)
	}
	if want := &f.Info; !reflect.DeepEqual(info, want) {
		t.Errorf("got  %+v\nwant %+v", info, want)
	}
	if _, err := Read(bytes.NewReader(header)); err == nil {
		t.Error("Read accepted a stream with no audio")
	}
	if _, err := ReadInfo(bytes.NewReader(header[:len(header)-1])); err == nil {
		t.Error("ReadInfo accepted a cut header")
	}

	// It leaves the audio unread, apart from what its buffer holds.
	r := bytes.NewReader(data)
	if _, err := ReadInfo(r); err != nil {
		t.Fatal(err)
	}
	if read := len(data) - r.Len(); read > len(header)+4096 {
		t.Errorf("read %d bytes of a %d-byte header", read, len(header))
	}
}

func TestReaderRejects(t *testing.T) {
	s := [][]int32{sine(2000, 44100, 440, 0.5)}
	cases := []struct {
		name string
		edit func(map[string]any)
		want string
	}{
		{"frames mismatch", func(m map[string]any) { a := m["audio"].(Audio); a.Frames++; m["audio"] = a }, "frames"},
		{"md5 mismatch", func(m map[string]any) {
			a := m["audio"].(Audio)
			a.MD5 = strings.Repeat("ab", 16)
			m["audio"] = a
		}, "md5"},
		{"rate mismatch", func(m map[string]any) { a := m["audio"].(Audio); a.SampleRate = 48000; m["audio"] = a }, "sampleRate"},
		{"major version", func(m map[string]any) { m["version"] = "2.0.0" }, "major version 2"},
		{"a draft other than 0.1.0", func(m map[string]any) { m["version"] = "0.2.0" }, "major version 0"},
		{"bad format", func(m map[string]any) { m["format"] = "XI" }, "format"},
		{"region past end", func(m map[string]any) {
			m["regions"] = []any{map[string]any{"id": "a", "start": 0, "end": 2001}}
		}, "audio.frames"},
		{"loop outside region", func(m map[string]any) {
			m["regions"] = []any{map[string]any{"id": "a", "start": 0, "end": 1000, "loop": map[string]any{"start": 10, "end": 1001}}}
		}, "loop"},
		{"overlapping keys", func(m map[string]any) {
			m["instruments"] = []any{map[string]any{"id": "i", "keymap": []any{
				map[string]any{"keys": []int{0, 60}, "region": "a"},
				map[string]any{"keys": []int{60, 70}, "region": "a"},
			}}}
		}, "overlap"},
		{"unknown region", func(m map[string]any) {
			m["instruments"] = []any{map[string]any{"id": "i", "keymap": []any{map[string]any{"keys": []int{0, 1}, "region": "zz"}}}}
		}, "does not exist"},
		{"time value with two units", func(m map[string]any) {
			m["instruments"] = []any{map[string]any{"id": "i", "keymap": []any{}, "voice": map[string]any{
				"fadeout": map[string]any{"seconds": 1, "beats": []int{1, 4}}}}}
		}, "exactly one key"},
		{"points not starting at zero", func(m map[string]any) {
			m["instruments"] = []any{map[string]any{"id": "i", "keymap": []any{}, "modulators": []any{map[string]any{
				"id": "e", "type": "points", "target": "volume", "amount": 1,
				"points": []any{map[string]any{"time": map[string]any{"seconds": 0.1}, "value": 1}}}}}}
		}, "must be zero"},
		{"region pan out of range", func(m map[string]any) {
			m["regions"] = []any{map[string]any{"id": "a", "start": 0, "end": 1000, "pan": 1.5}}
		}, "/regions/0/pan"},
		{"velocityAmount out of range", func(m map[string]any) {
			m["instruments"] = []any{map[string]any{"id": "i", "keymap": []any{}, "voice": map[string]any{"velocityAmount": 2}}}
		}, "velocityAmount"},
		{"adsr sustain out of range", func(m map[string]any) {
			m["instruments"] = []any{map[string]any{"id": "i", "keymap": []any{}, "modulators": []any{map[string]any{
				"id": "e", "type": "adsr", "target": "volume", "amount": 1, "sustain": 2,
				"attack": map[string]any{"seconds": 0}, "decay": map[string]any{"seconds": 0}, "release": map[string]any{"seconds": 0}}}}}
		}, "sustain"},
		{"one-shot with sustain loop", func(m map[string]any) {
			m["regions"] = []any{map[string]any{"id": "a", "start": 0, "end": 1000, "oneShot": true,
				"sustainLoop": map[string]any{"start": 0, "end": 10}}}
		}, "one-shot"},
		// Rules the reader gets from docrules.
		{"duplicate region id", func(m map[string]any) {
			m["regions"] = []any{
				map[string]any{"id": "a", "start": 0, "end": 1000},
				map[string]any{"id": "a", "start": 0, "end": 1000},
			}
		}, "/regions/1/id: duplicate region id"},
		{"points out of order", func(m map[string]any) {
			m["instruments"] = []any{map[string]any{"id": "i", "keymap": []any{}, "modulators": []any{map[string]any{
				"id": "e", "type": "points", "target": "volume", "amount": 1,
				"points": []any{
					map[string]any{"time": map[string]any{"seconds": 0}, "value": 1},
					map[string]any{"time": map[string]any{"seconds": 0}, "value": 0},
				}}}}}
		}, "/modulators/0/points/1/time"},
		{"sustain index outside points", func(m map[string]any) {
			m["instruments"] = []any{map[string]any{"id": "i", "keymap": []any{}, "modulators": []any{map[string]any{
				"id": "e", "type": "points", "target": "volume", "amount": 1, "sustain": 5,
				"points": []any{map[string]any{"time": map[string]any{"seconds": 0}, "value": 1}}}}}}
		}, "/modulators/0/sustain: index 5"},
		{"of names a missing modulator", func(m map[string]any) {
			m["instruments"] = []any{map[string]any{"id": "i", "keymap": []any{}, "modulators": []any{map[string]any{
				"id": "d", "type": "lfo", "target": "mod.amount", "of": "nope", "amount": 1,
				"shape": "sine", "rate": map[string]any{"hz": 1}}}}}
		}, "/modulators/0/of"},
		{"mod target without of", func(m map[string]any) {
			m["instruments"] = []any{map[string]any{"id": "i", "keymap": []any{}, "modulators": []any{map[string]any{
				"id": "d", "type": "lfo", "target": "mod.amount", "amount": 1,
				"shape": "sine", "rate": map[string]any{"hz": 1}}}}}
		}, "/modulators/0/of: is required"},
		{"duplicate tuning key", func(m map[string]any) {
			m["instruments"] = []any{map[string]any{"id": "i", "keymap": []any{}, "tuning": map[string]any{
				"frequencies": []any{map[string]any{"key": 60, "hz": 261}, map[string]any{"key": 60, "hz": 262}}}}}
		}, "/tuning/frequencies/1/key"},
		{"uppercase tag", func(m map[string]any) { m["meta"] = map[string]any{"tags": []any{"Drums"}} }, "/meta/tags/0"},
	}
	for _, c := range cases {
		data := build(t, s, testDoc, c.edit)
		_, err := Read(bytes.NewReader(data))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want error containing %q", c.name, err, c.want)
		}
		if _, infoErr := ReadInfo(bytes.NewReader(data)); infoErr == nil || err != nil && infoErr.Error() != err.Error() {
			t.Errorf("%s: ReadInfo got %v, Read got %v", c.name, infoErr, err)
		}
	}
}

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

func TestExactlyOneOSIFBlock(t *testing.T) {
	data := build(t, [][]int32{sine(100, 44100, 440, 0.5)}, testDoc, nil)
	// Add a second OSIF block after STREAMINFO by hand.
	blocks, audio, err := flacfile.Split(data)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	buf.WriteString("fLaC")
	all := append([]flacfile.Block{blocks[0], blocks[1]}, blocks[1:]...)
	for i, b := range all {
		hdr := b.Type
		if i == len(all)-1 {
			hdr |= 0x80
		}
		n := len(b.Data)
		buf.Write([]byte{hdr, byte(n >> 16), byte(n >> 8), byte(n)})
		buf.Write(b.Data)
	}
	buf.Write(audio)
	if _, err := Read(&buf); err == nil || !strings.Contains(err.Error(), "exactly one") {
		t.Fatalf("got %v", err)
	}

	flac, _ := EncodePCM([][]int32{sine(100, 44100, 440, 0.5)}, 44100, 16)
	if _, err := Read(bytes.NewReader(flac)); err == nil || !strings.Contains(err.Error(), "not an OSIF file") {
		t.Fatalf("plain FLAC: got %v", err)
	}
	if binary.BigEndian.Uint32([]byte("OSIF")) != AppID {
		t.Fatal("AppID")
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
		{func(in *Instrument) { in.Filter = mustFilter(`{"mode":"notch","cutoff":{"hz":800},"slope":18}`) }, "/filter/slope"},
		{func(in *Instrument) { in.Filter = mustFilter(`{"mode":"notch","cutoff":{"hz":800},"resonance":2}`) }, "/filter/resonance"},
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

// lyingFile returns a file whose STREAMINFO, and the document's audio object
// with it, claim a format the audio frames do not have. patch edits the eight
// STREAMINFO bytes that pack the sample rate, channels, bits per sample and
// frame count.
func lyingFile(t *testing.T, samples [][]int32, patch func(packed uint64) uint64) []byte {
	t.Helper()
	flac, err := EncodePCM(samples, 44100, 16)
	if err != nil {
		t.Fatal(err)
	}
	const packedAt = 4 + 4 + 10 // after the marker, the block header and ten bytes of STREAMINFO
	binary.BigEndian.PutUint64(flac[packedAt:], patch(binary.BigEndian.Uint64(flac[packedAt:])))
	a, err := StreamInfoAudio(flac)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(testDoc), &m); err != nil {
		t.Fatal(err)
	}
	m["audio"] = a
	doc, _ := json.Marshal(m)
	out, err := Embed(flac, doc)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestReadDistrustsStreamInfo reads files whose header lies about the audio.
// Read must return an error, not allocate what the header claims or index
// past the channels it names.
func TestReadDistrustsStreamInfo(t *testing.T) {
	mono := [][]int32{sine(1000, 44100, 440, 0.5)}
	stereo := [][]int32{mono[0], mono[0]}
	for _, c := range []struct {
		name    string
		samples [][]int32
		patch   func(uint64) uint64
		want    string
	}{
		// 2^36 - 1 frames would be half a terabyte of samples.
		{"frame count", mono, func(x uint64) uint64 { return x | (1<<36 - 1) }, "STREAMINFO says"},
		{"fewer frames", [][]int32{sine(9000, 44100, 440, 0.5)}, func(x uint64) uint64 { return x&^(1<<36-1) | 2000 }, "more than the 2000 frames"},
		{"one channel for two", stereo, func(x uint64) uint64 { return x &^ (7 << 41) }, "channels"},
		{"two channels for one", mono, func(x uint64) uint64 { return x | 1<<41 }, "channels"},
		{"bits per sample", mono, func(x uint64) uint64 { return x&^(0x1f<<36) | 23<<36 }, "bits"},
	} {
		_, err := Read(bytes.NewReader(lyingFile(t, c.samples, c.patch)))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: want an error naming %q, got %v", c.name, c.want, err)
		}
	}
}

// mustFilter and mustTuning decode the JSON form of a filter and a tuning map.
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
