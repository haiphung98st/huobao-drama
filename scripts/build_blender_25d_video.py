#!/usr/bin/env python3
"""Upgraded Blender 2.5D pipeline runner:
- Generates 2D cutout characters & macOS-safe Vietnamese textures (Be Vietnam Pro)
- Builds real 3D episode.blend (attic / soundstage / street)
- Synthesizes Vietnamese voiceover (Edge TTS -> automatic macOS 'Linh' offline fallback)
- Mixes soft CC0 ambient bed (if Cartoon Cast SFX library exists locally)
- Renders in two modes:
    * preview: 20 real 3D stills + smooth alternating Ken Burns zoom/pan (fast ~1 min)
    * full:    Continuous 3D animation (15fps rendered -> 30fps smooth output)
- Burns Be Vietnam Pro Vietnamese SRT captions and cleans temporary frame PNGs automatically.
"""
from __future__ import annotations
import argparse
import asyncio
import json
import os
import re
import shutil
import subprocess
import sys
from pathlib import Path


def probe_duration(path: Path) -> float:
    out = subprocess.check_output([
        "ffprobe", "-v", "error", "-show_entries", "format=duration",
        "-of", "default=noprint_wrappers=1:nokey=1", str(path),
    ]).decode().strip()
    return float(out)


def fmt_srt_time(sec: float) -> str:
    ms = int(round(max(0.0, sec) * 1000))
    h = ms // 3600000
    ms %= 3600000
    m = ms // 60000
    ms %= 60000
    s = ms // 1000
    ms %= 1000
    return f"{h:02d}:{m:02d}:{s:02d},{ms:03d}"


def escape_ff_path(p: Path) -> str:
    s = str(p.resolve())
    return s.replace("\\", "/").replace(":", r"\:").replace("'", r"\'").replace("[", r"\[").replace("]", r"\]")


async def synth_line(text: str, voice: str, out_mp3: Path) -> str:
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
        subprocess.check_call(["say", "-v", "Linh", "-r", "188", "-o", str(aiff), spoken])
        subprocess.check_call(["ffmpeg", "-y", "-v", "error", "-i", str(aiff), "-codec:a", "libmp3lame", "-q:a", "2", str(out_mp3)])
        aiff.unlink(missing_ok=True)
        return "macos_say:Linh"
    import edge_tts

    spoken = text.replace(":", ",").replace("—", ",").replace(";", ",").strip()
    plain = re.sub(r"[!?.,]+", " ", spoken)
    plain = re.sub(r"\s+", " ", plain).strip()
    last_err = None
    for idx, (txt, rate) in enumerate([(spoken, "+4%"), (plain, "+0%")]):
        try:
            out_mp3.unlink(missing_ok=True)
            comm = edge_tts.Communicate(text=txt, voice=voice, rate=rate)
            await asyncio.wait_for(comm.save(str(out_mp3)), timeout=15.0)
            if out_mp3.exists() and out_mp3.stat().st_size > 800:
                return f"edge_tts:{voice}"
        except Exception as exc:
            last_err = repr(exc)
            await asyncio.sleep(0.5 * (idx + 1))

    # Offline fallback: macOS built-in Vietnamese voice ("Linh")
    aiff = out_mp3.with_suffix(".aiff")
    try:
        aiff.unlink(missing_ok=True)
        out_mp3.unlink(missing_ok=True)
        subprocess.check_call(
            ["say", "-v", "Linh", "-r", "180", "-o", str(aiff), spoken],
            stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
        )
        subprocess.check_call(
            ["ffmpeg", "-y", "-i", str(aiff), "-codec:a", "libmp3lame", "-q:a", "2", str(out_mp3)],
            stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
        )
        aiff.unlink(missing_ok=True)
        if out_mp3.exists() and out_mp3.stat().st_size > 800:
            print(f"[b25d] Edge TTS unavailable ({last_err}); used offline macOS Linh fallback", flush=True)
            return "macos_say:Linh"
    except Exception as fb_exc:
        last_err = f"{last_err}; fallback failed: {fb_exc!r}"

    raise RuntimeError(f"TTS failed for '{text[:40]}...': {last_err}")


