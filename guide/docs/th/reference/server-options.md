# ตัวเลือกของ server

ตั้งเป็น flag ตอนรันคำสั่ง หรือเป็น environment variable (ถ้าติดตั้งบน seedbox อยู่ใน `~/streammkv/streammkv.env`, ใน Docker ใส่ใต้ `environment:`)

| Flag | Environment | ค่าเริ่มต้น | |
|---|---|---|---|
| `-root` | `STREAMMKV_ROOT` | Linux `.` · Windows *Videos* · macOS *Movies* | โฟลเดอร์ของ library แรก (library อื่นเพิ่มในหน้า admin) |
| `-listen` | `STREAMMKV_LISTEN` | `:8090` | address และ port |
| `-user` / `-pass` | `STREAMMKV_USER` / `STREAMMKV_PASS` | `admin` / สุ่มแล้วพิมพ์ออกมา | admin คนแรก (ใช้เฉพาะตอนที่ยังไม่มี user) |
| `-secret` | `STREAMMKV_SECRET` | สุ่ม เก็บไว้ใน `<data>/secret.key` | key ที่ใช้ sign token การ login |
| `-ffmpeg` / `-ffprobe` | `STREAMMKV_FFMPEG` / `STREAMMKV_FFPROBE` | จาก PATH (หรือ copy ของ Delos) | |
| `-ext` | `STREAMMKV_EXT` | `.mkv,.mp4,.m4v,.avi,.webm,.mov,.ts,…` | นามสกุลไฟล์วิดีโอ |
| `-cache` | `STREAMMKV_CACHE` | Linux `~/.cache/streammkv` · อื่นๆ: โฟลเดอร์แคชของ user `/Delos` | แคช subtitle และภาพตัวอย่าง |
| `-data` | `STREAMMKV_DATA` | Linux: เหมือนกับ cache · Windows `%AppData%\Delos` · macOS `~/Library/Application Support/Delos` | user การตั้งค่า ตำแหน่งที่ดู library … |
| `-max-streams` | `STREAMMKV_MAX_STREAMS` | `3` | ค่าเริ่มต้นของลิมิต *Transcodes* |
| `-tls` | `STREAMMKV_TLS` | `on` | https บน port เดียวกัน (`off` เพื่อปิด) |
| `-tls-cert` / `-tls-key` | `STREAMMKV_TLS_CERT` / `STREAMMKV_TLS_KEY` | — | ใบรับรองของคุณเอง (โหลดใหม่เมื่อไฟล์เปลี่ยน) |
| | `STREAMMKV_TLS_HOSTS` | — | ชื่อ / IP เพิ่มเติมสำหรับใบรับรองในตัว คั่นด้วยจุลภาค |
| | `STREAMMKV_ACME_DOMAINS`, `STREAMMKV_CF_TOKEN`, `STREAMMKV_ACME_EMAIL` | ตั้งในหน้า admin | Let's Encrypt ผ่าน Cloudflare DNS ใช้แทนค่าในหน้า admin |
| | `STREAMMKV_ACME_DIRECTORY` | Let's Encrypt | ACME server อื่น หรือ `staging` |
| | `STREAMMKV_RTORRENT` | หาเอง | address ของ rtorrent (socket path, `host:port`, `scgi://…` หรือ URL ของ ruTorrent) |
| | `STREAMMKV_YTDLP` / `STREAMMKV_YTDLP_JS` | copy ของ Delos | yt-dlp / JavaScript runtime ของคุณเอง |
| | `STREAMMKV_UPDATE_REPO` | `un4ckn0wl3z/delos` | GitHub repo ที่ใช้อัปเดต (สำหรับ fork) |

## เฉพาะ Docker {#docker-only}

| Environment | |
|---|---|
| `PUID` / `PGID` | user ที่เป็นเจ้าของไฟล์ที่ Delos และ rtorrent เขียน |
| `TZ` | เขตเวลา เช่น `Asia/Bangkok` |
| `RTORRENT=0` | ไม่ใช้ rtorrent ในตัว |

## Port {#ports}

| Port | ใช้กับ |
|---|---|
| port เว็บ (ค่าเริ่มต้น `8090`) | เว็บแอป แอป API — http และ https |
| port FTP + ช่วง passive | [FTP server](../admin/settings.md#ftp) ถ้าเปิดใช้ |
| `50000`, `6881/udp` | peer ของ rtorrent ใน Docker image |
| `26481` บน `127.0.0.1` | [Delos Bridge](../apps/discord.md#in-the-browser-delos-bridge) บนคอมของคุณ |
| UDP `1900`, TCP `58200` | [DLNA server](../apps/tv-dlna.md) ของแอป desktop ในเครือข่ายบ้าน |
