#!/usr/bin/env python3
"""Helper for Huobao Drama:
1) synthesize Vietnamese/multilingual neural voiceover via edge-tts
2) render crisp 1080x1920 transparent PNG caption overlays using Be Vietnam Pro
"""
import argparse
import asyncio
import json
import sys
import textwrap
from pathlib import Path


async def synthesize(text: str, out_path: str, voice: str, rate: str, pitch: str) -> None:
    import edge_tts

    Path(out_path).parent.mkdir(parents=True, exist_ok=True)
    # Try requested prosody first, then fall back to default prosody (+0%/+0Hz)
    # because Microsoft Edge TTS intermittently drops custom pitch/rate on vi-VN voices.
    attempts = [
        (voice, rate, pitch),
        (voice, "+0%", "+0Hz"),
        (voice, "+0%", "+0Hz"),
    ]
    last_err = None
    for idx, (v, r, p) in enumerate(attempts):
        try:
            communicate = edge_tts.Communicate(text=text, voice=v, rate=r, pitch=p)
            await communicate.save(out_path)
            if Path(out_path).exists() and Path(out_path).stat().st_size > 256:
                return
        except Exception as e:
            last_err = e
            await asyncio.sleep(0.8 * (idx + 1))

    # Final offline fallback on macOS using built-in Vietnamese voice "Linh"
    import shutil
    import subprocess
    if shutil.which("say") and shutil.which("ffmpeg"):
        tmp_aiff = str(Path(out_path).with_suffix(".aiff"))
        res = subprocess.run(["say", "-v", "Linh", "-o", tmp_aiff, text], capture_output=True)
        if res.returncode == 0 and Path(tmp_aiff).exists():
            subprocess.run(["ffmpeg", "-i", tmp_aiff, "-c:a", "libmp3lame", "-b:a", "128k", "-y", out_path], capture_output=True)
            Path(tmp_aiff).unlink(missing_ok=True)
            if Path(out_path).exists() and Path(out_path).stat().st_size > 256:
                return
    raise last_err or RuntimeError("edge-tts failed with no audio")


def wrap_lines(draw, text: str, font, max_width: int) -> list:
    words = text.strip().split()
    if not words:
        return []
    lines = []
    cur = words[0]
    for w in words[1:]:
        cand = cur + " " + w
        bbox = draw.textbbox((0, 0), cand, font=font)
        if bbox[2] - bbox[0] <= max_width:
            cur = cand
        else:
            lines.append(cur)
            cur = w
    lines.append(cur)
    return lines


