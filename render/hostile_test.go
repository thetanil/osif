package render

import (
	"bytes"
	"fmt"
	"testing"
	"time"

	"github.com/thetanil/osif/v2/osif"
)

// hostileFile packs a short file with one region and one instrument.
func hostileFile(t *testing.T, region, inst string) *osif.File {
	pcm := make([]int32, 2000)
	for i := range pcm {
		pcm[i] = int32(i%100) * 100
	}
	flac, err := osif.EncodePCM([][]int32{pcm}, 44100, 16)
	if err != nil {
		t.Fatal(err)
	}
	doc := `{"regions":[` + region + `],"instruments":[` + inst + `]}`
	file, err := osif.Pack(flac, []byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	f, err := osif.Read(bytes.NewReader(file))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// renderHostile renders one note on a document built to stall or crash the
// renderer, and fails if it does either.
func renderHostile(t *testing.T, name, region, inst string) {
	t.Helper()
	f := hostileFile(t, region, inst)
	done := make(chan string, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				done <- fmt.Sprint("panic: ", r)
			}
		}()
		_, err := Render(f, "i", []Note{{Key: 60, Velocity: 1, Duration: 0.5}}, Options{MaxTail: 0.5})
		if err != nil {
			done <- "error " + err.Error()
			return
		}
		done <- "ok"
	}()
	select {
	case s := <-done:
		if s != "ok" {
			t.Errorf("%s: %s", name, s)
		}
	case <-time.After(20 * time.Second):
		t.Errorf("%s: the render did not finish", name)
	}
}

// TestHostileDocuments renders documents that are valid and ask for the
// absurd: pitch amounts and root frequencies that make the playback speed
// overflow, and an LFO far faster than the sample rate. A file is untrusted
// input, so none of them may panic, stall or exhaust memory.
func TestHostileDocuments(t *testing.T) {
	km := `"keymap":[{"keys":[0,127],"region":"a"}]`
	renderHostile(t, "pingpong huge pitch", `{"id":"a","start":0,"end":2000,"loop":{"start":10,"end":500,"mode":"pingpong"}}`,
		`{"id":"i",`+km+`,"requires":["osif.modulation"],"modulators":[{"id":"m","type":"tracking","target":"pitch","amount":1e308,"source":"note","in":[0,127],"out":[1,1]}]}`)
	renderHostile(t, "forward huge pitch", `{"id":"a","start":0,"end":2000,"loop":{"start":10,"end":500}}`,
		`{"id":"i",`+km+`,"requires":["osif.modulation"],"modulators":[{"id":"m","type":"tracking","target":"pitch","amount":1e308,"source":"note","in":[0,127],"out":[1,1]}]}`)
	renderHostile(t, "tiny root pingpong", `{"id":"a","start":0,"end":2000,"root":{"hz":1e-300},"loop":{"start":10,"end":500,"mode":"pingpong"}}`,
		`{"id":"i",`+km+`}`)
	renderHostile(t, "random lfo 1e9 Hz", `{"id":"a","start":0,"end":2000,"loop":{"start":10,"end":500}}`,
		`{"id":"i",`+km+`,"requires":["osif.modulation"],"modulators":[{"id":"m","type":"lfo","target":"pan","amount":1,"shape":"random","rate":{"hz":1e9}}]}`)
	renderHostile(t, "nan pitch", `{"id":"a","start":0,"end":2000,"loop":{"start":10,"end":500}}`,
		`{"id":"i",`+km+`,"requires":["osif.modulation"],"modulators":[{"id":"m","type":"tracking","target":"pitch","amount":1e308,"source":"note","in":[0,127],"out":[1,1]},{"id":"n","type":"tracking","target":"pitch","amount":1e308,"source":"note","in":[0,127],"out":[1,1]},{"id":"o","type":"tracking","target":"pitch","amount":1e308,"source":"note","in":[0,127],"out":[-1,-1]}]}`)
}
