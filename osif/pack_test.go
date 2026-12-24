package osif

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/mewkiz/flac/frame"
	"github.com/thetanil/osif/v2/docrules"
	"github.com/thetanil/osif/v2/internal/flacfile"
	"github.com/thetanil/osif/v2/osifmeta"
	"github.com/thetanil/osif/v2/wav"
)

const packDoc = `{"x-unknown":{"big":12345678901234567890},
 "regions":[{"id":"a","start":0,"end":1000},{"id":"b","start":5000,"end":6000},
  {"id":"c","start":5001,"end":6000},{"id":"d","start":19999,"end":20000}],
 "instruments":[{"id":"i","keymap":[{"keys":[0,127],"region":"a"}]}]}`

func mustSplit(t *testing.T, data []byte) ([]flacfile.Block, []byte) {
	t.Helper()
	blocks, audio, err := flacfile.Split(data)
	if err != nil {
		t.Fatal(err)
	}
	return blocks, audio
}

func blockTypes(blocks []flacfile.Block) []byte {
	var types []byte
	for _, b := range blocks {
		types = append(types, b.Type)
	}
	return types
}

func samplesOf(pts []flacfile.SeekPoint) []uint64 {
	var s []uint64
	for _, p := range pts {
		s = append(s, p.Sample)
	}
	return s
}

// checkPoints checks that each point leads to the frame it describes, using
// the decoder, which knows nothing of flacfile.ScanFrames.
func checkPoints(t *testing.T, audio []byte, pts []flacfile.SeekPoint) {
	t.Helper()
	for _, p := range pts {
		fr, err := frame.Parse(bytes.NewReader(audio[p.Offset:]))
		if err != nil {
			t.Errorf("point %+v: %v", p, err)
			continue
		}
		if fr.BlockSize != p.Size {
			t.Errorf("point %+v: the frame has %d samples", p, fr.BlockSize)
		}
	}
}

