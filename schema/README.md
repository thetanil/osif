# OSIF JSON Schema

`osif-0.1.0.schema.json` is the JSON Schema (draft 2020-12) for the document stored in the `OSIF` application block of an OSIF file, as defined in [draft specification 0.1](../open_sound_instrument_format_osif_draft_spec_v0.1.md). One schema file is published for each version of the specification.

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

## Strictness

The schema rejects fields it does not define, except inside `annotations` values and `extensions`. This is for writers: a writer conforms when its documents validate (section 11), and a strict schema catches misspelt fields.

Readers follow different rules. Section 4 says a reader MUST ignore fields it does not know within a major version, so a reader should not reject a document from a later minor version just because it fails this schema. A reader also scopes each error as section 4 sets out: some errors reject the file, while an error in a region or instrument only skips the instruments it affects, and an error in `annotations` or `meta` only means that object is ignored. A schema failure tells you a document is invalid, not which of these applies.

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
- Every key in `requires` is a key the reader implements (a reader rule, not a document rule).
- The `audio` fields match the FLAC STREAMINFO block (section 3).

## Tests

`tests/valid/` holds documents that must validate. `tests/invalid.json` lists cases that each patch one of those documents and must fail. Run them with:

```sh
pip install jsonschema
python3 schema/tests/run.py
```
