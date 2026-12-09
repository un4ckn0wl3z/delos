# Fixing & organising

Most titles are matched automatically. When one isn't right, **admins and editors** can fix it from the web app. (The admin gives the *editor* right per user or through a role — see [permissions](../reference/permissions.md).)

## Fix a wrong poster or title

Open the film, series, episode, album or song and press **✎ Edit**:

- **Search TMDB** and pick the right title — add the year to narrow it down — or type its **TMDB ID** and press **Use ID**.
- Or **override fields by hand**: title, year, genres, overview, poster URL; for music the artist, album, track and cover URL.
- **Reset to automatic** removes your edit.

Edits are kept apart from the scan, so they survive rescans. In the app, long-press a title → **Identify…** does the TMDB part (and **Re-detect** goes back to automatic).

After an edit, everyone's open pages and apps reload that library by themselves within a few seconds — no refresh needed. Someone watching, typing or with a box open gets it when they're done; pages opened on top in the app keep theirs until they're opened again.

A poster, backdrop or episode picture you give as a URL from another site is copied to the server too, so it keeps showing if that site goes away.

!!! tip "See what was matched"
    **📄 File names** on a library page shows the original file name under each title — the quickest way to spot a mismatch. Admins can also run **Test** in *Libraries → Metadata* to list titles that weren't matched.

## Group files into a series

A season that was saved as loose files (or films that are really episodes) can be turned into one series:

1. On the library page press **☑ Select** and tap the files or series to pick them.
2. Press **📺 Group as series…**.
3. Type the series title — or pick an existing one to add to it — and the season. Number the episodes in the order you picked them, by file name, or keep the numbers already in the names. A preview shows *S1E1 ← file name* for each.

Undo it per episode with **✎ Edit → Reset to automatic**.

## Albums

On an album, **✎ Edit album** fixes the album name, album artist, year, genres and cover for every song at once.

## Several versions of one film

Files of the same film (e.g. a 1080p and a 4K copy) are grouped as **versions** on one page. After a download, other copies of the same title are listed as **⚠ Also in the library**.

If a file landed there by mistake — a different film matched to the same TMDB title, like *Avengers (2015) Age of Ultron* under *The Avengers* — fix just that file: on the web, **✎ Not this film? Match this file…** under it; in the app, its **⋮ → Identify…**. It moves to its own page. **✎ Edit / fix match…** at the bottom of the page changes every version at once.

## Your own libraries

If you may add downloads, you can make **personal libraries** under **⬇ Downloads → My libraries** — see [Downloads](../admin/downloads.md#personal-libraries). There you can:

- **Scan** it, **Open** it, or **Delete…** it.
- **🗑 Delete** files in your own libraries (the film's folder, its extras and the matching torrent go too). Nobody can delete from someone else's library; admins can delete anywhere.
- **🎁 Give…** it to everyone — *as its own library*, or *into a library everyone has* (the files move there). It stops counting toward your space, and from then on only admins can change it. Watch positions and playlists follow.
