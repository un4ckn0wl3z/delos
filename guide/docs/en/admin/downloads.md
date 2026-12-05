# Downloads & torrents

Admins — and users with the **downloader** right — can put new media straight into a library. In the dashboard it's the **⬇ Downloads** tab; in the web app **⬇ Downloads** in the sidebar; in the app the **Downloads** tab.

```mermaid
flowchart LR
  L["Paste a link"] --> K{"Kind?"}
  K -->|"http(s)"| H["Server downloads<br/>(resumes after a restart)"]
  K -->|"magnet / .torrent"| RT["rtorrent<br/>downloads & seeds"]
  K -->|"YouTube"| Y["yt-dlp<br/>video or tagged audio"]
  L --> DUP{"Already have it?"}
  DUP -->|"yes"| W["⚠ Warn · Download anyway?"]
  H --> F[("Library folder")]
  RT --> F
  Y --> F
  F --> S["Scan → match → shows up"]
```

## Add a download

Paste a link, pick the **library** and an optional **folder**, then **Download**.

- **http(s) links** — the server downloads them itself, checks free space first, resumes after a restart, and rescans the library when done.
- **magnet links, `.torrent` links and `.torrent` uploads** — handed to **rtorrent**, which downloads straight into the library folder and keeps seeding. They're labelled `StreamMKV` in ruTorrent.
- **YouTube / YouTube Music** links and playlists — downloaded with yt-dlp. Into a **music** library you get the audio — **M4A** (as YouTube has it) or **MP3** (best VBR quality) — with title, artist, album and cover art; into a video library, the video (up to 1080p, mkv). A playlist goes into a folder named after it; for a video that's part of a playlist you can tick **Whole playlist**. **🔄 Update** on a finished playlist fetches only what was added since.

Only download what you have the right to.

### Duplicates

Before downloading, Delos checks for:

- **the same torrent** (by info hash) — if it's already in rtorrent, the download is refused and you're told where it is;
- **the same file or link**;
- **the same film or episode** already in a library of that type, even under another file name.

For the last two you can choose **Download anyway**. After a download is matched, other copies are listed on it as *⚠ Also in the library*.

## rtorrent

Delos finds rtorrent by itself in most cases (it reads `~/.rtorrent.rc` and checks common socket paths). If not, enter its address in **Downloads → rtorrent** — a socket path, `127.0.0.1:5000`, or a ruTorrent URL like `https://user:pass@host/rutorrent/plugins/httprpc/action.php` — and press **Test**.

The Docker image has rtorrent built in; the seedbox installer uses the one already running or offers a static one. http and YouTube downloads work without rtorrent.

## Managing torrents

Each torrent shows its state (Downloading, Seeding, Paused, Stopped, Finished, Checking), ratio, uploaded amount, speeds and peers. Its owner or an admin can **⏸ Pause / ▶ Resume**, **⏹ Stop seeding** and **🌱 Seed** again, **🔁 Recheck files**, see **Trackers & files**, and **Remove** — the torrent only (files stay) or the torrent **and its files**.

### For admins: all of rtorrent

**Torrents** lists *everything* in rtorrent, including torrents added outside Delos, with filters and the same actions, plus:

- **Seeding rule** — stop at a ratio and/or after N hours of seeding, then *stop seeding* or *remove the torrent (keep files)*. Each torrent can override it.
- **Speed limits** — global ↓ / ↑ KB/s (until rtorrent restarts; put `throttle.global_down.max_rate` / `throttle.global_up.max_rate` in `.rtorrent.rc` to keep them).
- **🧹 Find unused files** — lists files and folders in rtorrent's download folder (or any folder) that no torrent uses any more, with their sizes. Pick what to delete; each is checked again just before it goes. Libraries and Delos's own folders are never offered whole.

*Remove with data* only deletes the torrent's own files, never a library folder or your home folder.

## Personal libraries

Downloaders can create **their own libraries** under *Downloads → My libraries*: a name, a type (Movies / TV / Music / Other videos) and whether to **share it with everyone**.

- The folder is created at `<personal libraries folder>/<user>/<library>` — set the base folder in **⬇ Downloads → Personal libraries folder** (default `~/streammkv-libraries`).
- **Private** libraries are seen by their owner and admins; **shared** ones by everyone, labelled *from bob*.
- Owners can delete files in their own libraries; nobody can delete from someone else's.
- **Limits** per user (*Users → Limits*): max items and/or max GB. Downloads that would go over are refused, and a user with a limit can only download into their own libraries.
- Owners can **🎁 Give** a library to everyone; admins can change any library's owner with **Owner…**.

## Rules for downloaders

Downloaders only see the libraries they have access to, only they or an admin can cancel or remove their downloads, and they can't download from private or local network addresses.
