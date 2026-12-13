# Discord status

Show **Watching …** / **Listening to …** with the poster on your Discord profile while you play.

## In the desktop app

**Settings → Discord → Show on my Discord profile**. Discord must be running on the same computer. If the setting says *Turned off on this server by the admin*, ask your admin.

## In the browser (Delos Bridge)

A web page can't talk to the Discord app, so the web app goes through **Delos Bridge** — a small program (about 9 MB, no window) that runs on the same computer as Discord and listens only on `127.0.0.1:26481`.

1. Download `delos-bridge-…` for your system from the [latest release](https://github.com/un4ckn0wl3z/delos/releases/latest):
    - **Windows:** run it once. It copies itself to `%LOCALAPPDATA%\Programs\Delos Bridge`, starts with Windows and keeps running. Running a newer download the same way upgrades it.
    - **macOS / Linux:** `chmod +x delos-bridge-*` (macOS also `xattr -d com.apple.quarantine delos-bridge-*`), then `./delos-bridge-… -install` — it starts at login and now.
2. In the web app: **Chats → 🎮 Discord status** → turn it on → **Connect**. The bridge opens its own page asking *Let https://your-server set your Discord status?* → **Allow**. Chrome / Edge may also ask to let the site reach devices on your network — allow it (that's the bridge).

Only sites you allowed can set your status. The bridge's own page, `http://127.0.0.1:26481`, shows Discord's state and the allowed sites (with **Remove**), turns starting with the computer on or off, and stops the bridge. `delos-bridge -uninstall` stops it and takes it out of startup.

**Updates:** the bridge updates itself — a minute after it starts and then once a day it looks for a newer Delos release, downloads its own file, checks it against the SHA-256 GitHub lists for it (a file that doesn't match is thrown away), swaps it in and restarts. Paired sites and settings carry over. Turn it off, or **Check now**, on the bridge's page. A bridge older than this feature needs one manual update: download the new file and run it (Windows) or put it in place of the old one and run `-install` again (macOS / Linux).

**On a TV:** what you play on a TV from Delos also shows on Discord, with *📺 TV name* — from the desktop app (TVs through its DLNA server) and from the web app (TVs through Delos Bridge), when nothing is playing on that computer itself.

## What you play on your other devices

When nothing plays on the computer with Discord, the status shows what you play **anywhere else**: the phone app (music, films, a TV it drives), another computer, another browser. The newest thing that is playing wins; something paused only shows when nothing plays.

- **Desktop app:** *Settings → Discord → …and on my other devices* (on by default).
- **Browser:** *Chats → 🎮 Discord status → …and what I play on my other devices* (on by default). Delos Bridge then asks your server itself every 15 s, so it keeps working **with no Delos tab open**. It gets a token that can only read *what you play now* (90 days; void when your password changes or you sign out everywhere); the bridge's page shows *also what you play on your other devices* next to the site.

If both the desktop app and Delos Bridge run on the same computer, the bridge shows the other devices and leaves out what the desktop app there plays (that shows by itself) — nothing appears twice. Music covers stay as the Delos logo (they need a sign-in that Discord doesn't have); film posters show.

!!! warning
    It needs the web app on **https** (or `localhost`) — browsers don't let a plain-http page reach the bridge.

## TVs from the browser (Delos Bridge)

The same bridge also lets the web app play on the **TVs on this computer's network** — no PC app, no phone: *Play on…* → **📺 set up** → turn on *Find the TVs through Delos Bridge*. The TVs then show up in *Play on…* (and on your other devices' remotes) as **straight from the server, via this browser**; the TV fetches the film from the server itself with a token for that one file, and the page passes pause / seek / volume on while it's open. Sound the TV can't play goes as the server's AC3 stream; a picture it can't play needs a PC at home (the same lists as the apps, set in that dialog). A site can only send a TV its own files.

## Subtitle translation on your PC

An admin can also let the bridge translate subtitles with Ollama on the same computer: see [Subtitle translation → Connect your PC](../admin/subtitles.md#pc). The bridge's page then says *translates its subtitles with Ollama on this computer* under that site.

## For admins

**⚙ Settings → Discord** in the dashboard sets the **Application ID**, the two **buttons** people see on the profile (*Open this film / song on the web*, *Visit the web app*, *Get Delos*, *Join our Discord* or none), and an optional **Join our Discord** invite link shown to users. **Turn off for everyone** disables the status on this server. See [Settings](../admin/settings.md#discord).
