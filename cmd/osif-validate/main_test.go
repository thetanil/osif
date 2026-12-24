package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/thetanil/osif/v2/osifmeta"
)

func TestExamplesPass(t *testing.T) {
	files, _ := filepath.Glob("../../examples/*/*.osif.flac")
	if len(files) == 0 {
		t.Fatal("no example files")
	}
	var out, errOut bytes.Buffer
	if code := run(files, &out, &errOut); code != 0 {
		t.Fatalf("exit %d\n%s%s", code, out.String(), errOut.String())
	}
}

func TestRejects(t *testing.T) {
	dir := t.TempDir()
	tone, err := os.ReadFile("../../examples/tone/tone.osif.flac")
	if err != nil {
		t.Fatal(err)
	}
	doc, _, err := readContainer(tone)
	if err != nil {
		t.Fatal(err)
	}

	// The audio object disagrees with STREAMINFO.
	bad := bytes.Replace(doc, []byte(`"sampleRate":44100`), []byte(`"sampleRate":1`), 1)
	if bytes.Equal(bad, doc) {
		t.Fatalf("tone document has no sampleRate of 44100: %s", doc)
	}
	mismatched, err := osifmeta.Embed(tone, bad)
	if err != nil {
		t.Fatal(err)
	}
	write := func(name string, data []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	flacPath := write("mismatch.osif.flac", mismatched)
	// A bare JSON document with a duplicate region id.
	jsonPath := write("dup.json", []byte(`{"format":"OSIF","version":"1.0.4",
		"audio":{"sampleRate":44100,"channels":1,"bitsPerSample":16,"frames":10,"md5":"9e107d9d372bb6826bd81d3542a419d6"},
		"regions":[{"id":"a","start":0,"end":1},{"id":"a","start":0,"end":1}],"instruments":[]}`))
	// A document only the schema rejects: a misspelt field and an all-zero md5.
	shapePath := write("shape.json", []byte(`{"format":"OSIF","version":"1.0.4",
		"audio":{"sampleRate":44100,"channels":1,"bitsPerSample":16,"frames":10,"md5":"00000000000000000000000000000000"},
		"regions":[{"id":"a","start":0,"end":1,"gian":1}],"instruments":[]}`))

	var out, errOut bytes.Buffer
	if code := run([]string{flacPath, jsonPath, shapePath}, &out, &errOut); code != 1 {
		t.Fatalf("want exit 1, got %d\n%s%s", code, out.String(), errOut.String())
	}
	for _, want := range []string{
		"mismatch.osif.flac: rejected",
		"/audio/sampleRate: is 1 but STREAMINFO says",
		"dup.json: rejected, 1 problem",
		`/regions/1/id: duplicate region id "a"`,
		"shape.json: rejected, 2 problems",
		"/regions/0: additional properties 'gian' not allowed",
		"/audio/md5: is a value the schema excludes",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, out.String())
		}
	}
}

func TestUsageAndReadErrors(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run(nil, &out, &errOut); code != 2 {
		t.Errorf("no arguments: want exit 2, got %d", code)
	}
	if code := run([]string{filepath.Join(t.TempDir(), "missing.json")}, &out, &errOut); code != 2 {
		t.Errorf("missing file: want exit 2, got %d", code)
	}
}

func TestPrintSchema(t *testing.T) {
	for _, tc := range []struct {
		args []string
		file string
	}{
		{[]string{"-schema"}, "osif-1.0.4.schema.json"},
		{[]string{"-schema", "1.0.0"}, "osif-1.0.0.schema.json"},
	} {
		want, err := os.ReadFile(filepath.Join("../../schema", tc.file))
		if err != nil {
			t.Fatal(err)
		}
		var out, errOut bytes.Buffer
		if code := run(tc.args, &out, &errOut); code != 0 || !bytes.Equal(out.Bytes(), want) || errOut.Len() > 0 {
			t.Errorf("%v: exit %d, %d bytes, want %s unchanged\n%s", tc.args, code, out.Len(), tc.file, errOut.String())
		}
	}
	for _, args := range [][]string{{"-schema", "9.9.9"}, {"-schema", "1.0.0", "1.0.4"}} {
		var out, errOut bytes.Buffer
		if code := run(args, &out, &errOut); code != 2 || out.Len() > 0 || errOut.Len() == 0 {
			t.Errorf("%v: want exit 2 and only an error, got %d, %q", args, code, out.String())
		}
	}
}

func TestCorePlayer(t *testing.T) {
	var out, errOut bytes.Buffer
	// saw-cycle is a core instrument; tone needs osif.filter and osif.polyphony.
	if code := run([]string{"-core", "../../examples/saw-cycle/saw-cycle.osif.flac"}, &out, &errOut); code != 0 {
		t.Fatalf("saw-cycle as a core player: exit %d\n%s%s", code, out.String(), errOut.String())
	}
	out.Reset()
	if code := run([]string{"-core", "-implements", "osif.filter", "../../examples/tone/tone.osif.flac"}, &out, &errOut); code != 1 ||
		!strings.Contains(out.String(), `"osif.polyphony"`) || strings.Contains(out.String(), `"osif.filter"`) {
		t.Fatalf("tone with only osif.filter: exit %d\n%s", code, out.String())
	}
}
