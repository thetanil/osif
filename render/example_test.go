package render

import (
	"testing"

	"github.com/thetanil/osif/v2/osif"
)

// TestExampleFile reads the example in examples/tone and renders it.
func TestExampleFile(t *testing.T) {
	f, err := osif.ReadFile("../examples/tone/tone.osif.flac")
	if err != nil {
		t.Fatal(err)
	}
	notes := []Note{{Key: 60, Velocity: 1, Start: 0, Duration: 1}, {Key: 48, Velocity: 1, Start: 1, Duration: 0.1}}
	res, err := Render(f, "lead", notes, Options{SampleRate: 48000})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Channels[0]) == 0 || len(res.Ignored) != 0 {
		t.Fatalf("got %d samples, ignored %+v", len(res.Channels[0]), res.Ignored)
	}
	peak := 0.0
	for _, s := range res.Channels[0] {
		peak = max(peak, s, -s)
	}
	if peak < 0.1 || peak > 1 {
		t.Fatalf("peak %v", peak)
	}
}
