# Music (Apollo)

![Music](../assets/images/music.webp){ .shot }

Switch the sidebar to **🎵 Music** (on a phone: the **Music** tab).

## Finding music

- **🎧 Listen now** — *Shuffle all*, recently added albums, artists and genres across all your music libraries.
- Each music library has tabs: **Albums**, **Artists**, **Genres** and **Songs**. **Songs** can be in order of artist (then album and track), album artist, title or recently added — the choice is remembered; in the app the A–Z rail on the right follows it.
- **Search** finds songs too.

Covers come from `cover.jpg` / `folder.jpg` in the album's folder, then the picture inside the file, then MusicBrainz / Cover Art Archive. Song details come from the files' tags.

## Playing

Press ▶ on a song, an album or an artist — or **🔀 Shuffle**. The **player bar** at the bottom has previous / play-pause / next, repeat (🔁 all · 🔂 one · off), the seek bar, volume, ☰ the queue, 🎉 party and ✕ stop.

- **＋** next to a song, album or artist: **Play next**, **Add to queue** or **add to a playlist**.
- **Now playing** (click the cover or title in the bar) shows the big cover, **Up next** with **Clear upcoming** and **＋ Save as playlist**, and 🎤 **lyrics**.
- Music keeps playing in the background, with lock-screen and media-key controls.
- Files the browser can't play (wma, ape, …) are converted on the fly by the server.

## Lyrics