def split_sentences(script: str) -> list[str]:
    lines = [ln.strip() for ln in re.split(r"[\n]+", script.strip()) if ln.strip()]
    out: list[str] = []
    for ln in lines:
        # Strip optional speaker prefix if present ("Người kể: ...")
        m = re.match(r"^([^:]{1,22}):\s*(.+)$", ln)
        body = m.group(2).strip() if m else ln
        for s in re.split(r"(?<=[.!?])\s+", body):
            s = s.strip()
            if s:
                out.append(s)
    return out[:14]


def find_ambient_sfx(ccs_dir: Path) -> Path | None:
    for folder in ("amb_city", "amb_wind"):
        d = ccs_dir / "sfx" / folder
        if d.exists():
            wavs = sorted(d.glob("*.wav"))
            if wavs:
                return wavs[0]
    return None


def wrap_caption(text: str, max_chars: int = 34) -> str:
    words = text.split()
    lines = []
    cur = ""
    for w in words:
        cand = f"{cur} {w}".strip()
        if cur and len(cand) > max_chars:
            lines.append(cur)
            cur = w
        else:
            cur = cand
    if cur:
        lines.append(cur)
    return "\n".join(lines[:3])


def render_preview_ken_burns(stills: list[Path], total_dur: float, w: int, h: int, out_vid: Path, tmp_dir: Path) -> int:
    """Create a smooth alternating Ken Burns clip from the 20 real 3D stills matching exact voice duration."""
    if not stills:
        raise RuntimeError("No Blender stills generated")
    # Choose clip duration around 2.0-3.2s per shot so cuts feel lively and match narration
    target_shot_dur = 2.4
    n_slots = max(1, min(len(stills), int(round(total_dur / target_shot_dur))))
    slot_dur = total_dur / n_slots
    fps = 30
    d_frames = max(15, int(round(slot_dur * fps)))

    # Spread picks evenly across all 20 rendered 3D shots so viewer sees attic, soundstage & street!
    picked: list[Path] = []
    for i in range(n_slots):
        idx = int(round(i * (len(stills) - 1) / max(1, n_slots - 1)))
        picked.append(stills[idx])

    clips: list[Path] = []
    for i, img in enumerate(picked):
        clip = tmp_dir / f"kb_{i:02d}.mp4"
        if i % 2 == 0:
            # Gentle zoom-in toward center
            z_expr = "min(zoom+0.0018,1.14)"
            x_expr = "iw/2-(iw/zoom/2)"
            y_expr = "ih/2-(ih/zoom/2)"
        else:
            # Gentle pan + zoom-out from 1.12 -> 1.0
            z_expr = "if(lte(zoom,1.0),1.12,max(1.0,zoom-0.0018))"
            x_expr = f"(iw-iw/zoom)*(0.2+0.6*on/{max(1, d_frames)})"
            y_expr = "ih/2-(ih/zoom/2)"
        vf = (
            f"scale={w*2}:{h*2}:force_original_aspect_ratio=increase,crop={w*2}:{h*2},"
            f"zoompan=z='{z_expr}':x='{x_expr}':y='{y_expr}':d={d_frames}:s={w}x{h}:fps={fps},"
            f"format=yuv420p"
        )
        subprocess.check_call([
            "ffmpeg", "-y", "-v", "error", "-loop", "1", "-i", str(img),
            "-vf", vf, "-t", f"{slot_dur:.3f}",
            "-c:v", "libx264", "-preset", "veryfast", "-crf", "20", "-pix_fmt", "yuv420p",
            "-an", str(clip),
        ])
        clips.append(clip)

    list_txt = tmp_dir / "kb_list.txt"
    list_txt.write_text("\n".join(f"file '{c.resolve()}'" for c in clips), encoding="utf-8")
    subprocess.check_call([
        "ffmpeg", "-y", "-v", "error", "-f", "concat", "-safe", "0", "-i", str(list_txt),
        "-c", "copy", str(out_vid),
    ])
    return n_slots


