# osif
Open Sound Instrument Format (OSIF)

The specification is [open_sound_instrument_format_osif_draft_spec_v0.1.md](open_sound_instrument_format_osif_draft_spec_v0.1.md), and the JSON Schema for its document model is in [schema/](schema/).

| Part | Where |
| --- | --- |
| Specification | [open_sound_instrument_format_osif_draft_spec_v0.1.md](open_sound_instrument_format_osif_draft_spec_v0.1.md) |
| JSON Schema for the document | [schema/](schema/) |
| Validator for the rules the schema cannot express | [cmd/osif-validate](cmd/osif-validate/), see [Validating a document](#validating-a-document) |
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
| [core-demos](examples/core-demos/) | One instrument for each audible parameter of the core feature set, with the notes that demonstrate it in `demos.json`. Every release attaches them rendered to Ogg Vorbis, with the instrument file |

The core demos' audio is synthesised by [examples/core-demos/gen](examples/core-demos/gen/). After a change to `core-demos.json`, rebuild the file and render the demos:

```sh
go run ./examples/core-demos/gen
go build -o osif-render ./cmd/osif-render
python3 .github/scripts/render_demos.py ./osif-render examples/core-demos/core-demos.osif.flac \
    examples/core-demos/demos.json demos/    # needs oggenc, from vorbis-tools
```

## Validating a document

A document is valid when it passes both the JSON Schema and `osif-validate`. The schema checks the shape of each object; `osif-validate` checks the rules that compare values across objects, such as unique ids, references to regions and modulators, keymap overlaps, region and loop bounds, point envelope order, tuning keys and the SPDX license expression. [schema/README.md](schema/README.md) lists both sets of rules.

```sh
# Check an OSIF file or a bare JSON document; give as many as you like
go run ./cmd/osif-validate examples/tone/tone.osif.flac my.json

# Also reject instruments whose requires names an extension this reader does not implement
go run ./cmd/osif-validate -implements org.example.granular my.osif.flac

# Check the shape against the schema (needs Python and jsonschema)
python schema/tests/run.py
```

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

The renderer declicks its audio, whatever the file asks for. Each voice's gain is smoothed so that it starts from silence and a jump in a volume or pan envelope becomes an S-shaped ramp of about 4 ms. Pitch moves at most an octave in 2 ms, so a stepped pitch LFO bends instead of clicking. A voice that ends at note-off fades out the same way, and one that runs out of audio at the end of a region, including a reversed or one-shot one, fades over its last 4 ms. A ping-pong loop slows to a stop and turns back over 2 ms instead of reversing at once. None of this changes a control value or a trace; `-no-declick` turns it off to hear the frames exactly as played.

`render.ClickScore` measures whether rendered audio clicks: for each millisecond it compares the sharpest high-frequency content with the sharpest in the 3 to 50 ms either side, so a step or corner that the surrounding sound does not have scores high. Clean audio scores below 3, and a click 15 or more. `go test ./examples/core-demos` renders every core demo and fails if any scores above 5; add `-v` to see every score. It is a heuristic, not a listening test: it can miss a click hidden under louder high frequencies.

Requires Go 1.24 or later.

```sh
# Look inside a file
go run ./cmd/osif-render -i examples/tone/tone.osif.flac -info

# Render notes given on the command line, as key[:velocity[:start[:duration]]] with times in beats
go run ./cmd/osif-render -i examples/tone/tone.osif.flac -instrument lead \
    -note 60:1:0:2 -note 64:1:1:2 -note 67:1:2:2 -tempo 120 -o out.wav

# Render a notes file, write 24-bit 48 kHz, and dump control values at 100 Hz
go run ./cmd/osif-render -i examples/tone/tone.osif.flac -notes examples/tone/notes.json \
    -rate 48000 -bits 24 -trace trace.json -o out.wav

# Make an OSIF file from FLAC or WAV audio and a JSON document
go run ./cmd/osif-pack -audio my.wav -doc my.json -o my.osif.flac
```

`osif-pack` fills in the document's `audio` object from the audio, so the integrity fields always match.

### Layout

| Package | Contents |
| --- | --- |
| `osif` | Container and document reading, integrity checks, validation, embedding a document in FLAC |
| `render` | Voices, loops, modulators and mixing |
| `rng` | The xoshiro128\*\* generator of section 9.7, checked against its test vectors |
| `wav` | WAV reading and writing |
| `docrules` | The document rules JSON Schema cannot express (listed in [schema/README.md](schema/README.md)), and SPDX expression checking |
| `conformance` | The test vectors, the test that checks the renderer against them, and the generator in `conformance/gen` |
| `cmd/osif-render`, `cmd/osif-pack`, `cmd/osif-validate` | Command-line tools |

### What it renders

The renderer implements the core of section 1. Features above the core are not rendered, and each one is reported as a JSON Pointer on stderr.

| Rendered | Reported and skipped |
| --- | --- |
| Forward and reversed regions, forward and ping-pong loops | Region `sustainLoop` |
| Keymap, region `gain` and `pan`, one-shot and unpitched regions, `root` in Hz or key and cents | `tuning` (keys use 12-TET, A4 = 440 Hz) |
| `points`, `ahd` and `adsr` envelopes on volume and pan, with `sustain` and `loop` markers on `points` | `filter` and every cutoff or resonance modulator |
| One `lfo` on pitch, all shapes and triggers, `fadeIn`, rates in Hz or beats | Envelopes on pitch, `tracking`, `random`, `mod.*`, LFOs on volume, pan and other targets, a second pitch LFO |
| `fadeout`, velocity scaling of volume (`velocityAmount`), voice limits (any `maxVoices`, not only 1) | |

Implementation choices where the draft leaves room:

- Resampling is linear interpolation. Pan is a balance law with unity gain at centre. Output is always stereo.
- Tempo comes from `-tempo`, then the instrument's `referenceTempo`, then 125 BPM (the export default of section 10.3).
- A `points` envelope counts as having a release stage when it has a `sustain` marker, and an `adsr` always has one; an `ahd` never does. Without a volume envelope with a release stage, and without `fadeout`, a voice ends at note-off (section 7).
- An `adsr` released before it reaches its sustain level falls to 0 from the value it had at note-off, over the full `release` time.
- On a one-shot region, point envelope `sustain` markers are ignored, so the envelope runs to its end, and an `adsr` holds at its sustain level (section 5).
- An unmapped key starts no voice and cuts nothing, but still counts as a note-on for `noteIndex`.
- A `random`-shape LFO draws a new value every 1/rate seconds from note-on (from transport time 0 when `free`), independent of `phase`.
- Any invalid document is rejected as a whole.

## Releases

Releases are git tags named `vMAJOR.MINOR.PATCH` on `main`; the first is [v0.1.0](https://github.com/thetanil/osif/releases/tag/v0.1.0). A released version never changes: any later change, however small, is released under a new version number.

Pushing an annotated tag `vMAJOR.MINOR.PATCH` on a commit of `main` whose CI passed runs [the release workflow](.github/workflows/release.yml). It checks that `schema/osif-MAJOR.MINOR.PATCH.schema.json` exists, renders the core demos and creates the GitHub release with an Ogg file for each demo and `core-demos.osif.flac`. The workflow refuses a tag that already has a release. v0.1.0 was tagged before the workflow existed, so it has no demos attached. CI uploads the same files as the `core-demos` artifact on every pull request, so the demos can be heard before a release.
