package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/thetanil/osif/v2/osifmeta"
)

func TestPrintInfo(t *testing.T) {
	const good = "../../examples/break/break.osif.flac"
	data, err := os.ReadFile(good)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	// The header is intact but most of the audio is missing.
	cut := filepath.Join(dir, "cut.osif.flac")
	if err := os.WriteFile(cut, data[:len(data)/2], 0o644); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(dir, "missing.osif.flac")

	var out, errOut bytes.Buffer
	err = printInfo(&out, &errOut, []string{good, missing, cut}, false, false)
	if err == nil || !strings.Contains(err.Error(), "1 of 3") {
		t.Errorf("got error %v, want 1 of 3 files failed", err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 || !strings.HasPrefix(lines[0], good+": OSIF ") || !strings.HasPrefix(lines[1], cut+": OSIF ") {
		t.Errorf("want one line each for the two readable files, got:\n%s", out.String())
	}
	if !strings.Contains(lines[0], "44100 Hz, 1 ch, 16 bit") || !strings.Contains(lines[0], "2 instruments (") {
		t.Errorf("summary: %s", lines[0])
	}
	if !strings.Contains(errOut.String(), missing) {
		t.Errorf("stderr does not name the missing file: %s", errOut.String())
	}

	// -verify decodes the audio, so it rejects the cut file.
	out.Reset()
	errOut.Reset()
	if err := printInfo(&out, &errOut, []string{good, cut}, false, true); err == nil {
		t.Error("-verify accepted a file with missing audio")
	}
	if !strings.Contains(out.String(), "audio verified") || strings.Contains(out.String(), cut) || !strings.Contains(errOut.String(), cut) {
		t.Errorf("-verify: stdout %q, stderr %q", out.String(), errOut.String())
	}

	// -json prints the stored document, on one line.
	out.Reset()
	if err := printInfo(&out, &errOut, []string{good}, true, false); err != nil {
		t.Fatal(err)
	}
	info, err := osifmeta.ReadInfoFile(good)
	if err != nil {
		t.Fatal(err)
	}
	var want bytes.Buffer
	if err := json.Compact(&want, info.RawDoc); err != nil {
		t.Fatal(err)
	}
	if out.String() != want.String()+"\n" {
		t.Error("-json does not print the stored document")
	}
}

func TestSummaryListsFewInstruments(t *testing.T) {
	doc := &osifmeta.Document{Version: "1.0.0", Audio: osifmeta.Audio{SampleRate: 100, Channels: 1, BitsPerSample: 16, Frames: 50}}
	doc.Regions = make([]osifmeta.Region, 1)
	for _, id := range []string{"a", "b", "c", "d", "e", "f"} {
		doc.Instruments = append(doc.Instruments, osifmeta.Instrument{ID: id})
	}
	want := "OSIF 1.0.0, 100 Hz, 1 ch, 16 bit, 0.500 s, 1 region, 6 instruments (a, b, c, d, 2 more)"
	if got := summary(doc); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}