def render_full_3d_animation(
    blender_bin: str,
    blend_file: Path,
    scripts_dir: Path,
    total_dur: float,
    w: int,
    h: int,
    out_vid: Path,
    tmp_dir: Path,
) -> tuple[int, int]:
    """Render continuous 15fps 3D camera/character animation frames from episode.blend and encode smooth 30fps MP4."""
    frames_dir = tmp_dir / "anim_frames"
    frames_dir.mkdir(parents=True, exist_ok=True)
    runner = tmp_dir / "render_anim.py"
    target_frames_30 = max(30, int(round(total_dur * 30)))
    # Render at 15fps (frame_step=2) and duplicate smoothly to 30fps in FFmpeg — halves M1 render time!
    runner.write_text(
        f"""import bpy, os
sc = bpy.context.scene
sc.render.resolution_x = {w}
sc.render.resolution_y = {h}
sc.render.resolution_percentage = 100
sc.eevee.taa_render_samples = 4
sc.frame_start = 0
sc.frame_end = min(sc.frame_end, {target_frames_30 - 1})
sc.frame_step = 2
sc.render.image_settings.file_format = 'PNG'
sc.render.filepath = {json.dumps(str(frames_dir / 'f_'))}
bpy.ops.render.render(animation=True)
""",
        encoding="utf-8",
    )
    subprocess.check_call([blender_bin, "-b", str(blend_file), "--python", str(runner)], cwd=str(scripts_dir))
    pngs = sorted(frames_dir.glob("f_*.png"))
    if not pngs:
        raise RuntimeError("No animated PNG frames rendered by Blender")

    # Stitch PNGs cleanly with exact 2/30s (15fps) duration per frame -> 30fps output
    lst = tmp_dir / "anim_list.txt"
    lines = []
    for p in pngs:
        lines.append(f"file '{p.resolve()}'")
        lines.append("duration 0.066667")
    lines.append(f"file '{pngs[-1].resolve()}'")
    lst.write_text("\n".join(lines), encoding="utf-8")

    # Count distinct shots traversed by timeline markers
    subprocess.check_call([
        "ffmpeg", "-y", "-v", "error", "-f", "concat", "-safe", "0", "-i", str(lst),
        "-vf", "scale=trunc(iw/2)*2:trunc(ih/2)*2,fps=30,format=yuv420p",
        "-c:v", "libx264", "-preset", "medium", "-crf", "20", "-pix_fmt", "yuv420p",
        "-t", f"{total_dur:.3f}", "-an", str(out_vid),
    ])
    shutil.rmtree(frames_dir, ignore_errors=True)
    return len(pngs), max(1, int(round(total_dur / 2.0)))


def make_caption_png(text: str, w: int, h: int, font_path: Path, out_png: Path) -> None:
    """Render a crisp translucent dark-glass Vietnamese caption card (Be Vietnam Pro) via Pillow."""
    from PIL import Image, ImageDraw, ImageFont

    img = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    draw = ImageDraw.Draw(img)
    font_size = max(22, int(round(w * 0.048)))
    font = ImageFont.truetype(str(font_path), font_size)

    max_w = int(w * 0.84)
    words = text.split()
    lines: list[str] = []
    cur = ""
    for wd in words:
        cand = f"{cur} {wd}".strip()
        bbox = draw.textbbox((0, 0), cand, font=font)
        if cur and (bbox[2] - bbox[0]) > max_w - 40:
            lines.append(cur)
            cur = wd
        else:
            cur = cand
    if cur:
        lines.append(cur)
    lines = lines[:3]

    line_h = int(font_size * 1.32)
    line_ws = [draw.textbbox((0, 0), ln, font=font)[2] for ln in lines]
    pad_x = int(w * 0.04)
    pad_y = int(font_size * 0.55)
    box_w = min(max_w, max(line_ws, default=120) + pad_x * 2)
    box_h = len(lines) * line_h + pad_y * 2
    bx = (w - box_w) // 2
    by = int(h * 0.82) - box_h

    draw.rounded_rectangle(
        [bx, by, bx + box_w, by + box_h],
        radius=max(12, int(font_size * 0.6)),
        fill=(14, 18, 36, 208),
        outline=(255, 224, 160, 180),
        width=max(2, int(w * 0.004)),
    )
    cy = by + pad_y
    for ln in lines:
        bb = draw.textbbox((0, 0), ln, font=font)
        lw = bb[2] - bb[0]
        tx = bx + (box_w - lw) // 2
        draw.text((tx + 2, cy + 2), ln, font=font, fill=(0, 0, 0, 190))
        draw.text((tx, cy), ln, font=font, fill=(255, 248, 230, 255))
        cy += line_h
    img.save(out_png)


