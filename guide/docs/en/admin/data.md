# Data

Delos keeps its data in JSON files in the [data folder](maintenance.md) — accounts, settings, libraries, where everyone stopped, watchlists, playlists, stats and so on. **⚙ Admin → 🗂 Data** lists them all, and lets you look inside, change, download and delete them.

## Looking at a file {#looking-at-a-file}

Pick a file on the left (the filter box finds it by name or by what it holds). Each one says what it's for.

- **Table** shows the records in the file as rows. Where a file holds several lists, pick one above the table — e.g. `progress.json` → *users › \** (every user's files in one table), or `users.json` → *users*. Columns are the fields most rows have; hover a cell for its full value (times also show as dates). **Filter rows…** narrows it down.
- **JSON** shows the file as it is.
- **⬇ Download** saves it. Files over 16 MB can only be downloaded.

## Changing it {#changing-it}

- In the table: **✎** edits a row (as JSON), **🗑** removes it, **+ Add** adds one (with the same fields as the others, to fill in).
- In **JSON**: edit the text; **Format** tidies it and tells you if something's wrong.
- **🗑 Delete file…** removes the whole file — Delos then starts that part empty, or from its defaults.

Nothing changes yet: **Stage changes** keeps your edit aside (the file shows *edited*). Do as many files as you like, then **Apply & restart…**:

1. a snapshot of how things are now is made — kind **“before a data edit”**, under [Snapshots](snapshots.md) (the last 5 are kept);
2. the server restarts — everyone is cut off for a few seconds;
3. the changes go in place before anything loads.

**Discard all** drops what's staged; **Unstage** drops one file's.

!!! warning "Take care"
    This changes Delos's data directly — a wrong value can break a feature, or lock someone out. If something goes wrong, restore the *before a data edit* snapshot. Fields Delos doesn't know are dropped the next time it saves that file.

!!! note "Why the restart"
    The server works from a copy in memory and writes it back as things change, so a file edited under it would be written over. Staging and applying at start (like a snapshot restore) avoids that. If the server can't restart itself (some setups), the changes go in place the next time you start it.

Not listed: caches (previews, trailers, trickplay, lyrics), snapshots, programs, pictures, and the TLS keys.
