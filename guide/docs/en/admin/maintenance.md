# Updates, data & backups

## Updates

- **The server** checks GitHub every 6 hours. With **Auto-update** on (the default; the box at the top of the dashboard) it downloads the new version, checks it against `SHA256SUMS`, swaps it in and restarts itself with the same process ID — only while nobody is streaming. **Check now** / **Update now** do it by hand. The previous version is kept as `streammkv.old`.
- **Docker:** `docker compose pull && docker compose up -d` (self-update is off inside Docker).
- **The web app** is part of the server and updates with it.
- **The apps** check for updates themselves — see [Install the apps](../apps/install-apps.md#updates).

Every release is on the [releases page](https://github.com/un4ckn0wl3z/delos/releases).

## Restart

**↻ Restart** in the dashboard (when the server can restart itself), `~/streammkv/run.sh restart` on a seedbox, or `docker compose restart`.

## Where things live

Everything Delos keeps is in the **data folder** (`-data` — by default `~/.cache/streammkv` on Linux, `%AppData%\Delos` on Windows, `~/Library/Application Support/Delos` on macOS, `/data` in Docker):

| File / folder | What |
|---|---|
| `users.json` | accounts (passwords hashed) |
| `settings.json` | dashboard settings |
| `libraries.json` | libraries |
| `progress.json` | everyone's watch positions, track choices and volume boost |
| `crashes/` | [crash reports](crash-reports.md) from the apps |
| `traffic_history.json` | [traffic history](dashboard.md#traffic-history) per user, per day |
| `secret.key` | the key that signs sign-in tokens |
| `index/`, `covers/` | library scans and artwork (can be rebuilt) |
| `tls/` | certificates (built-in and Let's Encrypt) |
| `bin/` | Delos's own copies of ffmpeg, yt-dlp, Deno |
| `login-logo` | the sign-in page logo, if you uploaded one |
| chat, playlists, parties, requests, stats… | more JSON files next to these |

Your media is never changed, except by downloads, deletes in personal libraries, FTP uploads and *Remove with data*.

Most changes are written at once; busy ones are batched (watch progress every 2 s, the music state every 10 s, parties every 20 s, ranking stats every minute) and written before an update restart or a stop.

## Backups

Use **[Snapshots](snapshots.md)** — the whole data folder in one file, on demand or on a schedule, restorable with one click, and the way to move to a new server.

By hand: copy the data folder (files are written atomically, so it's safe while the server runs), except `bin/`, `tmp/` and the caches.

## Speed and size

- JSON replies over 1 KB are gzipped (a big library list shrinks by ~90 %).
- Library lists carry an ETag, so unchanged lists aren't sent again.
- Text subtitles and seek-bar previews are cached after their first use.

## Limitations

- The first time a text subtitle is opened, the server reads the whole file to extract it (tens of seconds for a 20 GB file); after that it's cached.
- *Server remux* seeks to the nearest keyframe before the point you chose (usually 2–10 s earlier).
- Transcoding 4K or burning in subtitles uses a lot of CPU — on a weak seedbox set *Max height* to 720p and the *Transcodes* limit to 1.
- In-browser playback needs a recent browser with WebCodecs and https; HEVC needs a hardware decoder.
