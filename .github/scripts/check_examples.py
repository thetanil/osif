#!/usr/bin/env python3
"""Validate the document embedded in each example OSIF file.

Reads every examples/**/*.osif.flac, pulls the JSON document out of its OSIF
FLAC application block, and checks it against the JSON Schema. This covers
what osif-pack actually wrote, including the "audio" object it fills in.

Usage: check_examples.py SCHEMA FILE...
Requires the jsonschema package.
"""
import json
import pathlib
import struct
import sys

from jsonschema import Draft202012Validator

APPLICATION = 2
OSIF_ID = b"OSIF"


def osif_documents(data):
    """Yield the payload of every OSIF application block in a FLAC file."""
    if data[:4] != b"fLaC":
        raise ValueError("not a native FLAC file")
    pos = 4
    while True:
        if pos + 4 > len(data):
            raise ValueError("truncated metadata block header")
        header = data[pos]
        length = struct.unpack(">I", b"\0" + data[pos + 1 : pos + 4])[0]
        body = data[pos + 4 : pos + 4 + length]
        if len(body) != length:
            raise ValueError("truncated metadata block")
        if header & 0x7F == APPLICATION and body[:4] == OSIF_ID:
            yield body[4:]
        pos += 4 + length
        if header & 0x80:
            return


def main(argv):
    if len(argv) < 3:
        print(__doc__.strip(), file=sys.stderr)
        return 2
    schema = json.loads(pathlib.Path(argv[1]).read_text())
    validator = Draft202012Validator(schema)
    failures = 0
    for name in argv[2:]:
        try:
            docs = list(osif_documents(pathlib.Path(name).read_bytes()))
            if len(docs) != 1:
                raise ValueError(f"expected one OSIF application block, found {len(docs)}")
            doc = json.loads(docs[0].decode("utf-8-sig"))
        except (OSError, ValueError) as e:
            failures += 1
            print(f"FAIL {name}: {e}")
            continue
        errors = list(validator.iter_errors(doc))
        if errors:
            failures += 1
            print(f"FAIL {name} does not validate:")
            for e in errors:
                print(f"    {e.json_path}: {e.message}")
        else:
            print(f"ok   {name}")
    total = len(argv) - 2
    print(f"{total - failures} of {total} example files passed")
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
