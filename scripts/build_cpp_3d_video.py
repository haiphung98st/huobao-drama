#!/usr/bin/env python3
"""Extracts, compiles (clang++ C++20), and renders any of the 630 MIT cpp-3d-styles clips on CPU.
Optionally adds Vietnamese voiceover (edge-tts -> macOS Linh fallback), CC0 ambient audio,
and a crisp Be Vietnam Pro caption card overlay.
"""
from __future__ import annotations
import argparse
import asyncio
import json
import re
import shutil
import subprocess
from pathlib import Path


def probe_duration(path: Path) -> float:
    return float(subprocess.check_output([
        "ffprobe", "-v", "error", "-show_entries", "format=duration",
        "-of", "default=noprint_wrappers=1:nokey=1", str(path),
    ]).decode().strip())


def find_ambient(ccs_dir: Path) -> Path | None:
    for folder in ("amb_city", "amb_wind"):
        d = ccs_dir / "sfx" / folder
        if d.exists():
            ws = sorted(d.glob("*.wav"))
            if ws:
                return ws[0]
    return None


async def synth_vo(text: str, voice: str, out_mp3: Path) -> str:
    if voice.startswith("vieneu:"):
        import sys as _sys
        _sys.path.insert(0, "/Users/macbook/FilmMaker/huobao-drama/scripts")
        from vieneu_synth import synth_vieneu
        return synth_vieneu(text, voice, out_mp3)
    if voice.startswith("omnivoice:"):
        import sys as _sys
        _sys.path.insert(0, "/Users/macbook/FilmMaker/huobao-drama/scripts")
        from omnivoice_synth import synth_omnivoice
        return synth_omnivoice(text, voice, out_mp3)
    if voice == "macos:Linh":
        aiff = out_mp3.with_suffix(".aiff")
        spoken = text.replace(":", ",").replace("—", ",").replace(";", ",").strip()
        subprocess.check_call(["say", "-v", "Linh", "-r", "185", "-o", str(aiff), spoken])
        subprocess.check_call(["ffmpeg", "-y", "-v", "error", "-i", str(aiff), "-codec:a", "libmp3lame", "-q:a", "2", str(out_mp3)])
        aiff.unlink(missing_ok=True)
        return "macos_say:Linh"
    import edge_tts

    spoken = text.replace(":", ",").replace("—", ",").replace(";", ",").strip()
    try:
        comm = edge_tts.Communicate(text=spoken, voice=voice, rate="+2%")
        await asyncio.wait_for(comm.save(str(out_mp3)), timeout=14.0)
        if out_mp3.exists() and out_mp3.stat().st_size > 800:
            return f"edge_tts:{voice}"
    except Exception:
        pass
    aiff = out_mp3.with_suffix(".aiff")
    subprocess.check_call(
        ["say", "-v", "Linh", "-r", "180", "-o", str(aiff), spoken],
        stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
    )
    subprocess.check_call(
        ["ffmpeg", "-y", "-v", "error", "-i", str(aiff), "-codec:a", "libmp3lame", "-q:a", "2", str(out_mp3)]
    )
    aiff.unlink(missing_ok=True)
    return "macos_say:Linh"


def make_caption_png(text: str, w: int, h: int, font_path: Path, out_png: Path) -> None:
    from PIL import Image, ImageDraw, ImageFont

    img = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    draw = ImageDraw.Draw(img)
    font_size = max(20, int(round(min(w, h) * 0.044)))
    font = ImageFont.truetype(str(font_path), font_size)
    max_w = int(w * 0.84)
    lines: list[str] = []
    cur = ""
    for wd in text.split():
        cand = f"{cur} {wd}".strip()
        bb = draw.textbbox((0, 0), cand, font=font)
        if cur and (bb[2] - bb[0]) > max_w - 40:
            lines.append(cur)
            cur = wd
        else:
            cur = cand
    if cur:
        lines.append(cur)
    lines = lines[:3]
    line_h = int(font_size * 1.3)
    line_ws = [draw.textbbox((0, 0), ln, font=font)[2] for ln in lines]
    pad_x = max(20, int(w * 0.032))
    pad_y = max(12, int(font_size * 0.45))
    box_w = min(max_w, max(line_ws, default=120) + pad_x * 2)
    box_h = len(lines) * line_h + pad_y * 2
    bx = (w - box_w) // 2
    by = int(h * (0.84 if h > w else 0.90)) - box_h
    draw.rounded_rectangle(
        [bx, by, bx + box_w, by + box_h],
        radius=max(10, int(font_size * 0.5)),
        fill=(12, 16, 32, 204),
        outline=(255, 224, 160, 175),
        width=2,
    )
    cy = by + pad_y
    for ln in lines:
        bb = draw.textbbox((0, 0), ln, font=font)
        tx = bx + (box_w - (bb[2] - bb[0])) // 2
        draw.text((tx + 1, cy + 2), ln, font=font, fill=(0, 0, 0, 180))
        draw.text((tx, cy), ln, font=font, fill=(255, 248, 232, 255))
        cy += line_h
    img.save(out_png)


