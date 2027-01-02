#!/usr/bin/env python3
"""Build VieNeu-TTS (Trúc Ly) + MIT audio_fx (-9 dB ducking + -14 LUFS) for ScienceHostDemo."""
from __future__ import annotations

import json
import subprocess
import sys
import tempfile
from pathlib import Path

SCRIPTS_DIR = Path("/Users/macbook/FilmMaker/huobao-drama/scripts")
sys.path.insert(0, str(SCRIPTS_DIR))
sys.path.insert(0, str(SCRIPTS_DIR / "audio_fx"))
from vieneu_synth import synth_vieneu
from mix_master import build_master_mix

OUT_WAV = Path("/Users/macbook/FilmMaker/nha-be-tho-motion/public/science_demo_mix.wav")
OUT_JSON = Path("/Users/macbook/FilmMaker/nha-be-tho-motion/src/scienceDemoData.json")
FPS = 30

BEATS = [
    {
        "id": "hook",
        "pill": "VÌ SAO TRỜI XANH?",
        "pillColor": "#2E73E8",
        "caption": "Không phải do phản chiếu",
        "highlight": "NƯỚC BIỂN ĐÂU!",
        "pose": "explain",
        "mood": "happy",
        "showAtom": True,
        "showTablet": True,
        "text": "Bạn có biết bầu trời có màu xanh không phải vì phản chiếu màu nước biển đâu!",
        "sfx": "whoosh",
    },
    {
        "id": "prism",
        "pill": "ÁNH SÁNG MẶT TRỜI",
        "pillColor": "#F5B82E",
        "caption": "Ánh sáng trắng gồm đủ",
        "highlight": "7 SẮC CẦU VỒNG",
        "pose": "point",
        "mood": "surprised",
        "glasses": True,
        "text": "Ánh sáng mặt trời nhìn trắng nhưng thật ra trộn đủ bảy màu từ đỏ tới tím.",
        "sfx": "pop",
    },
    {
        "id": "rayleigh",
        "pill": "TÁN XẠ RAYLEIGH",
        "pillColor": "#0EA5E9",
        "caption": "Tia xanh bước sóng ngắn",
        "highlight": "BỊ TÁN XẠ MẠNH NHẤT",
        "pose": "think",
        "mood": "thinking",
        "showAtom": True,
        "text": "Khi xuyên qua khí quyển, tia màu xanh có bước sóng ngắn nên bị tán xạ đi khắp bầu trời!",
        "sfx": "chime",
    },
    {
        "id": "cta",
        "pill": "KHOA HỌC 60S",
        "pillColor": "#10B981",
        "caption": "Bấm follow ngay để xem",
        "highlight": "THÊM SỰ THẬT THÚ VỊ!",
        "pose": "explain",
        "mood": "wink",
        "glasses": True,
        "showTablet": True,
        "text": "Thật thú vị đúng không? Bấm follow kênh để khám phá thêm nhiều kiến thức khoa học nha!",
        "sfx": "chime",
    },
]


def ff_dur(p: Path) -> float:
    return float(subprocess.check_output([
        "ffprobe", "-v", "error", "-show_entries", "format=duration",
        "-of", "default=noprint_wrappers=1:nokey=1", str(p),
    ]).decode().strip())


def main() -> None:
    with tempfile.TemporaryDirectory() as td:
        tdir = Path(td)
        wavs, out_beats, events = [], [], []
        cursor = 0.2
        for i, b in enumerate(BEATS):
            mp3, wav, pad = tdir / f"s{i}.mp3", tdir / f"s{i}.wav", tdir / f"p{i}.wav"
            synth_vieneu(b["text"], "vieneu:truc_ly", mp3)
            subprocess.check_call(["ffmpeg", "-y", "-v", "error", "-i", str(mp3), "-ar", "48000", "-ac", "2", "-c:a", "pcm_s16le", str(wav)])
            d = ff_dur(wav) + 0.42
            subprocess.check_call(["ffmpeg", "-y", "-v", "error", "-i", str(wav), "-af", "apad=pad_dur=0.42", "-ar", "48000", "-ac", "2", "-c:a", "pcm_s16le", str(pad)])
            events.append({"t": cursor, "sfx": b["sfx"], "gain": 0.36, "pan": 0.1 if i % 2 else -0.1})
            out_beats.append({
                "id": b["id"],
                "pill": b["pill"],
                "pillColor": b["pillColor"],
                "caption": b["caption"],
                "highlight": b["highlight"],
                "pose": b["pose"],
                "mood": b["mood"],
                "glasses": b.get("glasses", False),
                "showAtom": b.get("showAtom", False),
                "showTablet": b.get("showTablet", False),
                "startFrame": int(round(cursor * FPS)),
                "durationInFrames": int(round(d * FPS)),
            })
            wavs.append(pad)
            cursor += d
        ct = tdir / "a.txt"
        ct.write_text("".join(f"file '{p}'\n" for p in wavs))
        vw = tdir / "voice_all.wav"
        subprocess.check_call(["ffmpeg", "-y", "-v", "error", "-f", "concat", "-safe", "0", "-i", str(ct), "-c", "copy", str(vw)])
        total_dur = cursor + 0.4
        res = build_master_mix(
            duration=total_dur,
            out_wav=str(OUT_WAV),
            bgm_style="editorial_pulse",
            bgm_gain=0.14,
            events=events,
            voice_path=str(vw),
            voice_offset=0.2,
        )
        OUT_JSON.write_text(json.dumps({
            "fps": FPS,
            "width": 1080,
            "height": 1920,
            "totalFrames": int(round(total_dur * FPS)),
            "audioFile": "science_demo_mix.wav",
            "beats": out_beats,
        }, ensure_ascii=False, indent=2), encoding="utf-8")
        print("AUDIO MASTER:", json.dumps(res))


if __name__ == "__main__":
    main()
