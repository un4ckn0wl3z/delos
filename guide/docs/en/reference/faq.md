# FAQ & troubleshooting

## Watching

??? question "The browser shows a certificate warning."
    The server uses its built-in certificate. Click *Advanced → Proceed* once, or install the certificate from `https://<server>:<port>/tls`. The real fix is a free trusted certificate on your own domain — see [HTTPS](../get-started/https.md).

??? question "The player says *remux · server* or *transcode* instead of *direct · in browser*."
    In-browser playback needs **https**, a recent browser with WebCodecs, and a device that can decode the video (HEVC needs hardware support). Open the https address, update the browser, or use the [app](../apps/index.md), which plays everything as it is.

??? question "It stutters or keeps buffering."
    Your connection can't keep up with the file's bitrate. In the web app choose *Video → Server transcode* and a lower *Max height*; in the app, ⚙ → *Transcode 720p*. In the app you can also raise *Settings → Streaming buffer*.

??? question "\"The server is busy\" / \"You're already watching 1 video at once\"."
    The admin's stream limits were reached. Try *In browser* or *Direct* mode (no server work), close another player, or ask your admin.

??? question "Subtitles are out of sync."
    Use **Sub delay** (− / +, or ++z++ / ++x++). The setting is per file.

??? question "A film is quiet."
    Turn on **Boost** (×1.5 … ×5) next to the audio track, or press ++b++. It's remembered for that film. See [Volume boost](../watch/player.md#volume-boost).

??? question "The surround track stutters on my phone."
    In the app: *Settings → Playback → Stereo audio (downmix 5.1 / 7.1)*.

??? question "Wrong poster or title."
    Ask an admin or editor to fix it with **✎ Edit** — see [Fixing & organising](../watch/library-tools.md).

## Accounts

??? question "I forgot my password."
    Ask an admin: *Users → Reset password*. Admins on the seedbox can also run `~/streammkv/run.sh user passwd NAME`.

??? question "I don't see a library my friend sees."
    Libraries are given per user or through roles. Ask the admin.

??? question "I don't see ⬇ Downloads."
    Only admins and users with the **downloader** right can add downloads. See [Permissions](permissions.md).

## Apps

??? question "Android says \"App not installed\" when updating."
    Uninstall the old app first, then install the new APK. Your progress is on the server.

??? question "Delos on my iPhone stopped opening."
    Apps from a free Apple ID expire after 7 days. Refresh Delos in SideStore / AltStore.

??? question "macOS says the app is damaged or from an unidentified developer."
    Run `xattr -dr com.apple.quarantine /Applications/Delos.app` once, or *System Settings → Privacy & Security → Open Anyway*.

??? question "My TV doesn't see the desktop app."
    Both must be on the same network. On Windows allow Delos on *Private networks*; on Linux allow UDP 1900 and TCP 58200. See [Your TV](../apps/tv-dlna.md).

## Running the server

??? question "Where's the admin password after installing?"
    At the end of the installer's output, or `docker compose logs delos`. Set your own with `STREAMMKV_PASS` before the first start, or reset it with `run.sh user passwd NAME`.

??? question "No posters."
    Add a TMDB key in *Libraries → Metadata* and press **Test**. Libraries of type *Other videos* never get posters.

??? question "Torrents don't work."
    Check *Downloads → rtorrent → Test*. Enter rtorrent's address by hand if it isn't found. http and YouTube downloads work without rtorrent.

??? question "YouTube downloads fail."
    YouTube changes often. *Settings → Tools → yt-dlp → Check / Update* (and Deno). Then try again.

??? question "How do I let everyone watch for an event?"
    [Open house](../admin/open-house.md).

??? question "How do I back up?"
    **⚙ Settings → 💾 Snapshots** — make one, or turn on automatic snapshots. See [Snapshots](../admin/snapshots.md).

??? question "How do I move Delos to another server?"
    Snapshot → download → install Delos on the new server → copy the media → upload the snapshot → restore and map the folders. Step by step: [Move to a new server](../admin/snapshots.md#move-to-a-new-server).
