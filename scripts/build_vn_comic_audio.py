#!/usr/bin/env python3
"""Build Vietnamese street-comic audio using:
- VieNeu-TTS local ONNX (Adam bựa + Trúc Ly, 0 cost, ~2-3s/line)
- Real CC0 Vietnamese comedy SFX from hoat-hinh-2d-viet/xuong/am/ (stereo panned)
- MIT audio_fx sidechain ducking (-9 dB) + broadcast -14 LUFS / -1.5 dBTP mastering
"""
from __future__ import annotations
import json
import subprocess
import sys
import tempfile
import wave
from pathlib import Path

import numpy as np

sys.path.insert(0, "/Users/macbook/FilmMaker/huobao-drama/scripts/audio_fx")
sys.path.insert(0, "/Users/macbook/FilmMaker/huobao-drama/scripts")
from synth_audio import SR, synth_bgm, stereo_pan, write_wav_stereo
from mix_master import compute_ducking_envelope, read_wav_stereo
from vieneu_synth import synth_vieneu

VN_SFX_DIR = Path("/Users/macbook/FilmMaker/hoat-hinh-2d-viet/xuong/am")
OUT_WAV = Path("/Users/macbook/FilmMaker/nha-be-tho-motion/public/vn_comic_mix.wav")
OUT_JSON = Path("/Users/macbook/FilmMaker/nha-be-tho-motion/src/vnComicData.json")
FPS = 30

# 4 lively Vietnamese street-comic scenes with character voices + exact CC0 SFX cues!
SCENES = [
    {
        "id": "cho_noi",
        "bg": "cho_noi",
        "banner": "QUÊN BÓP RỒI!",
        "voice": "vieneu:adam_bua",
        "text": "Sáng sớm đi chợ nổi mua bún cho vợ, tới lúc trả tiền mới tá hoả là quên bóp ở nhà!",
        "caption_pre": "Đi chợ nổi",
        "caption_hi": "quên bóp",
        "caption_post": "rồi!",
        "sfx": [("coi-xe.wav", 0.08, 0.34, -0.35), ("boing.wav", 0.72, 0.42, 0.2)],
    },
    {
        "id": "tap_hoa",
        "bg": "tap_hoa",
        "banner": "TRẢ BẰNG HEO!",
        "voice": "vieneu:truc_ly",
        "text": "Bố Thỏ lật đật chạy về đầu hẻm, đập luôn con heo đất ra gom từng đồng lẻ trả nợ.",
        "caption_pre": "Đập heo đất",
        "caption_hi": "trả nợ",
        "caption_post": "luôn!",
        "sfx": [("bop.wav", 0.12, 0.4, -0.2), ("dong-xu.wav", 0.52, 0.48, 0.25)],
    },
    {
        "id": "hem_saigon",
        "bg": "hem_saigon",
        "banner": "CẢ HẺM CƯỜI BÒ!",
        "voice": "vieneu:adam_bua",
        "text": "Bà con đầu hẻm thấy cảnh đó cười nghiêng ngả, khen ông bố này vừa thật thà vừa hài hước!",
        "caption_pre": "Cả hẻm",
        "caption_hi": "cười bò",
        "caption_post": "luôn!",
        "sfx": [("cuoi.wav", 0.58, 0.32, 0.1), ("vo-tay.wav", 0.85, 0.3, -0.15)],
    },
    {
        "id": "outro",
        "bg": "san_que",
        "banner": "AI HAY QUÊN NHẤT?",
        "voice": "vieneu:truc_ly",
        "text": "Nhà bạn ai hay đi chợ quên ví nhất? Bấm follow kênh và tag ngay người đó vào đây nha!",
        "caption_pre": "Tag ngay",
        "caption_hi": "người hay quên",
        "caption_post": "nha!",
        "sfx": [("phao-hoa.wav", 0.18, 0.28, 0.0), ("keng.wav", 0.72, 0.36, 0.2)],
    },
]


def ff_dur(p: Path) -> float:
    return float(subprocess.check_output([
        "ffprobe", "-v", "error", "-show_entries", "format=duration",
        "-of", "default=noprint_wrappers=1:nokey=1", str(p)
    ]).decode().strip())


