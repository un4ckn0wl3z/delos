# The player

![Player](../assets/images/player.webp){ .shot }

Press **▶ Play** on a film or episode. Move the mouse (or tap) to show the controls: play/pause, back 10 s, forward 30 s, the time, 🔒 lock, volume and full screen. Under the picture are the title and all the options.

## How a video plays

```mermaid
flowchart TD
  P(["▶ Play"]) --> C{"Can this browser decode<br/>the video?"}
  C -->|"yes"| B["In the browser<br/>the original file<br/>DTS / TrueHD / AC-3 → WebAssembly"]
  C -->|"no"| R{"Video OK for<br/>the browser?"}
  R -->|"yes"| X["Server remux<br/>video copied · audio → AAC"]
  R -->|"no / DVB subtitles"| T["Server transcode<br/>H.264"]
```

The badge on the player tells you which one is used:

| Badge | What happens | Server work |
|---|---|---|
| **direct · in browser** | Your browser reads the original file and decodes it itself (hardware video decoding; AC-3, E-AC-3, DTS and TrueHD audio in WebAssembly). Any audio track, instant seeking. | none — it only sends the file |
| **remux · server** | The server repackages the file for the browser: the video is copied, the chosen audio becomes stereo AAC. | light |
| **transcode** | The server re-encodes the video to H.264, up to your *max height*. | heavy |

In-browser playback needs **https** and a recent browser with WebCodecs. HEVC needs a hardware decoder on your device. When something isn't possible, Delos falls back to the server by itself.

**Video** under the player lets you choose: *Auto*, *In browser (original file)*, *Server remux* or *Server transcode H.264*. **Max height** limits transcoding (2160p … 480p) — lower it on a slow connection.

## Audio and subtitles

- **Audio** — every audio track in the file, with its language, codec and channels (e.g. `2. JPN · DTS-HD MA 5.1 ★`). ★ is the file's default.
- **Subtitles** — every subtitle track, or *Off*:
    - **Text** (SRT, WebVTT) — drawn by the player.
    - **ASS / SSA** — drawn with their styles: fonts, colours, outlines, signs placed on the picture, fades and rotation.
    - **PGS** (Blu-ray) and **VobSub** (DVD) picture subtitles — drawn by the player in every mode; nothing is re-encoded.
    - **DVB** (TV recordings) — burned into the picture by the server (forces *transcode*).
    - **.srt files** next to the video (*· .srt file*) , **translations** an admin made (*THA · Translated*) and picture subtitles read as text (*ENG · Read from pictures*) — after the file's own tracks. See [Subtitle translation](../admin/subtitles.md).
- **Sub delay** — **−** / **+** in 0.1 s steps (keys ++z++ / ++x++).
- **Sub size** — **−** / **+** (keys ++bracket-left++ / ++bracket-right++); double-click the number to reset.
- **Sub position** — **↓** / **↑** moves the subtitles up to 60 % of the picture height (keys ++shift+bracket-left++ / ++shift+bracket-right++); double-click to reset.

The first text subtitle of a big file can take a few seconds while the server extracts it; after that it's instant.

Your languages in ⚙ Settings choose the tracks when a file opens. Whatever you pick for a file is remembered for that file — on every device.

## Picture

