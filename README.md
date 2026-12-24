# osif
Open Sound Instrument Format (OSIF)

The specification is [open_sound_instrument_format_osif_spec_v2.0.md](open_sound_instrument_format_osif_spec_v2.0.md), and the JSON Schema for its document model is in [schema/](schema/).

| Part | Where |
| --- | --- |
| Specification | [open_sound_instrument_format_osif_spec_v2.0.md](open_sound_instrument_format_osif_spec_v2.0.md) |
| JSON Schema for the document | [schema/](schema/) |
| Validator, with the schema built in | [cmd/osif-validate](cmd/osif-validate/), see [Validating a document](#validating-a-document) |
| Conformance test vectors | [conformance/](conformance/), see [Conformance test vectors](#conformance-test-vectors) |
| Reference renderer | [cmd/osif-render](cmd/osif-render/), see [Reference renderer](#reference-renderer) |

## Examples

Each folder in [examples/](examples/) holds an OSIF file, its document as JSON, and a notes file for the renderer. Appendix A of the specification walks through the first three.

| Example | Shows |
| --- | --- |
| [glass-keys](examples/glass-keys/) | A complete document: two looped notes with every top-level field (A.1) |
| [break](examples/break/) | A drum break sliced one region per key, a second instrument sharing the slices, and a reversed slice (A.2) |
| [saw-cycle](examples/saw-cycle/) | A single-cycle waveform with its root at sample rate divided by cycle length (A.3) |
| [tone](examples/tone/) | A test tone used by the renderer's tests |
| [core-demos](examples/core-demos/) | One instrument for each audible parameter of version 2.0, the core and the four features above it, with the notes that demonstrate it in `demos.json`. Every release attaches them rendered to Ogg Vorbis, with the instrument file |

The core demos' audio is synthesised by [examples/core-demos/gen](examples/core-demos/gen/). After a change to `core-demos.json`, rebuild the file and render the demos:

```sh
go run ./examples/core-demos/gen
go build -o osif-render ./cmd/osif-render
python3 .github/scripts/render_demos.py ./osif-render examples/core-demos/core-demos.osif.flac \
    examples/core-demos/demos.json demos/    # needs oggenc, from vorbis-tools
```

## Validating a document

`osif-validate` checks a document in two parts. The JSON Schema, which is built into the program, checks the shape of each object, using the schema for the `version` the document names. The rest are the rules that compare values across objects or that the schema cannot express, such as unique ids, references to regions and modulators, keymap overlaps, region and loop bounds, point envelope order, tuning keys, the SPDX license expression, and that each instrument's `requires` lists exactly the features it uses. [schema/README.md](schema/README.md) lists both sets of rules.

```sh
# Check an OSIF file or a bare JSON document; give as many as you like
go run ./cmd/osif-validate examples/tone/tone.osif.flac my.json

# Also reject instruments whose requires names an extension this reader does not implement
go run ./cmd/osif-validate -implements org.example.granular my.osif.flac

# Check as a core player, which implements no feature: instruments that need one are listed
go run ./cmd/osif-validate -core my.osif.flac

# Write the built-in schema to standard output: the latest, or a given version
go run ./cmd/osif-validate -schema > osif.schema.json
go run ./cmd/osif-validate -schema 1.0.0
```

Each release from v1.0.1 on attaches `osif-validate`, `osif-render` and `osif-pack` built for Linux, macOS and Windows, so none of this needs Go.

`osif-validate` reports every problem with a JSON Pointer, and any problem rejects the whole file. Given an OSIF file, it reads the document from the `OSIF` application block and also compares the `audio` object with STREAMINFO. `-q` prints only rejected files. The exit status is 0 when every file passes, 1 when any file is rejected, and 2 on a usage or read error.

## Conformance test vectors

[conformance/](conformance/) holds the test vectors of section 11: the control values the reference renderer produces for a set of files, instruments and notes, sampled at a fixed control rate. They cover key frequencies, region and loop boundaries, every modulator and target value, voice limits, and the random generator of section 9.7. Another implementation renders the same inputs and compares its values with the expected traces.

| Path | Contents |
| --- | --- |
| [conformance/cases.json](conformance/cases.json) | Every case: input file, instrument, tempo, sample rate, control rate and notes |
| [conformance/expected/](conformance/expected/) | The expected trace for each case |
| [conformance/rng.json](conformance/rng.json) | Vectors for the random generator |
| [conformance/README.md](conformance/README.md) | The case list, the input and output formats, the timing rules and the comparison tolerance |

```sh
go test ./conformance        # render every case and compare it with its vector
go run ./conformance/gen     # rebuild the vectors after a change to the renderer or cases.json
```

## Reference renderer

This repository holds the Go reference renderer of section 11. It reads an OSIF file (a native FLAC stream with the document in an `OSIF` application block), checks it as a conforming reader, plays a list of notes on one instrument, and writes a WAV file. Its audio is informative; the control values it can write with `-trace` are the values section 11 makes normative.

The renderer declicks its audio, whatever the file asks for. Each voice's gain is smoothed so that it starts from silence and a jump in a volume or pan envelope becomes an S-shaped ramp of about 4 ms. Pitch moves at most an octave in 2 ms, so a stepped pitch LFO bends instead of clicking. A voice that ends at note-off fades out the same way, and one that runs out of audio at the end of a region, including a reversed or one-shot one, fades over its last 4 ms. A ping-pong loop slows to a stop and turns back over 2 ms instead of reversing at once. A filter's cutoff and resonance are smoothed over a fraction of a millisecond, so a step in either does not click. None of this changes a control value or a trace; `-no-declick` turns it off to hear the frames exactly as played.

`render.ClickScore` measures whether rendered audio clicks: for each millisecond it compares the sharpest high-frequency content with the sharpest in the 3 to 50 ms either side, so a step or corner that the surrounding sound does not have scores high. Clean audio scores below 3, and a click 15 or more. `go test ./examples/core-demos` renders every core demo and fails if any scores above 5; add `-v` to see every score. It is a heuristic, not a listening test: it can miss a click hidden under louder high frequencies.

Requires Go 1.24 or later.

```sh
# Summarize files, one line each
go run ./cmd/osif-render -info examples/*/*.osif.flac

# Print a file's whole document as JSON
go run ./cmd/osif-render -info -json examples/tone/tone.osif.flac

# Also decode the audio and check its MD5 signature
go run ./cmd/osif-render -info -verify examples/tone/tone.osif.flac

# Render notes given on the command line, as key[:velocity[:start[:duration]]] with times in beats
go run ./cmd/osif-render -i examples/tone/tone.osif.flac -instrument lead \
    -note 60:1:0:2 -note 64:1:1:2 -note 67:1:2:2 -tempo 120 -o out.wav

# Render a notes file, write 24-bit 48 kHz, and dump control values at 100 Hz
go run ./cmd/osif-render -i examples/tone/tone.osif.flac -notes examples/tone/notes.json \
    -rate 48000 -bits 24 -trace trace.json -o out.wav

# Make an OSIF file from FLAC or WAV audio and a JSON document
go run ./cmd/osif-pack -audio my.wav -doc my.json -o my.osif.flac
```

`osif-pack` fills in the document's `audio` object from the audio, so the integrity fields always match. The encoded audio of a FLAC file goes into the result exactly as it is, never encoded again. WAV audio is encoded to FLAC with a simple built-in encoder. The `flac` tool or ffmpeg can make a smaller file, so encode with one of those first if size matters.

It also adds what section 3 recommends: padding directly after the document, and a seek point for the start of every region. FLAC seek points name whole FLAC frames, so each is at the FLAC frame that holds the region's start. When a FLAC file has these blocks already:

- Its seek points are kept and the regions' are added. Placeholders, and points that do not match a frame of the stream, are dropped.
- Its padding moves to directly after the document. It keeps its size, or grows to the recommended one.

All its other metadata, such as tags and pictures, is kept. `osif-pack` rejects a document that breaks a rule a player depends on, but it does not run the JSON Schema. A misspelt field name counts as an unknown field and is kept without a warning, so check the result with `osif-validate`.

In Go, `osif.Pack` does all of this on bytes in memory: `file, err := osif.Pack(audio, document)`. It does not run the schema either; `schema.Check` does.

A Go program that encodes its own FLAC, or only needs documents and headers, can import package `osifmeta` instead of `osif`. It has the document types, `ReadInfo`, `Validate`, `Embed` and `PackFLAC`, and builds no FLAC codec into the program. `PackFLAC` does what `osif.Pack` does for a FLAC file and checks the checksum of every FLAC frame, but does not decode the audio to check its MD5 signature.

`-info` reads only each file's header, so it is fast however long the audio is, but it cannot tell whether the audio is damaged or cut short; `-verify` can. It checks the document in both cases. A file it cannot read is reported on standard error and the rest are still read; the exit status is then 1. With several files, `-json` prints one document per line, in the order the files were given. In Go, `osifmeta.ReadInfo` does the same as `-info` and `osif.Read` the same as `-info -verify`.

### In a Go program

```sh
go get github.com/thetanil/osif/v2
```

```go
f, err := osif.ReadFile("kit.osif.flac") // decodes the audio and checks the file as a conforming reader
if err != nil {
	return err
}
notes := []render.Note{{Key: 36, Velocity: 1, Start: 0, Duration: 0.5}}
res, err := render.Render(f, "kit", notes, render.Options{})
```

The import path ends in `/v2` because version 2 renamed parts of the Go API and two names in the format (`voice.fadeout` is now `fadeOut`, and the tracking source `note` is now `key`). Version 1 files still open: the document types always use the version 2 names, whichever version the file was written in. Version 1 of the module stays at `github.com/thetanil/osif`.

Every public package has runnable examples in its documentation; `go doc -all ./osif` prints them with the rest.

A file is untrusted input. `osif.Read` and `render.Render` return an error for a file that is damaged or invalid, and are tested against files built to crash or stall them: a header that claims more audio than the file holds, frames that disagree with the header, and valid documents that ask for absurd pitches and rates. Memory use follows the audio actually decoded and the length of the render, never a number the file only claims. The renderer's own limits are `render.MaxOctaves` and `render.MaxStep`.

### Layout

| Package | Contents |
| --- | --- |
| `osif` | Reading and decoding files, integrity checks, packing audio and a document into a file. |
| `osifmeta` | The parts that need no FLAC codec: document types and validation, reading a file's header, packing audio that is already FLAC |
| `render` | Voices, loops, modulators and mixing |
| `rng` | The xoshiro128\*\* generator of section 9.7, checked against its test vectors |
| `wav` | WAV reading and writing |
| `docrules` | The document rules JSON Schema cannot express (listed in [schema/README.md](schema/README.md)), and SPDX expression checking |
| `schema` | The published JSON Schemas, embedded, and validation against them |
| `conformance` | The test vectors, the test that checks the renderer against them, and the generator in `conformance/gen` |
| `cmd/osif-render`, `cmd/osif-pack`, `cmd/osif-validate` | Command-line tools |

### What it renders

The renderer is a full player of version 2.0: it implements the core and all four features of section 4 (`osif.sustainLoop`, `osif.polyphony`, `osif.filter` and `osif.modulation`). It also reads version 1 files (1.0.0 to 1.0.4) and version 0.1.0 files, the draft before 1.0, under the version 2 names.

| Area | Rendered |
| --- | --- |
| Regions | Forward and reversed regions, forward and ping-pong loops, region `sustainLoop`, `gain` and `pan`, one-shot and unpitched regions, `root` in Hz or key and cents |
| Keys | Keymap, and the `tuning` map (`referenceHz` and `frequencies`) |
| Filter | `lowpass`, `highpass`, `bandpass` and `notch`, at 12 or 24 dB, with `resonance` |
| Modulators | `points`, `ahd`, `adsr`, `lfo` (all shapes and triggers, `fadeIn`, rates in Hz or beats), `tracking` and `random`, on every target: volume, pan, pitch, cutoff and resonance, and `mod.amount` and `mod.rate` for complex modulators |
| Voices | `fadeOut`, velocity scaling of volume (`velocityAmount`), voice limits (any `maxVoices`) |

Implementation choices where the specification leaves room:

- Resampling is linear interpolation. Pan is a balance law with unity gain at centre. Output is always stereo.
- The filter is a state-variable filter per voice and channel, one two-pole stage for 12 dB and two for 24 dB. Resonance 0 is a Butterworth response, and resonance 1 gives the resonant stage a Q of 8, short of self-oscillation. Band-pass has unity gain at its centre. The cutoff stays between 10 Hz and 0.45 times the output rate. `render.MaxFilterQ` documents the details.
- With a tuning map, `keyHz` is the key's mapped frequency; a region's `root` in keys is still resolved in 12-TET with A4 = 440 Hz (section 6).
- At note-off, a voice in its sustain loop leaves it where it is and plays forward, into `loop` or to the end of the region. If it is already past the end of `loop`, it jumps to the loop's start, as Impulse Tracker does. A voice released while a ping-pong sustain loop plays backwards turns and plays forward.
- A modulator whose rate is modulated by `mod.rate` runs on its own clock, which advances by the rate factor each output sample. Its values therefore depend slightly on the output sample rate when the factor changes over time; with a constant factor, such as from `tracking` or `random`, they do not.
- A `tracking` modulator whose `in` range has zero width is a step: `out[0]` below it and `out[1]` at or above it.
- Tempo comes from `-tempo`, then the instrument's `referenceTempo`, then 125 BPM (the export default of section 10.3).
- A `points` envelope counts as having a release stage when it has a `sustain` marker, and an `adsr` always has one; an `ahd` never does. Without a volume envelope with a release stage, and without `fadeout`, a voice ends at note-off (section 7).
- An `adsr` released before it reaches its sustain level falls to 0 from the value it had at note-off, over the full `release` time.
- On a one-shot region, point envelope `sustain` markers are ignored, so the envelope runs to its end, and an `adsr` holds at its sustain level (section 5).
- An unmapped key starts no voice and cuts nothing, but still counts as a note-on for `noteIndex`.
- A `random`-shape LFO draws a new value every 1/rate seconds from note-on (from transport time 0 when `free`), independent of `phase`.
- Any invalid document is rejected as a whole.

## Releases

Releases are git tags named `vMAJOR.MINOR.PATCH` on `main`; the first is [v0.1.0](https://github.com/thetanil/osif/releases/tag/v0.1.0). A released version never changes: any later change, however small, is released under a new version number.

To release, either publish a release on GitHub's release page with a new tag `vMAJOR.MINOR.PATCH` on `main`, or push that tag. Both run [the release workflow](.github/workflows/release.yml). It checks that `schema/osif-MAJOR.MINOR.PATCH.schema.json` exists, waits for CI to pass on the commit, renders the core demos and builds the command-line tools with [build_release.sh](.github/scripts/build_release.sh). It then attaches an Ogg file for each demo, `core-demos.osif.flac`, an archive of the tools for each platform and `SHA256SUMS` to the release, which it creates if there is none. It refuses a release that already has its files.

If the workflow failed, run it by hand from the Actions tab with the tag. v0.1.0 and v1.0.0 have no files attached, and their sources have no build script to make them with. CI uploads the same files as the `core-demos` artifact on every pull request, so the demos can be heard before a release.
