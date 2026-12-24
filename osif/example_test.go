package osif_test

import (
	"bytes"
	"errors"
	"fmt"
	"log"

	"github.com/thetanil/osif/v2/osif"
	"github.com/thetanil/osif/v2/osifmeta"
)

// Read a file, with its audio decoded and checked, and look up an instrument.
func ExampleReadFile() {
	f, err := osif.ReadFile("../examples/break/break.osif.flac")
	if err != nil {
		log.Fatal(err) // not an OSIF file, an invalid document, or damaged audio
	}
	fmt.Printf("%d frames of %d-bit audio at %d Hz\n", f.Frames, f.BitsPerSample, f.SampleRate)

	inst, err := f.Doc.Instrument("break", nil)
	if err != nil {
		log.Fatal(err)
	}
	region := f.Doc.Region(inst.RegionForKey(38))
	fmt.Printf("key 38 plays %q, frames %d to %d\n", region.Name, region.Start, region.End)
	// Output:
	// 105840 frames of 16-bit audio at 44100 Hz
	// key 38 plays "Snare 1", frames 26460 to 39690
}

// ReadInfoFile reads only the header, so listing a library does not decode
// its audio.
func ExampleReadInfoFile() {
	info, err := osifmeta.ReadInfoFile("../examples/break/break.osif.flac")
	if err != nil {
		log.Fatal(err)
	}
	for _, in := range info.Doc.Instruments {
		fmt.Println(in.ID, in.Requires)
	}
	// Output:
	// break []
	// kit [osif.polyphony]
}

// An instrument that requires an extension the caller does not implement is
// skipped, and the rest of the file stays usable.
func ExampleDocument_Instrument() {
	doc, err := osifmeta.ParseDocument([]byte(`{
		"format": "OSIF", "version": "1.0.4",
		"audio": {"sampleRate": 44100, "channels": 1, "bitsPerSample": 16, "frames": 100, "md5": "9e107d9d372bb6826bd81d3542a419d6"},
		"regions": [{"id": "a", "start": 0, "end": 100}],
		"instruments": [
			{"id": "plain", "keymap": [{"keys": [0, 127], "region": "a"}]},
			{"id": "grains", "keymap": [{"keys": [0, 127], "region": "a"}], "requires": ["org.example.granular"]}
		]}`))
	if err != nil {
		log.Fatal(err)
	}
	for _, id := range []string{"plain", "grains"} {
		_, err := doc.Instrument(id, nil)
		fmt.Println(id, errors.Is(err, osifmeta.ErrSkipped))
	}
	// Output:
	// plain false
	// grains true
}

// Pack makes a file from audio and a document. It fills in the document's
// audio object, format and version.
func ExamplePack() {
	// One second of silence stands in for real audio, which is usually the
	// content of a FLAC or WAV file.
	audio, err := osif.EncodePCM([][]int32{make([]int32, 44100)}, 44100, 16)
	if err != nil {
		log.Fatal(err)
	}
	doc := `{
		"regions": [{"id": "hit", "start": 0, "end": 44100, "oneShot": true}],
		"instruments": [{"id": "kit", "keymap": [{"keys": [36, 36], "region": "hit"}]}]
	}`
	file, err := osif.Pack(audio, []byte(doc))
	if err != nil {
		log.Fatal(err)
	}
	// file is ready to write to disk as kit.osif.flac.
	info, err := osifmeta.ReadInfo(bytes.NewReader(file))
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(info.Doc.Format, info.Doc.Audio.Frames, len(info.Doc.Instruments))
	// Output:
	// OSIF 44100 1
}
