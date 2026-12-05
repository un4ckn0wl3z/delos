# การใช้แอป

## หลาย server {#servers}

คุณ login ได้ **หลาย Delos server** — ของคุณเอง ของเพื่อน แต่ละ server มี account คุณภาพ และภาษาแยกกัน

- **Home** แสดง server ทั้งหมดพร้อมชื่อเล่นและจุดบอกสถานะออนไลน์ แตะครั้งเดียวเพื่อสลับ
- **Settings → Account → Servers** (*Manage servers*): **Add server**, เปลี่ยนชื่อ (*Name this server*) หรือลบ

## การใช้งานแท็บ {#getting-around}

แท็บด้านล่าง (ถ้าจอกว้างจะอยู่ด้านซ้าย):

| แท็บ | มีอะไร |
|---|---|
| **Videos** | Home (Continue watching, Recently added), library หนัง ซีรีส์ และวิดีโอ พร้อมตัวกรองแนวและการค้นหา |
| **Music** | อัลบั้ม ศิลปิน แนว เพลง playlist และตัวเล่นเพลง |
| **Offline** | สิ่งที่เซฟไว้ในเครื่องและโฟลเดอร์ของคุณ — ดู [Offline](offline.md) |
| **Chat** | แชท และ **Party**, **Ranking**, **Requests**, **My profile**, **Watchlist** มีจุดแจ้งข้อความที่ยังไม่อ่านและข่าวเรื่องการขอหนัง |
| **Downloads** | สั่งดาวน์โหลดและจัดการ torrent — เฉพาะคนที่มีสิทธิ์ดาวน์โหลด |

แถบด้านบนมี **📣 ประกาศ**, **📡 Remote** (ควบคุมคอม / ทีวี), **🎉 Party**, ⟳ โหลดใหม่ และ ⚙ **Settings** เวลาเล่นเพลงจะมี mini player อยู่เหนือแท็บ

## เมนูกดค้าง {#long-press-menus}

**กดค้าง** ที่โปสเตอร์ ตอน หรือเพลง (บนคอมใช้คลิกขวา) จะมี:

- **Play / Resume**, **Start over**
- **Play and save offline** — เซฟลงเครื่องไปพร้อมกับดู
- **Play on…** — เล่นบนคอมหรือทีวี มือถือเครื่องนี้กลายเป็น[รีโมท](remote.md)
- **Send to a friend…** — ส่งเข้าแชท
- **Mark as watched** / **Mark as not watched** — [เครื่องหมายดูแล้ว ✓](../watch/web-app.md#watched-marks) ถ้ากดที่ซีรีส์จะติดทุกตอน
- **Remove from Continue watching**
- **Download to this device** (หนัง ตอน) / **Save to this device** (เพลง) และ **Remove from this device** — ต้องมีสิทธิ์ *offline*
- **Identify…** / **Re-detect** — แก้การจับคู่กับ TMDB (admin และ editor)
- **Delete from server** — ใน library ส่วนตัวของคุณ

หนังและตอนที่ดูแล้วมี **✓** สีเขียว ในหน้าซีรีส์แต่ละตอนมีปุ่ม **○ / ✓** และมี **Mark season watched** ข้างปุ่มเลือกซีซัน หน้าหนังมี **Mark watched** ส่วน **Clear all ✓ watched…** อยู่ในโปรไฟล์ของคุณ

## ตัวเล่น {#the-player}

ด้านบนของตัวเล่นบอกว่าวิดีโอมาจากไหน: **LOCAL** (สีเขียว — เซฟไว้ในเครื่องหรือโฟลเดอร์ของคุณ) หรือ **STREAM · Direct / Transcode** (สีฟ้า)

ปุ่ม: 🎉 **ดูด้วยกัน**, **Audio**, **Subtitles**, ⚙ **Settings**, 🔒 **ล็อคจอ** และ (บนคอม) เต็มจอ ในเมนู ⚙ มี:

- **Quality** — *Direct (original)* หรือ *Transcode 1080p / 720p / 480p* (ประหยัดเน็ตมือถือ)
- **Subtitle delay**, **Subtitle size**, **Subtitle position** (สูงสุด +60%)
- **Volume** และ **Volume boost** (*Off*, *×1.5* … *×3* จำไว้รายเรื่องและใช้ร่วมกับเว็บแอป — บน Windows และ Linux มี limiter ส่วน Android, iPhone/iPad และ Mac เป็นการขยายเสียงตรง ๆ ฉากที่ดังมากอาจแตกที่ ×2.5–×3)
- **Fill screen (crop)** และ **Enhance**

subtitle ทุกแบบแสดงได้: ตัวอักษร, ASS/SSA พร้อมสไตล์, PGS และ VobSub

### ท่าทาง {#gestures}

- **แตะสองครั้ง** ด้านซ้ายหรือขวา (หนึ่งในสามของจอ): ย้อน / ข้าม 10 วินาที
- **แตะสองครั้ง** ตรงกลาง: เล่น / หยุด (บนคอมคือเต็มจอ)
- **🔒 ล็อคจอ**: การแตะและปุ่ม Back ไม่มีผล แตะจอ แล้วแตะ 🔒 ทางซ้ายเพื่อปลดล็อค

### คีย์ลัด (คอม) {#keys-computers}

++space++ เล่น/หยุด · ++arrow-left++ / ++arrow-right++ ±10 วิ · ++j++ / ++l++ ±30 วิ · ++arrow-up++ / ++arrow-down++ เสียง · ++m++ ปิดเสียง · ++b++ volume boost · ++a++ audio · ++c++ subtitle · ++z++ / ++x++ sub delay · ++f++ เต็มจอ · ++esc++ ออกจากเต็มจอ ส่วน ++f11++ ทำให้ทั้งแอปเต็มจอ (จำค่าไว้)

## การตั้งค่า {#settings}

| หมวด | การตั้งค่า |
|---|---|
| **Account** | รูปโปรไฟล์ (เปลี่ยน / ลบ), address ของ server, **Servers**, เวอร์ชันของ server, **Sign out** |
| **Quality** | คุณภาพเริ่มต้น — *Direct* หรือ *Transcode* — และความสูงสูงสุดตอน transcode |
| **Preferred languages** | ภาษาเสียงและ subtitle ตัวแรกที่เจอจะถูกใช้ (เช่น `jpn,eng` / `tha,eng`) |
| **Playback** | **Stereo audio (downmix 5.1 / 7.1)** — แก้เสียง surround กระตุกบนมือถือหลายรุ่น ปิดไว้ถ้าต่อ AV receiver **Enhance picture** — Anime4K *light / balanced / quality* สำหรับแอนิเมชัน หรือ *RTX Super Resolution* บน Windows ที่มีการ์ด NVIDIA RTX **Smooth motion** — ผสมเฟรมให้ตรงกับรีเฟรชเรตของจอ **Picture look** — Standard, Vivid, Cinema หรือปรับเองแบบ Custom **Streaming buffer** — *Auto* (ประมาณ 2 นาทีของไฟล์) หรือ 64 MB – 1 GB **Subtitle size** |
| **TV** | **Share to TV (DLNA)** — แอป desktop ดู[ทีวี](tv-dlna.md) |
| **Desktop** | **Keep running in the tray when closed** Delos เปิดได้ทีละหน้าต่าง: เปิดซ้ำจะเรียกหน้าต่างเดิมขึ้นมา |
| **Discord** | **Show on my Discord profile** — ดู[สถานะบน Discord](discord.md) |
| **About** | เวอร์ชันแอป, **Check for app updates**, **Send crash reports** ([ส่งอะไรบ้าง](../admin/crash-reports.md)) |
