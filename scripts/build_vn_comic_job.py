#!/usr/bin/env python3
"""Dynamic job builder for the `vn_comic_2d` (Hẻm Việt 2D) art style.
Takes any user Vietnamese script, maps sentences onto Vietnamese street-comic backgrounds
(cho_noi, tap_hoa, hem_saigon, san_que), synthesizes narration with any selected voice
(VieNeu-TTS, Edge TTS, OmniVoice, or macOS Linh), adds CC0 Vietnamese comedy SFX
(stereo panned), ducks BGM (-9 dB), and masters to -14 LUFS / -1.5 dBTP.
"""
from __future__ import annotations

import argparse
import asyncio
import json
import re
import subprocess
import sys
from pathlib import Path

import numpy as np

SCRIPTS_DIR = Path(__file__).resolve().parent
sys.path.insert(0, str(SCRIPTS_DIR / "audio_fx"))
sys.path.insert(0, str(SCRIPTS_DIR))
from synth_audio import SR, synth_bgm, stereo_pan, write_wav_stereo
from mix_master import compute_ducking_envelope, read_wav_stereo

VN_SFX_DIR = Path("/Users/macbook/FilmMaker/hoat-hinh-2d-viet/xuong/am")
FPS = 30

BG_CYCLE = ["cho_noi", "tap_hoa", "hem_saigon", "san_que"]
SFX_CYCLE = [
    [("coi-xe.wav", 0.08, 0.34, -0.3), ("boing.wav", 0.72, 0.38, 0.2)],
    [("bop.wav", 0.12, 0.36, -0.2), ("dong-xu.wav", 0.52, 0.42, 0.22)],
    [("cuoi.wav", 0.58, 0.3, 0.1), ("vo-tay.wav", 0.84, 0.28, -0.15)],
    [("phao-hoa.wav", 0.18, 0.26, 0.0), ("keng.wav", 0.72, 0.34, 0.2)],
]


def ff_dur(p: Path) -> float:
    return float(subprocess.check_output([
        "ffprobe", "-v", "error", "-show_entries", "format=duration",
        "-of", "default=noprint_wrappers=1:nokey=1", str(p),
    ]).decode().strip())


def split_caption(text: str) -> tuple[str, str, str]:
    words = text.strip().split()
    if len(words) <= 3:
        return "", " ".join(words), ""
    if len(words) <= 7:
        mid = len(words) // 2
        return " ".join(words[:mid]), words[mid], " ".join(words[mid + 1:])
    # Pick concise punchy window from first 7 words
    w = words[:7]
    return " ".join(w[:2]), " ".join(w[2:4]), " ".join(w[4:6])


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
        # Fallback to macOS Linh if Edge temporarily drops connection
        if sys.platform == "darwin":
            aiff = out_mp3.with_suffix(".aiff")
            subprocess.check_call(["say", "-v", "Linh", "-r", "190", "-o", str(aiff), text])
            subprocess.check_call(["ffmpeg", "-y", "-v", "error", "-i", str(aiff), "-codec:a", "libmp3lame", "-q:a", "2", str(out_mp3)])
            aiff.unlink(missing_ok=True)
            return "macos_say:Linh"
        raise RuntimeError(f"Edge TTS failed: {last_err}")

    return asyncio.run(_run())


