#!/usr/bin/env python3
"""Builds a ready-to-render Cartoon Cast Studio film folder (film.json, film.js, voice.wav)
using real Vietnamese Edge TTS + CC0 SFX cues + painted 2D world + jointed characters.

Leaves /Users/macbook/FilmMaker/cartoon-cast-studio completely unmodified (respecting CCS-FREE-1).
"""
import argparse
import asyncio
import json
import math
import re
import subprocess
from pathlib import Path

VALID_FACES = ("smile", "talk", "mad", "shock", "panic", "dead")

THEMES = {
    "sunset": {
        "sky": [[0, "#6a4a9a"], [0.55, "#f08a78"], [1, "#ffd6a0"]],
        "ltx": "{L:[.7,-.55],warm:'255,214,150',amb:'#5a3a7a',am:.72,wm:.5,rim:5,sh:[-1.1,.32,.5,7],shc:'#2a1c4a'}",
        "town": "{shd:'#5a3a6e',mid:'#b06a72',lit:'#ffc890',rf:['#4a2848','#8a3f50','#e08a62'],win:['#fff0b8','#ffb45a'],glow:'rgba(255,190,90,.35)',hz:'#e8a08a',fog:'99'}",
        "sun_color": "#fff2c8",
        "sun_halo": "255,220,150",
        "mist": "#ffcfa8",
        "ground": [[0, "#d8b070"], [0.25, "#8a8a58"], [1, "#22403e"]],
        "vg": "#2a1440",
        "bed": "amb_birds_morning",
    },
    "morning": {
        "sky": [[0, "#4f8ec9"], [0.58, "#9cd0f2"], [1, "#fff1cf"]],
        "ltx": "{L:[-.6,-.6],warm:'255,238,195',amb:'#4a6d8c',am:.55,wm:.45,rim:5,sh:[1.0,.32,.42,7],shc:'#223a4f'}",
        "town": "{shd:'#4f6d8a',mid:'#8da7bd',lit:'#fff0cf',rf:['#3d5266','#6d8499','#c9a47f'],win:['#fff9dc','#ffd58a'],glow:'rgba(255,225,150,.3)',hz:'#cfe4f5',fog:'99'}",
        "sun_color": "#fffbe0",
        "sun_halo": "255,240,180",
        "mist": "#e6f2ff",
        "ground": [[0, "#cde08c"], [0.3, "#6d9d62"], [1, "#234a3a"]],
        "vg": "#1c334a",
        "bed": "amb_birds_morning",
    },
    "night": {
        "sky": [[0, "#0b1433"], [0.58, "#22305c"], [1, "#445282"]],
        "ltx": "{L:[.65,-.65],warm:'210,225,255',amb:'#1a2240',am:.82,wm:.42,rim:5,sh:[-1.0,.32,.55,7],shc:'#0d1226'}",
        "town": "{shd:'#1a2240',mid:'#334168',lit:'#7e94c2',rf:['#12172c','#273252','#4f628c'],win:['#ffe899','#ffae42'],glow:'rgba(255,210,110,.38)',hz:'#2f3d68',fog:'99'}",
        "sun_color": "#f4f7ff",
        "sun_halo": "180,210,255",
        "mist": "#33436e",
        "ground": [[0, "#3a4d66"], [0.28, "#233245"], [1, "#121a28"]],
        "vg": "#0a1026",
        "bed": "amb_city",
    },
}


def probe_duration(path: Path) -> float:
    out = subprocess.check_output([
        "ffprobe", "-v", "error", "-show_entries", "format=duration",
        "-of", "default=noprint_wrappers=1:nokey=1", str(path),
    ]).decode().strip()
    return float(out)


