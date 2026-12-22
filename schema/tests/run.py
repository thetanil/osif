#!/usr/bin/env python3
"""Check each OSIF JSON Schema against its test documents.

Each folder named for a version, such as 1.0.0/, tests the schema
osif-<version>.schema.json. Every file in its valid/ must validate. Every case
in its invalid.json applies a list of JSON Patch operations (add, replace,
remove) to a file in valid/, and the result must fail validation.

Requires the jsonschema package (pip install jsonschema).
"""
import copy
import json
import pathlib
import sys

from jsonschema import Draft202012Validator

HERE = pathlib.Path(__file__).resolve().parent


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


def check_version(folder):
    schema_path = HERE.parent / f"osif-{folder.name}.schema.json"
    schema = json.loads(schema_path.read_text())
    Draft202012Validator.check_schema(schema)
    validator = Draft202012Validator(schema)
    failures = 0

    valid = {p.name: json.loads(p.read_text()) for p in sorted((folder / "valid").glob("*.json"))}
    for name, doc in valid.items():
        errors = list(validator.iter_errors(doc))
        if errors:
            failures += 1
            print(f"FAIL {folder.name}/valid/{name} should validate:")
            for e in errors:
                print(f"    {e.json_path}: {e.message}")

    cases = json.loads((folder / "invalid.json").read_text())
    for case in cases:
        doc = apply_patch(valid[case["base"]], case["patch"])
        if validator.is_valid(doc):
            failures += 1
            print(f"FAIL {folder.name} invalid case should not validate: {case['description']}")

    total = len(valid) + len(cases)
    print(f"{schema_path.name}: {total - failures} of {total} checks passed")
    return failures


def main():
    folders = sorted(p for p in HERE.iterdir() if p.is_dir() and (p / "invalid.json").exists())
    failures = sum(check_version(f) for f in folders)
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
