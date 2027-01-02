#!/usr/bin/env python3
"""Builds Remotion props + single-voice Vietnamese TTS + CC0 SFX hits
for the 2D Bold-Ink Explainer Graphic preset (CableExplainerClone composition)."""
from __future__ import annotations
import argparse
import asyncio
import json
import re
import subprocess
from pathlib import Path


def probe_dur(p: Path) -> float:
    return float(subprocess.check_output([
        "ffprobe", "-v", "error", "-show_entries", "format=duration",
        "-of", "default=noprint_wrappers=1:nokey=1", str(p),
    ]).decode().strip())


def pick_sfx(sfx_root: Path, folder: str) -> Path | None:
    d = sfx_root / folder
    if d.exists():
        ws = sorted(d.glob("*.wav"))
        if ws:
            return ws[0]
    return None


async def synth_edge(text: str, voice: str, out_mp3: Path, rate: str = "+8%") -> bool:
    import edge_tts
    spoken = text.replace(":", ",").replace("—", ",").replace(";", ",").strip()
    for attempt in range(4):
        try:
            out_mp3.unlink(missing_ok=True)
            comm = edge_tts.Communicate(text=spoken, voice=voice, rate=rate)
            await asyncio.wait_for(comm.save(str(out_mp3)), timeout=20.0)
            if out_mp3.exists() and out_mp3.stat().st_size > 800:
                return True
        except Exception:
            await asyncio.sleep(0.8 * (attempt + 1))
    return False


def synth_linh(text: str, out_mp3: Path) -> None:
    spoken = text.replace(":", ",").replace("—", ",").replace(";", ",").strip()
    aiff = out_mp3.with_suffix(".aiff")
    aiff.unlink(missing_ok=True)
    out_mp3.unlink(missing_ok=True)
    subprocess.check_call(
        ["say", "-v", "Linh", "-r", "195", "-o", str(aiff), spoken],
        stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
    )
    subprocess.check_call(
        ["ffmpeg", "-y", "-v", "error", "-i", str(aiff), "-codec:a", "libmp3lame", "-q:a", "2", str(out_mp3)]
    )
    aiff.unlink(missing_ok=True)


def split_pills(sent: str) -> tuple[str, str, str]:
    clean = re.sub(r"\s+", " ", sent.strip())
    words = clean.split(" ")
    if len(words) <= 3:
        return ("Lưu ý", clean, clean)
    if len(words) <= 6:
        mid = len(words) // 2
        return (" ".join(words[:mid]), " ".join(words[mid:]), " ".join(words[-3:]))
    return (" ".join(words[:3]), " ".join(words[3:6]), " ".join(words[-4:]))


def pick_scene_meta(text: str, idx: int, total: int) -> tuple[str, str, str, str]:
    low = text.lower()
    if idx == 0:
        return ("hook", "red", "yellow", "wrong")
    if idx == total - 1 or any(k in low for k in ("gửi ngay", "bạn thân", "follow", "chia sẻ", "bình luận")):
        return ("cta", "yellow", "green", "pop_big")
    if any(k in low for k in ("so sánh", "trong khi", "sợi kia", "ngon", "đều")):
        return ("compare", "green", "green", "ding")
    if any(k in low for k in ("cổ dây", "điểm gãy", "sát đầu", "đúng khúc")):
        return ("collar", "red", "yellow", "pop_small")
    if any(k in low for k in ("lõi đồng", "đứt", "gập riết", "gãy", "bên trong")):
        return ("cutaway", "red", "red", "wood_break")
    if any(k in low for k in ("chạm", "đi qua", "dòng điện", "cầu", "tạm")):
        return ("bridge", "green", "green", "chime")
    if any(k in low for k in ("thay mới", "dù bện", "chọn", "bền hơn", "nâng cấp")):
        return ("braided", "yellow", "yellow", "bell_bright")
    if any(k in low for k in ("đừng", "tránh", "không nên", "thoải mái")):
        return ("dontbend", "red", "red", "wrong")
    cycle = [
        ("compare", "green", "green", "ding"),
        ("collar", "red", "yellow", "pop_small"),
        ("cutaway", "red", "red", "wood_break"),
        ("bridge", "green", "green", "chime"),
        ("braided", "yellow", "yellow", "bell_bright"),
        ("dontbend", "red", "red", "wrong"),
    ]
    return cycle[idx % len(cycle)]


