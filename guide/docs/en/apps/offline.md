# Offline

The app can play without the server, from two clearly separate places in the **Offline** tab.

## ☁️ Downloaded from the server

If the admin gave you the **offline** permission (admins always have it):

- **Films and episodes:** long-press → **Download to this device**. Downloads run in the background with a notification and can be paused and resumed. Downloaded posters get a 📥 badge.
- **Music:** long-press a song → **Save to this device**, or **Save** on an album, artist or playlist. Saved songs show ✓.
- **Save while playing:** **Play and save offline** (long-press menu, or ⤓ next to Play) saves the file while it plays, so next time it plays from the device. *Offline → ⚙ → Save while playing* does it for everything you play (off by default). The admin can turn this off per user.

Things you saved play from the device even when you're online (the player shows **LOCAL**), and your progress is sent to the server when it's reachable. **Remove from this device** frees the space — the file stays on the server.

## 📁 My folders

Add any folder of your own videos on the device — as *Movies*, *TV series* or *Other videos*. Delos reads the file names like the server does and fetches posters from TMDB: through the server when you're signed in (no key needed), or with your own TMDB key (*Offline → ⚙*) when you're not.

On iPhone / iPad, the folder is the app's own *Files → On My iPhone → Delos → My Videos*.

The offline player reads PGS, VobSub and ASS subtitles straight out of the MKV — no server needed.

## Finding a saved video {#find}

**Videos from server** and **My folders** have a search box, **All · Movies · Series · Continue watching**, and an order: name, year, recently saved, or size (biggest first — handy for making room).

## Saved music {#music}

**Offline → Music** has a search box and **Albums**, **Artists**, **Songs** (sorted by artist, album artist, title or recently saved) and **Playlists** — your playlists, kept whenever the app is online, with the songs of them saved on this device, in their order. All of it plays with no server.

## Removing several at once {#select}

**Select** (☑) on **Videos from server**, **Music** or **My folders**, then tap what to remove — a film, a whole series, a whole album — or **Select all**, and **Remove**. Downloads just leave this device (they stay on the server); in **My folders**, **Delete** deletes the files themselves, after asking.

## Where downloads go

*Offline → ⚙ Offline settings*:

- **Inside the app** (private, the default).
- **Android:** the app's folder on the device storage or SD card (`Android/data/dev.un4ckn0wl3z.streammkv/files/Delos` — visible over USB and in file managers; Android removes it when the app is uninstalled).
- **iPhone / iPad:** the app's folder in Files.
- **Windows, macOS, Linux:** any folder.

New downloads go to the new place; earlier ones stay where they are.

## Offline mode

On the sign-in screen choose **Use offline — without a server**: the app opens straight to the offline library from then on. If the server can't be reached while you're signed in, the error screen has an **Offline library** button. Music plays offline with lock-screen controls too.
