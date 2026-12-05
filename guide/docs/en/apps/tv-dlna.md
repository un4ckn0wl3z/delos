# Your TV (DLNA)

The **desktop apps** (Windows, macOS, Linux) can act as a **DLNA media server**: a smart TV on the same home network plays what's on that computer — and, if you like, everything on your Delos server. Handy on a PC or a handheld (e.g. ROG Ally) next to the TV.

```mermaid
flowchart LR
  TV["📺 TV<br/>media player"] -- "browse / play" --> DA["💻 Desktop app<br/>DLNA server"]
  DA --> LF[("Offline downloads<br/>+ your folders")]
  DA -. "Online folder" .-> SV["🌱 Delos server"]
  DA --> Q{"Audio the TV<br/>can't play?"}
  Q -->|"no"| D1["Sent as it is"]
  Q -->|"yes"| D2["TV copy, or converted<br/>live to Dolby Digital"]
```

## Turn it on

1. **Settings → Share to TV (DLNA)** (or 📺 in the Offline tab) → on.
2. **Windows:** allow Delos on *Private networks* when asked. **Linux** with a firewall: allow UDP 1900 and TCP 58200.
3. On the TV open its media player and pick **Delos (PC name)**:
    - **LG:** Media Player / Photo & Video
    - **Samsung:** Connected devices
    - **Android TV:** VLC or Kodi (UPnP)

You'll find *Recently added*, *Movies*, *TV shows* → seasons → episodes, *Videos* and *Music* (albums, artists, all songs), with posters. Rename the server on the same page. It runs while the app is open.

Files are sent as they are, with seeking. A `.srt` next to a video is offered to the TV as subtitles.

## Audio the TV can't play

Many TVs can't play **DTS** or **TrueHD / Atmos** (you pick which). Those tracks are converted to **Dolby Digital 5.1** on the fly — the picture is untouched — and seeking works by time. This needs ffmpeg, which the page downloads for you (≈ 150 MB).

## TV copies (convert ahead)

Make a converted copy of a file — or of all of them, or automatically for new files — so nothing is converted while you watch and seeking works on every TV. Copies live in the app's folder; delete them any time. Online files can get a copy too.

## Online library (passthrough)

Turn on the **Online** folder to show the server's libraries on the TV as well. Files stream from the server through the PC (seeking works). For files that need converting, choose where: **This PC** (ffmpeg on the PC) or **Server** (the seedbox converts and uses its CPU).

## Good to know

- The computer doesn't sleep while a TV plays from it (or is paused in the last few minutes) or while converting. On *Modern Standby* PCs (ROG Ally, most laptops) the screen stays on for that, since screen-off is sleep there. You can turn this off.
- The TVs this PC sees show up on your phone's **Play on…** and Remote — see [Phone as a remote](remote.md#tvs-without-delos).
