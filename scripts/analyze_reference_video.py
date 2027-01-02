#!/usr/bin/env python3
"""Analyze a reference video locally using FFmpeg + NumPy (0 cost, offline).
Extracts resolution, orientation, duration, scene-cut timestamps, per-cut keyframe
thumbnails, and lighting mood (morning / sunset / night) ready for Cartoon Cast Multi-Cut.
"""
from __future__ import annotations

import argparse
import json
import re
import subprocess
from pathlib import Path

import numpy as np


def probe_video(path: Path) -> dict:
    out = subprocess.check_output([
        "ffprobe", "-v", "error",
        "-show_entries", "format=duration:stream=codec_type,width,height,r_frame_rate",
        "-of", "json", str(path),
    ]).decode("utf-8")
    data = json.loads(out)
    dur = float(data.get("format", {}).get("duration") or 0.0)
    width, height, fps, has_audio = 1080, 1920, 30.0, False
    for st in data.get("streams", []):
        if st.get("codec_type") == "video":
            width = int(st.get("width") or width)
            height = int(st.get("height") or height)
            rf = st.get("r_frame_rate", "30/1")
            if "/" in rf:
                n, d = rf.split("/", 1)
                fps = float(n) / max(float(d), 1.0)
        elif st.get("codec_type") == "audio":
            has_audio = True
    orientation = "16:9" if width >= height else "9:16"
    return {
        "duration_sec": round(dur, 2),
        "width": width,
        "height": height,
        "orientation": orientation,
        "fps": round(fps, 2),
        "has_audio": has_audio,
    }


def detect_scene_cuts(path: Path, duration: float, max_cuts: int = 6) -> list[float]:
    """Return sorted start timestamps for up to max_cuts logical segments."""
    proc = subprocess.run(
        [
            "ffmpeg", "-v", "info", "-i", str(path),
            "-vf", "select='gt(scene,0.28)',showinfo",
            "-vsync", "vfr", "-f", "null", "-",
        ],
        capture_output=True, text=True,
    )
    pts = [0.0]
    for m in re.finditer(r"pts_time:([0-9]+(?:\.[0-9]+)?)", proc.stderr):
        t = float(m.group(1))
        if t - pts[-1] >= 1.5 and t < max(0.0, duration - 1.0):
            pts.append(round(t, 2))
    # Fallback to even segments if clip is one continuous take
    if len(pts) < 2:
        n = min(max_cuts, max(2, int(round(duration / 6.0)))) if duration >= 8.0 else 1
        step = duration / max(n, 1)
        pts = [round(i * step, 2) for i in range(n)]
    # Cap cleanly at max_cuts
    if len(pts) > max_cuts:
        idxs = np.linspace(0, len(pts) - 1, max_cuts, dtype=int)
        pts = [pts[int(i)] for i in idxs]
    return pts


def classify_frame_theme(frame_path: Path) -> tuple[str, str]:
    """Estimate lighting mood (morning | sunset | night) via FFmpeg raw RGB downsample."""
    raw = subprocess.check_output([
        "ffmpeg", "-v", "error", "-i", str(frame_path),
        "-vf", "scale=32:18", "-f", "rawvideo", "-pix_fmt", "rgb24", "-",
    ])
    arr = np.frombuffer(raw, dtype=np.uint8).reshape(-1, 3).astype(np.float32)
    r, g, b = arr[:, 0].mean(), arr[:, 1].mean(), arr[:, 2].mean()
    luma = 0.299 * r + 0.587 * g + 0.114 * b
    warmth = r - b
    if luma < 88:
        return "night", "Low-key cool/moonlit lighting"
    if warmth > 28 or (r > 135 and g < 120):
        return "sunset", "Warm golden-hour lighting"
    return "morning", "Bright daylight / balanced key"


def format_range(start: float, end: float) -> str:
    return f"{start:.1f}s–{end:.1f}s"


def main() -> None:
    p = argparse.ArgumentParser(description="Analyze a reference video into storyboard cuts")
    p.add_argument("--input", required=True, help="Path to reference video file")
    p.add_argument("--out-dir", required=True, help="Directory to write cut thumbnails")
    p.add_argument("--url-prefix", required=True, help="Public /static/... URL prefix for thumbnails")
    p.add_argument("--max-cuts", type=int, default=6)
    args = p.parse_args()

    vid = Path(args.input)
    out_dir = Path(args.out_dir)
    out_dir.mkdir(parents=True, exist_ok=True)

    info = probe_video(vid)
    dur = max(info["duration_sec"], 0.5)
    starts = detect_scene_cuts(vid, dur, max_cuts=max(1, min(6, args.max_cuts)))

    cuts = []
    scenes = {}
    scene_list = []
    for i, st in enumerate(starts):
        end = starts[i + 1] if i + 1 < len(starts) else dur
        seg_dur = round(max(0.5, end - st), 2)
        mid = min(dur - 0.05, st + seg_dur * 0.5)
        thumb_name = f"cut_{i + 1}.jpg"
        thumb_path = out_dir / thumb_name
        subprocess.check_call([
            "ffmpeg", "-y", "-v", "error", "-ss", f"{max(0.0, mid):.2f}",
            "-i", str(vid), "-frames:v", "1", "-vf", "scale=480:-2", "-q:v", "4",
            str(thumb_path),
        ])
        theme, lighting = classify_frame_theme(thumb_path)
        if theme not in scenes:
            scode = f"S0{len(scene_list) + 1}"
            scenes[theme] = scode
            scene_list.append({
                "code": scode,
                "theme": theme,
                "lighting": lighting,
                "anchors": "Matched from reference video frame",
            })
        cam = (
            "Wide establishing · Reference match"
            if i == 0
            else ("Wide pullback · Closing hold" if i == len(starts) - 1 else "Medium shot · Reference pacing")
        )
        cuts.append({
            "cut_number": i + 1,
            "time_range": format_range(st, end),
            "duration_sec": seg_dur,
            "shot_camera": cam,
            "start_mid_end": "Match reference framing -> deliver Vietnamese line -> hold beat",
            "theme": theme,
            "scene_code": scenes[theme],
            "characters": ["thin_villager", "elder"],
            "char_codes": ["C01", "C02"],
            "props": [],
            "action": f"Reference cut #{i + 1} ({seg_dur:.1f}s) — edit dialogue below to clone pacing",
            "dialogue": f"A: Cảnh {i + 1} — thay bằng lời thoại của bạn cho đoạn {format_range(st, end)}.",
            "sfx_hint": "night crickets + gentle wind" if theme == "night" else "morning birds + soft breeze",
            "thumbnail_url": f"{args.url_prefix.rstrip('/')}/{thumb_name}",
        })

    result = {
        "video": info,
        "title_suggestion": f"Clone — {vid.stem[:36]}",
        "theme": cuts[0]["theme"] if cuts else "sunset",
        "asset_contracts": {
            "characters": [
                {"code": "C01", "slot": "A", "id": "thin_villager", "name": "Host A", "label": "Thin Villager", "lock": "Locked across cloned cuts", "reason": "Default clone slot A"},
                {"code": "C02", "slot": "B", "id": "elder", "name": "Host B", "label": "Elder", "lock": "Locked across cloned cuts", "reason": "Default clone slot B"},
            ],
            "scenes": scene_list,
            "props": [],
        },
        "storyboard_cuts": cuts,
    }
    print(json.dumps(result, ensure_ascii=False))


if __name__ == "__main__":
    main()
