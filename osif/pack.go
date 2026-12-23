package osif

import (
	"bytes"
	"errors"
	"fmt"

	"github.com/thetanil/osif/osifmeta"
	"github.com/thetanil/osif/wav"
)

// Pack makes an OSIF file from audio and a JSON document, and returns its
// bytes. The audio is the content of a native FLAC file, or of an integer PCM
// WAV file of 8, 16 or 24 bits.
//
// The audio frames of a FLAC file are used exactly as provided, never encoded
// again. WAV audio is encoded by EncodePCM.
//
// The document is completed, and padding and seek points are added, as
// osifmeta.PackFLAC describes. Use that instead for FLAC audio in a program that
// should not include a codec.
//
// Pack reads the file back with Read before returning it, so it returns an
// error if the document is invalid or the audio is damaged.
//
// Pack does not check the document against the JSON Schema. Readers ignore
// fields they do not know, so a misspelt field name is kept and gives no error.
// To catch those, check the document of the finished file, Info.RawDoc, with
// schema.Check.
func Pack(audio, doc []byte) ([]byte, error) {
	if !bytes.HasPrefix(audio, []byte("fLaC")) {
		if !bytes.HasPrefix(audio, []byte("RIFF")) {
			return nil, errors.New("audio must be native FLAC or WAV")
		}
		pcm, err := wav.Read(bytes.NewReader(audio))
		if err != nil {
			return nil, err
		}
		if audio, err = EncodePCM(pcm.Samples, uint32(pcm.SampleRate), pcm.BitsPerSample); err != nil {
			return nil, err
		}
	}
	file, err := osifmeta.PackFLAC(audio, doc)
	if err != nil {
		return nil, err
	}
	if _, err := Read(bytes.NewReader(file)); err != nil {
		return nil, fmt.Errorf("the packed file does not read back: %w", err)
	}
	return file, nil
}
