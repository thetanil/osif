// Command osif-validate checks OSIF documents against the rules of the draft
// specification that the JSON Schema cannot express: unique ids, references
// to regions and modulators, keymap overlaps, region and loop bounds, point
// envelope order and indices, tuning keys, the SPDX license expression, tag
// case and the URL. The full list is in schema/README.md.
//
//	osif-validate kit.osif.flac
//	osif-validate -implements org.example.granular kit.json
//
// Each argument is either an OSIF file, from which the document is read out of
// the OSIF application block and its audio object is compared with STREAMINFO,
// or a bare JSON document. Run the JSON Schema as well: this command does not
// check the shape of the document.
//
// Any problem rejects the whole file. The exit status is 0 when every file
// passes, 1 when any file is rejected, and 2 on a usage or read error.
package main

import (
	"bytes"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/mewkiz/flac"
	"github.com/mewkiz/flac/meta"
	"github.com/thetanil/osif/docrules"
	"github.com/thetanil/osif/osif"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("osif-validate", flag.ContinueOnError)
	fs.SetOutput(stderr)
	implements := fs.String("implements", "", "comma-separated extension keys and features (such as osif.filter) this reader implements; when set, every name in an instrument's requires must be one of them")
	core := fs.Bool("core", false, "check as a core player: with -implements, only the listed features and extensions count as implemented; alone, none do")
	quiet := fs.Bool("q", false, "print only rejected files")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: osif-validate [-core] [-implements names] [-q] file...")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() == 0 {
		fs.Usage()
		return 2
	}
	var opt docrules.Options
	if *core {
		opt.Implements = map[string]bool{}
	}
	if *implements != "" {
		if opt.Implements == nil {
			opt.Implements = map[string]bool{}
		}
		for _, k := range strings.Split(*implements, ",") {
			if k = strings.TrimSpace(k); k != "" {
				opt.Implements[k] = true
			}
		}
	}

	status := 0
	for _, path := range fs.Args() {
		problems, err := checkFile(path, opt)
		if err != nil {
			fmt.Fprintf(stderr, "%s: %v\n", path, err)
			status = max(status, 2)
			continue
		}
		if len(problems) == 0 {
			if !*quiet {
				fmt.Fprintf(stdout, "%s: ok\n", path)
			}
			continue
		}
		noun := "problems"
		if len(problems) == 1 {
			noun = "problem"
		}
		fmt.Fprintf(stdout, "%s: rejected, %d %s\n", path, len(problems), noun)
		for _, p := range problems {
			fmt.Fprintf(stdout, "  %s\n", p)
		}
		status = max(status, 1)
	}
	return status
}

// checkFile reads path as an OSIF file if it starts with the FLAC marker, and
// as a JSON document otherwise. A broken container is a problem with the
// file, not a read error.
func checkFile(path string, opt docrules.Options) ([]docrules.Problem, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if !bytes.HasPrefix(data, []byte("fLaC")) {
		return docrules.Check(data, opt), nil
	}
	doc, si, err := readContainer(data)
	if err != nil {
		return []docrules.Problem{{Message: err.Error()}}, nil
	}
	opt.StreamInfo = si
	return docrules.Check(doc, opt), nil
}

// readContainer returns the document in the single OSIF application block and
// the STREAMINFO values.
func readContainer(data []byte) ([]byte, *docrules.StreamInfo, error) {
	stream, err := flac.Parse(bytes.NewReader(data))
	if err != nil {
		return nil, nil, fmt.Errorf("not a native FLAC stream: %w", err)
	}
	defer stream.Close()
	var doc []byte
	n := 0
	for _, b := range stream.Blocks {
		if app, ok := b.Body.(*meta.Application); ok && app.ID == osif.AppID {
			doc = app.Data
			n++
		}
	}
	switch {
	case n == 0:
		return nil, nil, errors.New("no OSIF application block: not an OSIF file")
	case n > 1:
		return nil, nil, fmt.Errorf("file must contain exactly one OSIF application block, found %d", n)
	}
	info := stream.Info
	return doc, &docrules.StreamInfo{
		SampleRate:    info.SampleRate,
		Channels:      int(info.NChannels),
		BitsPerSample: int(info.BitsPerSample),
		Frames:        info.NSamples,
		MD5:           hex.EncodeToString(info.MD5sum[:]),
	}, nil
}
