# คำถามที่พบบ่อย

## การดู {#watching}

??? question "เบราว์เซอร์ขึ้นคำเตือนเรื่องใบรับรอง"
    server ใช้ใบรับรองในตัวอยู่ กด *Advanced → Proceed* ครั้งเดียว หรือติดตั้งใบรับรองจาก `https://<server>:<port>/tls` วิธีแก้ที่ดีที่สุดคือใช้ใบรับรองฟรีที่เบราว์เซอร์เชื่อถือบนโดเมนของคุณเอง — ดู [HTTPS](../get-started/https.md)

??? question "ตัวเล่นขึ้นว่า *remux · server* หรือ *transcode* แทน *direct · in browser*"
    การเล่นในเบราว์เซอร์ต้องใช้ **https** เบราว์เซอร์รุ่นใหม่ที่มี WebCodecs และอุปกรณ์ที่ถอดรหัสวิดีโอนั้นได้ (HEVC ต้องมี hardware รองรับ) เปิดผ่าน address https อัปเดตเบราว์เซอร์ หรือใช้[แอป](../apps/index.md) ซึ่งเล่นได้ทุกไฟล์ตามต้นฉบับ

??? question "กระตุกหรือโหลดค้างบ่อย"
    เน็ตของคุณตามบิตเรตของไฟล์ไม่ทัน ในเว็บแอปเลือก *Video → Server transcode* และลด *Max height* ในแอปเลือก ⚙ → *Transcode 720p* ในแอปยังเพิ่ม *Settings → Streaming buffer* ได้ด้วย

??? question "\"The server is busy\" / \"You're already watching 1 video at once\""
    ชนลิมิต stream ที่ admin ตั้งไว้ ลองโหมด *In browser* หรือ *Direct* (server ไม่ต้องทำงาน) ปิดตัวเล่นอีกอัน หรือถาม admin

??? question "subtitle ไม่ตรงกับเสียง"
    ใช้ **Sub delay** (− / + หรือ ++z++ / ++x++) ค่านี้จำแยกรายไฟล์

??? question "หนังเสียงเบา"
    เปิด **Boost** (×1.5 … ×5) ข้าง audio track หรือกด ++b++ ระบบจะจำไว้กับหนังเรื่องนั้น ดู [Volume boost](../watch/player.md#volume-boost)

??? question "เสียง surround กระตุกบนมือถือ"
    ในแอป: *Settings → Playback → Stereo audio (downmix 5.1 / 7.1)*

??? question "โปสเตอร์หรือชื่อเรื่องผิด"
    ขอให้ admin หรือ editor แก้ด้วย **✎ Edit** — ดู[แก้ไขและจัดระเบียบ](../watch/library-tools.md)

## Account {#accounts}

??? question "ลืม password"
    ให้ admin กด *Users → Reset password* หรือ admin บน seedbox รัน `~/streammkv/run.sh user passwd NAME`

??? question "ไม่เห็น library ที่เพื่อนเห็น"
    library กำหนดให้รายคนหรือผ่าน role ถาม admin

??? question "ไม่เห็นเมนู ⬇ Downloads"
    เฉพาะ admin และผู้ใช้ที่มีสิทธิ์ **downloader** ที่สั่งดาวน์โหลดได้ ดู[สิทธิ์](permissions.md)

## แอป {#apps}

??? question "Android ขึ้น \"App not installed\" ตอนอัปเดต"
    ถอนแอปเก่าออกก่อน แล้วติดตั้ง APK ใหม่ ตำแหน่งที่ดูอยู่บน server ไม่หาย

??? question "Delos บน iPhone เปิดไม่ขึ้น"
    แอปที่ใช้ Apple ID ฟรีหมดอายุใน 7 วัน ให้ refresh Delos ใน SideStore / AltStore

??? question "macOS บอกว่าแอปเสียหายหรือมาจากผู้พัฒนาที่ไม่รู้จัก"
    รัน `xattr -dr com.apple.quarantine /Applications/Delos.app` ครั้งเดียว หรือ *System Settings → Privacy & Security → Open Anyway*

??? question "ทีวีไม่เห็นแอป desktop"
    ทั้งคู่ต้องอยู่ในเครือข่ายเดียวกัน บน Windows อนุญาต Delos ใน *Private networks* บน Linux เปิด UDP 1900 และ TCP 58200 ดู[ทีวี](../apps/tv-dlna.md)

## การดูแล server {#running-the-server}

??? question "password ของ admin หลังติดตั้งอยู่ไหน"
    ตอนท้ายของผลลัพธ์จากตัวติดตั้ง หรือ `docker compose logs delos` ตั้งเองได้ด้วย `STREAMMKV_PASS` ก่อนรันครั้งแรก หรือรีเซ็ตด้วย `run.sh user passwd NAME`

??? question "ไม่มีโปสเตอร์"
    ใส่ TMDB key ที่ *Libraries → Metadata* แล้วกด **Test** library ประเภท *Other videos* จะไม่มีโปสเตอร์

??? question "torrent ไม่ทำงาน"
    เช็ค *Downloads → rtorrent → Test* ถ้าหาไม่เจอให้ใส่ address ของ rtorrent เอง การโหลด http และ YouTube ใช้ได้แม้ไม่มี rtorrent

??? question "โหลดจาก YouTube ไม่ได้"
    YouTube เปลี่ยนบ่อย ไปที่ *Settings → Tools → yt-dlp → Check / Update* (และ Deno) แล้วลองใหม่

??? question "อยากให้ทุกคนดูได้ช่วงงานอีเวนต์"
    [Open house](../admin/open-house.md)

??? question "backup อย่างไร"
    **⚙ Settings → 💾 Snapshots** — สร้างเอง หรือเปิด snapshot อัตโนมัติ ดู [Snapshot](../admin/snapshots.md)

??? question "ย้าย Delos ไป server อื่นอย่างไร"
    สร้าง snapshot → ดาวน์โหลด → ติดตั้ง Delos บน server ใหม่ → copy ไฟล์สื่อ → อัปโหลด snapshot → restore แล้ว map โฟลเดอร์ ดูทีละขั้นที่ [ย้ายไป server ใหม่](../admin/snapshots.md#move-to-a-new-server)
