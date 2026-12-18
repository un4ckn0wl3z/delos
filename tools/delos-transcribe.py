#!/usr/bin/env python3
"""Delos: subtitles from a film's sound (transcribe.go on the server).

Delos Bridge runs this on your PC with the film's sound (an .ogg file) as the last argument, and
the options Delos picks before it (--model, --language, --diarize, --no-vad); it reads what it prints:

    {"language": "en",
     "segments": [{"start": 1.2, "end": 3.4, "text": "Where have you been?",
                   "words": [{"start": 1.2, "end": 1.5, "word": "Where"}, ...], "speaker": "SPEAKER_00"}, ...],
     "voices": {"segments": [{"start", "end", "speaker"}], "speakers": {"SPEAKER_00": {"gender": "male", "pitch": 118.0}}}}

"voices" (with --diarize) is who is talking: Delos keeps it for translating the film, as if
delos-voices.py had heard it.

Two engines:

    faster-whisper (default)   pip install faster-whisper
                               --diarize also needs pyannote.audio + librosa and a Hugging Face
                               token (--hf-token or HF_TOKEN), as for delos-voices.py
    whisperx                   pip install whisperx librosa — better word times; --diarize uses
                               pyannote through WhisperX (the same token)

The graphics card is used when there is one (CUDA); --device cpu works too, much slower.

Usage (set on Delos Bridge's page as the "transcribe program"):

    python delos-transcribe.py
    python delos-transcribe.py --engine whisperx --hf-token hf_xxx

Try it on a file by hand first: python delos-transcribe.py --model small --language en film.ogg
"""

import argparse
import importlib.util
import json
import os
import sys

HERE = os.path.dirname(os.path.abspath(__file__))


def log(*a):
    print(*a, file=sys.stderr, flush=True)


def device_auto(dev):
    if dev:
        return dev
    try:
        import torch

        return "cuda" if torch.cuda.is_available() else "cpu"
    except ImportError:
        try:
            import ctranslate2

            return "cuda" if ctranslate2.get_cuda_device_count() > 0 else "cpu"
        except Exception:
            return "cpu"


def voices_module():
    """delos-voices.py, next to this file: who speaks when, and each voice's gender."""
    p = os.path.join(HERE, "delos-voices.py")
    if not os.path.exists(p):
        raise SystemExit("--diarize needs delos-voices.py next to delos-transcribe.py")
    spec = importlib.util.spec_from_file_location("delos_voices", p)
    m = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(m)
    return m


def speaker_for(seg, turns):
    """The speaker who talks most over a stretch."""
    best, most = "", 0.0
    for t in turns:
        o = min(seg["end"], t["end"]) - max(seg["start"], t["start"])
        if o > most:
            best, most = t["speaker"], o
    return best


def run_faster_whisper(a):
    from faster_whisper import WhisperModel

    ct = a.compute_type or ("float16" if a.device == "cuda" else "int8")
    log(f"delos-transcribe: faster-whisper {a.model} on {a.device} ({ct})")
    model = WhisperModel(a.model, device=a.device, compute_type=ct)
    segs, info = model.transcribe(
        a.audio,
        language=a.language or None,
        vad_filter=not a.no_vad,
        word_timestamps=True,
        beam_size=5,
        condition_on_previous_text=False,  # fewer runaway repeats
        initial_prompt=a.prompt or None,  # names spelt right
    )
    out = []
    for s in segs:
        out.append({
            "start": round(s.start, 3), "end": round(s.end, 3), "text": s.text.strip(),
            "no_speech_prob": round(s.no_speech_prob, 3), "avg_logprob": round(s.avg_logprob, 3),
            "words": [{"start": round(w.start, 3), "end": round(w.end, 3), "word": w.word} for w in (s.words or [])],
        })
        if len(out) % 50 == 0:
            log(f"delos-transcribe: {s.end / 60:.1f} minutes in")
    return info.language, out