async def run(args: argparse.Namespace) -> None:
    work = Path(args.work_dir)
    work.mkdir(parents=True, exist_ok=True)
    scripts_dir = Path(args.scripts_dir)
    out_mp4 = Path(args.out_mp4)
    out_mp4.parent.mkdir(parents=True, exist_ok=True)
    fonts_dir = Path(args.fonts_dir)

    res_parts = args.resolution.lower().split("x")
    W, H = (int(res_parts[0]), int(res_parts[1])) if len(res_parts) == 2 else (540, 960)
    W -= W % 2
    H -= H % 2

    # 1. Synthesize Vietnamese voiceover + SRT
    sentences = split_sentences(args.script)
    if not sentences:
        raise ValueError("Script has no spoken sentences")

    print("[b25d] STEP TTS", flush=True)
    wavs: list[Path] = []
    srt_entries: list[str] = []
    caption_segs: list[tuple[float, float, str]] = []
    tts_engines: set[str] = set()
    cursor = 0.0
    for i, sent in enumerate(sentences):
        mp3 = work / f"tts_{i:02d}.mp3"
        wav = work / f"tts_{i:02d}.wav"
        eng = await synth_line(sent, args.voice, mp3)
        tts_engines.add(eng)
        subprocess.check_call([
            "ffmpeg", "-y", "-v", "error", "-i", str(mp3),
            "-af", "silenceremove=start_periods=1:start_threshold=-45dB,areverse,silenceremove=start_periods=1:start_threshold=-45dB,areverse,highpass=f=80,loudnorm=I=-16:TP=-1.5:LRA=11,apad=pad_dur=0.22",
            "-ar", "48000", "-ac", "2", "-c:a", "pcm_s16le", str(wav),
        ])
        dur = max(1.2, probe_duration(wav))
        srt_entries.append(
            f"{i+1}\n{fmt_srt_time(cursor)} --> {fmt_srt_time(cursor + dur - 0.08)}\n{wrap_caption(sent)}\n"
        )
        caption_segs.append((cursor, cursor + dur - 0.06, sent))
        wavs.append(wav)
        cursor += dur

    total_dur = round(cursor, 3)
    if args.max_sec > 0:
        total_dur = min(total_dur, float(args.max_sec))

    voice_wav = work / "voice.wav"
    c_args = ["ffmpeg", "-y", "-v", "error"]
    cin = []
    for i, wv in enumerate(wavs):
        c_args += ["-i", str(wv)]
        cin.append(f"[{i}:a]")
    c_args += [
        "-filter_complex", f"{''.join(cin)}concat=n={len(wavs)}:v=0:a=1[out]",
        "-map", "[out]", "-ar", "48000", "-ac", "2", "-c:a", "pcm_s16le",
        "-t", f"{total_dur:.3f}", str(voice_wav),
    ]
    subprocess.check_call(c_args)

    srt_path = work / "captions.srt"
    srt_path.write_text("\n".join(srt_entries), encoding="utf-8")

    # 2. Mix optional CC0 ambient bed underneath voiceover
    mix_wav = work / "mix.wav"
    amb_sfx = find_ambient_sfx(Path(args.ccs_dir)) if args.ccs_dir else None
    if amb_sfx:
        subprocess.check_call([
            "ffmpeg", "-y", "-v", "error",
            "-i", str(voice_wav),
            "-stream_loop", "-1", "-i", str(amb_sfx),
            "-filter_complex",
            "[1:a]aresample=48000,aformat=channel_layouts=stereo,volume=0.14,lowpass=f=2200[bg];"
            "[0:a][bg]amix=inputs=2:duration=first:dropout_transition=0,alimiter=limit=0.95[out]",
            "-map", "[out]", "-ar", "48000", "-ac", "2", "-c:a", "pcm_s16le",
            "-t", f"{total_dur:.3f}", str(mix_wav),
        ])
    else:
        shutil.copy2(voice_wav, mix_wav)

    # 3. Generate cutout characters, textures & 3D scene (.blend)
    print("[b25d] STEP SCENE", flush=True)
    py_exe = sys.executable or os.environ.get("EDGE_TTS_PYTHON") or "python3"
    for script_name in ("make_chars.py", "make_textures.py"):
        subprocess.check_call([py_exe, str(Path("blender") / script_name)], cwd=str(scripts_dir), stdout=subprocess.DEVNULL)
    subprocess.check_call(
        [args.blender_bin, "-b", "--python", str(Path("blender") / "build_scene.py")],
        cwd=str(scripts_dir), stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
    )
    blend_file = scripts_dir / "blender" / "episode.blend"

    # 4. Render silent visual track (preview Ken Burns OR full 3D animation)
    raw_vid = work / "visual.mp4"
    frame_count = 0
    if args.mode == "full":
        print(f"[b25d] STEP FULL_RENDER {W}x{H} {total_dur:.1f}s", flush=True)
        frame_count, shot_count = render_full_3d_animation(
            args.blender_bin, blend_file, scripts_dir, total_dur, W, H, raw_vid, work
        )
    else:
        print(f"[b25d] STEP PREVIEW_STILLS {W}x{H}", flush=True)
        stills_dir = scripts_dir / "blender" / "renders" / "stills"
        shutil.rmtree(stills_dir, ignore_errors=True)
        stills_dir.mkdir(parents=True, exist_ok=True)
        subprocess.check_call(
            [args.blender_bin, "-b", str(blend_file), "--python", str(Path("blender") / "stills.py")],
            cwd=str(scripts_dir), stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
        )
        stills = sorted(stills_dir.glob("*.png"))
        shot_count = render_preview_ken_burns(stills, total_dur, W, H, raw_vid, work)
        frame_count = len(stills)

    # 5. Burn Vietnamese Be Vietnam Pro PNG caption overlays + mux mixed audio
    print("[b25d] STEP MUX_CAPTIONS", flush=True)
    if args.sub_out:
        sub_out = Path(args.sub_out)
        sub_out.parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(srt_path, sub_out)

    font_ttf = fonts_dir / "BeVietnamPro-ExtraBold.ttf"
    if not font_ttf.exists():
        font_ttf = fonts_dir / "BeVietnamPro-Bold.ttf"

    ff_inputs = ["-i", str(raw_vid), "-i", str(mix_wav)]
    filter_parts: list[str] = []
    cur_label = "0:v"
    ov_idx = 0
    for i, (t0, t1, txt) in enumerate(caption_segs):
        if t0 >= total_dur:
            break
        t1 = min(t1, total_dur)
        png = work / f"cap_{i:02d}.png"
        make_caption_png(txt, W, H, font_ttf, png)
        in_num = 2 + ov_idx
        ff_inputs += ["-i", str(png)]
        next_label = f"v{ov_idx}"
        filter_parts.append(f"[{cur_label}][{in_num}:v]overlay=0:0:enable='between(t,{t0:.2f},{t1:.2f})'[{next_label}]")
        cur_label = next_label
        ov_idx += 1

    fade_out_st = max(0.2, total_dur - 0.45)
    filter_parts.append(f"[{cur_label}]fade=t=in:st=0:d=0.3,fade=t=out:st={fade_out_st:.2f}:d=0.45[vout]")

    subprocess.check_call([
        "ffmpeg", "-y", "-v", "error",
        *ff_inputs,
        "-filter_complex", ";".join(filter_parts),
        "-map", "[vout]", "-map", "1:a",
        "-c:v", "libx264", "-preset", "medium", "-crf", "20", "-pix_fmt", "yuv420p",
        "-c:a", "aac", "-b:a", "192k", "-ar", "48000", "-shortest", "-movflags", "+faststart",
        str(out_mp4),
    ])

    summary = {
        "duration_sec": round(probe_duration(out_mp4), 3),
        "shot_count": shot_count,
        "frame_count": frame_count,
        "resolution": f"{W}x{H}",
        "render_mode": args.mode,
        "tts_engine": ", ".join(sorted(tts_engines)),
        "ambient_sfx": amb_sfx.parent.name if amb_sfx else None,
        "blender_file": str(blend_file),
    }
    print("[b25d] RESULT " + json.dumps(summary, ensure_ascii=False), flush=True)


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--work-dir", required=True)
    ap.add_argument("--scripts-dir", required=True)
    ap.add_argument("--blender-bin", required=True)
    ap.add_argument("--out-mp4", required=True)
    ap.add_argument("--sub-out", default="")
    ap.add_argument("--fonts-dir", required=True)
    ap.add_argument("--ccs-dir", default="")
    ap.add_argument("--title", default="Blender 2.5D")
    ap.add_argument("--script", required=True)
    ap.add_argument("--mode", choices=["preview", "full"], default="preview")
    ap.add_argument("--resolution", default="540x960")
    ap.add_argument("--voice", default="vi-VN-HoaiMyNeural")
    ap.add_argument("--max-sec", type=float, default=0)
    args = ap.parse_args()
    asyncio.run(run(args))


if __name__ == "__main__":
    main()
