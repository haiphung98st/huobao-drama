#!/usr/bin/env python3
"""Dynamic job builder for the `science_explainer` (Science 2D) art style.
Takes any Vietnamese science/knowledge script (1-6 lines), builds dynamic
ScienceHostDemo scenes (rotating poses, moods, glasses, atom, tablet),
synthesizes narration with any selected voice (VieNeu-TTS, Edge TTS, OmniVoice,
or macOS Linh), adds Foley SFX + ducked editorial_pulse BGM (-9 dB) at -14 LUFS.
"""
from __future__ import annotations

import argparse
import asyncio
import json
import re
import subprocess
import sys
from pathlib import Path

SCRIPTS_DIR = Path(__file__).resolve().parent
sys.path.insert(0, str(SCRIPTS_DIR / "audio_fx"))
sys.path.insert(0, str(SCRIPTS_DIR))
from mix_master import build_master_mix

FPS = 30
BEAT_PRESETS = [
    {"id": "hook", "pillColor": "#2E73E8", "pose": "explain", "mood": "happy", "showAtom": True, "showTablet": True, "sfx": "whoosh"},
    {"id": "prism", "pillColor": "#F5B82E", "pose": "point", "mood": "surprised", "glasses": True, "sfx": "pop"},
    {"id": "rayleigh", "pillColor": "#0EA5E9", "pose": "think", "mood": "thinking", "showAtom": True, "sfx": "chime"},
    {"id": "cta", "pillColor": "#10B981", "pose": "explain", "mood": "wink", "glasses": True, "showTablet": True, "sfx": "chime"},
]


def ff_dur(p: Path) -> float:
    return float(subprocess.check_output([
        "ffprobe", "-v", "error", "-show_entries", "format=duration",
        "-of", "default=noprint_wrappers=1:nokey=1", str(p),
    ]).decode().strip())


