# Files

**⚙ Admin → 📁 Files** shows what the libraries hold and how much room they take, and moves things between them — a torrent that went into the wrong library, a film into a folder of its own, songs that landed in a video library.

## Storage {#storage}

- **Disk** — how full each disk the libraries are on is.
- **Libraries** — how many files each holds and their size; **Browse** opens one.
- **Biggest files** — every file, largest first, 50 to a page, with when anyone last watched or played them.
- **Not watched or played for** 30 / 90 / 180 / 365 days — what nobody has opened in that long (and how much room it takes): the first things to clear when the disk fills up. Also 50 to a page.

Tick files in these lists to **➜ Move to…** or **🗑 Delete** them.

## Browse {#browse}

Pick a library, open folders (the path at the top goes back up). Folder sizes count the media in them; 🌱 marks what's seeding. A big folder shows 100 to a page; the box at the top ticks the page you're on, and ticks stay when you change pages. Tick files or folders, then:

- **➜ Move to…** — pick a library and a folder in it (or **＋ New folder here**), then **Move here**. It warns when songs go into a video library or the other way round (they wouldn't show there).
- **✎ Rename** one file or folder (not while it's seeding — move it instead).
- **＋ New folder**.
- **🌐 Subtitles…** — translate the subtitles of the videos picked (a folder: every video inside); with one video, its translations are listed to remove. See [Subtitle translation](subtitles.md).
- **🎙 From audio…** — make subtitles from the sound of the videos picked, when it's turned on. See [Subtitles from audio](subtitles.md#from-audio).
- **🗑 Delete** — files, or folders with everything in them, from the disk. Torrents seeding them are removed. It can't be undone.

## What moves with the files {#what-moves}

Watch positions and "watched", plays, playlists, skip-intro times, corrections made to the files, hand-written lyrics, translated subtitles and the video's own `.srt` files beside it all follow them to the new place. A torrent seeding the files goes on seeding from where they are now (rtorrent is told); if only part of a torrent is moved, that torrent stops seeding (its files stay). On the same disk a move is instant; to another disk the files are copied, then removed — the box at the top shows how far along it is.
