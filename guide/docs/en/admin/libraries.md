# Libraries & metadata

**📚 Libraries** in the dashboard. Add as many libraries as you like, anywhere on the server.

## Library types

| Type | What you get |
|---|---|
| **Movies (TMDB)** | Matched to TMDB from the file or folder name (e.g. `Children.of.Men.2006.1080p…`): poster, backdrop, overview, genres, rating, director, cast, trailers. Several files of one film are grouped as *versions*. |
| **TV series (TMDB)** | `S01E02`, `1x02` and `Season N/` folders are recognised: show info, season tabs, episode titles, stills and overviews, *Next up*. |
| **Music** | `.mp3 .flac .m4a .ogg .opus .wav .wma …`, tags read from the files. Browse by album, artist, genre or song. Covers: `cover.jpg` / `folder.jpg`, then the picture in the file, then MusicBrainz / Cover Art Archive. |
| **Other videos** | A plain folder browser with no matching — home videos, courses, anything. |

## Add a library

1. Name it, pick the type, press **Browse…** and choose the folder.
2. **Add library**. It's scanned straight away.

Each library row has:

- **Scan** — look for new and removed files now (otherwise every 30 minutes).
- **Refresh metadata** — match everything again from scratch.
- **Edit** — name, type, folder and **Exclude folders**.
- **Owner…** — make it a library of the server (🌐 everyone) or give it to a user as their personal library, and choose whether it's **shared with everyone**.
- **Delete** — removes the library from Delos (the files stay on disk).

### Exclude folders

Under **Edit → Exclude folders**, one entry per line (or **Add folder…**):

- `Extras/Featurettes` (with a `/`) — that one folder.
- `Sample` or `Behind*` — any folder with that name, at any depth.

Excluded folders are left out of every list, and their files can't be played.

### Naming tips

- **Films:** `Title (Year)/Title.Year.quality.mkv` or `Title.Year.….mkv`.
- **Series:** `Show/Season 1/Show.S01E02.mkv` — `S01E02`, `1x02` and `Season N` folders all work.
- **Music:** good tags matter more than names; put `cover.jpg` in each album folder.
- **Lyrics:** a `.lrc` file next to the song with the same name (`03 - Song.lrc`).
- **Subtitles for TVs:** an `.srt` next to the video with the same name.

When a match is wrong anyway, fix it in the web app with **✎ Edit** — see [Fixing & organising](../watch/library-tools.md).

## Metadata (TMDB)

**📚 Libraries → Metadata**:

- **TMDB API key** — a free v3 key or a v4 read token from themoviedb.org.
- **Language** for titles and overviews — English, ไทย, 日本語, 한국어, 中文, Français, Deutsch, Español… When there's no text in that language, English is used.
- **Test** checks the key and whether the server reaches TMDB and MusicBrainz, whether this browser loads poster images, and how many items in each library have artwork. It lists titles that weren't matched and warns about libraries that will never get metadata (type *Other videos*). You can test a key before saving it.

Without a key, films and series still play — just without posters and info. Results are cached in `<data>/index/` and covers in `<data>/covers/`, so a rescan only looks up new titles.

### Pictures kept on the server {#pictures-kept-on-the-server}

Every TMDB picture the libraries use — posters, backdrops, cast photos, episode pictures — is copied to `<data>/tmdb-images/`. Browsers and the apps get them from the server, not from TMDB, so the library still looks right when TMDB is down or the server has no internet.

- New pictures are copied in the background after each scan, one at a time. Until a picture is copied, it's fetched the first time someone sees it.
- Under **Metadata** you see how many are kept and how much space they take, and **Copy now**. If TMDB can't be reached, the copying stops and tries again after the next scan.
- Browsers keep each picture for a year; the apps keep them on the device, so they show even with no connection to the server.
- Pictures given as a URL in an [edit](../watch/library-tools.md#fix-a-wrong-poster-or-title) are kept the same way.
- In a [snapshot](snapshots.md) they're part of *with artwork*.

## Who sees which library

- **Roles** give a set of libraries to their members — see [Users, roles & permissions](users-roles.md).
- A user **without a role** sees the libraries ticked for them (*Users → Libraries*; all by default).
- **Personal libraries** belong to one user; private ones are seen by the owner and admins only, shared ones by everyone (labelled *from bob*).
- Admins see everything.