func TestPackWAV(t *testing.T) {
	left, right := sine(20000, 44100, 440, 0.5), sine(20000, 44100, 220, 0.25)
	pcm := make([][]float64, 2)
	for i := range left {
		pcm[0] = append(pcm[0], float64(left[i])/32768)
		pcm[1] = append(pcm[1], float64(right[i])/32768)
	}
	var w bytes.Buffer
	if _, err := wav.Write(&w, pcm, 44100, 16); err != nil {
		t.Fatal(err)
	}
	data, err := Pack(w.Bytes(), []byte(packDoc))
	if err != nil {
		t.Fatal(err)
	}
	f, err := Read(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(f.Samples, [][]int32{left, right}) {
		t.Error("samples differ")
	}
	if f.Doc.Format != "OSIF" || f.Doc.Version != docrules.Version || f.Doc.Audio.Frames != 20000 {
		t.Errorf("document: %+v", f.Doc)
	}
	if !bytes.Contains(f.RawDoc, []byte(`"x-unknown":{"big":12345678901234567890}`)) {
		t.Errorf("unknown field changed: %s", f.RawDoc)
	}

	blocks, audio := mustSplit(t, data)
	if got := blockTypes(blocks); !bytes.Equal(got, []byte{flacfile.StreamInfoBlock, flacfile.ApplicationBlock, flacfile.PaddingBlock, flacfile.SeekTableBlock}) {
		t.Errorf("block types %v", got)
	}
	if n := len(blocks[2].Data); n != 4096 {
		t.Errorf("%d bytes of padding", n)
	}
	// Frames hold 4096 samples: regions b and c start in the second.
	pts := flacfile.ParseSeekTable(blocks[3].Data)
	if got := samplesOf(pts); !reflect.DeepEqual(got, []uint64{0, 4096, 16384}) {
		t.Errorf("seek points at %v", got)
	}
	checkPoints(t, audio, pts)
}

// TestPackFLAC packs a stream from another encoder, with metadata of its own.
func TestPackFLAC(t *testing.T) {
	tone, err := os.ReadFile("../examples/tone/tone.osif.flac")
	if err != nil {
		t.Fatal(err)
	}
	blocks, audio := mustSplit(t, tone)
	info, err := osifmeta.ReadInfo(bytes.NewReader(tone))
	if err != nil {
		t.Fatal(err)
	}
	frames, err := flacfile.ScanFrames(audio, uint64(info.Frames))
	if err != nil {
		t.Fatal(err)
	}
	if len(frames) < 5 {
		t.Fatalf("%d frames", len(frames))
	}
	checkPoints(t, audio, frames)

	// Its own seek table: a good point, one with a wrong offset and a
	// placeholder. Its own padding: two blocks, 9000 bytes in all.
	var table []byte
	add := func(sample, offset uint64, size uint16) {
		table = binary.BigEndian.AppendUint64(table, sample)
		table = binary.BigEndian.AppendUint64(table, offset)
		table = binary.BigEndian.AppendUint16(table, size)
	}
	add(frames[2].Sample, frames[2].Offset, frames[2].Size)
	add(frames[3].Sample, frames[3].Offset+1, frames[3].Size)
	add(1<<64-1, 0, 0)
	tags := flacfile.Block{Type: 4, Data: []byte("\x04\x00\x00\x00test\x00\x00\x00\x00")}
	in, err := flacfile.Join([]flacfile.Block{
		blocks[0],
		{Type: flacfile.PaddingBlock, Data: make([]byte, 8000)},
		{Type: flacfile.SeekTableBlock, Data: table},
		tags,
		{Type: flacfile.ApplicationBlock, Data: []byte("OSIFold")},
		{Type: flacfile.PaddingBlock, Data: make([]byte, 1000)},
	}, audio)
	if err != nil {
		t.Fatal(err)
	}
	doc := `{"regions":[{"id":"a","start":0,"end":100}],"instruments":[]}`
	data, err := Pack(in, []byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	got, gotAudio := mustSplit(t, data)
	if !bytes.Equal(gotAudio, audio) {
		t.Error("the encoded audio changed")
	}
	if !bytes.Equal(got[0].Data, blocks[0].Data) {
		t.Error("STREAMINFO changed")
	}
	if types := blockTypes(got); !bytes.Equal(types, []byte{flacfile.StreamInfoBlock, flacfile.ApplicationBlock, flacfile.PaddingBlock, flacfile.SeekTableBlock, 4}) {
		t.Fatalf("block types %v", types)
	}
	if n := len(got[2].Data); n != 9000 {
		t.Errorf("%d bytes of padding, want the 9000 it had", n)
	}
	if pts := flacfile.ParseSeekTable(got[3].Data); !reflect.DeepEqual(pts, []flacfile.SeekPoint{frames[0], frames[2]}) {
		t.Errorf("seek points %+v", pts)
	}
	if !bytes.Equal(got[4].Data, tags.Data) {
		t.Error("tags changed")
	}

	// osifmeta.PackFLAC, which has no codec, makes the same file.
	if same, err := osifmeta.PackFLAC(in, []byte(doc)); err != nil || !bytes.Equal(same, data) {
		t.Errorf("osifmeta.PackFLAC gives a different file, or an error: %v", err)
	}

	// Packing the result again changes nothing.
	again, err := Pack(data, []byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(again, data) {
		t.Error("packing twice gives a different file")
	}
}

func TestPackPaddingAndNoRegions(t *testing.T) {
	audio, err := EncodePCM([][]int32{sine(100, 44100, 440, 0.5)}, 44100, 16)
	if err != nil {
		t.Fatal(err)
	}
	doc := `{"regions":[],"instruments":[],"meta":{"description":"` + strings.Repeat("x", 40000) + `"}}`
	data, err := Pack(audio, []byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	blocks, _ := mustSplit(t, data)
	// An empty seek table is not valid FLAC, so there is none.
	if types := blockTypes(blocks); !bytes.Equal(types, []byte{flacfile.StreamInfoBlock, flacfile.ApplicationBlock, flacfile.PaddingBlock}) {
		t.Fatalf("block types %v", types)
	}
	if doc, pad := len(blocks[1].Data)-4, len(blocks[2].Data); pad*4 < doc || pad > doc/4+1 {
		t.Errorf("%d bytes of padding for a %d-byte document", pad, doc)
	}
}

func TestPackRejects(t *testing.T) {
	audio, err := EncodePCM([][]int32{sine(20000, 44100, 440, 0.5)}, 44100, 16)
	if err != nil {
		t.Fatal(err)
	}
	damaged := bytes.Clone(audio)
	damaged[len(damaged)/2] ^= 1
	badMD5 := bytes.Clone(audio)
	badMD5[8+18] ^= 1
	for _, c := range []struct {
		name       string
		audio, doc string
		want       string
	}{
		{"not audio", "OggS", packDoc, "native FLAC or WAV"},
		{"broken WAV", "RIFF", packDoc, "WAVE"},
		{"damaged audio", string(damaged), packDoc, "damaged"},
		{"cut audio", string(audio[:len(audio)-1]), packDoc, "damaged or cut short"},
		{"wrong MD5", string(badMD5), packDoc, "MD5"},
		{"not JSON", string(audio), "{", "document"},
		{"null", string(audio), "null", "JSON object"},
		{"trailing data", string(audio), packDoc + "{}", "after the JSON object"},
		{"not UTF-8", string(audio), "{\"a\":\"\xff\"}", "UTF-8"},
		{"region past the end", string(audio), `{"regions":[{"id":"a","start":30000,"end":30001}],"instruments":[]}`, "/regions/0/end"},
		{"negative start", string(audio), `{"regions":[{"id":"a","start":-1,"end":1}],"instruments":[]}`, "/regions/0/start"},
	} {
		if _, err := Pack([]byte(c.audio), []byte(c.doc)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want error containing %q", c.name, err, c.want)
		}
	}
}

func TestPackKeepsDocumentVersion(t *testing.T) {
	audio, _ := EncodePCM([][]int32{sine(100, 44100, 440, 0.5)}, 44100, 16)
	data, err := Pack(audio, []byte(`{"format":"OSIF","version":"1.0.0","audio":{"frames":1},"regions":[],"instruments":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	info, err := osifmeta.ReadInfo(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if info.Doc.Version != "1.0.0" || info.Doc.Audio.Frames != 100 || !json.Valid(info.RawDoc) {
		t.Errorf("document: %s", info.RawDoc)
	}
}