def split_caption(text: str) -> tuple[str, str, str]:
    words = text.strip().split()
    pill = " ".join(w.upper() for w in words[:3]) + ("?" if text.strip().endswith("?") else "")
    if len(words) <= 5:
        return pill, text.strip(), "SỰ THẬT THÚ VỊ"
    mid = max(2, min(5, len(words) // 2))
    caption = " ".join(words[:mid])
    highlight = " ".join(w.upper() for w in words[mid:mid + 4])
    return pill, caption, highlight


def synth_one(text: str, voice: str, out_mp3: Path, rate: str) -> str:
    if voice.startswith("vieneu:"):
        from vieneu_synth import synth_vieneu
        return synth_vieneu(text, voice, out_mp3)
    if voice.startswith("omnivoice:"):
        from omnivoice_synth import synth_omnivoice
        return synth_omnivoice(text, voice, out_mp3)
    if voice == "macos:Linh":
        aiff = out_mp3.with_suffix(".aiff")
        subprocess.check_call(["say", "-v", "Linh", "-r", "190", "-o", str(aiff), text])
        subprocess.check_call(["ffmpeg", "-y", "-v", "error", "-i", str(aiff), "-codec:a", "libmp3lame", "-q:a", "2", str(out_mp3)])
        aiff.unlink(missing_ok=True)
        return "macos_say:Linh"
    import edge_tts

    async def _run():
        last_err = None
        for attempt in range(3):
            try:
                await edge_tts.Communicate(text=text, voice=voice, rate=rate).save(str(out_mp3))
                if out_mp3.exists() and out_mp3.stat().st_size > 1000:
                    return f"edge_tts:{voice}"
            except Exception as e:
                last_err = e
                await asyncio.sleep(1.0 * (attempt + 1))
        if sys.platform == "darwin":
            aiff = out_mp3.with_suffix(".aiff")
            subprocess.check_call(["say", "-v", "Linh", "-r", "190", "-o", str(aiff), text])
            subprocess.check_call(["ffmpeg", "-y", "-v", "error", "-i", str(aiff), "-codec:a", "libmp3lame", "-q:a", "2", str(out_mp3)])
            aiff.unlink(missing_ok=True)
            return "macos_say:Linh"
        raise RuntimeError(f"Edge TTS failed: {last_err}")

    return asyncio.run(_run())


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--script", required=True)
    ap.add_argument("--work-dir", required=True)
    ap.add_argument("--public-dir", required=True)
    ap.add_argument("--audio-name", required=True)
    ap.add_argument("--props-out", required=True)
    ap.add_argument("--voice", default="vieneu:truc_ly")
    ap.add_argument("--rate", default="+4%")
    ap.add_argument("--title", default="Science 2D")
    args = ap.parse_args()

    work = Path(args.work_dir)
    work.mkdir(parents=True, exist_ok=True)
    pub = Path(args.public_dir)
    pub.mkdir(parents=True, exist_ok=True)

    raw_lines = [ln.strip() for ln in re.split(r"\n+", args.script.strip()) if ln.strip()]
    scenes = []
    for ln in raw_lines:
        m = re.match(r"^([^:]{1,22}):\s*(.+)$", ln)
        body = m.group(2).strip() if m else ln
        if body:
            scenes.append(body)
    scenes = scenes[:6]
    if not scenes:
        raise ValueError("Script has no usable lines")

    wavs, out_beats, events = [], [], []
    cursor = 0.2
    chosen_engine = args.voice

    for i, text in enumerate(scenes):
        preset = BEAT_PRESETS[i % len(BEAT_PRESETS)]
        mp3, wav, pad = work / f"s{i:02d}.mp3", work / f"s{i:02d}.wav", work / f"p{i:02d}.wav"
        chosen_engine = synth_one(text, args.voice, mp3, args.rate)
        subprocess.check_call(["ffmpeg", "-y", "-v", "error", "-i", str(mp3), "-ar", "48000", "-ac", "2", "-c:a", "pcm_s16le", str(wav)])
        d = ff_dur(wav) + 0.42
        subprocess.check_call(["ffmpeg", "-y", "-v", "error", "-i", str(wav), "-af", "apad=pad_dur=0.42", "-ar", "48000", "-ac", "2", "-c:a", "pcm_s16le", str(pad)])
        pill, caption, highlight = split_caption(text)
        events.append({"t": cursor, "sfx": preset["sfx"], "gain": 0.36, "pan": 0.1 if i % 2 else -0.1})
        out_beats.append({
            "id": preset["id"],
            "pill": pill,
            "pillColor": preset["pillColor"],
            "caption": caption,
            "highlight": highlight,
            "pose": preset["pose"],
            "mood": preset["mood"],
            "glasses": preset.get("glasses", False),
            "showAtom": preset.get("showAtom", False),
            "showTablet": preset.get("showTablet", False),
            "startFrame": int(round(cursor * FPS)),
            "durationInFrames": int(round(d * FPS)),
        })
        wavs.append(pad)
        cursor += d

    ct = work / "a.txt"
    ct.write_text("".join(f"file '{p}'\n" for p in wavs))
    vw = work / "voice_all.wav"
    subprocess.check_call(["ffmpeg", "-y", "-v", "error", "-f", "concat", "-safe", "0", "-i", str(ct), "-c", "copy", str(vw)])
    total_dur = cursor + 0.4
    out_wav = pub / args.audio_name
    build_master_mix(
        duration=total_dur,
        out_wav=str(out_wav),
        bgm_style="editorial_pulse",
        bgm_gain=0.14,
        events=events,
        voice_path=str(vw),
        voice_offset=0.2,
    )
    props = {
        "fps": FPS,
        "width": 1080,
        "height": 1920,
        "totalFrames": int(round(total_dur * FPS)),
        "totalSec": round(total_dur, 2),
        "audioFile": args.audio_name,
        "ttsEngine": chosen_engine,
        "beats": out_beats,
        "warnings": [],
    }
    Path(args.props_out).write_text(json.dumps(props, ensure_ascii=False, indent=2), encoding="utf-8")
    print(f"OK science_explainer -> {out_wav} ({total_dur:.2f}s, {len(out_beats)} beats, {chosen_engine})")


if __name__ == "__main__":
    main()
