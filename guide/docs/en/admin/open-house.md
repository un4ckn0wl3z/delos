# Open house

For a festival, a movie night or a weekend with family: let **anyone with the link watch on the web without an account**, then switch it off again — or let it switch itself off.

## Turn it on

1. **Make an account for guests** — *👥 Users & roles → Users*, add an ordinary user (not an admin), e.g. `festival`. Give it the libraries (or a role) guests may see — only films, say, and no music.
2. **⚙ Settings → 🎪 Open house**:
    - tick **On**,
    - **Watch as** → the account from step 1,
    - optionally **Until** — the date and time it switches itself off. Leave it empty to keep it on until you untick it.
3. **Save**. A green badge says *on* (or *on until …*).
4. Share the address. Add a [notice on the sign-in page](settings.md#sign-in-page) if you like — e.g. *"🎪 Open house this weekend — no account needed!"*

## What guests get

- The web app opens straight away, as **🎪 Guest**, with a short welcome.
- They can **browse and play** what the guest account may see — films, series, music.
- They **can't** use chat, requests, watchlists, playlists, parties, downloads, saving files, editing or profile settings. Their progress isn't saved.
- Each guest has their own *videos at once* count, so one guest can't use up another's.

## Seeing what guests watch {#seeing-what-guests-watch}

Each guest with a player open shows up in the dashboard's [Watching now](dashboard.md#watching-now) under the guest account, one row per browser: **🎪 guest 1 · 203.0.113.7 · Chrome on Windows**, with what they're watching, where they are and ▶ / ⏸. Their browser tells the server every 15 seconds; it's kept in memory only (nothing is saved, nothing goes into snapshots), and a row goes 90 seconds after they close the player or the page. The numbers start again from 1 once nobody's watching.

## What doesn't change

- People with accounts aren't affected. **🎪 Guest · Sign in** (top of the menu) signs them in as usual.
- The dashboard at `/admin` always asks for a sign-in.
- The apps (Android, iOS, desktop) still ask to sign in — open house is for the web.

## Safety

- An **admin account can never be the guest account** — the dashboard refuses it, and if the account is made admin later, open house stops by itself.
- If the guest account is deleted, open house stops.
- The badge says why it isn't active (*ended*, *pick an account*, …).

## Turn it off

Untick **On** and **Save** — or let **Until** do it.
