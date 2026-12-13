#!/usr/bin/env python3
"""Delos: who speaks when in a film's sound, for subtitle translation (voices.go on the server).

Delos Bridge runs this on your PC with the film's sound (an .ogg file) as the last argument and
reads what it prints:

    {"segments": [{"start": 1.2, "end": 3.4, "speaker": "SPEAKER_00"}, ...],
     "speakers": {"SPEAKER_00": {"gender": "male", "pitch": 118.0}, ...}}

Who speaks when comes from a speaker-diarization model; each voice's gender from how high it is
(its median pitch over all its speech). Two engines:

    pyannote (default)   pip install pyannote.audio librosa
                         needs a Hugging Face token that has accepted the terms of
                         pyannote/speaker-diarization-3.1 and pyannote/segmentation-3.0
    whisperx             pip install whisperx librosa   (uses pyannote for the same thing)

Usage (set on Delos Bridge's page as the "voices program"):

    python delos-voices.py --hf-token hf_xxx
    python delos-voices.py --engine whisperx --hf-token hf_xxx --device cuda

Try it on a file by hand first: python delos-voices.py --hf-token hf_xxx film.ogg
"""

import argparse
import json
import os
import sys


def log(*a):
    print(*a, file=sys.stderr, flush=True)


def load_audio(path):
    """The sound as 16 kHz mono float32 (librosa decodes Ogg/Opus through soundfile / audioread)."""
    import librosa

    y, sr = librosa.load(path, sr=16000, mono=True)
    return y, sr


def diarize_pyannote(path, y, sr, token, device):
    import torch
    from pyannote.audio import Pipeline

    pipe = Pipeline.from_pretrained("pyannote/speaker-diarization-3.1", use_auth_token=token)
    if pipe is None:
        raise SystemExit("couldn't load pyannote/speaker-diarization-3.1 — check the token and that its terms were accepted on Hugging Face")
    if device:
        pipe.to(torch.device(device))
    wave = {"waveform": torch.from_numpy(y).unsqueeze(0), "sample_rate": sr}
    out = pipe(wave)
    ann = getattr(out, "speaker_diarization", out)  # pyannote 4 wraps it
    return [{"start": round(t.start, 3), "end": round(t.end, 3), "speaker": str(s)} for t, _, s in ann.itertracks(yield_label=True)]


def diarize_whisperx(path, y, sr, token, device):
    import whisperx

    try:
        from whisperx.diarize import DiarizationPipeline
    except ImportError:
        DiarizationPipeline = whisperx.DiarizationPipeline
    pipe = DiarizationPipeline(use_auth_token=token, device=device or "cpu")
    df = pipe(y)
    return [{"start": round(float(r["start"]), 3), "end": round(float(r["end"]), 3), "speaker": str(r["speaker"])} for _, r in df.iterrows()]


def genders(y, sr, segments):
    """Each speaker's median pitch over (up to 60 s of) their speech → male / female / unknown."""
    import numpy as np
    import librosa

    by = {}
    for s in segments:
        by.setdefault(s["speaker"], []).append(s)
    out = {}
    for spk, segs in by.items():
        segs = sorted(segs, key=lambda s: s["end"] - s["start"], reverse=True)
        f0s, total = [], 0.0
        for s in segs:
            if total > 60:
                break
            a, b = int(s["start"] * sr), int(s["end"] * sr)
            if b - a < sr // 4:
                continue
            f0, voiced, _ = librosa.pyin(y[a:b], fmin=65, fmax=400, sr=sr, frame_length=1024)
            f = f0[voiced & ~np.isnan(f0)]
            if f.size:
                f0s.append(f)
            total += s["end"] - s["start"]
        if not f0s:
            out[spk] = {"gender": ""}
            continue
        p = float(np.median(np.concatenate(f0s)))
        g = "male" if p < 150 else "female" if p > 170 else ""
        out[spk] = {"gender": g, "pitch": round(p, 1)}
    return out


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--engine", choices=["pyannote", "whisperx"], default="pyannote")
    ap.add_argument("--hf-token", default=os.environ.get("HF_TOKEN", ""), help="Hugging Face token (or HF_TOKEN)")
    ap.add_argument("--device", default="", help="cuda / cpu (default: cuda when there is one)")
    ap.add_argument("audio")
    a = ap.parse_args()
    if not a.device:
        try:
            import torch

            a.device = "cuda" if torch.cuda.is_available() else "cpu"
        except ImportError:
            a.device = "cpu"
    log(f"delos-voices: {a.engine} on {a.device}: {a.audio}")
    y, sr = load_audio(a.audio)
    log(f"delos-voices: {len(y) / sr / 60:.1f} minutes of sound")
    seg = (diarize_whisperx if a.engine == "whisperx" else diarize_pyannote)(a.audio, y, sr, a.hf_token, a.device)
    log(f"delos-voices: {len(seg)} stretches of speech, {len({s['speaker'] for s in seg})} voices")
    json.dump({"segments": seg, "speakers": genders(y, sr, seg)}, sys.stdout)


if __name__ == "__main__":
    main()
