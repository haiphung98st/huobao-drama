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
    if voice.startswith("omnivoice:"):
        import sys as _sys
        _sys.path.insert(0, "/Users/macbook/FilmMaker/huobao-drama/scripts")
        from omnivoice_synth import synth_omnivoice
        return synth_omnivoice(text, voice, out_mp3)
    if voice == "macos:Linh":
        aiff = out_mp3.with_suffix(".aiff")
        spoken = text.replace(":", ",").replace("—", ",").replace(";", ",").strip()
        subprocess.check_call(["say", "-v", "Linh", "-r", "190", "-o", str(aiff), spoken])
        subprocess.check_call(["ffmpeg", "-y", "-v", "error", "-i", str(aiff), "-codec:a", "libmp3lame", "-q:a", "2", str(out_mp3)])
        aiff.unlink(missing_ok=True)
        return "macos_say:Linh"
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

    # Parse cast list (1 to 6 characters). Prefer --characters, fall back to --char-left/--char-right.
    cast_ids: list[str] = []
    if args.characters:
        cast_ids = [c.strip() for c in args.characters.split(",") if c.strip()]
    if not cast_ids:
        left = (args.char_left or "clerk").strip()
        right = (args.char_right or "grandma_modern").strip()
        cast_ids = [left, right] if right and right != "" else [left]
    cast_ids = cast_ids[:6]
    n_cast = len(cast_ids)

    raw_lines = [ln.strip() for ln in re.split(r"[\n]+", args.script.strip()) if ln.strip()]
    beats_raw: list[tuple[int, str, str]] = []
    label_to_slot: dict[str, int] = {}
    letters = "ABCDEF"
    for ln in raw_lines:
        m = re.match(r"^([^:]{1,24})\s*[:\-]\s*(.+)$", ln)
        slot = 0
        spk_label = ""
        body = ln
        if m:
            raw_lbl = m.group(1).strip()
            key = raw_lbl.lower()
            spk_label = raw_lbl.upper()
            if len(key) == 1 and key.upper() in letters:
                slot = letters.index(key.upper()) % n_cast
            elif key in label_to_slot:
                slot = label_to_slot[key]
            elif n_cast >= 2 and any(k in key for k in ("bà", "vua", "sếp", "ông")):
                slot = 1
                label_to_slot[key] = slot
            else:
                slot = len(label_to_slot) % n_cast
                label_to_slot[key] = slot
            body = m.group(2).strip()
        for sent in re.split(r"(?<=[.!?])\s+", body):
            sent = sent.strip()
            if sent:
                beats_raw.append((slot, spk_label, sent))
    if not beats_raw:
        raise ValueError("Script is empty")

    # Limit to 8 beats so 8GB RAM Mac renders swiftly
    beats_raw = beats_raw[:8]

    wavs: list[Path] = []
    timeline: list[dict] = []
    cursor = 0.0
    voice = args.voice or "vi-VN-HoaiMyNeural"
    for i, (slot, spk_label, txt) in enumerate(beats_raw):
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
            "speaker": letters[slot % len(letters)],
            "slot": slot,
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

    film_json = {
        "w": W,
        "h": H,
        "fps": FPS,
        "duration": total_dur,
        "cast": sorted(set(cast_ids)),
        "images": {},
    }
    (film_dir / "film.json").write_text(json.dumps(film_json, ensure_ascii=False, indent=2), encoding="utf-8")

    # Dynamic stage layout for 1..6 characters (smart scale & spacing for 9:16 and 16:9)
    g = 1480 if vertical else 880
    cam_cx = 540 if vertical else 960
    cam_cy = 1040 if vertical else 560
    sun_x = 780 if vertical else 1420
    sun_y = 660 if vertical else 430
    lbl_x = 70 if vertical else 110
    lbl_y = 260 if vertical else 110
    lbl_size = 54 if vertical else 62

    if vertical:
        scale_map = {1: 1.18, 2: 1.05, 3: 0.86, 4: 0.74, 5: 0.66, 6: 0.60}
        margin_x = 195 if n_cast <= 2 else (190 if n_cast == 3 else 155)
    else:
        scale_map = {1: 1.08, 2: 0.92, 3: 0.88, 4: 0.82, 5: 0.76, 6: 0.72}
        margin_x = 320 if n_cast <= 2 else (260 if n_cast == 3 else 200)
    k = scale_map.get(n_cast, 0.72)

    slots_cfg = []
    for i, cid in enumerate(cast_ids):
        if n_cast == 1:
            tx = cam_cx
            fl = 0
            view = "34"
            gy_off = 0
        else:
            tx = round(margin_x + (W - 2 * margin_x) * (i / (n_cast - 1)))
            fl = 0 if i < (n_cast / 2.0) else 1
            view = "side" if n_cast <= 3 else "34"
            # Subtle depth stagger for 4..6 characters so every face reads cleanly
            gy_off = (i % 2) * (18 if vertical else 14) if n_cast >= 4 else 0
        slots_cfg.append({
            "id": cid,
            "x": tx,
            "fl": fl,
            "view": view,
            "g": g + gy_off,
            "pan": round(-0.6 + 1.2 * (i / max(1, n_cast - 1)), 2) if n_cast > 1 else 0,
            "walkIn": (i == 0),
        })

    slots_js = json.dumps(slots_cfg, ensure_ascii=False)
    tl_js = json.dumps(timeline, ensure_ascii=False)
    tag_colors = json.dumps(["#ff9a62", "#7fe0b8", "#7dd3fc", "#fde047", "#f9a8d4", "#c4b5fd"])

    # Build safe film.js using ONLY CC0 SFX folders (never riser/tension so no PlayOnLoop credit needed)
    film_js = f"""// Generated by Huobao Drama adapter for Cartoon Cast Studio (free edition CCS-FREE-1)
const LTX={theme['ltx']};
const TOWN={theme['town']};
const TL={tl_js};
const SLOTS={slots_js};
const TAG_COLS={tag_colors};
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
  const walkDur=Math.min(1.6, DUR_*0.42);
  const walkShift={180 if vertical else 240};
  const walk=KF(t,[[0,-walkShift],[walkDur,0,lin],[walkDur+0.25,10,eo]]);
  const cam={{
    x: KF(t,[[0,{cam_cx - 32}],[DUR_,{cam_cx + 36},lin]]),
    y: {cam_cy},
    z: KF(t,[[0,1.0],[Math.min(2.2,DUR_*0.5),1.05],[DUR_,1.12]])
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

  const lip = (Math.sin(t*18) > 0.15) ? 'talk' : 'smile';
  // Draw non-speaking characters first so active speaker sits crisply in front
  const order = SLOTS.map((s, idx) => ({{s, idx}})).sort((a, b_) => (a.idx === B.slot ? 1 : 0) - (b_.idx === B.slot ? 1 : 0));
  for(const {{s, idx}} of order){{
    const talking = (idx === B.slot);
    let actor;
    if(s.walkIn && t <= walkDur + 0.3){{
      actor = goer({{c:s.id, x:s.x + walk, g:s.g, k, d:walk + walkShift, S:112, am:1-P0(t,walkDur,walkDur+0.25)}});
    }} else {{
      actor = stand({{c:s.id, x:s.walkIn ? s.x + 10 : s.x, g:s.g, k, v:s.view, fl:s.fl, t:t + idx*0.7}});
      actor.head = [0, 4*Math.sin(t*2.8 + idx)];
    }}
    actor.face = talking ? (B.face === 'talk' ? lip : B.face) : (t > walkDur ? 'smile' : (idx === 1 ? 'shock' : 'smile'));
    actor.ht = talking ? 0.05*Math.sin(t*6 + idx) : 0;
    if(talking && (!s.walkIn || t > walkDur + 0.12)){{
      const hi = s.walkIn ? eo(P0(t,walkDur+0.1,walkDur+0.38)) : 1;
      actor.hands[1] = ARM([lerp(18, 96, hi) + 14*Math.sin(t*6.5 + idx)*hi, lerp(14, 26, hi)]);
      actor.armTop = 1;
    }}
    man(actor, k, s.g, LTX);
  }}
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
        const col = TAG_COLS[item.slot % TAG_COLS.length];
        txt(b, tag, bx + 32, cy, tagFont, col, {{ls: 1.5}});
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
for(const item of TL.slice(1)) CUE(item.start, 'chime', 0.45, SLOTS[item.slot % SLOTS.length].pan);
BED(0, DUR_, '{theme['bed']}');
"""
    (film_dir / "film.js").write_text(film_js, encoding="utf-8")
    print(f"[ccs] READY film_dir={film_dir} duration={total_dur:.2f}s beats={len(timeline)} cast={n_cast}", flush=True)


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--film-dir", required=True)
    ap.add_argument("--title", default="Cartoon Cast Studio")
    ap.add_argument("--script", required=True)
    ap.add_argument("--characters", default="")
    ap.add_argument("--char-left", default="clerk")
    ap.add_argument("--char-right", default="grandma_modern")
    ap.add_argument("--orientation", default="9:16")
    ap.add_argument("--theme", default="sunset")
    ap.add_argument("--voice", default="vi-VN-HoaiMyNeural")
    args = ap.parse_args()
    asyncio.run(build(args))


if __name__ == "__main__":
    main()
