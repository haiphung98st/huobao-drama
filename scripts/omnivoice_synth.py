#!/usr/bin/env python3
"""Shared local OmniVoice-GGUF (Metal/CPU) synthesis helper for all Huobao pipelines.
Zero paid APIs, runs offline from /Users/macbook/FilmMaker/omnivoice-local/.
"""
from __future__ import annotations

import os
import subprocess
import tempfile
from pathlib import Path

OV_ROOT = Path(os.environ.get("OMNIVOICE_DIR", str(Path(__file__).resolve().parent.parent.parent / "omnivoice-local")))
OV_BIN_NAME = "omnivoice-tts.exe" if os.name == "nt" else "omnivoice-tts"
OV_BIN = OV_ROOT / "omnivoice.cpp" / "build" / OV_BIN_NAME
OV_MODEL = OV_ROOT / "models" / "omnivoice-base-Q4_K_M.gguf"
OV_CODEC = OV_ROOT / "models" / "omnivoice-tokenizer-Q4_K_M.gguf"

OMNIVOICE_PRESETS: dict[str, tuple[str, int]] = {
    "omnivoice:mom_warm": ("female, young adult, moderate pitch", 42),
    "omnivoice:girl_high": ("female, young adult, high pitch", 101),
    "omnivoice:mom_low": ("female, middle-aged, low pitch", 202),
    "omnivoice:male_dad": ("male, young adult, moderate pitch", 303),
}


def is_omnivoice_voice(voice: str) -> bool:
    return voice in OMNIVOICE_PRESETS


def omnivoice_available() -> bool:
    return OV_BIN.exists() and OV_MODEL.exists() and OV_CODEC.exists()


def synth_omnivoice(text: str, voice: str, out_mp3: Path, steps: int = 24) -> str:
    """Synthesize Vietnamese text with OmniVoice-GGUF and write MP3 to out_mp3."""
    if not omnivoice_available():
        raise RuntimeError(f"OmniVoice binary/model not found under {OV_ROOT}")
    instruct, seed = OMNIVOICE_PRESETS.get(voice, OMNIVOICE_PRESETS["omnivoice:mom_warm"])
    out_mp3.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.NamedTemporaryFile(suffix=".wav", delete=False) as tf:
        tmp_wav = Path(tf.name)
    try:
        proc = subprocess.run(
            [
                str(OV_BIN),
                "--model", str(OV_MODEL),
                "--codec", str(OV_CODEC),
                "--device", "MTL0",
                "--lang", "vi",
                "--instruct", instruct,
                "--steps", str(steps),
                "--seed", str(seed),
                "-o", str(tmp_wav),
            ],
            input=text.strip() + "\n",
            text=True,
            capture_output=True,
            timeout=180,
        )
        if proc.returncode != 0 or not tmp_wav.exists() or tmp_wav.stat().st_size < 1000:
            raise RuntimeError(f"omnivoice-tts failed (rc={proc.returncode}): {proc.stderr[-300:]}")
        subprocess.check_call([
            "ffmpeg", "-y", "-v", "error", "-i", str(tmp_wav),
            "-ar", "48000", "-ac", "1", "-c:a", "libmp3lame", "-b:a", "128k", str(out_mp3),
        ])
        return voice
    finally:
        tmp_wav.unlink(missing_ok=True)
