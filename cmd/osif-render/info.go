package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/thetanil/osif/v2/osif"
	"github.com/thetanil/osif/v2/osifmeta"
)

// maxListed is how many instrument ids a summary names.
const maxListed = 4

// printInfo writes one line to stdout for each file: a summary, or the whole
// document with asJSON. It reads only the header of each file unless verify is
// set. A file that cannot be read is reported on stderr and does not stop the
// others; the error returned at the end counts them.
func printInfo(stdout, stderr io.Writer, files []string, asJSON, verify bool) error {
	failed := 0
	for _, path := range files {
		line, err := infoLine(path, asJSON, verify)
		if err != nil {
			fmt.Fprintf(stderr, "%s: %v\n", path, err)
			failed++
			continue
		}
		if _, err := fmt.Fprintln(stdout, line); err != nil {
			return err
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d files failed", failed, len(files))
	}
	return nil
}

func infoLine(path string, asJSON, verify bool) (string, error) {
	var doc *osifmeta.Document
	var raw []byte
	if verify {
		f, err := osif.ReadFile(path)
		if err != nil {
			return "", err
		}
		doc, raw = f.Doc, f.RawDoc
	} else {
		info, err := osifmeta.ReadInfoFile(path)
		if err != nil {
			return "", err
		}
		doc, raw = info.Doc, info.RawDoc
	}
	if asJSON {
		var b bytes.Buffer
		if err := json.Compact(&b, raw); err != nil {
			return "", err
		}
		return b.String(), nil
	}
	s := path + ": " + summary(doc)
	if verify {
		s += ", audio verified"
	}
	return s, nil
}

// summary describes a document in one line. The reader has checked that its
// audio object matches the FLAC stream.
func summary(doc *osifmeta.Document) string {
	a := doc.Audio
	s := fmt.Sprintf("OSIF %s, %d Hz, %d ch, %d bit, %.3f s, %s, %s",
		doc.Version, a.SampleRate, a.Channels, a.BitsPerSample, float64(a.Frames)/float64(a.SampleRate),
		count(len(doc.Regions), "region"), count(len(doc.Instruments), "instrument"))
	if len(doc.Instruments) == 0 {
		return s
	}
	var ids []string
	for i, in := range doc.Instruments {
		if i == maxListed {
			ids = append(ids, fmt.Sprintf("%d more", len(doc.Instruments)-i))
			break
		}
		ids = append(ids, in.ID)
	}
	return s + " (" + strings.Join(ids, ", ") + ")"
}

func count(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}
