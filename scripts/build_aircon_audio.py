#!/usr/bin/env python3
"""Generate Vietnamese narration (vi-VN-HoaiMyNeural) + MIT audio_fx (-9 dB ducking + -14 LUFS)
for the original AirConNoseClone composition in nha-be-tho-motion.
"""
import asyncio
import json
import subprocess
import tempfile
from pathlib import Path

import sys
sys.path.insert(0, "/Users/macbook/FilmMaker/huobao-drama/scripts/audio_fx")
from mix_master import build_master_mix

import edge_tts

LINES = [
    ("hook", "Sáng dậy thấy bé hay khò khè nghẹt mũi, nhất là khi ngủ phòng điều hoà!"),
    ("diagram", "Không khí lạnh đi thẳng qua đường mũi làm cơ thể mất nước rất nhanh."),
    ("mucosa", "Niêm mạc mũi khô rát và nứt nẻ nên bé khó chịu, hay thức giấc giữa đêm."),
    ("tips", "Áp dụng ngay ba mẹo đơn giản: nhỏ nước muối sinh lý, bật tạo ẩm và giữ nhiệt độ hai mươi bảy độ."),
    ("night", "Đêm xuống bố mẹ kiểm tra phòng ẩm dịu, bé mút ti ngủ ngon lành cả đêm!"),
    ("outro", "Chủ động chăm mũi cho con mỗi ngày, bấm follow kênh để xem thêm mẹo hay nhé!"),
]

OUT_WAV = Path("/Users/macbook/FilmMaker/nha-be-tho-motion/public/aircon_clone_mix.wav")
OUT_JSON = Path("/Users/macbook/FilmMaker/nha-be-tho-motion/src/airconData.json")
FPS = 30


def ff_dur(p: Path) -> float:
    out = subprocess.check_output([
        "ffprobe", "-v", "error", "-show_entries", "format=duration",
        "-of", "default=noprint_wrappers=1:nokey=1", str(p)
    ]).decode().strip()
    return float(out)


async def synth(text: str, out_mp3: Path) -> None:
    last_err = None
    for attempt in range(4):
        try:
            comm = edge_tts.Communicate(text=text, voice="vi-VN-HoaiMyNeural", rate="+6%")
            await comm.save(str(out_mp3))
            if out_mp3.exists() and out_mp3.stat().st_size > 1000:
                return
        except Exception as e:
            last_err = e
            await asyncio.sleep(1.2 * (attempt + 1))
    # Fallback to macOS Linh if Edge TTS temporarily closes connection
    aiff = out_mp3.with_suffix(".aiff")
    subprocess.check_call(["say", "-v", "Linh", "-r", "190", "-o", str(aiff), text])
    subprocess.check_call(["ffmpeg", "-y", "-v", "error", "-i", str(aiff), "-codec:a", "libmp3lame", "-q:a", "2", str(out_mp3)])
    aiff.unlink(missing_ok=True)
    print(f"FALLBACK macOS Linh ({last_err})")


async def main() -> None:
    with tempfile.TemporaryDirectory() as td:
        tdir = Path(td)
        beats = []
        cursor = 0.25
        wav_parts = []
        events = []

        for idx, (bid, text) in enumerate(LINES):
            mp3 = tdir / f"{bid}.mp3"
            wav = tdir / f"{bid}.wav"
            await synth(text, mp3)
            subprocess.check_call([
                "ffmpeg", "-y", "-v", "error", "-i", str(mp3),
                "-ar", "48000", "-ac", "2", "-c:a", "pcm_s16le", str(wav),
            ])
            d = ff_dur(wav)
            pad = 0.32
            seg_dur = d + pad
            beats.append({
                "id": bid,
                "text": text,
                "startFrame": int(round(cursor * FPS)),
                "durationInFrames": int(round(seg_dur * FPS)),
            })
            # Subtle Foley cues matching each beat cut
            events.append({"t": cursor, "sfx": "pop" if idx > 0 else "whoosh", "gain": 0.42, "pan": 0.0})
            if bid == "tips":
                events.append({"t": cursor + 0.35, "sfx": "chime", "gain": 0.36, "pan": 0.2})
            if bid == "outro":
                events.append({"t": cursor + 0.2, "sfx": "chime", "gain": 0.34, "pan": -0.15})

            # Pad wav tail gently for breathing room
            padded = tdir / f"{bid}_pad.wav"
            subprocess.check_call([
                "ffmpeg", "-y", "-v", "error", "-i", str(wav),
                "-af", f"apad=pad_dur={pad:.3f}",
                "-ar", "48000", "-ac", "2", "-c:a", "pcm_s16le", str(padded),
            ])
            wav_parts.append(padded)
            cursor += seg_dur

        concat_txt = tdir / "concat.txt"
        concat_txt.write_text("".join(f"file '{p}'\n" for p in wav_parts))
        voice_wav = tdir / "voice_all.wav"
        subprocess.check_call([
            "ffmpeg", "-y", "-v", "error", "-f", "concat", "-safe", "0",
            "-i", str(concat_txt), "-c", "copy", str(voice_wav),
        ])

        total_dur = cursor + 0.4
        res = build_master_mix(
            duration=total_dur,
            out_wav=str(OUT_WAV),
            bgm_style="bento_warm",
            bgm_gain=0.14,
            events=events,
            voice_path=str(voice_wav),
            voice_offset=0.25,
        )
        total_frames = int(round(total_dur * FPS))
        OUT_JSON.write_text(json.dumps({
            "fps": FPS,
            "width": 1080,
            "height": 1920,
            "totalFrames": total_frames,
            "audioFile": "aircon_clone_mix.wav",
            "beats": beats,
        }, ensure_ascii=False, indent=2), encoding="utf-8")
        print("AUDIO MASTER:", json.dumps(res))
        print(f"WROTE {OUT_JSON} ({total_frames} frames, {total_dur:.2f}s)")


if __name__ == "__main__":
    asyncio.run(main())
