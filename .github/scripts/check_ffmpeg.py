#!/usr/bin/env python3
"""Check that slices can be added to a FLAC that ffmpeg encoded.

Encodes a FLAC with ffmpeg, packs it with osif-pack as an instrument of 2
regions, then packs the result again with 5. After each step it checks that:

- the encoded audio is byte for byte what ffmpeg wrote, and so is STREAMINFO;
- ffmpeg decodes it to the same samples as before;
- the seek table has a point at the FLAC frame that holds each region's start,
  and every point gives a true frame position, as ffprobe reports them;
- the stored document has the regions that were asked for;
- osif-validate accepts the file.

Reads the FLAC metadata itself, so it does not rely on the code it checks.

Usage: check_ffmpeg.py FFMPEG FFPROBE OSIF_PACK OSIF_VALIDATE
"""
import json
import pathlib
import struct
import subprocess
import sys
import tempfile

RATE = 44100
FRAMES = 4 * RATE
STREAMINFO, APPLICATION, SEEKTABLE = 0, 2, 3


def run(*args):
    return subprocess.run([str(a) for a in args], check=True, stdout=subprocess.PIPE).stdout


def split(path):
    """Return the metadata blocks of a FLAC file, and the audio after them."""
    data = path.read_bytes()
    assert data[:4] == b"fLaC", f"{path} is not a native FLAC file"
    blocks, pos, last = [], 4, False
    while not last:
        last = bool(data[pos] & 0x80)
        length = int.from_bytes(data[pos + 1 : pos + 4], "big")
        blocks.append((data[pos] & 0x7F, data[pos + 4 : pos + 4 + length]))
        pos += 4 + length
    return blocks, data[pos:]


def only(blocks, kind, prefix=b""):
    found = [b for t, b in blocks if t == kind and b.startswith(prefix)]
    assert len(found) == 1, f"{len(found)} metadata blocks of type {kind}, want 1"
    return found[0]


def frames(ffprobe, path):
    """Return (first sample, byte offset, samples) of every FLAC frame."""
    out = json.loads(run(ffprobe, "-v", "error", "-of", "json", "-show_entries",
                         "stream=time_base:packet=pts,pos,duration", path))
    assert out["streams"][0]["time_base"] == f"1/{RATE}", out["streams"]
    packets = [(int(p["pts"]), int(p["pos"]), int(p["duration"])) for p in out["packets"]]
    start = packets[0][1]
    return [(pts, pos - start, n) for pts, pos, n in packets]


def decode(ffmpeg, path):
    return run(ffmpeg, "-v", "error", "-xerror", "-i", path, "-f", "s16le", "-")


def main(argv):
    if len(argv) != 5:
        print(__doc__.strip(), file=sys.stderr)
        return 2
    ffmpeg, ffprobe, osif_pack, osif_validate = argv[1:]
    tmp = pathlib.Path(tempfile.mkdtemp())
    original = tmp / "ffmpeg.flac"
    run(ffmpeg, "-v", "error", "-f", "lavfi", "-i",
        f"aevalsrc=0.4*sin(2*PI*(200+100*t)*t)+0.1*random(0)|0.4*sin(2*PI*330*t):s={RATE}",
        "-frames:a", "1000000", "-af", f"atrim=end_sample={FRAMES}", "-c:a", "flac",
        "-sample_fmt", "s16", original)
    blocks, audio = split(original)
    samples = decode(ffmpeg, original)
    assert len(samples) == FRAMES * 4, f"ffmpeg decoded {len(samples)} bytes"
    all_frames = frames(ffprobe, original)
    assert len(all_frames) > 10 and sum(f[2] for f in all_frames) == FRAMES, all_frames
    print(f"ffmpeg wrote {len(all_frames)} FLAC frames, {len(audio)} bytes of audio")

    source = original
    for starts in [0, 90001], [0, 30000, 50000, 90001, 130000]:
        ends = starts[1:] + [FRAMES]
        regions = [{"id": f"slice{i}", "start": s, "end": e}
                   for i, (s, e) in enumerate(zip(starts, ends))]
        doc = tmp / "doc.json"
        doc.write_text(json.dumps({"regions": regions, "instruments": [{
            "id": "slices",
            "keymap": [{"keys": [60 + i, 60 + i], "region": r["id"]} for i, r in enumerate(regions)],
        }]}))
        packed = tmp / f"{len(starts)}-slices.osif.flac"
        run(osif_pack, "-audio", source, "-doc", doc, "-o", packed)
        valid = subprocess.run([osif_validate, packed], stdout=subprocess.PIPE, text=True)
        assert valid.returncode == 0, f"osif-validate: {valid.stdout}"

        new_blocks, new_audio = split(packed)
        assert new_audio == audio, "the encoded audio changed"
        assert only(new_blocks, STREAMINFO) == only(blocks, STREAMINFO), "STREAMINFO changed"
        assert decode(ffmpeg, packed) == samples, "the decoded audio changed"
        stored = json.loads(only(new_blocks, APPLICATION, b"OSIF")[4:])
        assert stored["regions"] == regions, stored["regions"]

        points = [(s, o, n) for s, o, n in struct.iter_unpack(">QQH", only(new_blocks, SEEKTABLE))]
        for p in points:
            assert p in all_frames, f"seek point {p} is not a FLAC frame"
        for start in starts:
            frame = next(f for f in all_frames if f[0] <= start < f[0] + f[2])
            assert frame in points, f"no seek point {frame} for the region at {start}"
        print(f"ok   {len(starts)} slices at {starts}: valid, seek points at {[p[0] for p in points]}")
        source = packed
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
