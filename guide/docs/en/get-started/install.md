# Install the server

Pick the way that fits your machine. All of them give you the same Delos.

| Platform | Server file |
|---|---|
| Linux x64 / ARM64 (seedbox, VPS, Raspberry Pi, NAS) | `streammkv-linux-amd64` / `streammkv-linux-arm64`, or the Docker image |
| Windows 10/11 (x64 / ARM) | `delos-server-windows-amd64.exe` / `delos-server-windows-arm64.exe` |
| macOS 11+ (Apple Silicon / Intel) | `delos-server-macos-arm64` / `delos-server-macos-amd64` |
| Anything with Docker | `ghcr.io/un4ckn0wl3z/delos` (linux/amd64, linux/arm64) |

!!! note "Torrents on Windows and macOS"
    rtorrent is a Linux program. On Windows and macOS, http and YouTube downloads work as usual; for torrents, point Delos at an rtorrent on another machine (*Downloads → rtorrent*).

=== "🐳 Docker"

    The image has the server, ffmpeg and a built-in rtorrent, for `linux/amd64` and `linux/arm64`.

    ```bash
    curl -O https://raw.githubusercontent.com/un4ckn0wl3z/delos/main/docker-compose.yml
    # edit: /path/to/media → your media folder, PUID/PGID → your user (run `id`)
    docker compose up -d
    docker compose logs delos          # the first start prints the admin password
    ```

    Then open `http://<host>:8090`.

    Without compose:

    ```bash
    docker run -d --name delos -p 8090:8090 -p 50000:50000 -p 6881:6881/udp \
      -e PUID=$(id -u) -e PGID=$(id -g) -e TZ=Asia/Bangkok \
      -v ./data:/data -v /path/to/media:/media ghcr.io/un4ckn0wl3z/delos:latest
    ```

    | | |
    |---|---|
    | `/media` | your media — the first library points here; add more in the dashboard (anywhere under `/media`, or mount more folders) |
    | `/data` | users, settings, watch progress, chat, caches and the built-in rtorrent's session |
    | `PUID` / `PGID` | files Delos and rtorrent write belong to this user |
    | `STREAMMKV_USER` / `STREAMMKV_PASS` | the first admin (only used while there are no users yet; otherwise a random password is printed in the log) |
    | `RTORRENT=0` | don't run the built-in rtorrent; `STREAMMKV_RTORRENT=scgi://host:5000` (or a socket path / http URL) uses another one |
    | ports | `8090` web app + API · `50000` and `6881/udp` for the built-in rtorrent's peers |

    **Updating:** `docker compose pull && docker compose up -d`. (The dashboard's self-update is off inside Docker.)

=== "🌱 Seedbox (no root)"

    On the seedbox, one line downloads Delos and a static ffmpeg, picks a free port, makes a password, starts the server and adds an autostart entry:

    ```bash
    curl -fsSL https://raw.githubusercontent.com/un4ckn0wl3z/delos/main/deploy/install.sh | MEDIA_ROOT=~/torrents bash
    ```

    It prints the address, user name and password at the end. Running it again upgrades to the latest release and keeps the port and password.

    - Manage it with `~/streammkv/run.sh start | stop | restart | status`.
    - Settings live in `~/streammkv/streammkv.env`.
    - **rtorrent:** if the seedbox already runs rtorrent (almost all do), Delos finds and uses it. If there is none, the installer offers a static rTorrent that needs no root, downloads into `<media>/downloads` and is started and watched by `run.sh`. Answer ahead with `INSTALL_RTORRENT=1` (or `0`).

=== "💻 From your PC"

    The deploy script asks for the seedbox host, SSH user and port, your media folder and an optional port, then installs or upgrades over SSH. You only type the SSH password, and it remembers your answers.

    - **Windows 10/11:** download [`deploy.cmd`](https://github.com/un4ckn0wl3z/delos/blob/main/deploy/deploy.cmd) and double-click it (it uses Windows' built-in OpenSSH).
    - **Linux / macOS:** download [`deploy.sh`](https://github.com/un4ckn0wl3z/delos/blob/main/deploy/deploy.sh) and run `bash deploy.sh`.

    At the end it prints the address, user name and password. Run it again any time to upgrade.

=== "🪟 Windows"

    1. Download `delos-server-windows-amd64.exe` (or `-arm64.exe` for Windows on ARM) from the [latest release](https://github.com/un4ckn0wl3z/delos/releases/latest). Windows may warn that it's from an unknown publisher: *More info → Run anyway*.
    2. Put it in a folder of its own and run it. Allow it on your network when Windows Firewall asks.
    3. The window shows the **first admin's password** — sign in at `http://localhost:8090/admin`. Your **Videos** folder becomes the first library.
    4. **⚙ Settings → Tools → ffmpeg → Install** downloads ffmpeg for you.

    Data lives in `%AppData%\Delos`. Options go after the file name, e.g. `delos-server-windows-amd64.exe -root D:\Movies -listen :8090`.

    **Start with Windows:** Task Scheduler → *Create Task* → *Run whether user is logged on or not*, trigger *At startup*, action: the `.exe` (with its options). Updates and **↻ Restart** work from the dashboard.

=== "🍎 macOS"

    1. Download `delos-server-macos-arm64` (Apple Silicon) or `delos-server-macos-amd64` (Intel) from the [latest release](https://github.com/un4ckn0wl3z/delos/releases/latest).
    2. In Terminal:

        ```bash
        brew install ffmpeg                       # Delos needs ffmpeg
        chmod +x delos-server-macos-arm64
        xattr -d com.apple.quarantine delos-server-macos-arm64   # it isn't notarized
        ./delos-server-macos-arm64
        ```

    3. It prints the **first admin's password** — sign in at `http://localhost:8090/admin`. Your **Movies** folder becomes the first library.

    Data lives in `~/Library/Application Support/Delos`. **Start at login:** a LaunchAgent, e.g. `~/Library/LaunchAgents/dev.delos.server.plist` with `ProgramArguments` set to the binary and `RunAtLoad` / `KeepAlive` true, then `launchctl load ~/Library/LaunchAgents/dev.delos.server.plist`. Updates and **↻ Restart** work from the dashboard.

=== "🛠️ By hand"

    ```bash
    mkdir -p ~/bin ~/streammkv && cd ~/streammkv
    # 1) the server: streammkv-linux-amd64 (or -arm64) from the latest release
    curl -LO https://github.com/un4ckn0wl3z/delos/releases/latest/download/streammkv-linux-amd64
    chmod +x streammkv-linux-amd64

    # 2) a static ffmpeg + ffprobe
    curl -L -o ffmpeg.tar.xz https://johnvansickle.com/ffmpeg/releases/ffmpeg-release-amd64-static.tar.xz
    tar xf ffmpeg.tar.xz && cp ffmpeg-*-static/ffmpeg ffmpeg-*-static/ffprobe ~/bin/ && rm -rf ffmpeg-*-static ffmpeg.tar.xz

    # 3) run it
    STREAMMKV_PASS='change-me' ./streammkv-linux-amd64 \
      -root ~/downloads -user me -listen :8090 \
      -ffmpeg ~/bin/ffmpeg -ffprobe ~/bin/ffprobe
    ```

    Keep it running without systemd with `nohup … &` or `screen`, and add `@reboot …` to `crontab -e` so it starts after a reboot. All flags are listed in [Server options](../reference/server-options.md).

## After installing

1. Open the address it printed — `http://<server>:<port>` — and sign in with the admin user name and password.
2. Continue with **[First steps](first-steps.md)**.

!!! tip "http and https on the same port"
    Delos answers both `http://` and `https://` on the same port. Browsers need https to play files in the browser, so read [HTTPS and your domain](https.md) next.

## Updates

- **Seedbox / by hand:** the server checks GitHub every 6 hours. With *Auto-update* on (the default, in the dashboard) it downloads the new version, checks it against `SHA256SUMS`, swaps it in and restarts itself — only while nobody is streaming. **Update now** in the dashboard does it at once.
- **Docker:** `docker compose pull && docker compose up -d`.
- **Web app:** part of the server — it updates with it.
- **Apps:** see [Install the apps](../apps/install-apps.md#updates).