async def run(args: argparse.Namespace) -> None:
    skill_dir = Path(args.cpp_dir)
    work = Path(args.work_dir)
    work.mkdir(parents=True, exist_ok=True)
    study_dir = work / "study"
    out_mp4 = Path(args.out_mp4)
    out_mp4.parent.mkdir(parents=True, exist_ok=True)

    recipe_path = skill_dir / "library" / "recipes" / f"{args.style_id}.json"
    if not recipe_path.exists():
        raise FileNotFoundError(f"Style #{args.style_id} not found")
    recipe = json.loads(recipe_path.read_text(encoding="utf-8"))
    style_name = recipe.get("style") or f"Style #{args.style_id}"

    # 1. Extract C++ source
    print(f"[cpp3d] EXTRACT #{args.style_id} {style_name}", flush=True)
    subprocess.check_call(
        ["python3", str(skill_dir / "scripts" / "styles.py"), "extract", str(args.style_id), str(study_dir)],
        stdout=subprocess.DEVNULL,
    )

    # 2. Compile & render frames via study's run.sh (24 fps native)
    dur_sec = max(2, min(6, int(args.duration_sec)))
    frames = dur_sec * 24
    raw_mp4 = work / "raw_cpp.mp4"
    print(f"[cpp3d] RENDER #{args.style_id} frames={frames} ({dur_sec}s @ 24fps)", flush=True)
    run_cmd = ["bash", "run.sh", "--start", "0", "--frames", str(frames), "--output", str(raw_mp4)]
    subprocess.check_call(run_cmd, cwd=str(study_dir))
    if not raw_mp4.exists():
        # Fallback: locate generated clip in clips/
        clips = sorted((study_dir / "clips").glob("*.mp4")) if (study_dir / "clips").exists() else []
        if not clips:
            raise RuntimeError("C++ 3D render produced no MP4 output")
        shutil.copy2(clips[0], raw_mp4)

    # 3. Determine output dimensions (keep crisp native 16:9 or smart vertical 9:16)
    vertical = args.orientation == "9:16"
    if vertical:
        W, H = 720, 1280
        scale_vf = "scale=-2:1280:force_original_aspect_ratio=increase,crop=720:1280"
    else:
        W, H = 1024, 576
        scale_vf = "scale=1024:576:force_original_aspect_ratio=decrease,pad=1024:576:(ow-iw)/2:(oh-ih)/2"

    # 4. Optional Vietnamese voiceover + CC0 ambient + Be Vietnam Pro caption card
    script_txt = (args.script or "").strip()
    tts_engine = None
    amb_sfx = find_ambient(Path(args.ccs_dir)) if args.ccs_dir else None
    has_audio = False

    if len(script_txt) >= 5:
        mp3 = work / "vo.mp3"
        vo_wav = work / "vo.wav"
        tts_engine = await synth_vo(script_txt, args.voice, mp3)
        subprocess.check_call([
            "ffmpeg", "-y", "-v", "error", "-i", str(mp3),
            "-af", "silenceremove=start_periods=1:start_threshold=-45dB,areverse,silenceremove=start_periods=1:start_threshold=-45dB,areverse,highpass=f=80,loudnorm=I=-16:TP=-1.5:LRA=11,apad=pad_dur=0.25",
            "-ar", "48000", "-ac", "2", "-c:a", "pcm_s16le", str(vo_wav),
        ])
        vo_dur = probe_duration(vo_wav)
        final_dur = max(float(dur_sec), min(vo_dur, 18.0))
        mix_wav = work / "mix.wav"
        if amb_sfx:
            subprocess.check_call([
                "ffmpeg", "-y", "-v", "error", "-i", str(vo_wav),
                "-stream_loop", "-1", "-i", str(amb_sfx),
                "-filter_complex",
                "[1:a]aresample=48000,aformat=channel_layouts=stereo,volume=0.18[bg];"
                "[0:a][bg]amix=inputs=2:duration=first:dropout_transition=0,alimiter=limit=0.95[out]",
                "-map", "[out]", "-ar", "48000", "-ac", "2", "-c:a", "pcm_s16le",
                "-t", f"{final_dur:.3f}", str(mix_wav),
            ])
        else:
            shutil.copy2(vo_wav, mix_wav)

        font_ttf = Path(args.fonts_dir) / "BeVietnamPro-ExtraBold.ttf"
        if not font_ttf.exists():
            font_ttf = Path(args.fonts_dir) / "BeVietnamPro-Bold.ttf"
        cap_png = work / "cap.png"
        make_caption_png(script_txt, W, H, font_ttf, cap_png)

        subprocess.check_call([
            "ffmpeg", "-y", "-v", "error",
            "-stream_loop", "-1", "-i", str(raw_mp4),
            "-i", str(mix_wav),
            "-i", str(cap_png),
            "-filter_complex",
            f"[0:v]{scale_vf},format=yuv420p[vb];[vb][2:v]overlay=0:0:enable='between(t,0.15,{final_dur - 0.15:.2f})'[vout]",
            "-map", "[vout]", "-map", "1:a",
            "-c:v", "libx264", "-preset", "medium", "-crf", "20", "-pix_fmt", "yuv420p",
            "-c:a", "aac", "-b:a", "192k", "-ar", "48000",
            "-t", f"{final_dur:.3f}", "-movflags", "+faststart", str(out_mp4),
        ])
        has_audio = True
    elif amb_sfx:
        subprocess.check_call([
            "ffmpeg", "-y", "-v", "error",
            "-i", str(raw_mp4),
            "-stream_loop", "-1", "-i", str(amb_sfx),
            "-vf", f"{scale_vf},format=yuv420p",
            "-filter_complex", "[1:a]aresample=48000,aformat=channel_layouts=stereo,volume=0.28[aout]",
            "-map", "0:v", "-map", "[aout]",
            "-c:v", "libx264", "-preset", "medium", "-crf", "20", "-pix_fmt", "yuv420p",
            "-c:a", "aac", "-b:a", "160k", "-ar", "48000",
            "-shortest", "-movflags", "+faststart", str(out_mp4),
        ])
        has_audio = True
    else:
        subprocess.check_call([
            "ffmpeg", "-y", "-v", "error", "-i", str(raw_mp4),
            "-vf", f"{scale_vf},format=yuv420p",
            "-c:v", "libx264", "-preset", "medium", "-crf", "20", "-pix_fmt", "yuv420p",
            "-movflags", "+faststart", str(out_mp4),
        ])

    summary = {
        "style_id": int(args.style_id),
        "style_name": style_name,
        "resolution": f"{W}x{H}",
        "duration_sec": round(probe_duration(out_mp4), 3),
        "frame_count": frames,
        "has_audio": has_audio,
        "tts_engine": tts_engine,
        "ambient_sfx": amb_sfx.parent.name if amb_sfx else None,
        "license": "MIT (petergpt/cpp-3d-styles)",
    }
    print("[cpp3d] RESULT " + json.dumps(summary, ensure_ascii=False), flush=True)


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--cpp-dir", required=True)
    ap.add_argument("--work-dir", required=True)
    ap.add_argument("--out-mp4", required=True)
    ap.add_argument("--fonts-dir", required=True)
    ap.add_argument("--ccs-dir", default="")
    ap.add_argument("--style-id", type=int, default=503)
    ap.add_argument("--duration-sec", type=int, default=4)
    ap.add_argument("--orientation", default="16:9")
    ap.add_argument("--script", default="")
    ap.add_argument("--voice", default="vi-VN-HoaiMyNeural")
    args = ap.parse_args()
    asyncio.run(run(args))


if __name__ == "__main__":
    main()
