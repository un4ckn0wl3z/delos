# Phone as a remote

Use your phone to start and control Delos on a PC or a TV — the app, or the web app in any browser (TV browsers too) — signed in as **the same user**.

```mermaid
sequenceDiagram
  autonumber
  participant Phone as 📱 Phone (app)
  participant Server as 🌱 Delos server
  participant PC as 💻 PC / TV
  PC->>Server: I'm here (every 30 s) + what's playing
  Phone->>Server: list my devices
  Server-->>Phone: PC · idle, 📺 LG TV via PC
  Phone->>Server: play "Low Orbit" on PC
  Server-->>PC: command
  PC->>Server: playing 00:12
  Server-->>Phone: seek bar, subtitles, audio, next episode
```

## Start something on another device

On the phone, long-press a film, episode or song → **Play on…** → pick the device. It starts there, and the phone shows the remote. On the **web**, the 📺 button next to a film's file or an episode does the same, and the dialog becomes the remote.

**Music:** a song plays on through the list you started it from — long-press a song in an album, a playlist or an artist's songs, or use **Queue → Play on…** for the whole album / playlist (web: **＋ → 📺 Play on…** next to a song, or **＋ Queue / playlist → 📺 Play on…**). Another Delos app plays the list as its queue; a **TV** plays the songs one after the other by itself, and the remote gets ⏮ / ⏭ with *Next: …*. A song started on its own plays on through its album.

## The remote

**📡 Remote** in the app's top bar lists your online devices and what each one is playing. Controls:

- play / pause, seek, ±10 s / ±30 s, previous / next song, volume, stop;
- for videos: **subtitles** (pick a track or off), **subtitle delay** ±0.1 s (double-tap to reset), **audio track**, **next episode**, **full screen** and **Home** (closes the player and goes back to the start page).

Rename a device with **🪪** (e.g. *Living room PC*). Commands go through your server, so the phone and the TV don't need to be on the same Wi-Fi. A device appears while Delos is open on it.

!!! note "Full screen from the remote"
    Browsers only allow full screen after one click on that screen. If the remote's full-screen button doesn't work, click the page once.

## TVs without Delos

While the [desktop app](tv-dlna.md) runs its DLNA server at home, the smart TVs on its network appear on your phone too, as *"TV via PC name"*. **Play on…** → the TV plays the film from the PC, and the remote drives it: play/pause, seek, ±10/30 s, volume, stop, **next episode** and **audio track** (the TV can't switch tracks, so it restarts from the same spot with the track you chose, converted). Progress is saved as usual. Turn this off in the desktop app: *Settings → Share to TV (DLNA) → Show the TVs on your phone*.

Songs on a TV play one after the other whichever way they go — through the PC, straight from the phone, or through Delos Bridge (the bridge moves on by itself, even with the web page closed). The TV moves on when a song ends; pressing stop ends the list.

### Straight from the phone (no PC)

The **Android app** finds the TVs on its own Wi-Fi too, and plays on them **straight from the server**: the TV fetches the film itself with a token good for that one file (a few hours, read-only) — nothing passes through the phone, and no PC is needed. Sound the TV can't play is sent as the server's light AC3 stream (picture copied); a picture the TV can't play (e.g. 10-bit H.264) can't go this way — *Play on…* says so, play it through a PC. Close the app and the TV keeps playing; open it again and the remote and watch progress carry on. *Settings → Play on TV from this phone* (on/off, and which sound / picture your TV can't play). Admins can switch it off (and the AC3 stream for it) in the dashboard: *Play on TV without a PC*.

Many TVs' players (LG's among them) can't open **https** links — the TV says *Resource not found (716)*. So when the server uses https, the TV gets a plain **http** link to the same port (the server answers http there too); the link is for that one file, for 12 hours. Admins can turn this off (*…give TVs an http link*) or set the address TVs fetch from (*TV address*, e.g. a server at home on `http://192.168.1.10:8080`).

### Which way?

When a TV can be reached more than one way — a PC at home sees it **and** your phone does — *Play on…* shows it once and asks: **Through the PC** (it converts sound and picture the TV can't play on its graphics card, uses its TV copies; the PC has to stay on) or **Straight from the server**. It never picks for you, and the remote always shows which way is playing.

In the **browser**, [Delos Bridge](discord.md#tvs-from-the-browser-delos-bridge) does the same for the TVs on that computer's network.