Songs an admin had translated also show **Original / Both / Translation** under the lyrics (in the apps: 🌐 at the top of the lyrics screen) — see [Song lyrics](../admin/subtitles.md#lyrics).

Songs an admin had translated also show **Original / Both / Translation** under the lyrics (in the apps: 🌐 at the top of the lyrics screen) — see [Song lyrics](../admin/subtitles.md#lyrics).

🎤 shows the words of the song. **Synced lyrics** highlight the current line and scroll along — click a line to jump there. Delos looks for a `.lrc` (or text) file next to the song, then lyrics inside the file's tags, then [LRCLIB](https://lrclib.net) online. *Search again* tries once more. (Admins can turn lyrics or the online lookup off.)

When an admin had a song's lyrics translated, **Original / Both / Translation** under them switch how they show (in the apps: 🌐 at the top of the lyrics) — for as long as the song plays; each song opens the way the admin set it. See [Subtitle translation → Song lyrics](../admin/subtitles.md#lyrics).

## Lyrics on the whole screen {#lyrics-full}

On the web, **⛶** next to 🎤 on *Now playing* (or **L** anywhere while a song plays) puts the synced lyrics on the whole screen, line by line as they're sung. Move the mouse for the bar at the top: the **style**, what's **behind the words** (the album cover, dark, or a spectrum), **Calm**, ⏮ ⏯ ⏭ and ✕. **Esc** or **L** closes it; space plays / pauses.

| Style | What it does |
|---|---|
| **Pop-punk** | Words slam in one at a time, tilted, some on torn colour blocks, over halftone dots — the screen shakes on the drums |
| **Glitch** | Letters scramble then settle, the colours split and slice, scanlines |
| **Matrix** | Green glyphs rain behind; the line decodes out of them |
| **Karaoke** | Each word fills with colour as it's sung; the next line waits below |
| **Neon** | Glowing tubes that flicker, over a moving synthwave grid and sun |
| **Typewriter** | Typed out letter by letter on an amber terminal; the lines before scroll up |
| **Minimal** | Big and clean, each line fading in |
| **Blood** | Dark red lettering; blood splatters on the drums and on each line, drips running down, a red flash on the hits |
| **Cult** | Pale blackletter by candlelight, word by word out of the dark; a slow ritual circle of runes, fog, embers rising |
| **Doom** | An old horror reel: sepia, grain, scratches, the light breathing; heavy blackletter lines that come in slowly |

The style is kept in this browser. The effects follow the music's bass (for songs from this server); **Calm** turns the shaking and flicker off (it starts on when your system asks for less motion). A translated song follows its Original / Both / Translation choice. Words get their own times from lyrics that have them (enhanced LRC); otherwise a line's time is shared out between its words. Everything is drawn by your browser. The metal styles' lettering is two free fonts kept on the server (*UnifrakturMaguntia* and *Metal Mania*, SIL Open Font License); lines in other scripts, Thai included, use your system's font. Admins can turn it off, or pick which styles listeners may use, under *Features → Full-screen lyrics*.

## Playlists

Everyone can make their own playlists:

- **＋ → add to a playlist** on a song, album, artist or the Now-playing queue, or **＋ New playlist** in **📃 Playlists**.
- Rename, reorder (drag or ↑ ↓), play or shuffle a playlist.
- Songs from someone's personal library are marked with their name (👤).

## Carry on listening anywhere

The web app and the apps tell the server what's playing. Open Delos on another device — or the same one later — and the player is there with the same queue and song, paused where you stopped. Press ▶. Closing the player (✕) forgets it.

## Downloading music

If the admin gave you the *offline* permission:

- **⬇** next to a song saves it.
- **⬇ Download** on an album, artist or playlist saves one `.zip` (playlists in their order).

In the app, saved songs play without the server — see [Offline](../apps/offline.md).

## Listening together

🎉 in the player bar starts a [party](../together/party.md): friends hear the same song at the same moment, and follow when you skip.

## Player style {#player-style}

**🎨** in the music bar (web) dresses the player up, for this browser:

- **Spectrum** — bars, a mirror or a wave behind the music bar and on **Now playing**, moving with the song.
- **Colours** — rainbow, fire, blood, ice, toxic, neon, mono, or two colours of your own.
- **Seek bar** — classic, 🔥 fire (embers off the part played, higher with the bass), 🩸 blood (drips that swell and fall), ⚡ lightning (a bolt that crackles with the beat), 💡 neon (glows with the bass), 🌈 rainbow, or your colours.
- **Presets** — Thrash, Groove, Black metal, Death, Doom, Synthwave, Party, Classic.

It's drawn in the browser from the song as it plays (nothing on the server), about 30 times a second, and only while a song plays with the bar showing. The spectrum and the beat need Delos opened from its own address.

**Background** (🎨, signed-in users): a picture or GIF of your own behind the music bar — upload one or give a link (the server keeps a copy) — with **Fill / Fit / Tile**, **Pan** or **Zoom** to make a still picture move, and **Darken**. Your style and picture are kept with your account, so every browser shows the same. An admin can turn the pictures off or cap their size (**Settings → Features**).

## Public playlists {#public-playlists}

On one of your playlists, **🔒 Private** / **🌐 Public** switches who sees it. Public ones show up for everyone else in **Listen now → Playlists from others** — with only the songs from libraries they can open — where they can play it, queue it or **＋ Save a copy**. Nobody else can change yours. An admin can turn public playlists off (**Settings → Features**).

## Finding the right lyrics {#lyrics-find}

When a song's title or artist in the file differs from the original (a Thai or translated title, "Track 01", a typo), the automatic lookup misses — or finds the wrong song. Admins and editors click **🔎 Find lyrics** (or **🔎 Wrong lyrics? Find**) under the lyrics on **Now playing** (in the apps: the 🔍 button at the top of the lyrics screen, or **Find lyrics** when none were found), type the original title and artist and **Search** LRCLIB. Results with the same length as the song (✓) and synced lyrics come first; click one to see its words, then **Use these**. The choice is kept by the server for everyone (shown as *Lyrics from LRCLIB, chosen by hand*) and works offline in the apps like any lyrics; **✎ Edit → Remove mine** (in the apps: **Remove mine** on the Find lyrics screen) goes back to the automatic lookup. It's off when the admin turns lyrics or the online lookup off.

## Adding lyrics by hand {#lyrics-edit}

When a song has no lyrics (or wrong ones), admins and editors can click **✎ Add lyrics** / **✎ Edit** under the lyrics on **Now playing**: paste LRC (`[01:02.30] a line`) for lyrics that follow the song, or plain text. To time them yourself, play the song and click **⏱ … — click: time this line** as each line starts. They're kept by the server (not in the music folders) and come before the .lrc file, the tags and LRCLIB, for everyone; **Remove mine** goes back to those.