def load_sfx_stereo(name: str, pan: float = 0.0) -> np.ndarray | None:
    p = VN_SFX_DIR / name
    if not p.exists():
        return None
    arr = read_wav_stereo(str(p))
    mono = arr.mean(axis=1)
    # Apply equal-power stereo panning
    return stereo_pan(mono, pan)


def main() -> None:
    with tempfile.TemporaryDirectory() as td:
        tdir = Path(td)
        wav_parts = []
        beats = []
        sfx_events = []
        cursor = 0.2

        for sc in SCENES:
            mp3 = tdir / f"{sc['id']}.mp3"
            wav = tdir / f"{sc['id']}.wav"
            pad = tdir / f"{sc['id']}_pad.wav"
            print(f"SYNTH {sc['id']} ({sc['voice']})...", flush=True)
            synth_vieneu(sc["text"], sc["voice"], mp3)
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
            for sfx_name, rel_pos, gain, pan in sc["sfx"]:
                sfx_events.append((cursor + seg_dur * rel_pos, sfx_name, gain, pan))
            beats.append({
                "id": sc["id"],
                "bg": sc["bg"],
                "banner": sc["banner"],
                "captionPre": sc["caption_pre"],
                "captionHi": sc["caption_hi"],
                "captionPost": sc["caption_post"],
                "startFrame": int(round(cursor * FPS)),
                "durationInFrames": int(round(seg_dur * FPS)),
            })
            wav_parts.append(pad)
            cursor += seg_dur

        concat_txt = tdir / "concat.txt"
        concat_txt.write_text("".join(f"file '{p}'\n" for p in wav_parts))
        voice_wav = tdir / "voice_all.wav"
        subprocess.check_call([
            "ffmpeg", "-y", "-v", "error", "-f", "concat", "-safe", "0",
            "-i", str(concat_txt), "-c", "copy", str(voice_wav),
        ])

        total_dur = cursor + 0.45
        total_n = int(total_dur * SR)
        master = np.zeros((total_n, 2), dtype=np.float64)

        # 1. Voice track
        voice_arr = read_wav_stereo(str(voice_wav))
        v_start = int(0.2 * SR)
        v_copy = min(len(voice_arr), total_n - v_start)
        shifted_voice = np.zeros((total_n, 2), dtype=np.float64)
        shifted_voice[v_start:v_start + v_copy] = voice_arr[:v_copy]
        master += shifted_voice * 0.96

        # 2. Procedural BGM with smooth -9 dB sidechain ducking under voice
        bgm = synth_bgm("bento_warm", total_dur) * 0.16
        duck = compute_ducking_envelope(shifted_voice, total_n, duck_db=-9.0)
        master += bgm[:total_n] * duck[:, None]

        # 3. Real CC0 Vietnamese comedy SFX (stereo panned!)
        placed = 0
        for t_sec, name, gain, pan in sfx_events:
            clip = load_sfx_stereo(name, pan)
            if clip is None:
                continue
            st = max(0, int(t_sec * SR))
            n = min(len(clip), total_n - st)
            if n > 0:
                master[st:st + n] += clip[:n] * gain
                placed += 1

        peak = float(np.max(np.abs(master)))
        if peak > 0.96:
            master *= 0.92 / peak

        pre_wav = tdir / "pre.wav"
        write_wav_stereo(str(pre_wav), master)
        OUT_WAV.parent.mkdir(parents=True, exist_ok=True)
        subprocess.check_call([
            "ffmpeg", "-y", "-v", "error", "-i", str(pre_wav),
            "-af", "loudnorm=I=-14:TP=-1.5:LRA=11",
            "-ar", str(SR), "-ac", "2", str(OUT_WAV),
        ])

        total_frames = int(round(total_dur * FPS))
        OUT_JSON.write_text(json.dumps({
            "fps": FPS,
            "width": 1080,
            "height": 1920,
            "totalFrames": total_frames,
            "audioFile": "vn_comic_mix.wav",
            "beats": beats,
        }, ensure_ascii=False, indent=2), encoding="utf-8")
        print(f"OK {OUT_WAV} ({total_dur:.2f}s, {placed} CC0 VN SFX placed, -14 LUFS mastered)")


if __name__ == "__main__":
    main()
