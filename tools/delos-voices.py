#!/usr/bin/env python3
"""Delos: who speaks when in a film's sound, for subtitle translation (voices.go on the server).

Delos Bridge runs this on your PC with the film's sound (an .ogg file) as the last argument and
reads what it prints:

    {"segments": [{"start": 1.2, "end": 3.4, "speaker": "SPEAKER_00"}, ...],
     "speakers": {"SPEAKER_00": {"gender": "male", "pitch": 118.0}, ...}}

Who speaks when comes from a speaker-diarization model; each voice's gender from how high it is
(its median pitch over all its speech). Two engines:

    pyannote (default)   pip install pyannote.audio librosa
                         needs a Hugging Face token that has accepted the terms of the model
                         (pyannote.audio 4: pyannote/speaker-diarization-community-1;
                          pyannote.audio 3: pyannote/speaker-diarization-3.1 — use --model)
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


def load_pipeline(model, token):
    from pyannote.audio import Pipeline

    try:
        return Pipeline.from_pretrained(model, token=token)  # pyannote.audio 4
    except TypeError:
        return Pipeline.from_pretrained(model, use_auth_token=token)  # pyannote.audio 3


def diarize_pyannote(path, y, sr, token, device, model):
    import torch

    pipe = load_pipeline(model, token)
    if pipe is None:
        raise SystemExit(f"couldn't load {model} — check the token, and that the model's terms were accepted on huggingface.co")
    if device:
        pipe.to(torch.device(device))
    wave = {"waveform": torch.from_numpy(y).unsqueeze(0), "sample_rate": sr}
    out = pipe(wave)
    # pyannote 4: the turns without overlaps fit subtitle lines best; pyannote 3: the annotation itself
    ann = getattr(out, "exclusive_speaker_diarization", None) or getattr(out, "speaker_diarization", out)
    return [{"start": round(t.start, 3), "end": round(t.end, 3), "speaker": str(s)} for t, _, s in ann.itertracks(yield_label=True)]


def diarize_whisperx(path, y, sr, token, device, model):
    import whisperx

    try:
        from whisperx.diarize import DiarizationPipeline
    except ImportError:
        DiarizationPipeline = whisperx.DiarizationPipeline
    try:
        pipe = DiarizationPipeline(model_name=model, token=token, device=device or "cpu")
    except TypeError:  # older WhisperX
        pipe = DiarizationPipeline(model_name=model, use_auth_token=token, device=device or "cpu")
    df = pipe(y)
    if isinstance(df, tuple):
        df = df[0]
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
    ap.add_argument("--model", default="", help="the diarization model (default: pyannote/speaker-diarization-community-1, or -3.1 with pyannote.audio 3)")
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
    if not a.model:
        try:
            from importlib.metadata import version

            a.model = "pyannote/speaker-diarization-3.1" if version("pyannote.audio").startswith("3.") else "pyannote/speaker-diarization-community-1"
        except Exception:
            a.model = "pyannote/speaker-diarization-community-1"
    seg = (diarize_whisperx if a.engine == "whisperx" else diarize_pyannote)(a.audio, y, sr, a.hf_token, a.device, a.model)
    log(f"delos-voices: {len(seg)} stretches of speech, {len({s['speaker'] for s in seg})} voices")
    json.dump({"segments": seg, "speakers": genders(y, sr, seg)}, sys.stdout)


if __name__ == "__main__":
    main()
