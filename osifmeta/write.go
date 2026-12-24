package osifmeta

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"unicode/utf8"

	"github.com/thetanil/osif/v2/docrules"
	"github.com/thetanil/osif/v2/internal/flacfile"
)

// osifBlock returns the application block that stores doc.
func osifBlock(doc []byte) flacfile.Block {
	app := binary.BigEndian.AppendUint32(make([]byte, 0, 4+len(doc)), AppID)
	return flacfile.Block{Type: flacfile.ApplicationBlock, Data: append(app, doc...)}
}

// isOSIF reports whether b is an application block with the OSIF ID.
func isOSIF(b flacfile.Block) bool {
	return b.Type == flacfile.ApplicationBlock && len(b.Data) >= 4 && binary.BigEndian.Uint32(b.Data) == AppID
}

// StreamInfoAudio reads STREAMINFO from a FLAC stream and returns the audio
// description a document must record for it.
func StreamInfoAudio(data []byte) (Audio, error) {
	blocks, _, err := flacfile.Split(data)
	if err != nil {
		return Audio{}, err
	}
	a, err := parseStreamInfo(blocks[0].Data)
	if err != nil {
		return Audio{}, err
	}
	if a.MD5 == noMD5 {
		return a, errors.New("STREAMINFO has no MD5 signature; re-encode the audio with an encoder that writes one")
	}
	if a.Frames == 0 {
		return a, errors.New("STREAMINFO has no total sample count")
	}
	return a, nil
}

// Embed returns a copy of the FLAC stream with doc stored as its only OSIF
// application block. Any existing OSIF block is replaced; all other metadata
// and the audio frames are kept unchanged.
func Embed(data []byte, doc []byte) ([]byte, error) {
	if len(doc) > MaxDocumentSize {
		return nil, fmt.Errorf("document is %d bytes, more than %d", len(doc), MaxDocumentSize)
	}
	blocks, audio, err := flacfile.Split(data)
	if err != nil {
		return nil, err
	}
	out := []flacfile.Block{blocks[0], osifBlock(doc)}
	for _, b := range blocks[1:] {
		if !isOSIF(b) {
			out = append(out, b)
		}
	}
	return flacfile.Join(out, audio)
}

// minPadding is the least padding section 3 recommends after the OSIF block.
const minPadding = 4096

// PackFLAC makes an OSIF file from the content of a native FLAC file and a JSON
// document, and returns its bytes. The encoded audio is used exactly as
// provided.
//
// PackFLAC sets the document's audio object from the FLAC stream, and its
// format and version when they are missing. It keeps every other field,
// including ones it does not know.
//
// The file follows the recommendations of section 3:
//
//   - A PADDING block directly after the OSIF block, of 4,096 bytes or a
//     quarter of the document's size, whichever is larger. It replaces any
//     padding the stream has, and is never smaller than that was.
//   - A seek point for the start of every region. FLAC seek points name whole
//     FLAC frames, so each is at the FLAC frame that holds the region's start,
//     and regions that start in the same one share it. The points of the
//     stream's own seek table are kept, except placeholders and points that do
//     not match a frame.
//
// All other metadata is kept, apart from an OSIF block, which is replaced.
//
// PackFLAC returns an error if the document is invalid, or if a FLAC frame is
// missing or fails its checksum. It does not decode the audio, so it cannot
// check it against the MD5 signature in STREAMINFO; osif.Pack does.
//
// PackFLAC does not check the document against the JSON Schema. Readers ignore
// fields they do not know, so a misspelt field name is kept and gives no error.
// To catch those, check the document of the finished file, Info.RawDoc, with
// schema.Check.
func PackFLAC(data, doc []byte) ([]byte, error) {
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
	if err := checkAudio(a); err != nil {
		return nil, err
	}
	blocks, audio, err := flacfile.Split(data)
	if err != nil {
		return nil, err
	}
	frames, err := flacfile.ScanFrames(audio, uint64(a.Frames))
	if err != nil {
		return nil, err
	}

	padding := max(minPadding, (len(raw)+3)/4)
	var oldPadding int
	var oldPoints []flacfile.SeekPoint
	var others []flacfile.Block
	for _, b := range blocks[1:] {
		switch {
		case b.Type == flacfile.PaddingBlock:
			oldPadding += len(b.Data)
		case b.Type == flacfile.SeekTableBlock:
			oldPoints = append(oldPoints, flacfile.ParseSeekTable(b.Data)...)
		case isOSIF(b):
		default:
			others = append(others, b)
		}
	}
	padding = min(max(padding, oldPadding), flacfile.MaxBlockSize)

	out := []flacfile.Block{
		blocks[0],
		osifBlock(raw),
		{Type: flacfile.PaddingBlock, Data: make([]byte, padding)},
	}
	starts := make([]uint64, len(d.Regions))
	for i, r := range d.Regions {
		starts[i] = uint64(r.Start)
	}
	if table := flacfile.SeekTable(frames, starts, oldPoints); len(table) > 0 {
		out = append(out, flacfile.Block{Type: flacfile.SeekTableBlock, Data: table})
	}
	return flacfile.Join(append(out, others...), audio)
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
