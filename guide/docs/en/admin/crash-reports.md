# Crash reports

When a Delos app crashes or hits an error, it sends a report to its server. Admins read them at **⚙ Settings → 🐞 Crash reports** in the admin page.

## What gets sent {#what-gets-sent}

| Kind | From | When it arrives |
|---|---|---|
| 💥 **native crash** — the player (libmpv) or the app's engine crashed and Android closed the app | Android 11+ | the **next time the app opens**: nothing can be sent while it's crashing, so Android keeps a record and the app sends that. On **Android 12+** it has the full **backtrace** of every thread and the app's last log lines. |
| ☕ **Java crash** | Android | the next time the app opens, with the stack |
| ⏳ **not responding** (ANR — Android's *"Delos isn't responding"*) | Android 11+ | the next time the app opens, with every thread's stack |
| 🎯 **app error** — an error in the app's own code (it usually keeps running) | every app: Android, iPhone/iPad, Windows, macOS, Linux | right away (or once it's signed in) |

Each report also has the app version, the platform, the device model and its OS version, and who was signed in.

!!! note "The first time"
    An app that has just got crash reports sends what Android kept from the **last week** (the latest three), so a crash that happened before the update still shows up.

## Reading them {#reading-them}

The same crash — the same signal and the same top of the stack, or the same error from the same place — is **one row with a count**, so a crash that keeps happening doesn't flood the list. Each row shows when it was last and first seen, what it was (*SIGSEGV in libmpv.so (…) — thread mpv/vo*), where, how many times, and who.

- **View** — the latest report in full: the signal and fault address, the crashing thread's backtrace (`#00 pc … libmpv.so (function+offset) (BuildId: …)`), the other threads, the last log lines, and every time it happened. **Copy** or **⬇ Download** it to attach to a bug report.
- **🗑** deletes one; **🗑 Clear all…** deletes every report.

### Search and filters {#filters}

Above the list:

- **Search** — words in the error or where it happened, a user, a phone (`xiaomi`, `SM-S918B`), an OS (`android 15`) or a version. Every word has to match: `null samsung` finds the *Null check* errors on Samsung phones.
- **User**, **Device**, **Platform**, **Version**, **Kind** — pick one, or several together. **Device** lists the phone models under their maker, with *All samsung* (and so on) on top.

The counts follow the filters: a row shows how many of its reports match (*4 of 5*), and the top line shows how many kinds and reports are left. Click a user or a phone in the **Who** column to filter by it; **✕ Clear filters** shows everything again. In **View**, **Who had it** lists every user × phone × version with its own count (the ones matching the filters first), and **Every time** keeps only the matching reports.

!!! note
    Reports from before 2.8.80 were not counted per user and phone. A filter on them counts only the last 30 times kept with each crash.

The server keeps up to 300 kinds of crash (the ones not seen for longest go first) and takes at most 40 reports an hour from one user. Reports live in `crashes/` in the [data folder](maintenance.md) and are part of [snapshots](snapshots.md).

## Turning it off {#turning-it-off}

Each user can turn it off in the app: **Settings → About → Send crash reports**. A report has the error, the app's last log lines, the app version and the phone model.