def run_whisperx(a):
    import whisperx

    ct = a.compute_type or ("float16" if a.device == "cuda" else "int8")
    log(f"delos-transcribe: WhisperX {a.model} on {a.device} ({ct})")
    audio = whisperx.load_audio(a.audio)
    opts = {}
    if a.no_vad:
        opts["vad_options"] = {"vad_onset": 0.0, "vad_offset": 0.0}
    if a.prompt:
        opts["asr_options"] = {"initial_prompt": a.prompt}
    model = whisperx.load_model(a.model, a.device, compute_type=ct, language=a.language or None, **opts)
    res = model.transcribe(audio, batch_size=16)
    lang = res.get("language") or a.language
    try:
        am, meta = whisperx.load_align_model(language_code=lang, device=a.device)
        res = whisperx.align(res["segments"], am, meta, audio, a.device, return_char_alignments=False)
    except Exception as e:  # no alignment model for the language: the stretches' own times
        log(f"delos-transcribe: no word times for {lang}: {e}")
    out = []
    for s in res["segments"]:
        words = [{"start": round(w["start"], 3), "end": round(w["end"], 3), "word": w["word"]}
                 for w in s.get("words", []) if "start" in w and "end" in w]
        out.append({"start": round(s["start"], 3), "end": round(s["end"], 3), "text": s["text"].strip(), "words": words})
    return lang, out, audio


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--engine", choices=["faster-whisper", "whisperx"], default="faster-whisper")
    ap.add_argument("--model", default="large-v3-turbo", help="large-v3, large-v3-turbo, medium, small…")
    ap.add_argument("--language", default="", help="the language spoken (en, ja…); empty: heard")
    ap.add_argument("--no-vad", action="store_true", help="keep music and silence in (Whisper tends to make words up there)")
    ap.add_argument("--prompt", default="", help="words to expect: names, the film's title (Delos sends them)")
    ap.add_argument("--diarize", action="store_true", help="who is talking too (pyannote; needs a Hugging Face token)")
    ap.add_argument("--hf-token", default=os.environ.get("HF_TOKEN", ""), help="Hugging Face token (or HF_TOKEN), for --diarize")
    ap.add_argument("--device", default="", help="cuda / cpu (default: cuda when there is one)")
    ap.add_argument("--compute-type", default="", help="float16 / int8_float16 / int8 (default: float16 on cuda, int8 on cpu)")
    ap.add_argument("audio")
    a, unknown = ap.parse_known_args()  # options a newer Delos sends: not a reason to fail
    if unknown:
        log(f"delos-transcribe: ignoring {' '.join(x.split('=')[0] for x in unknown)}")
    a.device = device_auto(a.device)

    if a.engine == "whisperx":
        lang, segs, _ = run_whisperx(a)
    else:
        lang, segs = run_faster_whisper(a)
    voices = None
    if a.diarize:  # who speaks when: as delos-voices.py works it out
        vm = voices_module()
        y, sr = vm.load_audio(a.audio)
        model = "pyannote/speaker-diarization-community-1"
        try:
            from importlib.metadata import version

            if version("pyannote.audio").startswith("3."):
                model = "pyannote/speaker-diarization-3.1"
        except Exception:
            pass
        turns = (vm.diarize_whisperx if a.engine == "whisperx" else vm.diarize_pyannote)(a.audio, y, sr, a.hf_token, a.device, model)
        voices = {"segments": turns, "speakers": vm.genders(y, sr, turns)}
    if voices:
        for s in segs:
            s["speaker"] = speaker_for(s, voices["segments"])
        log(f"delos-transcribe: {len(voices['speakers'])} voices")
    log(f"delos-transcribe: {len(segs)} stretches of speech, {lang}")
    out = {"language": lang or "", "segments": segs}
    if voices:
        out["voices"] = voices
    json.dump(out, sys.stdout, ensure_ascii=False)


if __name__ == "__main__":
    main()
