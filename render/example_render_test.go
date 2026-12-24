package render_test

import (
	"fmt"
	"log"

	"github.com/thetanil/osif/v2/osif"
	"github.com/thetanil/osif/v2/render"
)

// Render one note and look at the audio. Channels holds the left and right
// output as floats, ready for wav.Write.
func ExampleRender() {
	f, err := osif.ReadFile("../examples/saw-cycle/saw-cycle.osif.flac")
	if err != nil {
		log.Fatal(err)
	}
	notes := []render.Note{{Key: 57, Velocity: 1, Start: 0, Duration: 0.5}}
	res, err := render.Render(f, "saw", notes, render.Options{SampleRate: 48000})
	if err != nil {
		log.Fatal(err)
	}
	// The note lasts half a second, and the release of its envelope a quarter
	// more.
	fmt.Printf("%d channels at %d Hz, %.1f seconds\n",
		len(res.Channels), res.SampleRate, float64(len(res.Channels[0]))/float64(res.SampleRate))
	// Output:
	// 2 channels at 48000 Hz, 0.8 seconds
}
