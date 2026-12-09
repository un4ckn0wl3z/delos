# Your TV (DLNA)

The **desktop apps** (Windows, macOS, Linux) can act as a **DLNA media server**: a smart TV on the same home network plays what's on that computer — and, if you like, everything on your Delos server. Handy on a PC or a handheld (e.g. ROG Ally) next to the TV.

```mermaid
flowchart LR
  TV["📺 TV<br/>media player"] -- "browse / play" --> DA["💻 Desktop app<br/>DLNA server"]
  DA --> LF[("Offline downloads<br/>+ your folders")]
  DA -. "Online folder" .-> SV["🌱 Delos server"]
  DA --> Q{"Audio or video the<br/>TV can't play?"}
  Q -->|"no"| D1["Sent as it is"]
  Q -->|"yes"| D2["TV copy, or converted live:<br/>sound → Dolby Digital,<br/>picture → HEVC / H.264 on the GPU"]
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

## Video the TV can't play

Some videos don't play on a TV at all: **10-bit H.264** (common in anime), **Xvid / DivX**, **WMV** and other old codecs (you pick which). The picture of those files is **encoded again on the PC** while you watch — on the **graphics card** when there is one (NVIDIA NVENC, Intel Quick Sync, AMD AMF, Apple VideoToolbox), else on the CPU. Everything else still goes to the TV as it is.

- **Encoder:** *Automatic* uses the first graphics card encoder that works on that PC (the page checks with a short test); or pick one.
- **HEVC** (default) keeps 10-bit and HDR films in HDR; **H.264** plays on every TV but is 8-bit only. The CPU always makes H.264.
- **Quality:** Best picture / Balanced / Fastest.
- **Picture subtitles** (PGS from Blu-ray, VobSub from DVD): turn on *Draw picture subtitles into the video* for TVs that don't show them. The forced track — else the default one — is drawn in, placed where a Blu-ray player would put it. Text subtitles still go to the TV as they are.
- Always done on the PC, never on the server — also for online files and for *Play on…*. Seeking works by time; a TV copy seeks like a normal file.

## TV copies (convert ahead)

Make a converted copy of a file — or of all of them, or automatically for new files — so nothing is converted while you watch and seeking works on every TV. Copies live in the app's folder; delete them any time. Online files can get a copy too.

## Online library (passthrough)

Turn on the **Online** folder to show the server's libraries on the TV as well. Files stream from the server through the PC (seeking works). For files whose sound needs converting, choose where: **This PC** (ffmpeg on the PC) or **Server** (the seedbox converts and uses its CPU). Video is always converted on the PC.

## Good to know

- The computer doesn't sleep while a TV plays from it (or is paused in the last few minutes) or while converting. On *Modern Standby* PCs (ROG Ally, most laptops) the screen stays on for that, since screen-off is sleep there. You can turn this off.
- The TVs this PC sees show up on your phone's **Play on…** and Remote — see [Phone as a remote](remote.md#tvs-without-delos).
