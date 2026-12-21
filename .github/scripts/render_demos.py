#!/usr/bin/env python3
"""Render the core demos to Ogg Vorbis.

Plays every demo in DEMOS (examples/core-demos/demos.json) on its instrument in
FILE with the reference renderer, encodes the result with oggenc, and writes
DIR/NAME.ogg for each demo and DIR/DEMOS.md, a list of the demos and what each
one lets you hear.

A demo fails, and so does this script, if the renderer ignores any feature
(it renders every feature of version 0.1) or clips the output.

Usage: render_demos.py OSIF_RENDER FILE DEMOS DIR
"""

import json
import os
import subprocess
import sys
import tempfile


def main():
    if len(sys.argv) != 5:
        sys.exit(__doc__.strip())
    renderer, osif_file, demos_path, out_dir = sys.argv[1:]
    with open(demos_path, encoding="utf-8") as f:
        demos = json.load(f)
    os.makedirs(out_dir, exist_ok=True)
    failed = []
    lines = [
        "## Core demos",
        "",
        f"Each Ogg file plays one instrument of `{os.path.basename(osif_file)}`, also attached, "
        "with the reference renderer. The first demos use the core feature set, and the rest "
        "the feature level above it: filters, sustain loops, tuning, `tracking` and `random` "
        "modulators, complex modulators, and LFOs and envelopes on every target.",
        "",
        "| File | Demo | Listen for |",
        "| --- | --- | --- |",
    ]
    with tempfile.TemporaryDirectory() as tmp:
        for d in demos:
            notes = os.path.join(tmp, d["name"] + ".notes.json")
            wav = os.path.join(tmp, d["name"] + ".wav")
            ogg = os.path.join(out_dir, d["name"] + ".ogg")
            with open(notes, "w", encoding="utf-8") as f:
                json.dump(d["notes"], f)
            r = subprocess.run(
                [renderer, "-i", osif_file, "-instrument", d["instrument"], "-notes", notes, "-o", wav],
                capture_output=True, text=True,
            )
            msg = r.stderr.strip()
            if r.returncode != 0 or "ignored" in msg or "clipped" in msg:
                failed.append(d["name"])
                print(f"FAIL {d['name']}\n{msg}")
                continue
            subprocess.run(
                ["oggenc", "--quiet", "-q", "6", "-t", d["title"], "-c", "COMMENT=" + d["listen"], "-o", ogg, wav],
                check=True,
            )
            print(f"ok   {d['name']}.ogg: {msg.splitlines()[-1]}")
            lines.append(f"| `{d['name']}.ogg` | {d['title']} | {d['listen']} |")
    with open(os.path.join(out_dir, "DEMOS.md"), "w", encoding="utf-8") as f:
        f.write("\n".join(lines) + "\n")
    if failed:
        sys.exit(f"{len(failed)} of {len(demos)} demos failed: {', '.join(failed)}")
    print(f"{len(demos)} demos rendered")


if __name__ == "__main__":
    main()
