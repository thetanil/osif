#!/usr/bin/env python3
"""Check the OSIF JSON Schema against the test documents.

Every file in valid/ must validate. Every case in invalid.json applies a list
of JSON Patch operations (add, replace, remove) to a file in valid/, and the
result must fail validation.

Requires the jsonschema package (pip install jsonschema).
"""
import copy
import json
import pathlib
import sys

from jsonschema import Draft202012Validator

HERE = pathlib.Path(__file__).resolve().parent
SCHEMA = HERE.parent / "osif-0.1.0.schema.json"


def pointer_parts(path):
    return [p.replace("~1", "/").replace("~0", "~") for p in path.split("/")[1:]]


def apply_patch(doc, ops):
    doc = copy.deepcopy(doc)
    for op in ops:
        *parents, last = pointer_parts(op["path"])
        target = doc
        for part in parents:
            target = target[int(part)] if isinstance(target, list) else target[part]
        if isinstance(target, list):
            index = len(target) if last == "-" else int(last)
            if op["op"] == "add":
                target.insert(index, op["value"])
            elif op["op"] == "replace":
                target[index] = op["value"]
            else:
                del target[index]
        else:
            if op["op"] == "remove":
                del target[last]
            else:
                if op["op"] == "replace" and last not in target:
                    raise KeyError(op["path"])
                target[last] = op["value"]
    return doc


def main():
    schema = json.loads(SCHEMA.read_text())
    Draft202012Validator.check_schema(schema)
    validator = Draft202012Validator(schema)
    failures = 0

    valid = {p.name: json.loads(p.read_text()) for p in sorted((HERE / "valid").glob("*.json"))}
    for name, doc in valid.items():
        errors = list(validator.iter_errors(doc))
        if errors:
            failures += 1
            print(f"FAIL valid/{name} should validate:")
            for e in errors:
                print(f"    {e.json_path}: {e.message}")

    cases = json.loads((HERE / "invalid.json").read_text())
    for case in cases:
        doc = apply_patch(valid[case["base"]], case["patch"])
        if validator.is_valid(doc):
            failures += 1
            print(f"FAIL invalid case should not validate: {case['description']}")

    total = len(valid) + len(cases)
    print(f"{total - failures} of {total} checks passed")
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
