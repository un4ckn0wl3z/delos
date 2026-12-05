# Snapshots & moving servers

A **snapshot** is all of Delos's data in one file — like a VM snapshot. Make one before a big change, keep automatic ones as backups, restore any of them, or carry one to a new server.

**⚙ Settings → 💾 Snapshots** in the dashboard.

## What's in a snapshot

| In it | Not in it |
|---|---|
| users and roles (password hashes), settings, libraries, watch progress and track choices, volume boosts | **your media files** |
| chat and its files, playlists, watchlists, parties, requests, announcements, ranking stats | caches that are rebuilt (subtitles, seek-bar previews, lyrics, trailers) |
| metadata edits and matches (the library index), profile pictures, the sign-in page logo | Delos's own copies of ffmpeg, yt-dlp, Deno |
| HTTPS certificates, Let's Encrypt settings, the key that signs sign-ins | the Docker image's rtorrent session, other snapshots |
| posters and covers — only *with artwork* | |

It's a normal `.tar.gz`: a `manifest.json` (when, where, which Delos version, which libraries and folders) and a `data/` folder.

!!! warning "Keep snapshots private"
    A snapshot holds password hashes, chat, keys and certificates. Treat it like a password.

## Make one

Press **📸 Make a snapshot**. Tick **with artwork** to include posters and covers (bigger, but nothing has to be fetched again after a restore). It's saved on the server and shows up in the list.

Each snapshot in the list shows when it was made, its kind, the server and Delos version it came from, what's in it and its size, with:

- **⬇** — download it to your computer,
- **↺ Restore…** — see [Restore](#restore),
- **🗑** — delete it.

Kinds: **📸 manual** (made by you), **⏱ automatic**, **↺ before a restore** (made by Delos just before a restore), **⬆ uploaded**.

## Automatic snapshots

In the **Automatic** row:

- **every** — *off*, 6 hours, 12 hours, a day, 3 days or a week;
- **keep the newest** — older automatic snapshots are deleted (default 7);
- **with artwork**;
- **in** — the folder they're saved in. Empty = `<data>/backups`. Pick another disk with **Browse…** to keep them away from the data they protect.

Snapshots you make yourself and uploaded ones are never deleted automatically. Delos also keeps the 3 newest *before a restore* snapshots.

## Purge

**🧹 Purge…** deletes many at once: all *automatic* ones, all *before a restore* ones, or *every* snapshot — optionally only those older than N days.

## Restore

**↺ Restore…** on any snapshot:

1. **Where are the media folders on this server?** Each library folder from the snapshot is listed with ✓ (it's here) or ⚠ (not here). If the media moved, type or **Browse…** to its new place. One row can cover many libraries (everything under it follows), and personal libraries follow their root folder.
2. **Also restore the HTTPS certificates and keys** — leave it ticked on the same server; untick it on a server with another address.
3. **↺ Restore**.

Delos then:

- saves the current state as a **before a restore** snapshot (so a restore can itself be undone),
- checks that every library folder exists (if not, it lists them and offers **Restore anyway**),
- restarts and puts the snapshot in place before anything loads.

Sign in again with an account **from the snapshot**. This server's own rtorrent address and snapshot settings are kept.

!!! note
    On a platform where the server can't restart itself, the snapshot is put in place the next time you start the server.

## Move to a new server

```mermaid
flowchart LR
  A["Old server:<br/>📸 Make a snapshot<br/>⬇ Download"] --> B["New server:<br/>install Delos"]
  B --> C["Copy the media over<br/>(rsync, FTP, disk…)"]
  C --> D["⬆ Upload the snapshot"]
  D --> E["↺ Restore — map each<br/>old folder → new folder"]
  E --> F["Sign in with your<br/>old account ✓"]
```

1. **On the old server:** **📸 Make a snapshot** (with artwork) and **⬇** download it.
2. **Install Delos** on the new server ([Install](../get-started/install.md)) and sign in with the admin it creates.
3. **Copy your media** to the new server — `rsync`, FTP, a disk, however you like. Snapshots never carry media.
4. **⚙ Settings → 💾 Snapshots → ⬆ Upload a snapshot…**
5. **↺ Restore…** — map each old folder to where the media is now, e.g. `/home/old/torrents/Movies` → `/srv/media/Movies`. Untick the certificates if the new server has another address.
6. After the restart, sign in with your **old** admin account. Users, progress, playlists, chat, requests and edits are all there, pointing at the new folders.

If the address stays the same (e.g. you moved your domain to the new machine), people's apps keep working without signing in again.
