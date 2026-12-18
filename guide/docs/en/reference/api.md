# API

The web app and the apps use a plain HTTP + JSON API, so you can script Delos too.

## Signing in

Everything except the web app's own files, `POST /api/login` and the sign-in page info needs one of:

- the `streammkv` cookie (set by `/api/login`),
- an `Authorization: Bearer <token>` header,
- or `?token=<token>` (for media URLs).

```
POST /api/login        {"username","password"} → {"token","expires","user","admin"} + Set-Cookie
GET  /api/loginpage    → {version, motto, notice, logo, downloads[], releases}   (no sign-in needed)
```

## Libraries and media

```
GET  /api/me                → {user, admin, editor, downloader, offline, roles, version, features, …}
GET  /api/libraries         → [{id,name,type,count,scanned}]   (only libraries this user may see)
GET  /api/lib/{id}          → {library, items[] (+pos/watched), movies{}, shows{}}   (ETag)
     event "lib-changed" {lib} on GET /api/events (the live stream) when a library's data changes: load it again
GET  /api/cover/{key}       → image
GET  /api/img/{size}/{file}  → a TMDB picture from the server's copy (fetched and kept the first time); clients swap https://image.tmdb.org/t/p/ for it. size "ext": a picture from an edit (library data says "api/img/ext/<file>")
GET  /api/admin/tmdb-images  → {files,bytes,missing,failed,running,progress,lastRun} · POST /api/admin/tmdb-images/fetch: copy the missing ones now
GET  /api/probe     ?path=  → {duration, start, video, audio[], subs[]}   (subs after the file's own: extra "file" = a .srt beside it, "translated", with ref)
GET  /api/raw       ?path=  → the original file (HTTP Range)
GET  /api/stream    ?path=&audio=N&start=S&v=copy|transcode&burn=N&maxh=1080  → fragmented MP4
GET  /api/keyframe  ?path=&t=          → {"t": keyframe time ≤ t}
GET  /api/audio     ?path=&fmt=mp3|aac&start=S   → converted audio
GET  /api/subtitle  ?path=&sub=N       → WebVTT
GET  /api/ass       ?path=&sub=N       → the ASS/SSA track as written
GET  /api/pgs       ?path=&sub=N&from=S&dur=D  → PGS (.sup) for that stretch
GET  /api/vobsub    ?path=&sub=N&from=S&dur=D  → {width, height, palette, packets}
GET  /api/lyrics    ?path=[&refresh=1] → {synced, plain, source, pick, tr?: {lang, mode, synced, plain}}
GET  /api/lyrics/search ?path=&title=&artist= → {results:[{id, track, artist, album, duration, instrumental, synced, plain}]}   (admins / editors)
POST /api/lyrics/edit {path, text, pick?}   (admins / editors; text "" removes)
GET  /api/trickplay ?path=             → seek-bar preview sheets (202 while being made)
GET  /api/trailers  ?lib=&movie=<id>|&show=<key> → YouTube trailers from TMDB
```

## Your progress

