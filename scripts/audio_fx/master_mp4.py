#!/usr/bin/env python3
"""Master any existing MP4 or WAV with MIT audio_fx (sidechain ducking -9 dB + -14 LUFS loudnorm).

Usage:
  python master_mp4.py --in input.mp4 --out output.mp4 --bgm minimal_pad --bgm-gain 0.16
"""
from __future__ import annotations

import argparse
import json
import subprocess
import tempfile
from pathlib import Path

from mix_master import build_master_mix


def main() -> None:
    p = argparse.ArgumentParser(description="Apply ducked procedural BGM + Foley SFX + -14 LUFS mastering to an MP4")
    p.add_argument("--in", dest="inp", required=True, help="Input MP4 path")
    p.add_argument("--out", required=True, help="Output mastered MP4 path")
    p.add_argument("--bgm", default="minimal_pad", help="BGM preset or 'none'")
    p.add_argument("--bgm-gain", type=float, default=0.16, help="BGM level before ducking (default 0.16)")
    p.add_argument("--events-json", default=None, help="Optional JSON array/file of [{t, sfx, gain, pan}]")
    args = p.parse_args()

    inp = Path(args.inp)
    out = Path(args.out)
    out.parent.mkdir(parents=True, exist_ok=True)
    events = []
    if args.events_json:
        ep = Path(args.events_json)
        raw = json.loads(ep.read_text(encoding="utf-8")) if ep.exists() else json.loads(args.events_json)
        events = raw.get("events", raw) if isinstance(raw, dict) else raw

    with tempfile.TemporaryDirectory() as td:
        voice_wav = Path(td) / "src.wav"
        master_wav = Path(td) / "master.wav"
        subprocess.check_call([
            "ffmpeg", "-y", "-v", "error", "-i", str(inp),
            "-vn", "-ar", "48000", "-ac", "2", "-c:a", "pcm_s16le", str(voice_wav),
        ])
        res = build_master_mix(
            duration=0.0,
            out_wav=str(master_wav),
            bgm_style=args.bgm,
            bgm_gain=args.bgm_gain,
            events=events,
            voice_path=str(voice_wav),
            voice_offset=0.0,
        )
        subprocess.check_call([
            "ffmpeg", "-y", "-v", "error",
            "-i", str(inp), "-i", str(master_wav),
            "-map", "0:v:0", "-map", "1:a:0",
            "-c:v", "copy", "-c:a", "aac", "-b:a", "192k",
            "-shortest", "-movflags", "+faststart",
            str(out),
        ])
        print(json.dumps({"ok": True, "out": str(out), "master": res}))


if __name__ == "__main__":
    main()
