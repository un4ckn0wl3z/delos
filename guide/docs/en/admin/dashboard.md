# The admin dashboard

Open `https://<server>:<port>/admin` (or **🛡** in the web app's sidebar). Users who aren't admins only get a *My account* page there, to change their password.

At the top: the **version box** (current version, **Auto-update**, **Check now**, **Update now** when one is ready), and the buttons **↻ Restart** (when the server can restart itself), **Change password** and **Log out**.

The dashboard has six tabs and remembers the last one (`/admin#users` opens a tab directly):

| Tab | What's in it |
|---|---|
| 📊 **Overview** | Cards, announcements, watching now, connections and limits, recently watched |
| 📚 **Libraries** | [Libraries](libraries.md) and [Metadata (TMDB)](libraries.md#metadata-tmdb) |
| 🙋 **Requests** | Everyone's [requests](../together/requests.md), with status, notes, votes and filters |
| ⬇ **Downloads** | [Downloads, rtorrent, torrents, seeding rule, speed limits](downloads.md) |
| 👥 **Users & roles** | [Roles and users](users-roles.md) |
| ⚙ **Settings** | [Open house](open-house.md), [snapshots](snapshots.md), [sign-in page, tools, features, chat files, ranking data, FTP, Discord, HTTPS](settings.md) |

## Overview

### Cards

| Card | Shows |
|---|---|
| **Users** | how many accounts |
| **Library** | files and total size |
| **Disk** | free space on the media disk |
| **Streams** | open streams, and how many transcode / light slots are in use |
| **Uptime** | how long the server has run, and its memory |
| **Traffic** | live upload ↑ and download ↓ speed, data sent since start, a graph of the last minutes and the peak |
| **ffmpeg** | the ffmpeg version and the subtitle cache size |

!!! info "About the traffic monitor"
    Traffic is counted on the server's own connections, so it's what really crosses the network (all of the web app, apps and API — not FTP). It costs next to nothing: a counter is added to on each read and write, and speeds are worked out every 2 seconds (shown as a 6-second average).

### 📣 Announcements

Post a message to users — see [Settings → Announcements](settings.md#announcements).

### Watching now

Everyone with a player open: who, what (🎬 / 🎵), position, ▶ playing or ⏸ paused, and which app. [Open-house](open-house.md#seeing-what-guests-watch) guests are here too, one row per browser (*🎪 guest 1 · address · browser*).

### 🕹 Players {#players}

Every app and web page that's signed in and open right now, whoever it belongs to — what it's playing, where, ▶ / ⏸ and its volume — and you can drive it like a [remote](../apps/remote.md):

- **⏸ / ▶**, **⏪ 10 s**, **⏩ 30 s**, **🔉** (quieter), **⏹** stop, **💬** send a message to that screen.
- **⋯** for the rest: go to a time, set the volume, change the audio track or subtitles, next episode, full screen, close the player — and a message.

Whatever you do shows on their screen with your name (*“⏸ Paused by admin”*), so nothing happens unexplained; a message shows as *📣 admin: …* for a few seconds (on the apps with ✕ to close). A row that's greyed out hasn't been heard from for a while — the page was probably closed. Open-house guests aren't listed (they aren't signed in). It costs nothing extra: the apps and pages already tell the server what they're playing, and the commands go the way chat does.

### Connections

The open streams: user, file, **mode** (`direct`, `copy`, `transcode`, `audio-transcode`, `download`…), **Speed** of that connection right now (hover for the data sent), client and how long ago it started.

**Limits** (apply at once, no restart):

| Limit | Counts | Default |
|---|---|---|
| **Transcodes** | re-encoding video (Transcode mode, DVB subtitle burn-in) — CPU heavy; a typical seedbox manages 1–2 at 1080p | 3 |
| **Light streams** | ffmpeg work that doesn't re-encode video: server remux, music converted on the fly | 10 |
| **Per user** | different videos one person can watch at once, in any mode (including the app's Direct play). Music doesn't count, admins are never limited. Guests in [Open house](open-house.md) each count separately. | 0 = unlimited |

When a limit is reached, the player says why (e.g. *"The server is busy: 2 of 2 transcodes running — try Direct mode"*).

### Traffic history {#traffic-history}

What the server sent, **per user**, split into **video** (playback, subtitles, previews), **music**, **download** (saving files) and **other** (pictures, the library, the web app). Pick **Today**, **7 days**, **30 days**, **This month**, **Last month** or **13 months** (by month): a bar chart of each day (or month) and a table with each user's total and share. On a phone the split shows under each total.

- It's counted as it's sent (one addition per write), kept in memory and saved once a minute in `traffic_history.json` — 13 months are kept. Days are the server's time.
- Open-house guests count under the guest account; **—** is what was sent before signing in (the web app itself, the sign-in page).
- It counts what Delos sends, after compression — not FTP, not what the torrent client uploads. The live **Traffic** card above counts the whole connection, so the two can differ a little.
- **🗑 Clear history…** starts counting again from now.

### Recently watched

What people watched lately.
