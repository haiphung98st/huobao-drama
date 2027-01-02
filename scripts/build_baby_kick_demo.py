#!/usr/bin/env python3
"""Builds audio + frame-accurate props for the 11-beat dynamic Maternity 2D video
'Vì sao con đạp nhiều ban đêm?' using VieNeu-TTS (truc_ly) + Foley SFX + ducked BGM (-14 LUFS).
"""
from __future__ import annotations

import json
import subprocess
import sys
from pathlib import Path

SCRIPTS_DIR = Path(__file__).resolve().parent
sys.path.insert(0, str(SCRIPTS_DIR / "audio_fx"))
sys.path.insert(0, str(SCRIPTS_DIR))
from mix_master import build_master_mix
from vieneu_synth import synth_vieneu

FPS = 30
WORK = Path("/tmp/baby_kick_job")
PUBLIC_DIR = Path("/Users/macbook/FilmMaker/nha-be-tho-motion/public")
PROPS_OUT = Path("/Users/macbook/FilmMaker/nha-be-tho-motion/src/babyKickData.json")
AUDIO_NAME = "baby_kick_night_mix.wav"

SCENES = [
    {
        "id": "hook_night",
        "top": "VÌ SAO CON ĐẠP NHIỀU BAN ĐÊM?",
        "pill": "NGÀY ĐẠP ÍT • ĐÊM ĐẠP NHIỀU",
        "pillBg": "#F28B82",
        "highlight": "đạp nhiều ban đêm",
        "text": "Mẹ có biết vì sao ban ngày bé đạp ít, nhưng ban đêm lại đạp nhiều đến mức mẹ khó ngủ không?",
        "sfx": "whoosh",
        "sfx2": ("pop", 0.9),
    },
    {
        "id": "day_walk",
        "top": "BAN NGÀY",
        "pill": "MẸ VẬN ĐỘNG LIÊN TỤC",
        "pillBg": "#F5B041",
        "highlight": "đi lại nhiều",
        "text": "Nguyên nhân là ban ngày mẹ đi lại nhiều, cơ thể mẹ liên tục chuyển động cùng nhịp sinh hoạt.",
        "sfx": "whoosh",
    },
    {
        "id": "rhythm_wave",
        "top": "CƠ THỂ MẸ CHUYỂN ĐỘNG",
        "pill": "NHỊP ĐIỆU ĐỀU ĐẶN",
        "pillBg": "#5E8075",
        "highlight": "những nhịp điệu đều đặn",
        "text": "Những chuyển động ấy vô tình tạo ra những nhịp điệu đều đặn, nhẹ nhàng bao quanh em bé.",
        "sfx": "chime",
    },
    {
        "id": "cradle_swing",
        "top": "GIỐNG NHƯ ĐANG RU BÉ",
        "pill": "BÉ NGỦ RẤT NHANH",
        "pillBg": "#5D9CEC",
        "highlight": "chiếc nôi đang ru",
        "text": "Cảm giác giống hệt chiếc nôi đang ru, khiến bé chìm vào giấc ngủ rất nhanh và ngủ thật sâu.",
        "sfx": "chime",
    },
    {
        "id": "night_sleep",
        "top": "NGƯỢC LẠI...",
        "pill": "BUỔI TỐI MẸ NẰM YÊN",
        "pillBg": "#E6958E",
        "highlight": "nằm yên nghỉ ngơi",
        "text": "Ngược lại, khi buổi tối mẹ nằm yên nghỉ ngơi, nhịp ru biến mất nên bé bắt đầu hoạt động mạnh mẽ.",
        "sfx": "whoosh",
    },
    {
        "id": "wake_sleep_swap",
        "top": "NHỊP THỨC – NGỦ",
        "pill": "MẸ & BÉ ĐẢO NGƯỢC",
        "pillBg": "#5E8075",
        "highlight": "đảo ngược nhau",
        "text": "Điều thú vị là nhịp thức và ngủ của mẹ với bé thường đảo ngược nhau rất rõ rệt.",
        "sfx": "pop",
    },
    {
        "id": "long_timeline",
        "top": "KÉO DÀI KHÁ LÂU",
        "pill": "NHẤT LÀ TAM CÁ NGUYỆT CUỐI",
        "pillBg": "#F5B041",
        "highlight": "cuối thai kỳ",
        "text": "Hiện tượng này kéo dài khá lâu, đặc biệt rõ hơn vào giai đoạn cuối thai kỳ.",
        "sfx": "chime",
    },
    {
        "id": "doctor_normal",
        "top": "RẤT BÌNH THƯỜNG",
        "pill": "THAI NHI ĐANG PHÁT TRIỂN",
        "pillBg": "#48A878",
        "highlight": "rất bình thường",
        "text": "Đó là dấu hiệu rất bình thường cho thấy thai nhi đang phát triển khỏe mạnh, dù mẹ hơi mất ngủ.",
        "sfx": "chime",
    },
    {
        "id": "warning_chart",
        "top": "CÁC MẸ NHỚ NHA!",
        "pill": "THEO DÕI SỐ LẦN ĐẠP",
        "pillBg": "#E67E22",
        "highlight": "ít hơn hẳn",
        "text": "Nhưng mẹ nhớ nha, nếu thấy bé đạp ít hơn hẳn, yếu đi hoặc khác mọi ngày thì cần chú ý ngay.",
        "sfx": "pop",
    },
    {
        "id": "hospital_cta",
        "top": "ĐI VIỆN KIỂM TRA NGAY",
        "pill": "ĐỪNG CHỜ QUA HÔM SAU",
        "pillBg": "#E06666",
        "highlight": "đừng chờ qua hôm sau",
        "text": "Khi đó mẹ nhớ đi viện kiểm tra sớm nhé, đừng chờ qua hôm sau cho yên tâm.",
        "sfx": "whoosh",
    },
    {
        "id": "outro_comment",
        "top": "COMMENT CHO MÌNH NHA",
        "pill": "BÉ NHÀ BẠN ĐẠP LÚC NÀO?",
        "pillBg": "#5E8075",
        "highlight": "follow kênh",
        "text": "Bé nhà mình đạp nhiều nhất vào lúc nào? Comment chia sẻ và follow kênh để xem thêm mẹo bầu nhé!",
        "sfx": "chime",
    },
]


