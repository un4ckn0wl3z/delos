# Settings

Most of these are in the dashboard's **⚙ Settings** tab. Changes apply at once — no restart.

## Open house

Let anyone watch on the web without signing in, for a while. It has its own page: [Open house](open-house.md).

## Snapshots

Back up and restore all of Delos's data, on a schedule too, and move servers: [Snapshots & moving servers](snapshots.md).

## Sign-in page

What people see before they sign in to the web app:

| Setting | Default |
|---|---|
| **Logo** — *Upload logo…* (PNG, JPEG, GIF or WebP, up to 2 MB, square works best) | the Delos logo — *Use the Delos logo* goes back to it |
| **Motto** — a line under the name | 🌙 Artemis for films · ☀️ Apollo for music |
| **Notice for this page** — only people who aren't signed in see it; lines are kept and links are clickable | none |
| **App downloads** — for Android, iPhone / iPad, Windows, macOS and Linux: a link of your own, or leave it empty; untick to hide a platform | empty = the file from the latest Delos release |

The page also shows the server's **version**. Visitors' own platform comes first and is highlighted. The same downloads appear for signed-in people in **📲 Get the app**. *Open the web app ↗* lets you look (use a private window to see it as a visitor).

## Tools

The programs Delos runs — **ffmpeg / ffprobe**, **yt-dlp**, **Deno** (which YouTube now needs) and **rtorrent** — with their version and where each comes from (the system's, Delos's own copy in `<data>/bin`, or one you set yourself):

- **Check** for the newest release (ffmpeg from BtbN's static builds, yt-dlp and Deno from GitHub).
- **Update / Install** into `<data>/bin` — the new files must run before they replace anything; ffmpeg and ffprobe go together. A tool you set yourself is left alone.
- **Test** with a small real job (ffmpeg makes and reads back a 2 s video and says whether it has an MP3 encoder, yt-dlp reads a YouTube title, Deno runs a line of JavaScript, rtorrent reports its version).
- **Use system copy** removes Delos's own copy again.

rtorrent is shown and tested here but updated with your system or seedbox.

## Features

| Feature | Options |
|---|---|
| **Lyrics** | on / off. *Look up online*: **LRCLIB (lrclib.net)**, **another LRCLIB server…** (LRCLIB is open source — point it at your own), or **Don't — local files only**. |
| **Seek-bar previews** | on / off — turn off to save CPU. |
| **Requests** | on / off. |
| **Trailers** | on / off. |

## Logs {#logs}

The **📜 Logs** tab shows what the server writes, live: scans, downloads, errors, and **audit** lines — every sign-in (and failed one) with the address and app it came from, and every change an admin made in this dashboard (who, what, which fields — never their values — and whether it worked). Search, *Audit only* and *Problems only* narrow it down. The latest 5000 lines are on the page; the server also keeps a file a day in `<data>/logs` — download one day, or all of them as a .zip. *Keep* sets how many days of files are kept (14 by default). Snapshots leave the logs out.

## Oldest app allowed {#oldest-app}

Turn on **Turn away apps older than** and give a version (like `2.9.0`) to stop older apps using this server. They can't sign in or load anything; the app shows **Update Delos** with an Update button (apps from before this setting show the server's message: *needs the app 2.9.0 or newer — update the app*). A web page that was open from before a server update just reloads itself. Players, TVs, Delos Bridge and scripts that don't say which app they are aren't affected, and neither is this page.

Below the setting: every app used in the last 60 days with its version, and which of them the version you type would turn away — before you save. The version can't be newer than the server's own (no app that new exists). Turn it off to let every app in again.

## Splash screen {#splash}

For a moment when Delos opens — on the web, in the apps, or both — something fills the screen while the libraries load underneath:

- **Films & series:** one from the libraries (that person may see), with its backdrop, title, year, genres and TMDB tagline, and **Open** to go straight to it. Any film or series with a backdrop, or **only these** — type to add titles (your Alien, Star Wars, Rambo…).
- **Intros**, Delos's own: **Computer boot** (amber text on a ship's computer), **Hyperspace** (stars stretch, a flash, the logo), **Action** (titles slam in, sparks), **Horror** (static and a red glitch). **preview** opens each on the web.

With both on, films and intros take turns. **For** sets the seconds (intros take at least 3), **How often**: every time it opens, once per visit, or once a day.

It never holds anything up: a click, a tap or a key skips it, and a film whose picture isn't there within 1.5 s gives way to an intro (or to nothing). Links to a page go straight there. Each viewer can turn it off for themselves — **Don't show in this browser / on this device** on the splash, and back on in Settings. Taglines for titles matched by an older Delos are fetched the first time they come up.

## Seasonal decorations {#decorations}

Dresses up the **web app and the apps** on the days you choose: fireworks at New Year, lanterns at Chinese New Year, hearts at Valentine's, water at Songkran, ghosts and bats at Halloween (or **Halloween, gory**: blood running down from the top of the window and splattering over the page, bats and skulls), floating lanterns at Loy Krathong and snow at Christmas — and the **Delos** logo gets that day's colours and a little badge. Turn on **Decorate Delos on these days** (**On**: the web and the apps, or just one), tick the ones you want and give their dates:

- `12-20` to `12-26` comes back **every year** (`12-31` to `01-02` goes over New Year).
- `2027-02-05` to `2027-02-08` is for **that year only** — for days that move, like Chinese New Year and Loy Krathong.

**How many** sets a few / normal / lots. **Preview** opens the web app with that decoration whatever the date; **Today** says which one viewers see today (by their own date).