```
GET  /api/progress  [?path=]   → {"items":{path:{pos,duration,audio,sub,gain,updated}}} or one entry
POST /api/progress  {"path","pos","duration","audio","sub" (-1 = off),"gain" (1 … 3),"done"}
POST /api/watched        {"paths":[…],"on":true|false}   ✓ on / off (up to 5000 files) → {"ok","count"}
POST /api/watched/clear  {}                               every ✓ off → {"ok","cleared"}
POST /api/crash          {"kind":"native|java|anr|dart","time","version","platform","device","os","title","text","traceGz"}   a crash report (traceGz: base64 gzip of the tombstone or ANR dump)
POST /api/guest/now     {"id","activity"|null}   open-house guests only: what this browser plays (memory only, for Watching now)
GET  /api/admin/remote/devices   every user's open apps / pages, with what they play · POST /api/admin/remote/{user}/{id}/cmd {cmd,…} (as /api/remote, plus "toast" {message})
GET  /api/admin/traffic/history?from=&to=   {"days": {day: {user: {video,music,download,other}}}, "since", "today"} · DELETE clears it
GET  /api/admin/data                         the data files (+ what's staged) · GET /api/admin/data/file?path=[&staged=1][&download=1]
POST /api/admin/data/stage {"path","content"|"delete":true|"unstage":true} · POST /api/admin/data/discard · POST /api/admin/data/apply (snapshot, restart)
POST /api/admin/intro/detect {"lib","show","redoManual"[,"path"]}   find a series' intros & credits (one job at a time; 409 while one runs); with "path": that episode only, compared with up to 4 around it
GET  /api/admin/intro/status   {"job": {lib,show,title,total,done,phase,current,found,credits,kept,log,started,finished}|null} · POST /api/admin/intro/cancel
POST /api/admin/intro {"path","introStart","introEnd","creditsStart"}   set one episode by hand (all 0: clear). Items in /api/lib carry introStart/introEnd/creditsStart/introSource
GET  /api/admin/subtr   settings (keys as apiKeySet / deeplKeySet), engines {api,deepl,pc}, pc {online,models,seen}, job, kept · POST /api/admin/subtr/settings
POST /api/admin/subtr/start {"paths":[files/folders] | "lib","show" (+ "paths": only those episodes), "title","lang","engine":"api|deepl|pc","ocr":""|"api"|"pc"|"browser","source":{index,lang,title,codec,extra}|null,"redo","lyricsMode":"orig|both|tr","voices":""|"pitch"|"pc","characters","rebuild"}   (songs: their lyrics)   translate subtitles (one job at a time; 409 while one runs) · POST /api/admin/subtr/cancel
POST /api/admin/subtr/start {"transcribe":true, "paths" | "lib","show", "title","engine":"pc|api","spoken":"en"|"" (heard),"diarize","bare" (only videos without subtitles),"redo"}   subtitles from the sound (the same job slot; the job says "heard":true) · tracks of kind "stt", listed in /sources as "heard"
POST /api/admin/subtr/sound {"path","track":N|null}   the sound track (0:a:N) to make subtitles from and hear who is talking in, kept for the file (null: by itself — the language spoken, else the default); /sources gives "sounds" (the picks) and, for one file, "audio" (its tracks)
POST /api/admin/subtr/preview (as start) → {file, system, user, note, skipped} · POST /api/admin/lyrics/mode {"paths","mode"} · POST /api/admin/subtr/characters {"paths"|"lib","show" | "key","text"} → {key,text,at,by} · GET /api/subtr/audio?wt=&id= (Delos Bridge: the sound for its voices program) · POST /api/admin/subtr/sources {"paths" | "lib","show"} → {files, looked, tracks[], done{path: translated[]}} · POST /api/admin/subtr/test {"engine"} → {text} · GET /api/admin/subtr/tracks?path= → {translated[], subs[]} · POST /api/admin/subtr/remove {"path","id"} · POST /api/admin/subtr/main {path, id} (the ★ main translation of its language) · POST /api/admin/subtr/pin {path, source|null} (the track one file is always translated from; /start takes fallback too) · GET /api/admin/subtr/lines?path=&id= → {lang, by, main, sheet, lines[{s,e,t,ed}]} · POST /api/admin/subtr/lines {path, id, set[{s,t}], note} (fix lines; "" takes one out; note → characters sheet)
POST /api/admin/subtr/workertoken → {token}   for Delos Bridge: POST /api/subtr/work?wt=<token> {result?:{id,content,error}, models[]} → {task?:{id,model,messages}} (long poll; a task with "images": read them) · POST /api/admin/subtr/browserwork — the same for an admin's open page (web/ocr.js, Tesseract): tasks {id,kind:"ocr",lang,images[]}
GET  /api/admin/crashes  · GET/DELETE /api/admin/crashes/{id} (?download=1: the text) · DELETE /api/admin/crashes   admin; each group has "who": [{user,device,os,version,count,last}]
# GET /api/lib/{id} items carry "done": when they were marked ✓ (unix time)
```

## Requests

```
GET  /api/requests                         → {requests[], tmdb, manage}
GET  /api/requests/search ?q=&kind=movie|tv
POST /api/requests        {"kind","tmdbId"}  (asks, or votes when already asked for)
POST /api/requests/{id}/vote {"on"}         DELETE /api/requests/{id}
```

## Editors

```
GET  /api/meta/search ?lib=&type=movie|tv&q=&year=
POST /api/meta/match  {"lib","key","tmdbId"}
POST /api/meta/edit   {"lib","key","fields":{…}}   (fields: null = back to automatic)
```

## Admins

```
GET    /api/admin/overview           → cards, connections (+speed), watching now, traffic, recent
GET    /api/admin/users              POST /api/admin/users {"name","password"?,"admin"}
POST   /api/admin/users/{name}/password | /role | /revoke | /editor | /downloader | /libraries
DELETE /api/admin/users/{name}       GET|DELETE /api/admin/users/{name}/progress
GET|POST /api/admin/settings         (auto-update, TMDB, features, open house, …)
GET|POST /api/admin/libraries        PUT|DELETE /api/admin/libraries/{id}
POST   /api/admin/libraries/{id}/scan[?refresh=1]
GET|POST /api/admin/loginpage        POST|DELETE /api/admin/loginpage/logo
GET    /api/admin/update             POST /api/admin/update/check | /api/admin/update/install
GET|POST /api/admin/snapshots          POST /api/admin/snapshots/settings | /upload | /purge
GET    /api/admin/snapshots/{name}[/download]   POST /api/admin/snapshots/{name}/restore {"paths":[{from,to}],"tls"}
POST   /api/requests/{id}/status     {"status":"pending|approved|declined|available","note"}
```

!!! note
    This is a summary of the most useful calls, not a frozen contract — the API grows with Delos. The source is in the [repository](https://github.com/un4ckn0wl3z/delos).

```
GET  /api/upload/list?path=lib/rel   (admins, FTP "upload") the libraries, or a folder's folders and files
POST /api/upload/mkdir {dir, name}
POST /api/upload/start {dir, name, size, overwrite} → {id, have, chunk}   have: bytes already there (carry on)
PUT  /api/upload/chunk?id=&off= (bytes, up to chunk) → {have}   409 {have} when off isn't where it got to
POST /api/upload/finish {id} → {path} · POST /api/upload/cancel {id}
POST /api/admin/files/addtrack {video, file, lang, title, delay (s), default, keep, remove}   a sound / subtitle file into the video (ffmpeg copy into .mkv); progress in /api/admin/files/job ("what":"add")
```