def ff_dur(p: Path) -> float:
    return float(subprocess.check_output([
        "ffprobe", "-v", "error", "-show_entries", "format=duration",
        "-of", "default=noprint_wrappers=1:nokey=1", str(p),
    ]).decode().strip())


def main() -> None:
    WORK.mkdir(parents=True, exist_ok=True)
    PUBLIC_DIR.mkdir(parents=True, exist_ok=True)

    wavs, out_beats, events = [], [], []
    cursor = 0.15
    voice = "vieneu:truc_ly"
    chosen_engine = voice

    for i, sc in enumerate(SCENES):
        mp3 = WORK / f"s{i:02d}.mp3"
        wav = WORK / f"s{i:02d}.wav"
        pad = WORK / f"p{i:02d}.wav"
        chosen_engine = synth_vieneu(sc["text"], voice, mp3)
        subprocess.check_call(["ffmpeg", "-y", "-v", "error", "-i", str(mp3), "-ar", "48000", "-ac", "2", "-c:a", "pcm_s16le", str(wav)])
        pad_tail = 0.36 if i < len(SCENES) - 1 else 0.55
        d = ff_dur(wav) + pad_tail
        subprocess.check_call([
            "ffmpeg", "-y", "-v", "error", "-i", str(wav),
            "-af", f"apad=pad_dur={pad_tail}", "-ar", "48000", "-ac", "2", "-c:a", "pcm_s16le", str(pad),
        ])
        events.append({"t": cursor, "sfx": sc["sfx"], "gain": 0.25, "pan": 0.08 if i % 2 else -0.08})
        if "sfx2" in sc:
            s2_name, s2_dt = sc["sfx2"]
            events.append({"t": cursor + s2_dt, "sfx": s2_name, "gain": 0.28, "pan": 0.15})

        out_beats.append({
            "id": sc["id"],
            "top": sc["top"],
            "pill": sc["pill"],
            "pillBg": sc["pillBg"],
            "text": sc["text"],
            "highlight": sc["highlight"],
            "startFrame": int(round(cursor * FPS)),
            "durationInFrames": int(round(d * FPS)),
        })
        wavs.append(pad)
        cursor += d
        print(f"[{i+1:02d}/{len(SCENES)}] {sc['id']}: {d:.2f}s", flush=True)

    ct = WORK / "concat.txt"
    ct.write_text("".join(f"file '{p}'\n" for p in wavs))
    vw = WORK / "voice_all.wav"
    subprocess.check_call(["ffmpeg", "-y", "-v", "error", "-f", "concat", "-safe", "0", "-i", str(ct), "-c", "copy", str(vw)])

    total_dur = cursor + 0.3
    out_wav = PUBLIC_DIR / AUDIO_NAME
    build_master_mix(
        duration=total_dur,
        out_wav=str(out_wav),
        bgm_style="bento_warm",
        bgm_gain=0.14,
        events=events,
        voice_path=str(vw),
        voice_offset=0.15,
    )

    props = {
        "fps": FPS,
        "width": 1080,
        "height": 1920,
        "totalFrames": int(round(total_dur * FPS)),
        "totalSec": round(total_dur, 2),
        "audioFile": AUDIO_NAME,
        "ttsEngine": chosen_engine,
        "beats": out_beats,
    }
    PROPS_OUT.write_text(json.dumps(props, ensure_ascii=False, indent=2), encoding="utf-8")
    print(f"OK baby_kick_night -> {out_wav} ({total_dur:.2f}s, {len(out_beats)} beats, {chosen_engine})")


if __name__ == "__main__":
    main()