| Option | What it does |
|---|---|
| **Fill screen (crop)** | Crops the picture to fill the screen — no black bars (key ++w++). |
| **Picture** | *Standard*, *Vivid* (punchy colour and contrast, a cool white, like a TV's Vivid), *Cinema* (calm, a warm white) or *Custom…* with sliders for brightness, contrast, colour, sharpness and temperature. |
| **Enhance** | Anime4K on your graphics card (WebGPU): cleans up and sharpens drawn animation — *Off*, *light*, *balanced*, *quality*. Shown when your browser supports it. |
| **Smooth motion** | Draws at your screen's refresh and blends the two frames at each change, so pans lose the 24 fps judder on a 60 Hz screen (WebGPU; HDR shows as SDR). |

## Volume boost

Some films are mixed too quietly. **Boost** (next to Audio) makes them louder than 100 %: *Off*, *×1.5*, *×2*, *×2.5*, *×3*, *×4* or *×5*. A limiter keeps loud scenes from distorting (×4 and ×5 are for films that are really quiet: at those, loud scenes can still sound squeezed). Press ++b++ to step through it; the volume button shows 🔊⁺ while it's on.

The boost is **remembered for that film** and follows you to the app and other devices.

## 🔒 Screen lock

Handing the tablet to a child, watching in bed, a cat on the keyboard? Press **🔒** in the controls: touches, clicks, keys and the Back button do nothing until you unlock.

To unlock, **tap the screen** — a 🔒 appears on the left for 3 seconds — and **tap it**.

## Seek-bar previews

Hover the seek bar (or drag it on a phone) to see a small picture of that moment. The first time a video is played the server prepares them; until then the bubble says *preparing previews · N %*. (Admins can turn previews off.)

## ⏭ Skip intro {#skip-intro}

In series where an admin [found the intros](../admin/skip-intro.md):

- During the intro a **⏭ Skip intro** button shows at the bottom right; it jumps to where the intro ends.
- From the end credits on, **⏭ Next: S1E5** plays the next episode straight away.
- **Skip intros by itself** (under the player in the browser; **Settings → Playback** in the apps) jumps over the intro without a button, once per episode, with **Watch it** to go back. Off by default.

## Next episode, trailers and more

- When an episode ends you get **Up next: S1E5 …** with **▶ Play next**.
- **🎞 Trailer** on a film or series page plays its trailer on YouTube.
- **🎉 Watch together** starts a [watch party](../together/party.md) with what's playing.
- **⬇ Save** downloads the file to your computer — only if the admin allowed you *offline* saving.
- The screen doesn't go to sleep while a video plays.
- **← Back** (or ++esc++) closes the player. Your position is saved every few seconds.

## Keyboard

| Key | Action |
|---|---|
| ++space++ / ++k++ | play / pause |
| ++arrow-left++ / ++arrow-right++ | back / forward 10 s |
| ++j++ / ++l++ | back / forward 30 s |
| ++arrow-up++ / ++arrow-down++ | volume |
| ++m++ | mute |
| ++b++ | volume boost |
| ++a++ | next audio track |
| ++c++ | next subtitle track |
| ++z++ / ++x++ | subtitle delay −/+ 0.1 s |
| ++bracket-left++ / ++bracket-right++ | subtitle size |
| ++shift+bracket-left++ / ++shift+bracket-right++ | subtitle position |
| ++f++ / double-click | full screen |
| ++w++ | fill screen (crop) |
| ++esc++ | leave full screen, then close the player |

Admins can fix a line of a translation Delos made while watching: **✎** or **E** ([how](../admin/subtitles.md#fix)).

## 📊 Stats {#stats}

Press **i** (web, desktop) or turn on **Stats** (web: under the player; app: ⚙ Quality → Stats) for a small box in the corner that says how the video plays:

- **Mode** — direct / remux / transcode, and why (e.g. *this browser can't play hevc*, *burning in the picture subtitles*)
- **Source** — the file's picture and its average bitrate; **Audio** — the track, and what the server turns it into
- **Picture** — what is shown, and (app) whether the GPU or the CPU decodes it
- **Frames** — fps, and frames dropped (if they climb, the device can't keep up)
- **Ahead** — how many seconds are loaded ahead; near 0 = the network (or the server) can't keep up
- **Download / Bitrate** — how fast it comes in, or (web, server streams) the bitrate being played

It only reads numbers the player keeps anyway, once a second while it shows — nothing at all when it's off. A TV (Play on) doesn't say these things, so there's no box for it.

## When something doesn't play

- *"The server is busy: 2 of 2 transcodes running"* — the admin's limit is reached; try *Video → In browser* or *Server remux*, or wait.
- *"You're already watching 1 video at once"* — your account has a limit; close the other player.
- Stutters on a slow connection — choose *Server transcode* and a lower *Max height*.

See also the [FAQ](../reference/faq.md).

## Offline {#offline}

Films and episodes saved on the device play in the same player, with the same subtitles, audio, boost, Enhance and Stats (**i**). An episode whose next one is saved too gets **⏭ Next** (or **N**), the **Next:** button at the end credits and **Up next** when it ends; **Skip intro** works offline too: the intro and credits times are saved with each episode (ones saved earlier get them the next time the app is online). Saved songs keep their lyrics too — songs saved earlier get them the first time they play while the server is reachable.
