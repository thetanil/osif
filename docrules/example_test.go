package docrules_test

import (
	"fmt"

	"github.com/thetanil/osif/v2/docrules"
)

// Check reports every broken rule with a JSON Pointer to where it is.
func ExampleCheck() {
	doc := []byte(`{
		"format": "OSIF", "version": "1.0.4",
		"audio": {"sampleRate": 44100, "channels": 1, "bitsPerSample": 16, "frames": 100, "md5": "9e107d9d372bb6826bd81d3542a419d6"},
		"regions": [{"id": "a", "start": 0, "end": 200}],
		"instruments": [{"id": "i", "keymap": [{"keys": [0, 60], "region": "a"}, {"keys": [60, 127], "region": "b"}]}]
	}`)
	for _, p := range docrules.Check(doc, docrules.Options{}) {
		fmt.Println(p)
	}
	// Output:
	// /regions/0/end: is 200 but must be at most audio.frames (100)
	// /instruments/0/keymap/1/region: names region "b", which does not exist
	// /instruments/0/keymap/1/keys: range 60 to 127 overlaps /instruments/0/keymap/0 at key 60
}

// InstrumentFeatures works out what each instrument needs beyond the core.
func ExampleInstrumentFeatures() {
	doc := []byte(`{
		"regions": [{"id": "a", "start": 0, "end": 100, "sustainLoop": {"start": 10, "end": 50}}],
		"instruments": [
			{"id": "core", "keymap": []},
			{"id": "pad", "keymap": [{"keys": [0, 127], "region": "a"}], "voice": {"maxVoices": 8},
			 "filter": {"mode": "lowpass", "cutoff": {"hz": 900}}}
		]}`)
	features, err := docrules.InstrumentFeatures(doc)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(features[0])
	fmt.Println(features[1])
	// Output:
	// []
	// [osif.filter osif.polyphony osif.sustainLoop]
}
