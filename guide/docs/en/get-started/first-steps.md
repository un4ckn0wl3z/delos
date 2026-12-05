# First steps

You've installed the server. Here's how to make it ready for everyone in about ten minutes.

## 1. Sign in as the admin

Open `http://<server>:<port>/admin` and sign in.

- **Docker / installers:** the user name and password were printed at the end of the install (or in `docker compose logs delos`).
- **By hand:** the first admin comes from `-user` / `-pass` (or `STREAMMKV_USER` / `STREAMMKV_PASS`). These are only used while no users exist yet.

!!! tip
    Change the password straight away: **My account** at the bottom of the dashboard, or the *Change password* button at the top.

The dashboard has six tabs — 📊 **Overview**, 📚 **Libraries**, 🙋 **Requests**, ⬇ **Downloads**, 👥 **Users & roles**, ⚙ **Settings** — and remembers the last one you used. See [The admin dashboard](../admin/dashboard.md) for a tour.

## 2. Add your libraries

Go to **📚 Libraries → Libraries**:

1. Give the library a name (e.g. *Movies*).
2. Choose the type:

    | Type | Use it for |
    |---|---|
    | **Movies (TMDB)** | films — matched to TMDB from the file or folder name |
    | **TV series (TMDB)** | series — `S01E02`, `1x02` and `Season N/` folders are recognised |
    | **Music** | songs — tags read from the files, covers from the folder, the file or MusicBrainz |
    | **Other videos** | anything else — a plain folder browser, no matching |

3. Press **Browse…**, pick the folder on the server, then **Add library**.

Delos scans it straight away and again every 30 minutes. Add as many libraries as you like. More in [Libraries & metadata](../admin/libraries.md).

## 3. Add a TMDB key (posters and info)

Films and series get their posters, backdrops, overviews, cast and trailers from [TMDB](https://www.themoviedb.org/). Get a free API key at *themoviedb.org → Settings → API*, then:

1. **📚 Libraries → Metadata** → paste the **TMDB API key** (a v3 key or a v4 read token both work).
2. Pick the **language** for titles and overviews (e.g. ไทย). When TMDB has no text in that language, English is used.
3. Press **Test** — it checks the key, whether the server can reach TMDB and MusicBrainz, whether your browser can load the posters, and how many items have artwork — then **Save**.

Without a key, everything still plays; you just don't get posters and info. Music doesn't need a key.

## 4. Add people

Go to **👥 Users & roles → Users** and add an account for each person (leave the password empty to have one made up for you). Then decide what they may see and do:

- **Roles** are the easy way: make a role such as *Family* (Movies + Series + Kids) or *Music only*, and give it to people. See [Users, roles & permissions](../admin/users-roles.md).
- Without a role, a user sees the libraries ticked for them alone (all of them by default).
- Extra rights — **editor** (fix posters and titles), **downloader** (add downloads), **offline** (save files to their devices), **FTP** — are off until you give them.

## 5. Make it secure and easy to reach

- Browsers only play files directly on **https** pages. Delos has https built in — see [HTTPS and your domain](https.md) for the built-in certificate or a free trusted one on your own domain.
- Optionally set up the [sign-in page](../admin/settings.md#sign-in-page) with your own logo, a motto and a notice.

## 6. Tell everyone

Send people:

- the address (e.g. `https://media.example.com:26480`),
- their user name and password,
- and where to get the apps — the sign-in page and the **📲 Get the app** menu list them for every platform.

They can start with [Watch & listen](../watch/index.md).
