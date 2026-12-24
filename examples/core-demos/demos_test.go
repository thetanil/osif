// Package coredemos_test renders every core demo with the reference renderer
// and checks that none of them clicks.
package coredemos_test

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/thetanil/osif/v2/osif"
	"github.com/thetanil/osif/v2/osifmeta"
	"github.com/thetanil/osif/v2/render"
)

type demo struct {
	Name       string `json:"name"`
	Instrument string `json:"instrument"`
	Notes      []struct {
		Key      int                 `json:"key"`
		Velocity *float64            `json:"velocity"`
		Start    osifmeta.TimeValue  `json:"start"`
		Duration *osifmeta.TimeValue `json:"duration"`
	} `json:"notes"`
}

// TestDemosDoNotClick renders each demo as the release does and fails if its
// ClickScore is above render.ClickThreshold. Run with -v to see every score.
func TestDemosDoNotClick(t *testing.T) {
	f, err := osif.ReadFile("core-demos.osif.flac")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("demos.json")
	if err != nil {
		t.Fatal(err)
	}
	var demos []demo
	if err := json.Unmarshal(raw, &demos); err != nil {
		t.Fatal(err)
	}
	for _, d := range demos {
		inst, err := f.Doc.Instrument(d.Instrument, nil)
		if err != nil {
			t.Fatalf("%s: %v", d.Name, err)
		}
		bpm := float64(render.DefaultTempo)
		if inst.ReferenceTempo != nil {
			bpm = inst.ReferenceTempo.BPM
		}
		var notes []render.Note
		for _, n := range d.Notes {
			vel, dur := 1.0, 60/bpm
			if n.Velocity != nil {
				vel = *n.Velocity
			}
			if n.Duration != nil {
				dur = n.Duration.SecondsAt(bpm)
			}
			notes = append(notes, render.Note{Key: n.Key, Velocity: vel, Start: n.Start.SecondsAt(bpm), Duration: dur})
		}
		res, err := render.Render(f, d.Instrument, notes, render.Options{Tempo: bpm})
		if err != nil {
			t.Fatalf("%s: %v", d.Name, err)
		}
		score, at := render.ClickScore(res.Channels, res.SampleRate)
		t.Logf("%-22s click score %4.1f at %6.3f s", d.Name, score, at)
		if score > render.ClickThreshold {
			t.Errorf("%s clicks: score %.1f at %.3f s, above %v", d.Name, score, at, render.ClickThreshold)
		}
	}
}
