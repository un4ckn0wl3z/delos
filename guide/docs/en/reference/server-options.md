# Server options

Set them as command-line flags or environment variables (on a seedbox install they're in `~/streammkv/streammkv.env`; in Docker under `environment:`).

| Flag | Environment | Default | |
|---|---|---|---|
| `-root` | `STREAMMKV_ROOT` | Linux `.` · Windows *Videos* · macOS *Movies* | folder of the first library (later ones are added in the dashboard) |
| `-listen` | `STREAMMKV_LISTEN` | `:8090` | address and port |
| `-user` / `-pass` | `STREAMMKV_USER` / `STREAMMKV_PASS` | `admin` / made up and printed | the first admin (only while no users exist) |
| `-secret` | `STREAMMKV_SECRET` | random, saved in `<data>/secret.key` | key that signs sign-in tokens |
| `-ffmpeg` / `-ffprobe` | `STREAMMKV_FFMPEG` / `STREAMMKV_FFPROBE` | from PATH (or Delos's copy) | |
| `-ext` | `STREAMMKV_EXT` | `.mkv,.mp4,.m4v,.avi,.webm,.mov,.ts,…` | video file extensions |
| `-cache` | `STREAMMKV_CACHE` | Linux `~/.cache/streammkv` · others: the user cache folder `/Delos` | subtitle and preview cache |
| `-data` | `STREAMMKV_DATA` | Linux: same as the cache · Windows `%AppData%\Delos` · macOS `~/Library/Application Support/Delos` | users, settings, progress, libraries, … |
| `-max-streams` | `STREAMMKV_MAX_STREAMS` | `3` | starting value of the *Transcodes* limit |
| `-tls` | `STREAMMKV_TLS` | `on` | https on the same port (`off` to disable) |
| `-tls-cert` / `-tls-key` | `STREAMMKV_TLS_CERT` / `STREAMMKV_TLS_KEY` | — | your own certificate (reloaded when the file changes) |
| | `STREAMMKV_TLS_HOSTS` | — | extra names / IPs for the built-in certificate, comma-separated |
| | `STREAMMKV_ACME_DOMAINS`, `STREAMMKV_CF_TOKEN`, `STREAMMKV_ACME_EMAIL` | set in the dashboard | Let's Encrypt via Cloudflare DNS; override the dashboard |
| | `STREAMMKV_ACME_DIRECTORY` | Let's Encrypt | another ACME server, or `staging` |
| | `STREAMMKV_RTORRENT` | found automatically | rtorrent's address (socket path, `host:port`, `scgi://…` or a ruTorrent URL) |
| | `STREAMMKV_YTDLP` / `STREAMMKV_YTDLP_JS` | Delos's own copy | your own yt-dlp / JavaScript runtime |
| | `STREAMMKV_UPDATE_REPO` | `un4ckn0wl3z/delos` | GitHub repo to update from (forks) |

## Docker only

| Environment | |
|---|---|
| `PUID` / `PGID` | the user that owns files Delos and rtorrent write |
| `TZ` | time zone, e.g. `Asia/Bangkok` |
| `RTORRENT=0` | don't run the built-in rtorrent |

## Ports

| Port | For |
|---|---|
| the web port (`8090` by default) | web app, apps, API — http and https |
| FTP port + passive range | the [FTP server](../admin/settings.md#ftp), if you turn it on |
| `50000`, `6881/udp` | the Docker image's rtorrent peers |
| `26481` on `127.0.0.1` | [Delos Bridge](../apps/discord.md#in-the-browser-delos-bridge) on your own computer |
| UDP `1900`, TCP `58200` | the desktop app's [DLNA server](../apps/tv-dlna.md) on your home network |