async def synth_line(text: str, voice: str, out_mp3: Path) -> str:
    import edge_tts

    spoken = text.replace(":", ",").replace("—", ",").replace(";", ",").strip()
    plain = re.sub(r"[!?.,]+", " ", spoken)
    plain = re.sub(r"\s+", " ", plain).strip()
    last_err = None
    for idx, (txt, rate) in enumerate([(spoken, "+8%"), (plain, "+0%")]):
        try:
            out_mp3.unlink(missing_ok=True)
            comm = edge_tts.Communicate(text=txt, voice=voice, rate=rate)
            await asyncio.wait_for(comm.save(str(out_mp3)), timeout=15.0)
            if out_mp3.exists() and out_mp3.stat().st_size > 800:
                return f"edge_tts:{voice}"
        except Exception as exc:
            last_err = repr(exc)
            await asyncio.sleep(0.5 * (idx + 1))

    # Offline fallback: macOS built-in Vietnamese voice ("Linh") when Edge TTS throttles/closes
    aiff = out_mp3.with_suffix(".aiff")
    try:
        aiff.unlink(missing_ok=True)
        out_mp3.unlink(missing_ok=True)
        subprocess.check_call(
            ["say", "-v", "Linh", "-r", "185", "-o", str(aiff), spoken],
            stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
        )
        subprocess.check_call(
            ["ffmpeg", "-y", "-i", str(aiff), "-codec:a", "libmp3lame", "-q:a", "2", str(out_mp3)],
            stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
        )
        aiff.unlink(missing_ok=True)
        if out_mp3.exists() and out_mp3.stat().st_size > 800:
            print(f"[ccs] Edge TTS unavailable ({last_err}); used offline macOS Linh fallback", flush=True)
            return "macos_say:Linh"
    except Exception as fb_exc:
        last_err = f"{last_err}; fallback failed: {fb_exc!r}"

    raise RuntimeError(f"TTS failed for '{text[:40]}...': {last_err}")


def js_str(s: str) -> str:
    return json.dumps(s, ensure_ascii=False)


def split_label(text: str) -> tuple[str, str]:
    words = re.sub(r"\s+", " ", text.strip()).split(" ")
    if len(words) <= 4:
        return (text.strip(), "")
    return (" ".join(words[:4]), " ".join(words[4:9]))


def pick_face(text: str, is_first: bool, is_last: bool) -> str:
    low = text.lower()
    if any(k in low for k in ("bực", "tức", "sai", "đừng", "không được")):
        return "mad"
    if any(k in low for k in ("sốc", "bất ngờ", "!", "ủa", "thật á", "sao lại")):
        return "shock"
    if any(k in low for k in ("lo", "sợ", "hỏng", "nguy", "khó")):
        return "panic"
    if is_last:
        return "smile"
    if is_first:
        return "shock"
    return "talk"


