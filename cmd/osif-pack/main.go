// Command osif-pack writes an OSIF file from audio and a JSON document. It
// fills in the document's "audio" object from the audio, embeds the document
// in an OSIF application block, and checks the result with the reader.
//
//	osif-pack -audio kit.wav -doc kit.json -o kit.osif.flac
//
// The audio may be FLAC, which is kept as encoded, or integer PCM WAV, which
// is encoded to FLAC.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/thetanil/osif/osif"
	"github.com/thetanil/osif/schema"
	"github.com/thetanil/osif/wav"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "osif-pack:", err)
		os.Exit(1)
	}
}

func run() error {
	audioPath := flag.String("audio", "", "input audio, .flac or .wav (required)")
	docPath := flag.String("doc", "", "input JSON document (required)")
	out := flag.String("o", "", "output file, conventionally name.osif.flac (required)")
	flag.Parse()
	if *audioPath == "" || *docPath == "" || *out == "" {
		flag.Usage()
		return errors.New("-audio, -doc and -o are required")
	}
	audio, err := os.ReadFile(*audioPath)
	if err != nil {
		return err
	}
	if !bytes.HasPrefix(audio, []byte("fLaC")) {
		if !strings.HasSuffix(strings.ToLower(*audioPath), ".wav") && !bytes.HasPrefix(audio, []byte("RIFF")) {
			return errors.New("audio must be native FLAC or WAV")
		}
		pcm, err := wav.Read(bytes.NewReader(audio))
		if err != nil {
			return err
		}
		if audio, err = osif.EncodePCM(pcm.Samples, uint32(pcm.SampleRate), pcm.BitsPerSample); err != nil {
			return err
		}
	}
	a, err := osif.StreamInfoAudio(audio)
	if err != nil {
		return err
	}
	docRaw, err := os.ReadFile(*docPath)
	if err != nil {
		return err
	}
	// Decode into a generic object so unknown fields are kept.
	var doc map[string]any
	if err := json.Unmarshal(docRaw, &doc); err != nil {
		return fmt.Errorf("%s: %w", *docPath, err)
	}
	doc["audio"] = a
	if _, ok := doc["format"]; !ok {
		doc["format"] = "OSIF"
	}
	if _, ok := doc["version"]; !ok {
		doc["version"] = schema.Latest
	}
	enc, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	file, err := osif.Embed(audio, enc)
	if err != nil {
		return err
	}
	if _, err := osif.Read(bytes.NewReader(file)); err != nil {
		return fmt.Errorf("the packed file does not read back: %w", err)
	}
	if err := os.WriteFile(*out, file, 0o644); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "wrote %s: %d frames, %d-byte document\n", *out, a.Frames, len(enc))
	return nil
}
