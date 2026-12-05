# Get started

This part is for whoever runs Delos — usually one person who sets it up on a seedbox, a VPS or a home computer, and then invites family and friends.

```mermaid
flowchart LR
  A["1 · Install the server"] --> B["2 · Sign in to /admin"]
  B --> C["3 · Add libraries<br/>+ TMDB key"]
  C --> D["4 · Add users / roles"]
  D --> E["5 · HTTPS & your domain"]
  E --> F["6 · Share the address<br/>and the apps"]
```

1. **[Install the server](install.md)** — Docker, a one-line installer for seedboxes without root, or a script you run from your PC.
2. **[First steps](first-steps.md)** — the first admin, your libraries, the TMDB key for posters, and accounts for everyone else.
3. **[HTTPS and your domain](https.md)** — the built-in certificate, a free Let's Encrypt certificate through Cloudflare, or a reverse proxy.

!!! info "Just want to watch?"
    If someone already runs a Delos server for you, skip this part. You need the server's **address**, a **user name** and a **password** — then go to [Watch & listen](../watch/index.md) or [install the app](../apps/install-apps.md).

## What you need

| | |
|---|---|
| **A computer that stays on** | A seedbox, a VPS, a home server or your own PC — Linux, Windows or macOS (x64 or ARM); Docker works everywhere. |
| **Your media** | Folders of films, series, music or other videos on that computer. |
| **ffmpeg** | Included in the Docker image and fetched by the installers. Delos can also install and update it for you ([Tools](../admin/settings.md#tools)). |
| **Optional** | A free [TMDB](https://www.themoviedb.org/settings/api) API key (posters and info), rtorrent (torrent downloads), a domain on Cloudflare (a trusted HTTPS certificate). |
