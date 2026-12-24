// Command osif-pack writes an OSIF file from audio and a JSON document, with
// osif.Pack. It fills in the document's "audio" object from the audio, embeds
// the document with padding and a seek table, and checks the result with the
// reader.
//
//	osif-pack -audio kit.wav -doc kit.json -o kit.osif.flac
//
// The audio may be FLAC, whose encoded audio is kept as it is, or integer PCM
// WAV, which is encoded to FLAC.
//
// It does not check the document against the JSON Schema, so a misspelt field
// name gets through. Run osif-validate on the result to check that.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/thetanil/osif/v2/osif"
	"github.com/thetanil/osif/v2/osifmeta"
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
	doc, err := os.ReadFile(*docPath)
	if err != nil {
		return err
	}
	file, err := osif.Pack(audio, doc)
	if err != nil {
		return err
	}
	info, err := osifmeta.ReadInfo(bytes.NewReader(file))
	if err != nil {
		return err
	}
	if err := os.WriteFile(*out, file, 0o644); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "wrote %s: %d frames, %d-byte document\n", *out, info.Frames, len(info.RawDoc))
	return nil
}
