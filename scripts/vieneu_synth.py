#!/usr/bin/env python3
"""Shared local VieNeu-TTS (ONNX Runtime, 0 cost, offline) synthesis helper.
Runs inside /Users/macbook/FilmMaker/vieneu-local/.venv to avoid dependency conflicts
with the main .venv-tts environment. Supports all 25 native Vietnamese preset voices
via `vieneu:<PresetName>` (e.g. `vieneu:Trúc Ly`, `vieneu:Adam bựa`).
"""
from __future__ import annotations

import json
import os
import subprocess
import tempfile
from pathlib import Path

VIENEU_PY = Path(os.environ.get("VIENEU_PYTHON", "/Users/macbook/FilmMaker/vieneu-local/.venv/bin/python"))

VIENEU_ALIASES: dict[str, str] = {
    "vieneu:truc_ly": "Trúc Ly",
    "vieneu:ngoc_huyen": "Ngọc Huyền",
    "vieneu:my_duyen": "Mỹ Duyên",
    "vieneu:adam_bua": "Adam bựa",
}


def is_vieneu_voice(voice: str) -> bool:
    return voice.startswith("vieneu:")


def resolve_preset_name(voice: str) -> str:
    if voice in VIENEU_ALIASES:
        return VIENEU_ALIASES[voice]
    return voice.split(":", 1)[1].strip() or "Trúc Ly"


def vieneu_available() -> bool:
    return VIENEU_PY.exists()


def synth_vieneu(text: str, voice: str, out_mp3: Path) -> str:
    """Synthesize Vietnamese text with VieNeu-TTS ONNX and write MP3 to out_mp3."""
    if not vieneu_available():
        raise RuntimeError(f"VieNeu-TTS venv not found at {VIENEU_PY}")
    preset = resolve_preset_name(voice)
    out_mp3 = Path(out_mp3)
    out_mp3.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory() as td:
        wav_path = Path(td) / "out.wav"
        code = (
            "import json, sys; from vieneu import Vieneu; "
            "p = json.loads(sys.argv[1]); "
            "tts = Vieneu(); "
            "v = tts.get_preset_voice(p['preset']) if hasattr(tts, 'get_preset_voice') else p['preset']; "
            "audio = tts.infer(p['text'], voice=v); "
            "tts.save(audio, p['wav'])"
        )
        payload = json.dumps({"text": text, "preset": preset, "wav": str(wav_path)}, ensure_ascii=False)
        subprocess.check_call([str(VIENEU_PY), "-c", code, payload])
        subprocess.check_call([
            "ffmpeg", "-y", "-v", "error", "-i", str(wav_path),
            "-codec:a", "libmp3lame", "-q:a", "2", str(out_mp3),
        ])
    return f"vieneu:{preset}"
