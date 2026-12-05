# Users, roles & permissions

**👥 Users & roles** in the dashboard. Every user has their own watch progress, track choices, playlists, watchlist and chats.

## Users

Add a user with a name and a password (leave the password empty to have one generated). Each user row shows their badges (*admin*, *editor*, *downloader*, *offline*, *ftp*, their roles — or **Guest** when they have no role), last seen, how much they've watched, open streams, their devices and, for personal libraries, their usage.

Actions on a user:

| Action | What it does |
|---|---|
| **Reset password** | set a new one (or have one generated) — signs them out everywhere |
| **Make admin / Remove admin** | full control, sees everything, never limited |
| **Roles** | give or take roles |
| **Libraries** / **Extra libraries** | without roles: which libraries they see (all by default). With roles: libraries *on top of* their roles |
| **Make editor** | may fix titles, posters and metadata (✎ Edit, Identify…, Group as series) |
| **Make downloader** | may add downloads and create personal libraries |
| **Allow offline** | may save films and music to their devices (and ⬇ Save in the browser) |
| **Save while playing: on / off** | whether the app may save while playing (needs *offline*) |
| **FTP** | *No FTP*, *Download only*, or *Download and upload* — see [FTP](settings.md#ftp) |
| **Limits** | for personal libraries: *Max items* and/or *Max storage (GB)* |
| **History** | what they watched and where they stopped — can be cleared |
| **Sign out** | ends every session of that user on every device |
| **Remove picture** | removes their profile picture |
| **Delete** | removes the account |

## Roles

A **role** is a named set of libraries — e.g. *Family*: Movies + Series + Kids, *Music only*: Music, or **All libraries** (including ones added later) — optionally with permissions: **editor**, **downloader**, **offline**.

```mermaid
flowchart LR
  F["🏷 Family"] --> L1["🎬 Movies"]
  F --> L2["📺 Series"]
  MU["🏷 Music lovers"] --> L3["🎵 Music"]
  theo --> F
  theo --> MU
  ploy --> F
  sam["sam (Guest)"] -. "own list only" .-> L1
  A["👑 admin"] ==> ALL["everything"]
```

- Give users one or more roles in **Users → Roles**. They see every library of all their roles, and the permissions add up.
- **Extra libraries** gives one user more on top of their roles.
- Deleting a role takes it off its members.
- Users without roles keep their own library list and show as **Guest**.
- Admins always see everything.

Everyone sees their own roles under their name in the web app and the app, and other people's next to their names in People.

!!! tip "A simple setup"
    1. Make a role **Family** with *All libraries* and *offline*.
    2. Make a role **Friends** with Movies and Series only.
    3. Give the one or two people who add films the **downloader** right (a role or per user).

All rights are explained in [Permissions](../reference/permissions.md).

## From the command line

On the seedbox:

```bash
~/streammkv/run.sh user list
~/streammkv/run.sh user add NAME [--admin] [--password P]
~/streammkv/run.sh user passwd NAME
~/streammkv/run.sh user admin NAME on|off
~/streammkv/run.sh user revoke NAME      # sign out everywhere
~/streammkv/run.sh user del NAME
```

Leave out the password to have one generated. The running server picks up changes within 2 seconds. Users live in `<data>/users.json` with PBKDF2-SHA256 password hashes.