def load_sfx(name: str, pan: float) -> np.ndarray | None:
    p = VN_SFX_DIR / name
    if not p.exists():
        return None
    arr = read_wav_stereo(str(p))
    return stereo_pan(arr.mean(axis=1), pan)


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--script", required=True)
    ap.add_argument("--work-dir", required=True)
    ap.add_argument("--public-dir", required=True)
    ap.add_argument("--audio-name", required=True)
    ap.add_argument("--props-out", required=True)
    ap.add_argument("--voice", default="vieneu:truc_ly")
    ap.add_argument("--rate", default="+4%")
    ap.add_argument("--title", default="VN Comic 2D")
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

    wav_parts = []
    beats = []
    sfx_events = []
    cursor = 0.2
    chosen_engine = args.voice

    for i, text in enumerate(scenes):
        mp3 = work / f"s{i:02d}.mp3"
        wav = work / f"s{i:02d}.wav"
        pad = work / f"p{i:02d}.wav"
        chosen_engine = synth_one(text, args.voice, mp3, args.rate)
        subprocess.check_call([
            "ffmpeg", "-y", "-v", "error", "-i", str(mp3),
            "-ar", str(SR), "-ac", "2", "-c:a", "pcm_s16le", str(wav),
        ])
        d = ff_dur(wav)
        tail = 0.42
        seg_dur = d + tail
        subprocess.check_call([
            "ffmpeg", "-y", "-v", "error", "-i", str(wav),
            "-af", f"apad=pad_dur={tail:.3f}",
            "-ar", str(SR), "-ac", "2", "-c:a", "pcm_s16le", str(pad),
        ])
        pre, hi, post = split_caption(text)
        banner_words = [w.upper() for w in text.split()[:3]]
        banner = " ".join(banner_words) + "!"
        for sfx_name, rel_pos, gain, pan in SFX_CYCLE[i % len(SFX_CYCLE)]:
            sfx_events.append((cursor + seg_dur * rel_pos, sfx_name, gain, pan))
        beats.append({
            "id": ["cho_noi", "tap_hoa", "hem_saigon", "outro"][i % 4],
            "bg": BG_CYCLE[i % len(BG_CYCLE)],
            "banner": banner,
            "captionPre": pre,
            "captionHi": hi,
            "captionPost": post,
            "startFrame": int(round(cursor * FPS)),
            "durationInFrames": int(round(seg_dur * FPS)),
        })
        wav_parts.append(pad)
        cursor += seg_dur

    concat_txt = work / "concat.txt"
    concat_txt.write_text("".join(f"file '{p}'\n" for p in wav_parts))
    voice_wav = work / "voice_all.wav"
    subprocess.check_call([
        "ffmpeg", "-y", "-v", "error", "-f", "concat", "-safe", "0",
        "-i", str(concat_txt), "-c", "copy", str(voice_wav),
    ])

    total_dur = cursor + 0.45
    total_n = int(total_dur * SR)
    master = np.zeros((total_n, 2), dtype=np.float64)
    voice_arr = read_wav_stereo(str(voice_wav))
    v_start = int(0.2 * SR)
    v_copy = min(len(voice_arr), total_n - v_start)
    shifted = np.zeros((total_n, 2), dtype=np.float64)
    shifted[v_start:v_start + v_copy] = voice_arr[:v_copy]
    master += shifted * 0.96

    bgm = synth_bgm("bento_warm", total_dur) * 0.16
    master += bgm[:total_n] * compute_ducking_envelope(shifted, total_n, duck_db=-9.0)[:, None]

    for t_sec, name, gain, pan in sfx_events:
        clip = load_sfx(name, pan)
        if clip is None:
            continue
        st = max(0, int(t_sec * SR))
        n = min(len(clip), total_n - st)
        if n > 0:
            master[st:st + n] += clip[:n] * gain

    peak = float(np.max(np.abs(master)))
    if peak > 0.96:
        master *= 0.92 / peak
    pre_wav = work / "pre.wav"
    write_wav_stereo(str(pre_wav), master)
    out_wav = pub / args.audio_name
    subprocess.check_call([
        "ffmpeg", "-y", "-v", "error", "-i", str(pre_wav),
        "-af", "loudnorm=I=-14:TP=-1.5:LRA=11",
        "-ar", str(SR), "-ac", "2", str(out_wav),
    ])

    props = {
        "fps": FPS,
        "width": 1080,
        "height": 1920,
        "totalFrames": int(round(total_dur * FPS)),
        "totalSec": round(total_dur, 2),
        "audioFile": args.audio_name,
        "ttsEngine": chosen_engine,
        "beats": beats,
        "warnings": [],
    }
    Path(args.props_out).write_text(json.dumps(props, ensure_ascii=False, indent=2), encoding="utf-8")
    print(f"OK vn_comic_2d -> {out_wav} ({total_dur:.2f}s, {len(beats)} beats, {chosen_engine})")


if __name__ == "__main__":
    main()
