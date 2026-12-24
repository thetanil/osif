package osifmeta

import (
	"bytes"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"testing"

	"github.com/thetanil/osif/v2/internal/flacfile"
)

// TestNoCodec checks that programs can import this package without building a
// FLAC codec, or anything else from outside this module and the standard
// library.
func TestNoCodec(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", "-f", "{{if not .Standard}}{{.ImportPath}}{{end}}", ".").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range strings.Fields(string(out)) {
		if !strings.HasPrefix(p, "github.com/thetanil/osif/v2/") {
			t.Errorf("imports %s", p)
		}
	}
}

// TestReadInfoIgnoresOtherMetadata checks that a header is read past an ID3v2
// tag and past blocks whose content is broken or unknown.
func TestReadInfoIgnoresOtherMetadata(t *testing.T) {
	tone, err := os.ReadFile("../examples/tone/tone.osif.flac")
	if err != nil {
		t.Fatal(err)
	}
	want, err := ReadInfo(bytes.NewReader(tone))
	if err != nil {
		t.Fatal(err)
	}
	blocks, audio, err := flacfile.Split(tone)
	if err != nil {
		t.Fatal(err)
	}
	data, err := flacfile.Join(append(blocks,
		flacfile.Block{Type: flacfile.PaddingBlock, Data: []byte("not zero")},
		flacfile.Block{Type: flacfile.ApplicationBlock, Data: []byte("x")},
		flacfile.Block{Type: 4, Data: []byte("broken tags")},
		flacfile.Block{Type: 100, Data: []byte("from the future")},
	), audio)
	if err != nil {
		t.Fatal(err)
	}
	tag := "ID3\x04\x00\x00\x00\x00\x01\x02" + strings.Repeat("x", 130)
	got, err := ReadInfo(strings.NewReader(tag + string(data)))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestPackFLACRejectsDamagedAudio(t *testing.T) {
	tone, err := os.ReadFile("../examples/tone/tone.osif.flac")
	if err != nil {
		t.Fatal(err)
	}
	tone[len(tone)-100] ^= 1
	if _, err := PackFLAC(tone, []byte(`{"regions":[],"instruments":[]}`)); err == nil || !strings.Contains(err.Error(), "damaged") {
		t.Errorf("got %v", err)
	}
}