async def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--script", required=True)
    ap.add_argument("--work-dir", required=True)
    ap.add_argument("--public-dir", required=True)
    ap.add_argument("--audio-name", required=True)
    ap.add_argument("--props-out", required=True)
    ap.add_argument("--ccs-dir", default="")
    ap.add_argument("--voice", default="vi-VN-HoaiMyNeural")
    ap.add_argument("--rate", default="+8%")
    args = ap.parse_args()

    work = Path(args.work_dir)
    work.mkdir(parents=True, exist_ok=True)
    public_dir = Path(args.public_dir)
    public_dir.mkdir(parents=True, exist_ok=True)
    sfx_root = Path(args.ccs_dir) / "sfx" if args.ccs_dir else Path("/Users/macbook/FilmMaker/cartoon-cast-studio/sfx")

    raw_lines = [ln.strip() for ln in re.split(r"[\n]+", args.script.strip()) if ln.strip()]
    sentences: list[str] = []
    for ln in raw_lines:
        m = re.match(r"^([^:]{1,22}):\s*(.+)$", ln)
        body = m.group(2).strip() if m else ln
        for s in re.split(r"(?<=[.!?])\s+", body):
            s = s.strip()
            if s:
                sentences.append(s)
    sentences = sentences[:8]
    if not sentences:
        raise ValueError("Script has no sentences")

    # Lock ONE consistent voice across the whole video (test Edge TTS on beat 1; if throttled, use macOS Linh for ALL beats!)
    if args.voice.startswith("vieneu:"):
        import sys as _sys
        _sys.path.insert(0, str(Path(__file__).resolve().parent))
        from vieneu_synth import synth_vieneu
        chosen_engine = args.voice
        mp3s = []
        for i, sent in enumerate(sentences):
            mp3 = work / f"b{i:02d}.mp3"
            synth_vieneu(sent, args.voice, mp3)
            mp3s.append(mp3)
        use_edge = False
    elif args.voice.startswith("omnivoice:"):
        import sys as _sys
        _sys.path.insert(0, str(Path(__file__).resolve().parent))
        from omnivoice_synth import synth_omnivoice
        chosen_engine = args.voice
        mp3s = []
        for i, sent in enumerate(sentences):
            mp3 = work / f"b{i:02d}.mp3"
            synth_omnivoice(sent, args.voice, mp3)
            mp3s.append(mp3)
        use_edge = False
    else:
        use_edge = args.voice != "macos:Linh"
        chosen_engine = f"edge_tts:{args.voice}" if use_edge else "macos_say:Linh"
        mp3s = []
        for i, sent in enumerate(sentences):
            mp3 = work / f"b{i:02d}.mp3"
            if use_edge:
                ok = await synth_edge(sent, args.voice, mp3, rate=args.rate)
                if not ok:
                    # Switch to macOS Linh for ALL beats to guarantee 100% consistent voice!
                    use_edge = False
                    chosen_engine = "macos_say:Linh"
                    for j in range(i):
                        synth_linh(sentences[j], work / f"b{j:02d}.mp3")
                    synth_linh(sent, mp3)
            else:
                synth_linh(sent, mp3)
            mp3s.append(mp3)

    fps = 30
    wavs: list[Path] = []
    sfx_events: list[tuple[float, Path]] = []
    props_beats: list[dict] = []
    cursor = 0.0
    for i, (sent, mp3) in enumerate(zip(sentences, mp3s)):
        wav = work / f"b{i:02d}.wav"
        subprocess.check_call([
            "ffmpeg", "-y", "-v", "error", "-i", str(mp3),
            "-af", "silenceremove=start_periods=1:start_threshold=-45dB,areverse,silenceremove=start_periods=1:start_threshold=-45dB,areverse,highpass=f=85,loudnorm=I=-15:TP=-1.5:LRA=11,apad=pad_dur=0.22",
            "-ar", "48000", "-ac", "2", "-c:a", "pcm_s16le", str(wav),
        ])
        dur = max(1.3, probe_dur(wav))
        scene_id, main_col, call_col, sfx_name = pick_scene_meta(sent, i, len(sentences))
        top_p, main_p, call_p = split_pills(sent)
        props_beats.append({
            "id": scene_id,
            "startFrame": int(round(cursor * fps)),
            "durationInFrames": int(round(dur * fps)),
            "topPill": top_p,
            "mainPill": main_p,
            "mainColor": main_col,
            "callout": call_p,
            "calloutColor": call_col,
        })
        sp = pick_sfx(sfx_root, sfx_name)
        if sp:
            sfx_events.append((cursor, sp))
        wavs.append(wav)
        cursor += dur

    total_frames = props_beats[-1]["startFrame"] + props_beats[-1]["durationInFrames"]
    total_sec = round(total_frames / fps, 3)

    voice_wav = work / "voice.wav"
    c_args = ["ffmpeg", "-y", "-v", "error"]
    cin = []
    for i, wv in enumerate(wavs):
        c_args += ["-i", str(wv)]
        cin.append(f"[{i}:a]")
    c_args += [
        "-filter_complex", f"{''.join(cin)}concat=n={len(wavs)}:v=0:a=1[out]",
        "-map", "[out]", "-ar", "48000", "-ac", "2", "-c:a", "pcm_s16le", str(voice_wav),
    ]
    subprocess.check_call(c_args)

    mix_wav = public_dir / args.audio_name
    if sfx_events:
        ins = ["-i", str(voice_wav)]
        parts = []
        labels = ["[0:a]"]
        for idx, (t, sp) in enumerate(sfx_events, 1):
            ins += ["-i", str(sp)]
            ms = int(round(t * 1000))
            parts.append(f"[{idx}:a]aresample=48000,aformat=channel_layouts=stereo,volume=0.26,adelay={ms}|{ms}[s{idx}]")
            labels.append(f"[s{idx}]")
        fc = ";".join(parts) + f";{''.join(labels)}amix=inputs={len(labels)}:duration=first:normalize=0,alimiter=limit=0.95[out]"
        subprocess.check_call([
            "ffmpeg", "-y", "-v", "error", *ins, "-filter_complex", fc,
            "-map", "[out]", "-ar", "48000", "-ac", "2", "-c:a", "pcm_s16le", str(mix_wav),
        ])
    else:
        subprocess.check_call(["cp", str(voice_wav), str(mix_wav)])

    props = {
        "totalFrames": total_frames,
        "fps": fps,
        "width": 1080,
        "height": 1920,
        "audioFile": args.audio_name,
        "beats": props_beats,
    }
    Path(args.props_out).write_text(json.dumps(props, ensure_ascii=False, indent=2), encoding="utf-8")
    print("[explainer] RESULT " + json.dumps({
        "total_sec": total_sec,
        "shot_count": len(props_beats),
        "tts_engine": chosen_engine,
    }, ensure_ascii=False), flush=True)


if __name__ == "__main__":
    asyncio.run(main())
