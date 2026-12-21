// Command osif-render is the OSIF reference renderer: it plays notes on one
// instrument of an OSIF file and writes the result to a WAV file.
//
//	osif-render -i kit.osif.flac -instrument kit -note 36 -note 38:1:1:0.5 -o out.wav
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/thetanil/osif/osif"
	"github.com/thetanil/osif/render"
	"github.com/thetanil/osif/wav"
)

type noteFlags []string

func (n *noteFlags) String() string     { return strings.Join(*n, " ") }
func (n *noteFlags) Set(s string) error { *n = append(*n, s); return nil }

// noteJSON is one entry of a notes file. Times use the document's time value
// form, {"seconds": s} or {"beats": [n, d]}.
type noteJSON struct {
	Key      int             `json:"key"`
	Velocity *float64        `json:"velocity"`
	Start    osif.TimeValue  `json:"start"`
	Duration *osif.TimeValue `json:"duration"`
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "osif-render:", err)
		os.Exit(1)
	}
}

func run() error {
	var (
		in        = flag.String("i", "", "input OSIF file (required)")
		instID    = flag.String("instrument", "", "instrument id (default: the first instrument)")
		out       = flag.String("o", "out.wav", "output WAV file")
		tempo     = flag.Float64("tempo", 0, "tempo in BPM (default: the instrument's referenceTempo, else 125)")
		rate      = flag.Int("rate", 0, "output sample rate (default: the file's)")
		bits      = flag.Int("bits", 16, "output bits per sample, 16 or 24")
		notesFile = flag.String("notes", "", `JSON notes file: [{"key":60,"velocity":1,"start":{"beats":[0,1]},"duration":{"beats":[1,1]}}]`)
		tail      = flag.Float64("tail", 10, "seconds voices may sound after the last note-off")
		trace     = flag.String("trace", "", "write control values as JSON test vectors to this file")
		traceRate = flag.Float64("trace-rate", 100, "control rate of -trace, in Hz")
		info      = flag.Bool("info", false, "print the file's instruments and regions, and exit")
		noDeclick = flag.Bool("no-declick", false, "write the frames and gains exactly, without the smoothing that stops voices clicking")
		notes     noteFlags
	)
	flag.Var(&notes, "note", "note as key[:velocity[:start[:duration]]], times in beats (repeatable; default duration 1 beat)")
	flag.Parse()
	if *in == "" {
		flag.Usage()
		return errors.New("-i is required")
	}

	f, err := osif.ReadFile(*in)
	if err != nil {
		return err
	}
	if *info {
		printInfo(f)
		return nil
	}
	if *instID == "" {
		if len(f.Doc.Instruments) == 0 {
			return errors.New("the file has no instruments")
		}
		*instID = f.Doc.Instruments[0].ID
	}
	bpm := *tempo
	if bpm == 0 {
		bpm = render.DefaultTempo
		for _, inst := range f.Doc.Instruments {
			if inst.ID == *instID && inst.ReferenceTempo != nil {
				bpm = inst.ReferenceTempo.BPM
			}
		}
	}
	if bpm <= 0 {
		return errors.New("tempo must be positive")
	}

	var list []render.Note
	for _, s := range notes {
		n, err := parseNote(s, bpm)
		if err != nil {
			return err
		}
		list = append(list, n)
	}
	if *notesFile != "" {
		more, err := readNotes(*notesFile, bpm)
		if err != nil {
			return err
		}
		list = append(list, more...)
	}
	if len(list) == 0 {
		return errors.New("no notes: give -note or -notes")
	}

	res, err := render.Render(f, *instID, list, render.Options{
		Tempo: bpm, SampleRate: *rate, MaxTail: *tail, TraceRate: traceRateIf(*trace, *traceRate),
		NoDeclick: *noDeclick,
	})
	if err != nil {
		return err
	}
	for _, ig := range res.Ignored {
		fmt.Fprintf(os.Stderr, "ignored %s: %s\n", ig.Path, ig.Reason)
	}
	w, err := os.Create(*out)
	if err != nil {
		return err
	}
	clipped, err := wav.Write(w, res.Channels, res.SampleRate, *bits)
	if cerr := w.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if clipped > 0 {
		fmt.Fprintf(os.Stderr, "warning: %d samples clipped\n", clipped)
	}
	fmt.Fprintf(os.Stderr, "wrote %s: %.3f s at %d Hz\n", *out, float64(len(res.Channels[0]))/float64(res.SampleRate), res.SampleRate)
	if *trace != "" {
		b, err := json.MarshalIndent(res.Trace, "", " ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(*trace, append(b, '\n'), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func traceRateIf(path string, rate float64) float64 {
	if path == "" {
		return 0
	}
	return rate
}

func parseNote(s string, bpm float64) (render.Note, error) {
	parts := strings.Split(s, ":")
	if len(parts) > 4 {
		return render.Note{}, fmt.Errorf("note %q: want key[:velocity[:start[:duration]]]", s)
	}
	vals := []float64{0, 1, 0, 1}
	for i, p := range parts {
		v, err := strconv.ParseFloat(p, 64)
		if err != nil {
			return render.Note{}, fmt.Errorf("note %q: %v", s, err)
		}
		vals[i] = v
	}
	beat := 60 / bpm
	key := int(vals[0])
	if float64(key) != vals[0] {
		return render.Note{}, fmt.Errorf("note %q: key must be an integer", s)
	}
	return render.Note{Key: key, Velocity: vals[1], Start: vals[2] * beat, Duration: vals[3] * beat}, nil
}

func readNotes(path string, bpm float64) ([]render.Note, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var raw []noteJSON
	if err := json.Unmarshal(b, &raw); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	var notes []render.Note
	for _, n := range raw {
		vel, dur := 1.0, 60/bpm
		if n.Velocity != nil {
			vel = *n.Velocity
		}
		if n.Duration != nil {
			dur = n.Duration.Sec(bpm)
		}
		notes = append(notes, render.Note{Key: n.Key, Velocity: vel, Start: n.Start.Sec(bpm), Duration: dur})
	}
	return notes, nil
}

func printInfo(f *osif.File) {
	a := f.Doc.Audio
	fmt.Printf("OSIF %s: %d Hz, %d ch, %d bit, %d frames (%.3f s)\n",
		f.Doc.Version, a.SampleRate, a.Channels, a.BitsPerSample, a.Frames, float64(a.Frames)/float64(a.SampleRate))
	fmt.Printf("regions:\n")
	for _, r := range f.Doc.Regions {
		fmt.Printf("  %-16s frames %d..%d", r.ID, r.Start, r.End)
		if r.Loop != nil {
			fmt.Printf(" loop %d..%d %s", r.Loop.Start, r.Loop.End, modeName(r.Loop))
		}
		if r.Reverse {
			fmt.Print(" reverse")
		}
		if r.OneShot {
			fmt.Print(" one-shot")
		}
		fmt.Println()
	}
	fmt.Printf("instruments:\n")
	for _, in := range f.Doc.Instruments {
		fmt.Printf("  %-16s %q, %d keymap entries, %d modulators\n", in.ID, in.Name, len(in.Keymap), len(in.Modulators))
		for _, e := range in.Keymap {
			fmt.Printf("    keys %3d..%3d -> %s\n", e.Keys[0], e.Keys[1], e.Region)
		}
	}
}

func modeName(l *osif.Loop) string {
	if l.PingPong() {
		return "pingpong"
	}
	return "forward"
}
