# อัปเดต ข้อมูล และการสำรอง

## การอัปเดต {#updates}

- **Server** เช็ค GitHub ทุก 6 ชั่วโมง ถ้าเปิด **Auto-update** ไว้ (ค่าเริ่มต้น อยู่ในกล่องด้านบนของหน้า admin) จะโหลดเวอร์ชันใหม่ ตรวจกับ `SHA256SUMS` สลับไฟล์ แล้วรีสตาร์ทตัวเองด้วย process ID เดิม — เฉพาะตอนที่ไม่มีใครสตรีม **Check now** / **Update now** ใช้ทำเองทันที เวอร์ชันก่อนหน้าเก็บไว้เป็น `streammkv.old`
- **Docker:** `docker compose pull && docker compose up -d` (ใน Docker การอัปเดตตัวเองจะปิดไว้)
- **เว็บแอป** เป็นส่วนหนึ่งของ server จึงอัปเดตไปพร้อมกัน
- **แอป** เช็คอัปเดตเอง — ดู[ติดตั้งแอป](../apps/install-apps.md#updates)

ทุก release อยู่ที่[หน้า releases](https://github.com/un4ckn0wl3z/delos/releases)

## รีสตาร์ท {#restart}

**↻ Restart** ในหน้า admin (เมื่อ server รีสตาร์ทตัวเองได้), `~/streammkv/run.sh restart` บน seedbox หรือ `docker compose restart`

## ข้อมูลอยู่ที่ไหน {#where-things-live}

ทุกอย่างที่ Delos เก็บอยู่ใน **โฟลเดอร์ data** (`-data` ค่าเริ่มต้นบน Linux คือ `~/.cache/streammkv`, Windows `%AppData%\Delos`, macOS `~/Library/Application Support/Delos`, ใน Docker คือ `/data`):

| ไฟล์ / โฟลเดอร์ | คืออะไร |
|---|---|
| `users.json` | account (hash password แล้ว) |
| `settings.json` | การตั้งค่าในหน้า admin |
| `libraries.json` | library |
| `progress.json` | ตำแหน่งที่ดูค้าง track ที่เลือก และ volume boost ของทุกคน |
| `crashes/` | [crash report](crash-reports.md) จากแอป |
| `traffic_history.json` | [traffic history](dashboard.md#traffic-history) ต่อ user ต่อวัน |
| `secret.key` | key ที่ใช้ sign token การ login |
| `index/`, `covers/` | ผลการสแกนและภาพ (สร้างใหม่ได้) |
| `tls/` | ใบรับรอง (ในตัวและ Let's Encrypt) |
| `bin/` | ffmpeg, yt-dlp, Deno ของ Delos เอง |
| `login-logo` | โลโก้หน้า login ถ้าคุณอัปโหลดไว้ |
| แชท playlist party คำขอหนัง สถิติ… | ไฟล์ JSON อื่นๆ ข้างๆ กัน |

ไฟล์สื่อของคุณจะไม่ถูกแก้ไข ยกเว้นจากการดาวน์โหลด การลบใน library ส่วนตัว การอัปโหลดผ่าน FTP และ *Remove with data*

การเปลี่ยนแปลงส่วนใหญ่เขียนลงไฟล์ทันที ส่วนที่เปลี่ยนบ่อยจะรวมเขียนเป็นช่วง (ตำแหน่งที่ดูทุก 2 วินาที สถานะเพลงทุก 10 วินาที party ทุก 20 วินาที สถิติอันดับทุกนาที) และเขียนให้หมดก่อนรีสตาร์ทเพื่ออัปเดตหรือก่อนหยุด server

## การสำรองข้อมูล {#backups}

ใช้ **[Snapshot](snapshots.md)** — โฟลเดอร์ data ทั้งหมดในไฟล์เดียว สร้างเองหรือตั้งเวลาอัตโนมัติ restore ได้ในคลิกเดียว และใช้ย้ายไป server ใหม่ได้

ถ้าจะทำเอง: copy โฟลเดอร์ data (ไฟล์เขียนแบบ atomic จึง copy ระหว่างที่ server ทำงานได้) ยกเว้น `bin/`, `tmp/` และแคช

## ความเร็วและขนาด {#speed-and-size}

- คำตอบ JSON ที่ใหญ่กว่า 1 KB ถูกบีบอัดด้วย gzip (รายการ library ใหญ่ๆ เล็กลง ~90%)
- รายการ library มี ETag ถ้าไม่เปลี่ยนจะไม่ส่งซ้ำ
- subtitle แบบตัวอักษรและภาพตัวอย่างบนแถบเลื่อนเก็บแคชไว้หลังใช้ครั้งแรก

## ข้อจำกัด {#limitations}

- ครั้งแรกที่เปิด subtitle แบบตัวอักษร server ต้องอ่านทั้งไฟล์เพื่อดึงออกมา (ไฟล์ 20 GB ใช้เวลาหลายสิบวินาที) หลังจากนั้นใช้แคช
- *Server remux* กรอไปที่ keyframe ที่ใกล้ที่สุดก่อนจุดที่เลือก (ปกติเร็วกว่า 2–10 วินาที)
- การ transcode 4K หรือฝัง subtitle ใช้ CPU มาก — บน seedbox ที่สเปกไม่แรงให้ตั้ง *Max height* เป็น 720p และลิมิต *Transcodes* เป็น 1
- การเล่นในเบราว์เซอร์ต้องใช้เบราว์เซอร์รุ่นใหม่ที่มี WebCodecs และ https ส่วน HEVC ต้องมี hardware ถอดรหัส