It's drawn on each viewer's device — nothing extra on the server. It never covers a playing film or episode (in the apps it's on the library screens only), stops in a hidden tab or a backgrounded app, after 3 idle minutes on the web and when the device is set to reduce motion / remove animations (unless **Also when a device is set to reduce motion** is on — or, on the web, the viewer clicks the badge to have them anyway), and each viewer can hide it by tapping the badge next to the logo (in the apps: Settings → Seasonal decorations too). Open pages and apps pick up a change when they reload / reopen.

## Chat files

**Largest file** (MB, default 25, 0 = no files) and **Keep for days** (default 30, 0 = forever). After that the message stays and says the file expired.

## Ranking data

The watch and listen time behind Ranking, badges, streaks and *Recently played*. The line shows how many people, days and songs it holds and its size. **Clear** what's *older than 3 months*, *6 months*, *1 year*, or **everything** (everyone starts from zero). What people watched to the end and where they stopped are kept. It can't be undone.

## FTP

A built-in **FTPS** server for moving files by hand with FileZilla or WinSCP, signing in with Delos accounts.

- **Port** (e.g. the web port + 1), **Passive ports** (a small range such as `26490-26499` if the seedbox has a firewall), **Public IP** (when it can't be guessed), **Allow plain FTP** (not recommended — passwords and files would be unencrypted).
- **Who:** admins, and users you give FTP in *Users → FTP*: **Download only**, or **Download and upload** (new files and folders; they can change or delete only what they uploaded).
- **What:** the top folder lists the libraries that user can see. Uploads, renames and deletes start a rescan.
- **FileZilla:** host = your server, port = the FTP port, *Require explicit FTP over TLS*, your Delos user name and password. It uses the same certificate as https.
- Personal-library limits apply to uploads; 8 wrong passwords from one address lock it out for 15 minutes.
- **Upload in the browser** (on by default) — the same people can upload without FileZilla: admins in *Files → ⬆ Upload*, users with **Download and upload** in the web app's **⬆ Upload** (in the menu). The same rules as FTP. Files go in 16 MB parts; a dropped line or a closed tab carries on from what arrived when the same file is sent to the same place again. **up to … GB** caps one file (empty = any size).

## Discord

For the *Watching … / Listening to …* status in the desktop app and in browsers with Delos Bridge ([Discord status](../apps/discord.md)):

- **Application ID** — the Discord application shown as the activity (Delos's own by default); **Turn off for everyone**.
- **Button 1 / Button 2** — *Open this film / song on the web*, *Visit the web app*, *Get Delos (project page)*, *Join our Discord (invite link)* or none. Buttons are seen by people looking at the profile; the web buttons use this server's address.
- **Invite link** and **Show a "Join our Discord" button to users** — adds 💬 *Join our Discord* to the web app and the app.

### Posts to Discord channels {#discord-posts}

Delos can post to your Discord server's channels: new films, watch parties, requests — and notes for admins.

1. In Discord: the channel's ⚙ → **Integrations → Webhooks → New Webhook → Copy Webhook URL**. One per channel you want, e.g. `#new-films` and a private `#admin`.
2. Here: give it a name, paste the URL, **＋ Add webhook**, then **Test** — a test message appears in the channel.
3. For each event: tick it, pick the webhook, and optionally a **mention** and your own **text**. Save.

| Event | Posted when |
|---|---|
| New films & episodes | new files in a library — gathered until it's been quiet for a few minutes (*post after N quiet minutes*), one post with each film's poster and each series' new episodes |
| New music | new songs in a music library, gathered the same way — one post with an entry per album (artist, year, its new songs, a link to the album). Pick the libraries under *New music from* (none ticked = the shared ones). Album covers aren't sent: they need a sign-in on your server |
| Watch party started | someone starts or schedules a **public** party (🔒 when it has a password) |
| New request / Request available | someone asks for a title / it has arrived |
| Announcement | an announcement for everyone |
| Download finished · Seeding rule stopped a torrent · New crash in the apps · Disk almost full | for an admins' channel; *disk*: under *N GB free* on a library's or the data folder's disk, once until it has room again |

- **Mention** — `@here`, `@everyone`, a role `<@&role id>` or a person `<@user id>` (Discord: Developer Mode → right-click → Copy ID). Only this pings anyone — never a name or title in the text.
- **Text** — your own wording, with the values in braces shown under each, e.g. `🍿 {count} new: {titles}`. Empty = the text shown.
- **New films from** — which libraries; none ticked = the main and shared libraries (someone's own library only if you tick it). Music isn't posted. A library's first scan isn't posted either.
- Links in posts go to the **Link address** above; empty = posts without links. Posters come from TMDB, so Discord can show them.

The webhook URLs are secrets (anyone with one can post to that channel): only admins see them, and only partly.


The certificate in use, the names it covers, and **Let's Encrypt** with Cloudflare DNS. See [HTTPS and your domain](../get-started/https.md).

## Announcements

In **📊 Overview → 📣 Announcements**, **+ New announcement**:

- a **title** and a **message** (links are clickable);
- a **level** — *Info* and *Warning* show as a banner at the top of the web app (and a bar in the app), *Important* pops up;
- **who** gets it — everyone or chosen users;
- an **expiry** (or never) and **Pin** to keep it in the 📣 list after it's read.

Announcements arrive live to everyone with Delos open, and to the rest the next time they open it. The list shows how many of the audience have read each one (hover for names). Editing can **show it again to everyone**; deleting removes it everywhere.

## Stream limits

In **📊 Overview → Connections → Limits** — see [The dashboard](dashboard.md#connections).
