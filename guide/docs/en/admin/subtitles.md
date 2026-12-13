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
- **Notes for the translator** — anything that helps: *keep names in English*, *casual Thai*, how a show's names are written. LLMs and your PC use them; DeepL gets them as context.
- **Test** next to each one translates two lines, to check the address, key and model.
- **Also write a .srt next to the video** — saves each translation as `Film.th.srt` beside the video too, for other players (Plex, Jellyfin, a TV's own player). Off by default.
- **Show .srt files next to videos** — see [below](#srt-files). On by default.

Keys are kept on the server and never shown again; type a new one to change it, or `-` to remove it.

### Connect your PC {#pc}

1. Install and start **Delos Bridge** and **Ollama** on the computer, and pull a model.
2. Open **Admin → Settings → Subtitle translation** in a browser **on that computer** and click **Connect this PC**. The first time, Delos Bridge asks whether this site may use it — allow it, then click **Connect this PC** again.
3. Type the model's name in **Ollama model** (the box suggests the models the PC has) and **Save**. The line next to it says *🟢 your PC is connected*.

The server never connects to your PC: Delos Bridge asks the server for work, runs it on Ollama and sends the answer back — through any router or firewall, with nothing to open. It uses a key that can only do that, for this admin, until the password changes. Ollama's address is always this computer's (`OLLAMA_HOST`, else `127.0.0.1:11434`). To stop, remove the site on Delos Bridge's own page.

## Translate {#translate}

- **A film or a series** — on its page, admins see **🌐 Subtitles · Translate…** (a series: every episode).
- **Any files or folders** — **📁 Files → Browse**, tick them, **🌐 Subtitles…** (a folder: every video inside).

Choose **who translates** (a translator that isn't set up, or a PC that isn't connected, is greyed out) and the language, then **Translate**. The box shows *File 2 of 10 — … · 120 of 800 lines*, a log, and **Cancel**. You can close it; open it again to see where it got to. One translation runs at a time.

What it translates from, for each video: its best **text** subtitles — the file's own or a `.srt` beside it — **English first**, a plain one before *SDH* / hearing-impaired, never *forced*. It skips a video that already has subtitles in that language, and one it translated before (tick **translate again the ones done before** to redo those).

!!! note "Picture subtitles"
    PGS (Blu-ray) and VobSub (DVD) subtitles are pictures, so they'd have to be read (OCR) first. That comes in a later update; for now those videos are skipped with a note in the log.

A file the translator gets wrong (lines merged or split) is retried in smaller parts until every line lines up, so the timing always stays the original's. Lines it can't translate keep their original words.

## Remove one {#remove}

In **📁 Files**, tick one video and click **🌐 Subtitles…**: its translations are listed with **✕ remove**.

Moving or renaming a video in **📁 Files** keeps its translations; deleting it removes them.

## .srt files next to videos {#srt-files}

Subtitle files that come with a video — `Film.en.srt`, `Film.srt`, `Film.English.srt`, or in a `Subs` folder (a film alone in its folder: everything in `Subs/`; an episode: `Subs/<episode name>/`) — show as more subtitle tracks, named after the file (*ENG en · .srt file*). Old Thai files (TIS-620) and Windows-1252 files are read correctly. They're also what a translation can start from. Moving, renaming or deleting a video in **📁 Files** takes its `.srt` files along.

Turn **Show .srt files next to videos** off to hide them.

## Offline {#offline}

Films and episodes saved on a phone or computer keep these tracks — translations and `.srt` files. Ones saved before a translation was made get it the next time they play while the server is reachable.
