# OSIF JSON Schema

`osif-2.0.0.schema.json` is the JSON Schema (draft 2020-12) for the document stored in the `OSIF` application block of an OSIF file, as defined in [specification 2.0](../open_sound_instrument_format_osif_spec_v2.0.md). One schema file is published for each version of the specification, and each stays unchanged once its version is released: `osif-0.1.0.schema.json` is the schema of the 0.1.0 draft, as tagged `v0.1.0`, and `osif-1.0.0.schema.json`, `osif-1.0.1.schema.json`, `osif-1.0.2.schema.json` and `osif-1.0.4.schema.json` are the schemas of versions 1.0.0, 1.0.1, 1.0.2 and 1.0.4. No version 1.0.3 was released, so it has no schema.

The 2.0.0 schema differs from 1.0.4 in two names and in nothing else: `voice.fadeout` is `voice.fadeOut`, and the `tracking` source `note` is `key`. The 1.0.4, 1.0.2, 1.0.1 and 1.0.0 schemas accept the same documents as each other, apart from the value of `version`. From 1.0.1 on, the `md5` pattern has no lookahead, so every pattern compiles with Go's `regexp` package and other RE2 engines; the two schemas before it need an engine with lookahead.

All of them are built into `osif-validate`, which checks each document against the schema for the version it names. `osif-validate -schema` writes the latest schema to standard output, and `osif-validate -schema 1.0.0` writes that version's. Go programs can use the package in this folder, `github.com/thetanil/osif/v2/schema`. For a new version, add its schema file, set `Version` in [docrules.go](../docrules/docrules.go), and list the version before it in `versions` in [schema.go](schema.go).

## What the schema checks

The schema checks the shape of every object in sections 3 to 9: required fields, types, enumerations, numeric ranges, identifier and reverse-domain patterns, the time, rate and frequency value forms, and the fields allowed for each modulator type.

It also checks these rules that depend on other fields of the same object:

- A filter with a `mode` other than `off` has a `cutoff`.
- A one-shot region has no `sustainLoop`.
- A modulator has `of` exactly when its target is `mod.amount` or `mod.rate`.
- `amount` is 0 to 1 for `volume` and `mod.amount` targets, and above 0 for `mod.rate`.
- `points` values and `out` ranges lie within 0 to 1 for unipolar targets and -1 to +1 for bipolar targets.
- The first point of a point envelope has time zero, and all its points use the same time unit.
- Annotation keys beginning with `osif.` are limited to `osif.loudness`.
- Names in `requires` that begin with `osif.` are one of the four features, and extension keys do not begin with `osif.`.
- An instrument lists a feature in `requires` when one of its own fields needs it: `osif.filter` for a filter whose `mode` is not `off` or a modulator on `cutoff` or `resonance`, `osif.polyphony` for a `maxVoices` other than 1, and `osif.modulation` for any modulator that is not core by section 9.8, including a second core vibrato.

## Strictness

The schema rejects fields it does not define, except inside `annotations` values and `extensions`. This is for writers: a writer conforms when its documents validate (section 11), and a strict schema catches misspelt fields.

Readers follow different rules. Section 4 says a reader MUST ignore fields it does not know within a major version, so a reader should not reject a document from a later minor version just because it fails this schema. A reader also scopes each error as section 4 sets out: an error in the document, a region or an instrument rejects the whole file, except that an instrument requiring a feature of a later version is skipped without being checked, and an error in `annotations` or `meta` only means that object is ignored. A schema failure tells you a document is invalid, not which of these applies.

The size limits of section 4 (regions, instruments, modulators, points) are minimums a reader must accept, not caps, so the schema does not enforce them. It does enforce the hard limits of 128 keymap entries and 128 tuning entries.

## Rules the schema cannot check

JSON Schema cannot compare values across objects or within arrays, so a writer or validator must check these separately:

- `id` values are unique among regions, among instruments, and among each instrument's modulators.
- Every keymap `region` and every modulator `of` names an existing region or modulator.
- The modulator named in `of` does not itself have a `mod.*` target.
- `mod.rate` does not name a `tracking` or `random` modulator.
- Region `end` is greater than `start` and at most `audio.frames`.
- Loop `start` is less than loop `end`, and loop `end` is at most the region length.
- Keymap ranges have `low <= high` and do not overlap.
- Each key appears at most once in `tuning.frequencies`.
- Point envelope times increase strictly.
- `sustain` and `loop` indices lie within `points`.
- A `sustain` pair `[i, j]` has `i <= j`: a sustain loop's start must not come after its end. A pair with `i` equal to `j` is a sustain point and means the same as the single index `i` (section 9.4).
- A `loop` pair has `i < j`.
- `meta.license` is a valid SPDX license expression. The schema only requires a non-empty string.
- `meta.tags` entries are lowercase. The schema rejects only ASCII capitals.
- `meta.url` is a URI. The schema marks it with `format: uri`, which most validators don't enforce by default.
- An instrument lists `osif.sustainLoop` when a region it maps has a `sustainLoop`, or a `points` `sustain` pair has `i < j`. The first crosses from instrument to region, and the second compares two array items.
- `requires` lists no feature the instrument does not use.
- Every name in `requires` is an extension or feature the reader implements (a reader rule, not a document rule).
- The `audio` fields match the FLAC STREAMINFO block (section 3).

## Tests

Each schema has a folder of tests named for its version, such as `tests/2.0.0/`. Its `valid/` holds documents that must validate, and its `invalid.json` lists cases that each patch one of those documents and must fail. Run every version's tests with:

```sh
pip install jsonschema
python3 schema/tests/run.py
```

`go test ./schema` runs the same documents and cases through the schemas built into `osif-validate`.
