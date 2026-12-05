---
hide:
  - navigation
  - toc
---

<div class="hero" markdown>
![Delos](../assets/logo.png)

# Delos User Guide

Your own streaming service on a seedbox — one small server, a web app and apps for every platform.
</div>

Delos is named after the island where the twins were born: 🌙 **Artemis** for films and series, ☀️ **Apollo** for music. It plays the files you already have — any MKV, any audio track, any subtitle — in a browser, on your phone, on your computer and on your TV.

![Home](../assets/images/home.webp){ .shot }

## Where do you want to start?

<div class="grid cards" markdown>

-   :material-play-circle:{ .lg } **I want to watch**

    ---

    Sign in, find a film, press play. Learn the web app, the player and music.

    [:octicons-arrow-right-24: Watch & listen](watch/index.md)

-   :material-cellphone:{ .lg } **I want the app**

    ---

    Android, iPhone/iPad, Windows, macOS, Linux — with offline downloads, TV casting and a phone remote.

    [:octicons-arrow-right-24: Apps & devices](apps/index.md)

-   :material-account-group:{ .lg } **I want to watch with friends**

    ---

    Who's online, chat, watch parties, profiles, ranking and requests.

    [:octicons-arrow-right-24: Together](together/index.md)

-   :material-server:{ .lg } **I run the server**

    ---

    Install Delos, add libraries and users, downloads, roles, HTTPS and every admin setting.

    [:octicons-arrow-right-24: Get started](get-started/index.md) · [:octicons-arrow-right-24: Run the server](admin/index.md)

</div>

## What Delos can do

| | |
|---|---|
| 🎬 | **Plays the original file in the browser** — DTS, TrueHD and AC-3 audio are decoded in WebAssembly; the server only transcodes when a device really can't play something. |
| 🗂️ | **Movies, series, music and other videos** with posters and info from TMDB and MusicBrainz, seasons, *Next up* and *Continue watching*. |
| 🎤 | **Synced lyrics**, **seek-bar previews**, **trailers** and **requests** for things that aren't there yet. |
| ⬇️ | **Downloads** from http links, torrents (rtorrent) and YouTube straight into a library, with duplicate checks. |
| 📲 | **Apps** for Android, iOS, Windows, macOS and Linux (mpv inside), offline downloads, your own folders and several servers. |
| 📺 | **Your TV**: any DLNA TV through the desktop app, with audio converted on the fly; your phone as the **remote**. |
| 🎉 | **Watch parties**, chat, profiles, watchlists, ranking and Discord status. |
| 🛡️ | **Many users** with roles, per-library access, limits, announcements, *Open house* and a full admin dashboard. |

## How it fits together

```mermaid
flowchart LR
  subgraph Seedbox["🌱 Seedbox / server"]
    direction TB
    S["Delos server<br/>(Go, one program)"]
    FF["ffmpeg"]
    RT["rtorrent"]
    YT["yt-dlp"]
    LIB[("Media folders")]
    S --- FF
    S --- RT
    S --- YT
    RT --> LIB
    YT --> LIB
    S --> LIB
  end
  TMDB["🎞️ TMDB · 🎵 MusicBrainz"]
  S -->|posters & info| TMDB
  W["🌐 Web app"] <--> S
  A["📱 Phone app"] <--> S
  D["💻 Desktop app"] <--> S
  D -->|DLNA| TV["📺 TV"]
  A -.->|remote control| D
```

Everything runs as one program next to your files. Browsers get the web app from the same address, and the apps talk to the same server.

!!! tip "Words used in this guide"
    - **Server** — the Delos program running on your seedbox, VPS or home computer.
    - **Web app** — what you see when you open the server's address in a browser.
    - **App** — the Delos app for Android, iOS, Windows, macOS or Linux.
    - **Admin** — a user who can change everything, through the **dashboard** at `/admin`.
    - **Library** — a folder of films, series, music or other videos that the admin added.
