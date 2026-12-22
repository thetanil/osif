package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/thetanil/osif/osif"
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
	mismatched, err := osif.Embed(tone, bad)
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
	jsonPath := write("dup.json", []byte(`{"regions":[{"id":"a","start":0,"end":1},{"id":"a","start":0,"end":1}]}`))

	var out, errOut bytes.Buffer
	if code := run([]string{flacPath, jsonPath}, &out, &errOut); code != 1 {
		t.Fatalf("want exit 1, got %d\n%s%s", code, out.String(), errOut.String())
	}
	for _, want := range []string{
		"mismatch.osif.flac: rejected",
		"/audio/sampleRate: is 1 but STREAMINFO says",
		"dup.json: rejected, 1 problem",
		`/regions/1/id: duplicate region id "a"`,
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