def render_caption_png(
    text: str,
    out_path: str,
    font_path: str,
    width: int = 1080,
    height: int = 1920,
    speaker: str = "",
    hook_top: str = "",
    hook_main: str = "",
) -> None:
    from PIL import Image, ImageDraw, ImageFont

    img = Image.new("RGBA", (width, height), (0, 0, 0, 0))
    draw = ImageDraw.Draw(img)

    # Optional 2-tier TikTok Hook header (for Shot #1)
    if hook_top or hook_main:
        # Subtle dark top gradient for crisp readability (top 32% of frame)
        grad_h = int(height * 0.34)
        for y in range(grad_h):
            alpha = int(205 * (1.0 - (y / grad_h) ** 1.4))
            draw.line([(0, y), (width, y)], fill=(38, 24, 18, alpha))

        font_top = ImageFont.truetype(font_path, 48)
        font_main = ImageFont.truetype(font_path, 68)

        y_cur = 96
        if hook_top:
            for line in wrap_lines(draw, hook_top, font_top, width - 96):
                bbox = draw.textbbox((0, 0), line, font=font_top, stroke_width=8)
                tw = bbox[2] - bbox[0]
                th = bbox[3] - bbox[1]
                draw.text(
                    ((width - tw) // 2, y_cur),
                    line,
                    font=font_top,
                    fill=(255, 255, 255, 255),
                    stroke_width=8,
                    stroke_fill=(74, 50, 40, 255),
                )
                y_cur += th + 14
            y_cur += 10
        if hook_main:
            for line in wrap_lines(draw, hook_main.upper(), font_main, width - 80):
                bbox = draw.textbbox((0, 0), line, font=font_main, stroke_width=12)
                tw = bbox[2] - bbox[0]
                th = bbox[3] - bbox[1]
                draw.text(
                    ((width - tw) // 2, y_cur),
                    line,
                    font=font_main,
                    fill=(255, 209, 71, 255),
                    stroke_width=12,
                    stroke_fill=(140, 36, 22, 255),
                )
                y_cur += th + 16

    # Bottom TikTok safe-zone caption block (above bottom buttons/cart bar)
    clean_text = text.strip()
    if clean_text:
        cap_font = ImageFont.truetype(font_path, 48)
        lines = wrap_lines(draw, clean_text, cap_font, width - 140)
        # Keep caption compact if very long (shrink font slightly)
        if len(lines) > 3:
            cap_font = ImageFont.truetype(font_path, 40)
            lines = wrap_lines(draw, clean_text, cap_font, width - 120)

        line_metrics = []
        total_h = 0
        max_w = 0
        for line in lines:
            bbox = draw.textbbox((0, 0), line, font=cap_font, stroke_width=5)
            lw = bbox[2] - bbox[0]
            lh = bbox[3] - bbox[1]
            line_metrics.append((line, lw, lh))
            max_w = max(max_w, lw)
            total_h += lh + 14
        total_h -= 14

        pad_x, pad_y = 36, 24
        box_w = min(width - 72, max_w + pad_x * 2)
        box_h = total_h + pad_y * 2
        if speaker:
            box_h += 42
        box_x = (width - box_w) // 2
        # Place comfortably inside TikTok 9:16 safe zone (~72–85% down)
        box_y = int(height * 0.80) - box_h // 2

        draw.rounded_rectangle(
            [box_x, box_y, box_x + box_w, box_y + box_h],
            radius=28,
            fill=(74, 50, 40, 212),
            outline=(244, 140, 55, 235),
            width=4,
        )

        y_text = box_y + pad_y
        if speaker:
            sp_font = ImageFont.truetype(font_path, 30)
            sp_label = speaker.upper()
            sb = draw.textbbox((0, 0), sp_label, font=sp_font)
            sw = sb[2] - sb[0]
            draw.text(
                ((width - sw) // 2, y_text - 6),
                sp_label,
                font=sp_font,
                fill=(255, 209, 71, 255),
            )
            y_text += 42

        for line, lw, lh in line_metrics:
            draw.text(
                ((width - lw) // 2, y_text),
                line,
                font=cap_font,
                fill=(255, 252, 244, 255),
                stroke_width=5,
                stroke_fill=(52, 34, 26, 255),
            )
            y_text += lh + 14

    Path(out_path).parent.mkdir(parents=True, exist_ok=True)
    img.save(out_path, "PNG")


def main() -> None:
    parser = argparse.ArgumentParser()
    sub = parser.add_subparsers(dest="cmd", required=True)

    p_tts = sub.add_parser("tts")
    p_tts.add_argument("--text", required=True)
    p_tts.add_argument("--out", required=True)
    p_tts.add_argument("--voice", default="vi-VN-HoaiMyNeural")
    p_tts.add_argument("--rate", default="+0%")
    p_tts.add_argument("--pitch", default="+0Hz")

    p_cap = sub.add_parser("caption")
    p_cap.add_argument("--text", required=True)
    p_cap.add_argument("--out", required=True)
    p_cap.add_argument("--font", required=True)
    p_cap.add_argument("--width", type=int, default=1080)
    p_cap.add_argument("--height", type=int, default=1920)
    p_cap.add_argument("--speaker", default="")
    p_cap.add_argument("--hook-top", default="")
    p_cap.add_argument("--hook-main", default="")

    args = parser.parse_args()
    if args.cmd == "tts":
        asyncio.run(synthesize(args.text, args.out, args.voice, args.rate, args.pitch))
        print(json.dumps({"ok": True, "out": args.out}))
    elif args.cmd == "caption":
        render_caption_png(
            args.text,
            args.out,
            args.font,
            args.width,
            args.height,
            args.speaker,
            args.hook_top,
            args.hook_main,
        )
        print(json.dumps({"ok": True, "out": args.out}))


if __name__ == "__main__":
    main()
