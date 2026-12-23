package osif

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"unicode/utf8"

	"github.com/thetanil/osif/docrules"
	"github.com/thetanil/osif/wav"
)

// minPadding is the least padding section 3 recommends after the OSIF block.
const minPadding = 4096

// Pack makes an OSIF file from audio and a JSON document, and returns its
// bytes. The audio is the content of a native FLAC file, or of an integer PCM
// WAV file of 8, 16 or 24 bits.
//
// The audio frames of a FLAC file are used exactly as provided, never encoded
// again. WAV audio is encoded as FLAC without compression, so for a smaller
// file encode it with a FLAC encoder first.
//
// Pack sets the document's audio object from the audio, and its format and
// version when they are missing. It keeps every other field, including ones it
// does not know.
//
// The file follows the recommendations of section 3:
//
//   - A PADDING block directly after the OSIF block, of 4,096 bytes or a
//     quarter of the document's size, whichever is larger. It replaces any
//     padding a provided FLAC has, and is never smaller than that was.
//   - A seek point for the start of every region. FLAC seek points name whole
//     FLAC frames, so each is at the FLAC frame that holds the region's start,
//     and regions that start in the same one share it. The points of a provided
//     FLAC's own seek table are kept, except placeholders and points that do
//     not match a frame of the stream.
//
// All other metadata of a provided FLAC is kept, apart from an OSIF block,
// which is replaced.
//
// Pack reads the file back with Read before returning it, so it returns an
// error if the document is invalid or the audio is damaged.
func Pack(audio, doc []byte) ([]byte, error) {
	if !bytes.HasPrefix(audio, []byte(flacMagic)) {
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
	file, err := packFLAC(audio, doc)
	if err != nil {
		return nil, err
	}
	if _, err := Read(bytes.NewReader(file)); err != nil {
		return nil, fmt.Errorf("the packed file does not read back: %w", err)
	}
	return file, nil
}

// packFLAC is Pack for FLAC audio, without the final check.
func packFLAC(data, doc []byte) ([]byte, error) {
	a, err := StreamInfoAudio(data)
	if err != nil {
		return nil, err
	}
	raw, err := completeDocument(doc, a)
	if err != nil {
		return nil, err
	}
	d, err := ParseDocument(raw)
	if err != nil {
		return nil, err
	}
	if err := Validate(d); err != nil {
		return nil, err
	}
	blocks, audio, err := splitFLAC(data)
	if err != nil {
		return nil, err
	}
	frames, err := scanFrames(audio, a.Frames)
	if err != nil {
		return nil, err
	}

	padding := max(minPadding, (len(raw)+3)/4)
	var oldPadding int
	var oldPoints []seekPoint
	var others []rawBlock
	for _, b := range blocks[1:] {
		switch {
		case b.typ == blockPadding:
			oldPadding += len(b.data)
		case b.typ == blockSeekTable:
			oldPoints = append(oldPoints, parseSeekTable(b.data)...)
		case b.isOSIF():
		default:
			others = append(others, b)
		}
	}
	padding = min(max(padding, oldPadding), maxBlockSize)

	out := []rawBlock{
		blocks[0],
		osifBlock(raw),
		{typ: blockPadding, data: make([]byte, padding)},
	}
	if table := seekTable(frames, d.Regions, oldPoints); len(table) > 0 {
		out = append(out, rawBlock{typ: blockSeekTable, data: table})
	}
	return joinFLAC(append(out, others...), audio)
}

// completeDocument returns doc with its audio object set to a, and with the
// format and version filled in when missing.
func completeDocument(doc []byte, a Audio) ([]byte, error) {
	if !utf8.Valid(doc) {
		return nil, errors.New("document is not valid UTF-8")
	}
	// Decode into a generic object so unknown fields are kept, and keep
	// numbers as written.
	dec := json.NewDecoder(bytes.NewReader(doc))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil {
		return nil, fmt.Errorf("document: %w", err)
	}
	if m == nil {
		return nil, errors.New("document must be a JSON object")
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("document has data after the JSON object")
	}
	m["audio"] = a
	if _, ok := m["format"]; !ok {
		m["format"] = "OSIF"
	}
	if _, ok := m["version"]; !ok {
		m["version"] = docrules.Version
	}
	return json.Marshal(m)
}