async def build(args: argparse.Namespace) -> None:
    film_dir = Path(args.film_dir)
    film_dir.mkdir(parents=True, exist_ok=True)
    tmp_dir = film_dir / "_tts"
    tmp_dir.mkdir(exist_ok=True)

    raw_lines = [ln.strip() for ln in re.split(r"[\n]+", args.script.strip()) if ln.strip()]
    beats_raw: list[tuple[str, str, str]] = []
    for ln in raw_lines:
        m = re.match(r"^([^:]{1,24})\s*[:\-]\s*(.+)$", ln)
        speaker = "A"
        spk_label = ""
        body = ln
        if m:
            raw_lbl = m.group(1).strip()
            lbl = raw_lbl.lower()
            if any(k in lbl for k in ("bà", "vua", "b", "sếp", "ông")):
                speaker = "B"
            spk_label = raw_lbl.upper()
            body = m.group(2).strip()
        for sent in re.split(r"(?<=[.!?])\s+", body):
            sent = sent.strip()
            if sent:
                beats_raw.append((speaker, spk_label, sent))
    if not beats_raw:
        raise ValueError("Script is empty")

    # Limit to 8 beats so 8GB RAM Mac renders swiftly
    beats_raw = beats_raw[:8]

    wavs: list[Path] = []
    timeline: list[dict] = []
    cursor = 0.0
    voice = args.voice or "vi-VN-HoaiMyNeural"
    for i, (spk, spk_label, txt) in enumerate(beats_raw):
        mp3 = tmp_dir / f"b{i:02d}.mp3"
        wav = tmp_dir / f"b{i:02d}.wav"
        print(f"[ccs] TTS {i+1}/{len(beats_raw)}: {txt[:48]}", flush=True)
        await synth_line(txt, voice, mp3)
        subprocess.check_call([
            "ffmpeg", "-y", "-i", str(mp3),
            "-af", "silenceremove=start_periods=1:start_threshold=-45dB,areverse,silenceremove=start_periods=1:start_threshold=-45dB,areverse,highpass=f=85,equalizer=f=3200:t=q:w=1.2:g=2,apad=pad_dur=0.18",
            "-ar", "48000", "-ac", "2", "-c:a", "pcm_s16le", str(wav),
        ], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        dur = max(1.6, probe_duration(wav))
        timeline.append({
            "speaker": spk,
            "label": spk_label,
            "text": txt,
            "start": round(cursor, 3),
            "end": round(cursor + dur, 3),
            "face": pick_face(txt, i == 0, i == len(beats_raw) - 1),
        })
        wavs.append(wav)
        cursor += dur

    total_dur = round(cursor, 3)
    # Concatenate voice.wav
    c_args = ["ffmpeg", "-y"]
    cin = []
    for i, w in enumerate(wavs):
        c_args += ["-i", str(w)]
        cin.append(f"[{i}:a]")
    voice_wav = film_dir / "voice.wav"
    c_args += [
        "-filter_complex", f"{''.join(cin)}concat=n={len(wavs)}:v=0:a=1[out]",
        "-map", "[out]", "-ar", "48000", "-ac", "2", "-c:a", "pcm_s16le", str(voice_wav),
    ]
    subprocess.check_call(c_args, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)

    vertical = args.orientation != "16:9"
    W, H = (1080, 1920) if vertical else (1920, 1080)
    FPS = 24
    theme = THEMES.get(args.theme, THEMES["sunset"])
    char_l = args.char_left or "clerk"
    char_r = args.char_right or "grandma_modern"

    film_json = {
        "w": W,
        "h": H,
        "fps": FPS,
        "duration": total_dur,
        "cast": sorted({char_l, char_r}),
        "images": {},
    }
    (film_dir / "film.json").write_text(json.dumps(film_json, ensure_ascii=False, indent=2), encoding="utf-8")

    # Coordinate setup tuned cleanly for both 9:16 vertical and 16:9 horizontal
    g = 1480 if vertical else 880
    k = 1.05 if vertical else 0.9
    cam_cx = 540 if vertical else 960
    cam_cy = 1040 if vertical else 560
    x_l_start = 180 if vertical else 360
    x_l_end = 360 if vertical else 720
    x_r = 760 if vertical else 1280
    sun_x = 780 if vertical else 1420
    sun_y = 660 if vertical else 430
    lbl_x = 70 if vertical else 110
    lbl_y = 260 if vertical else 110
    lbl_size = 54 if vertical else 62

    tl_js = json.dumps(timeline, ensure_ascii=False)
    # Build safe film.js using ONLY CC0 SFX folders (never riser/tension so no PlayOnLoop credit needed)
    film_js = f"""// Generated by Huobao Drama adapter for Cartoon Cast Studio (free edition CCS-FREE-1)
const LTX={theme['ltx']};
const TOWN={theme['town']};
const TL={tl_js};
const CHAR_L={js_str(char_l)};
const CHAR_R={js_str(char_r)};
const TITLE={js_str(args.title)};
const VERT={1 if vertical else 0};
const DUR_={total_dur};

function activeBeat(t){{
  for(const x of TL) if(t>=x.start && t<x.end) return x;
  return TL[TL.length-1];
}}

SCN.push({{a:0,z:DUR_,draw(t){{
  const g={g}, k={k};
  const B=activeBeat(t);
  const walkDur=Math.min(1.8, DUR_*0.45);
  const walk=KF(t,[[0,0],[walkDur,{x_l_end - x_l_start},lin],[walkDur+0.25,{x_l_end - x_l_start + 16},eo]]);
  const cam={{
    x: KF(t,[[0,{cam_cx - 40}],[DUR_,{cam_cx + 45},lin]]),
    y: {cam_cy},
    z: KF(t,[[0,1.0],[Math.min(2.2,DUR_*0.5),1.06],[DUR_,1.14]])
  }};
  // Sky
  b.fillStyle=LG(b,0,0,0,{H}, {json.dumps(theme['sky'])}); BIG(b);
  // Sun / moon layer
  sv(); LYR(cam,.08);
  halo({sun_x},{sun_y},620,'{theme['sun_halo']}',.8);
  b.fillStyle='{theme['sun_color']}'; b.fill(ell({sun_x},{sun_y},92,92));
  rs();
  // Town parallax layer
  sv(); LYR(cam,.3);
  SET.city('town',TOWN,{{sd:3}});
  SET.row('town',-300,3,{g - 30},.85);
  SET.mist(-600,3200,{g - 50},120,'{theme['mist']}',.78);
  rs();
  // World layer
  sv(); VIEW(cam.x,cam.y,cam.z);
  solid(poly([[-900,g-60],[2900,g-60],[2900,{H + 500}],[-900,{H + 500}]]),
    LG(b,0,g-60,0,g+420,{json.dumps(theme['ground'])}));
  GRASS.row(['m0','m1','m2'],-400,2500,g-34,.72,t);

  const talkingA = B.speaker === 'A';
  const talkingB = B.speaker === 'B';
  const lip = (Math.sin(t*18) > 0.15) ? 'talk' : 'smile';

  const P = goer({{c:CHAR_L, x:{x_l_start}+walk, g, k, d:walk, S:112, am:1-P0(t,walkDur,walkDur+0.25)}});
  P.face = talkingA ? (B.face === 'talk' ? lip : B.face) : 'smile';
  if(t > walkDur + 0.15 && talkingA){{
    const hi = eo(P0(t,walkDur+0.1,walkDur+0.4));
    P.hands[1] = ARM([lerp(18, 108, hi) + 12*Math.sin(t*7)*hi, lerp(14, 24, hi)]);
    P.armTop = 1;
  }}

  const Q = stand({{c:CHAR_R, x:{x_r}, g, k, v:'side', fl:1, t}});
  Q.face = talkingB ? (B.face === 'talk' ? lip : B.face) : (t > walkDur ? 'smile' : 'shock');
  Q.head = [0, 5*Math.sin(t*3)];
  Q.ht = talkingB ? 0.05*Math.sin(t*6) : 0;
  if(talkingB){{
    Q.hands[1] = ARM([92 + 16*Math.sin(t*6), 24]);
    Q.armTop = 1;
  }}

  man(Q, k, g, LTX);
  man(P, k, g, LTX);
  GRASS.row(['n0','n1','n2'],-400,2500,g+210,1.3,t);
  rs();
  vg(.32,'{theme['vg']}');

  HUD(()=>{{
    for(const item of TL){{
      const u = TXT.vis(t, item.start, item.end, 0.25);
      if(u <= 0) continue;
      const capFont = FB({lbl_size - 6}, 800);
      const tagFont = FB(26, 800);
      const maxBoxW = Math.max(360, (VERT ? SAFE.x1 - SAFE.x0 : W - 260) - 40);
      const maxTxtW = maxBoxW - 64;
      const words = item.text.trim().split(/\\s+/);
      const lines = [];
      let cur = '';
      for(const wd of words){{
        const cand = cur ? cur + ' ' + wd : wd;
        if(cur && TXT.w(capFont, cand) > maxTxtW){{ lines.push(cur); cur = wd; }}
        else cur = cand;
      }}
      if(cur) lines.push(cur);
      const tag = item.label || TITLE;
      const lineH = Math.round({lbl_size - 6} * 1.28);
      const innerW = Math.max(tag ? TXT.w(tagFont, tag) * 1.04 : 0, ...lines.map(ln => TXT.w(capFont, ln)));
      const boxW = Math.min(maxBoxW, Math.max(240, innerW + 64));
      const boxH = 44 + (tag ? 34 : 0) + lines.length * lineH;
      const bx = {lbl_x};
      const by = {lbl_y} + 14 * (1 - u);
      TXT.glass(bx, by, boxW, boxH, 22, u);
      b.save();
      b.globalAlpha = u;
      let cy = by + 40;
      if(tag){{
        txt(b, tag, bx + 32, cy, tagFont, item.speaker === 'B' ? '#7fe0b8' : '#ff9a62', {{ls: 1.5}});
        cy += 42;
      }}else{{
        cy += 10;
      }}
      for(const ln of lines){{
        txt(b, ln, bx + 32, cy + Math.round({lbl_size - 6} * 0.2), capFont, '#fff6e0');
        cy += lineH;
      }}
      b.restore();
    }}
  }});
}}}});

// Real Freesound CC0 SFX cues placed safely
for(let i=0; i<Math.min(7, Math.floor(DUR_/0.3)); i++) CUE(0.12 + i*0.26, 'step_grass', 0.65, -0.35 + i*0.05);
CUE(0.05, 'pop_small', 0.6, 0);
for(const item of TL.slice(1)) CUE(item.start, 'chime', 0.45, item.speaker==='A' ? -0.25 : 0.25);
BED(0, DUR_, '{theme['bed']}');
"""
    (film_dir / "film.js").write_text(film_js, encoding="utf-8")
    print(f"[ccs] READY film_dir={film_dir} duration={total_dur:.2f}s beats={len(timeline)}", flush=True)


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--film-dir", required=True)
    ap.add_argument("--title", default="Cartoon Cast Studio")
    ap.add_argument("--script", required=True)
    ap.add_argument("--char-left", default="clerk")
    ap.add_argument("--char-right", default="grandma_modern")
    ap.add_argument("--orientation", default="9:16")
    ap.add_argument("--theme", default="sunset")
    ap.add_argument("--voice", default="vi-VN-HoaiMyNeural")
    args = ap.parse_args()
    asyncio.run(build(args))


if __name__ == "__main__":
    main()
