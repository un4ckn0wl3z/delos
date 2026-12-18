# 🌐 Subtitle translation

Delos can translate a film's or a series' subtitles into another language **ahead of time**, so the translation is ready when someone presses play. Like [Skip intro](skip-intro.md), nothing runs by itself: an admin starts it. The result is a new subtitle track — *THA · Translated* — in every player: the web app, the phone and desktop apps, films saved for offline and TVs. The video file isn't touched.

## Set up a translator {#setup}

**Admin → Settings → 🌐 Subtitle translation.** Set up one or more; you choose which one each time you translate.

| | What you need | Good to know |
|---|---|---|
| **LLM API** | The API's address, a key and a model name. Any **OpenAI-compatible** API works: OpenAI `https://api.openai.com/v1`, Gemini `https://generativelanguage.googleapis.com/v1beta/openai`, OpenRouter `https://openrouter.ai/api/v1`, DeepSeek `https://api.deepseek.com/v1` | Natural, spoken translations. Paid per use (a film is one to two thousand short lines). |
| **DeepL** | A DeepL API key (Free keys end in `:fx`) | Not an LLM. Has a free monthly allowance. |
| **Your PC** | [Delos Bridge](../apps/discord.md#in-the-browser-delos-bridge) and [Ollama](https://ollama.com) on your computer, with a model pulled (e.g. `ollama pull qwen3:8b`) | Free; runs on your graphics card. The PC must be on while it works. |

- **Into** — the language to translate into (`th` Thai by default; `en`, `ja`, `zh`, `vi`…).
- **Lines per request** — how many subtitle lines go in one request (40). More is faster; fewer is steadier with small models.
- **Earlier lines for context** — the lines just before each part go along (15), so the translator follows the conversation. 0 sends none. **…with their translation** (on): LLMs get them with how they were translated (*original ⇒ translation*), so names, pronouns and how people speak stay the same from one part to the next.
- **Send the film's / series' details** — the translator is told which film or episode it is, from TMDB: title, genres, what it's about, the episode's title and story, and the main cast with who they play. That's how it knows who is talking to whom — which matters a lot for Thai (ครับ/ค่ะ, ฉัน/กู, คุณ/แก). On by default.
- **Notes for the translator** — anything that helps: *keep names in English*, *casual Thai*, how a show's names are written. LLMs and your PC use them; DeepL gets them as context.
- **Vision model** (LLM API and your PC) — the model that reads [picture subtitles](#picture-subtitles); it has to take images. For the API, empty means the translating model.
- **Test** next to each one translates two lines, to check the address, key and model.
- **Also write a .srt next to the video** — saves each translation as `Film.th.srt` beside the video too, for other players (Plex, Jellyfin, a TV's own player). Off by default.
- **Show .srt files next to videos** — see [below](#srt-files). On by default.

Keys are kept on the server and never shown again; type a new one to change it, or `-` to remove it.

### Connect your PC {#pc}

1. Install and start **Delos Bridge** and **Ollama** on the computer, and pull a model.
2. Open **Admin → Settings → Subtitle translation** in a browser **on that computer** and click **Connect this PC**. The first time, Delos Bridge asks whether this site may use it — allow it, then click **Connect this PC** again.
3. Type the model's name in **Ollama model** (the box suggests the models the PC has) and **Save**. The line next to it says *🟢 your PC is connected*. For picture subtitles, also a **vision model** — one that reads images (Gemma 4 does both: `gemma4:26b` in both boxes).
   **Context length** (optional) — how much text the model takes in at once, in tokens, sent with every request. Empty: Ollama's own setting on the PC (its app's *Settings → Context length*, or `OLLAMA_CONTEXT_LENGTH`). Translating sends a few dozen lines at a time and fits the default; the [characters sheet](#who-is-talking) sends the whole script at once — about 6 000 tokens for a 20-minute episode — so set **16384** here or in Ollama. With a length set, a script too long for it is cut to its first lines. A bigger length takes more of the graphics card's memory.

The server never connects to your PC: Delos Bridge asks the server for work, runs it on Ollama and sends the answer back — through any router or firewall, with nothing to open. It uses a key that can only do that, for this admin, until the password changes. Ollama's address is always this computer's (`OLLAMA_HOST`, else `127.0.0.1:11434`). To stop, remove the site on Delos Bridge's own page.

## Translate {#translate}

- **A film or a series** — on its page, admins see **🌐 Subtitles · Translate…** (a series: every episode). For one episode, open **Episodes** at the bottom of the box: each row shows what the episode is translated into already (✓ TH), with **👁** to preview it and **🌐 Translate** for that episode alone, using the options above.
- **Any files or folders** — **📁 Files → Browse**, tick them, **🌐 Subtitles…** (a folder: every video inside).

Choose **who translates** (a translator that isn't set up, or a PC that isn't connected, is greyed out), the language and how to read [picture subtitles](#picture-subtitles), then **Translate**. The box shows *File 2 of 10 — … · 120 of 800 lines*, a log, and **Cancel**. You can close it; open it again to see where it got to. One translation runs at a time.

**Translate from** — *The best one* picks, for each video, its best **text** subtitles — the file's own or a `.srt` beside it — **English first**, a plain one before *SDH* / hearing-impaired, never *forced*; picture subtitles only when there's nothing else. Or pick a track yourself: for one film the list is its tracks; for a series it's the tracks of its first episodes, and each episode uses its own track like the one picked (same language, title and kind — *in 3 of the first 4* says some episodes don't have it; those are skipped). A picture track that was read before starts from the words read.

- **If an episode hasn't got it** (several videos, once a track is picked) — a second choice for the episodes without the first: say *ENG · subrip*, and *JPN · subrip* where there's no English. Without it, those episodes are skipped.
- **One episode, its own subtitles** — in a series' **Episodes** list (or **File by file** in 📁 Files, with several files ticked), **From** shows that one video's tracks: pick one and it's kept on the server — this video is translated from it every time, ahead of the choice above and the fallback (📌 marks it; *as above* takes it off). The log says which one each video was translated from, and why.

It skips a video that already has subtitles in that language — its own, or a `.srt` beside it — or that the same translator and model translated before. Tick **translate anyway, even if it has them already** to translate it all the same.

### Several translations into one language {#several}

Each translator and model keeps its own: translate with your PC's `gemma4:26b`, then with DeepL, and the video has both — **Translated · gemma4:26b** and **Translated · DeepL** in the players' 💬 menu. Translating again with the same translator and model (tick **translate anyway**) keeps the new one beside the old as a new version — **Translated · gemma4:26b · v2** — so you can compare them; remove the ones you don't want with ✕. Lines you fixed by hand in the newest one are carried into the new version. To have a new one replace the newest instead, turn off **Keep versions (v1, v2…)** in Settings → Subtitle translation.

The **★ main** one is first in the players (it's the one picked for someone who wants that language) and is the `.srt` next to the video. Until you pick, the newest is the main one. To pick, click **☆** next to it: in the box of a film, in a series' **Episodes** list, or in **📁 Files**. Saving a video for offline keeps all of them.

## Who is talking {#who-is-talking}

Subtitles don't say who speaks, so a translator has to guess whether a line is a man's or a woman's (ครับ / ค่ะ), and who is senior to whom (ผม / กู, คุณ / แก). Two optional helps, under **Who is talking** in the translate box:

**Work out the characters first** — before translating, the translator reads the whole script once (with the film's details from TMDB) and writes a short **sheet**: each character, man or woman, their role, who they are to the others and how they speak to each other in the target language. Every request then carries the sheet, so the pronouns stay the same all through. A series keeps **one sheet for all its episodes** (made from the first episode translated); **make the sheet again** writes it anew — once, from the first episode of the job; the others use the new sheet. **👥 Characters…** shows the sheet — fix what's wrong (or write one yourself) and **Save the sheet**. One more request per film or series; DeepL can't write one.

**Read the whole story first** (on) — before translating, the translator reads this video's whole script once and writes short notes: what happens, who is who to whom (whose father, sister, boss…), names and how to write them. The notes go with every part, so each line is translated knowing the whole film or episode. Kept per video; **make the sheet again** makes them again too. One more request per video.

**Send the whole script with every part** (off) — the most context: every part also carries the whole script. Many more tokens (about one script's worth per part) — for models with a long context, such as cloud ones. Neither works with DeepL.

**Listen to the voices** — each line gets a hint of who says it, sent as `«S1·m»` in front of the line (the translator is told to use it and leave it out):

| | | |
|---|---|---|
| **Listen on the server** | how high the voice is in each line → *m* (a man's) / *f* (a woman's) / not sure | nothing to install; ffmpeg reads the whole film's sound once, at the lowest priority (a few minutes of CPU per film). Children, shouting, music under the voice can fool it — it's a hint, not an answer |
| **Your PC — who speaks when** | a speaker-diarization model (**pyannote**, or **WhisperX**) tells the voices apart (S1, S2… the same person all through) and each voice's gender | much better; runs on your PC through Delos Bridge, which fetches the film's sound (~15 MB an hour) from the server. Done once per file and kept |

DeepL takes no instructions, so with DeepL the voices aren't listened to (the choice is greyed out) and no `«S1·m»` goes with the lines.

### Set up pyannote / WhisperX on your PC {#voices-pc}

1. Install Python 3.10+ and, for an NVIDIA card, PyTorch with CUDA (pytorch.org).
2. `pip install pyannote.audio librosa` (or `pip install whisperx librosa` for WhisperX).
3. On huggingface.co: make an access token (Read), and accept the terms on the page of `pyannote/speaker-diarization-community-1` (with pyannote.audio 3: `pyannote/speaker-diarization-3.1` and `pyannote/segmentation-3.0`).
4. Download [`delos-voices.py`](https://github.com/un4ckn0wl3z/delos/blob/main/tools/delos-voices.py) and try it on any sound file: `python delos-voices.py --hf-token hf_… film.ogg` — it prints JSON.
5. On **Delos Bridge's page** (`http://127.0.0.1:26481`), under **Who speaks**, set the program: `python C:\path\delos-voices.py --hf-token hf_…` (add `--engine whisperx` for WhisperX) → **Save**. The bridge gives it the sound file as the last argument.

**Your PC — who speaks when** is then offered in the translate box (with the PC connected). Only the program set on the bridge's own page ever runs — the server can't choose what runs on your PC.

## Subtitles from audio {#from-audio}

A video with **no subtitles at all** can get some from its sound: the words spoken are written down as a subtitle track **in the language spoken** (no translation — translate that track afterwards like any other, if you like). Turn it on in **Admin → Settings → 🎙 Subtitles from audio**, set up who listens, then on a film's or series' page click **🎙 From audio…** (or pick files in Admin → **Files** → **🎙 From audio…**).

Who listens:

- **Your PC** — free; Delos Bridge runs [faster-whisper](https://github.com/SYSTRAN/faster-whisper) or WhisperX on your graphics card ([set up below](#from-audio-pc)). Pick the Whisper model in Settings: **large-v3-turbo** is fast and nearly as good as **large-v3**. A film takes a few minutes on a modern card; on the CPU it works but is much slower.
- **Speech-to-text API** — any OpenAI-compatible `/audio/transcriptions` (OpenAI `whisper-1`, Groq `whisper-large-v3-turbo`…), paid by the minute. The sound goes in 10-minute parts as small mp3 files.

The server only cuts the sound out of the video (low priority); the listening happens on your PC or at the API.

In the box:

- **Language spoken** — say it when you know it. Left to guess, a quiet start or an opening song can make it guess wrong.
- **who is talking too** (your PC only) — also works out who speaks when, with pyannote. That's kept for the video: translating it later with *Your PC — who speaks when* uses it straight away (ครับ/ค่ะ, ผม/ฉัน) without listening again.
- **only videos without subtitles** — skips the ones that have any (their own, a .srt beside them, or translated). The 🎙 next to one episode does that episode whatever it has.
- **make them again** — replaces the track made before.
- **Words to listen for** — names and made-up words, spelt as you want them (*Saiyan, Kamehameha*). With English sound the title and the characters' names are given by themselves too (from TMDB and the [👥 characters sheet](#who-is-talking)), and with the API each 10-minute part also gets the end of the one before, so names stay spelt the same and a cut sentence carries on. Whisper reads it as a hint, not as instructions; if hint words turn up where nobody talks, turn off **Give hints** in Settings.
- **Sound track** (a video with several, e.g. a Thai dub and the Japanese original) — **by itself** listens to the one in the language spoken (as said in the box or in Settings), else the one marked default, else the first. Pick one to keep it for that video; for a series, in the **Sound** column of the episodes. *Who is talking* is heard in the same track, for translations too. The log says which was used (`sound: 2. JPN · ac3 5.1 (its language)`).

With the API, each 10-minute part heard is kept until the video is done: stopped half way (cancelled, an error, a restart), it carries on from that part next time. When the API says to wait (its limit — e.g. Groq's free 30 minutes of sound an hour), Delos waits as long as it says and goes on by itself; the box shows until when.

The track shows under 💬 as **From audio · <model>**, and (unless turned off in Settings) is written as `<video>.<lang>.srt` next to the video — or `….delos.srt` when a file of that name is already there. Lines are cut to two of at most 42 characters (Settings) and 7 seconds; stretches Whisper made up over music or silence ("Thanks for watching!") are left out, and **Skip music and silence** (on by default) keeps most of them from happening. Fix wrong words with [✎ while watching](#fix), as for translations.

### Set up faster-whisper / WhisperX on your PC {#from-audio-pc}

1. Install Python 3.10+; for an NVIDIA card, the CUDA 12 runtime with cuDNN 9 (faster-whisper's page explains it), or PyTorch with CUDA for WhisperX.
2. `pip install faster-whisper` (or `pip install whisperx librosa`). For **who is talking too**, also what [delos-voices.py](#voices-pc) needs (pyannote and a Hugging Face token).
3. Download [`delos-transcribe.py`](https://github.com/un4ckn0wl3z/delos/blob/main/tools/delos-transcribe.py) into the same folder as `delos-voices.py` (it uses it for who is talking), and try it: `python delos-transcribe.py --model small --language en film.ogg` — it prints JSON. The first run downloads the model.
4. On **Delos Bridge's page** (`http://127.0.0.1:26481`), under **Subtitles from the sound**, set the program: `python C:\path\delos-transcribe.py` (add `--engine whisperx`, and `--hf-token hf_…` for who is talking) → **Save**.

Delos adds `--model`, `--language`, `--diarize` and `--no-vad` from its settings and the box, then the sound file; the bridge passes on only those options, with plain values.

## Picture subtitles (PGS / VobSub) {#picture-subtitles}

Blu-ray (PGS) and DVD (VobSub) subtitles are pictures of words. A video that has only those gets them **read first** — if you choose how under **Picture subtitles** in the translate box:

| | | |
|---|---|---|
| **Read with the LLM API** | its **vision model** reads the pictures, 10 at a time | the page can be closed; costs more tokens than translating |
| **Read on your PC** | Ollama's **vision model** on your PC, through Delos Bridge | free; the PC must be on |
| **Read in this browser** | **Tesseract**, right in the page you started it from | free; **keep the translate box open** until it's done (Tesseract itself is fetched from jsDelivr the first time) |
| **Skip those videos** | (the default) | |

The server only copies the subtitle track out of the file and turns each subtitle into a small picture — cropped to the words, dark on white — nothing is installed on it. The words are kept as their own track, ***ENG · Read from pictures***, so players that can't draw picture subtitles get text too, and the translation (and any later one, into another language) starts from it without reading the pictures again. To read them again, remove that track (see [below](#remove)).

The box shows *reading pictures: 120 of 1400*, then the lines being translated.

A file the translator gets wrong (lines merged or split) is retried in smaller parts until every line lines up, so the timing always stays the original's. Lines it can't translate keep their original words.

## See what's sent {#preview}

**👁 Preview** in the translate box builds the first request for the first file it would translate — the instructions (with the film's or song's details and your notes) and the lines — and shows it, **without sending anything**. While a translation runs, **What was sent last** under the log shows the latest request.

## Song lyrics {#lyrics}

Songs get their **lyrics** translated the same way — an admin starts it:

- an **album** or a **playlist**: **🌐 Lyrics** at the top of its page;
- **one song**: on **Now playing**, **🌐 Translate** under the lyrics;
- songs or folders in **📁 Files** (music libraries) → **🌐 Subtitles…**.

The whole song goes in one request, with its title, artist, album, year and genres, so the translator sees all of it. The translation keeps each line's timing, and is kept for everyone (it's offline too, on songs saved to a device). If the song's lyrics change later (picked or edited by hand), the old translation isn't shown until it's translated again.

**Show the lyrics as** sets how the songs show by default: **the original** (the default), **original with the translation under each line**, or **only the translation**. **Set for these songs only** changes that for songs already translated, without translating. Listeners can switch with **Original / Both / Translation** under the lyrics (in the apps: the 🌐 button at the top of the lyrics) for as long as the song plays; the next song comes back to its own default. Admins also get **✓ default for this song** there.

## Fix lines while watching {#fix}

Most of a translation is right and a word here and there isn't (a father called "แม่"). In the web player, with one of Delos's translations on, admins get **✎** next to 🔒 (or press **E**). The video pauses and a box opens with the line on screen, the two before and after it (click one to fix that one instead):

- **Find & replace** — every line of this film or episode with the word, ticked; untick the ones that are right, then **Replace in the ticked lines**.
- **Every line** — the whole translation; click a time to see that moment, the words to fix them. Empty a line to take it out.
- **Note for next time** (optional) — added to the end of the film's or series' [characters sheet](#who-is-talking), so the next translations of it know (*Mr. Dinkley is Velma's father*).

**Save** and the subtitles on screen change at once; the `.srt` next to the video too, when it's the ★ main one. Fixed lines stay when the same translator and model translate it again: only the other lines are made again.

## Remove one {#remove}

In **📁 Files**, tick one video and click **🌐 Subtitles…**: its translations and the words read from its pictures are listed with **✕ remove** (a film's own translate box lists them too). Removing the main one makes the next newest the main one.

Moving or renaming a video in **📁 Files** keeps its translations; deleting it removes them.

## .srt files next to videos {#srt-files}

Subtitle files that come with a video — `Film.en.srt`, `Film.srt`, `Film.English.srt`, or in a `Subs` folder (a film alone in its folder: everything in `Subs/`; an episode: `Subs/<episode name>/`) — show as more subtitle tracks, named after the file (*ENG en · .srt file*). Old Thai files (TIS-620) and Windows-1252 files are read correctly. They're also what a translation can start from. Moving, renaming or deleting a video in **📁 Files** takes its `.srt` files along.

Turn **Show .srt files next to videos** off to hide them.

## Offline {#offline}

Films and episodes saved on a phone or computer keep these tracks — translations, words read from pictures and `.srt` files. Ones saved before a translation was made get it the next time they play while the server is reachable.
