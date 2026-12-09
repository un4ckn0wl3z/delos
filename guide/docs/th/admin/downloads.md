# การดาวน์โหลดและ torrent

admin — และผู้ใช้ที่มีสิทธิ์ **downloader** — โหลดสื่อใหม่เข้า library ได้โดยตรง ในหน้า admin คือแท็บ **⬇ Downloads** ในเว็บแอปคือ **⬇ Downloads** ในแถบเมนู ในแอปคือแท็บ **Downloads**

```mermaid
flowchart LR
  L["วางลิงก์"] --> K{"ลิงก์แบบไหน?"}
  K -->|"http(s)"| H["server โหลดเอง<br/>(โหลดต่อหลังรีสตาร์ท)"]
  K -->|"magnet / .torrent"| RT["rtorrent<br/>โหลดและ seed"]
  K -->|"YouTube"| Y["yt-dlp<br/>วิดีโอ หรือเสียงพร้อม tag"]
  L --> DUP{"มีอยู่แล้ว?"}
  DUP -->|"ใช่"| W["⚠ เตือน · Download anyway?"]
  H --> F[("โฟลเดอร์ library")]
  RT --> F
  Y --> F
  F --> S["สแกน → จับคู่ → ขึ้นให้ทุกคนเห็น"]
```

## สั่งดาวน์โหลด {#add-a-download}

วางลิงก์ เลือก **library** และ **โฟลเดอร์** (ไม่บังคับ) แล้วกด **Download**

- **ลิงก์ http(s)** — server โหลดเอง เช็คพื้นที่ว่างก่อน โหลดต่อหลังรีสตาร์ทได้ และสแกน library ใหม่เมื่อเสร็จ
- **ลิงก์ magnet, ลิงก์ `.torrent` และการอัปโหลดไฟล์ `.torrent`** — ส่งให้ **rtorrent** ซึ่งโหลดเข้าโฟลเดอร์ library โดยตรงและ seed ต่อ ใน ruTorrent จะมี label `StreamMKV`
- **ลิงก์และ playlist ของ YouTube / YouTube Music** — โหลดด้วย yt-dlp ถ้าโหลดเข้า library **เพลง** จะได้เสียง — **M4A** (ตามที่ YouTube มี) หรือ **MP3** (คุณภาพ VBR สูงสุด) — พร้อมชื่อเพลง ศิลปิน อัลบั้ม และปก ถ้าเข้า library วิดีโอจะได้วิดีโอ (สูงสุด 1080p, mkv) playlist จะลงโฟลเดอร์ตามชื่อ playlist ถ้าเป็นวิดีโอที่อยู่ใน playlist ติ๊ก **Whole playlist** ได้ **🔄 Update** ที่ playlist ที่โหลดเสร็จแล้วจะโหลดเฉพาะที่เพิ่มมาใหม่

โหลดเฉพาะสิ่งที่คุณมีสิทธิ์เท่านั้น

### ไฟล์ซ้ำ {#duplicates}

ก่อนดาวน์โหลด Delos จะเช็ค:

- **torrent เดียวกัน** (ตาม info hash) — ถ้ามีใน rtorrent แล้วจะปฏิเสธและบอกว่าอยู่ที่ไหน
- **ไฟล์หรือลิงก์เดียวกัน**
- **หนังหรือตอนเดียวกัน** ที่มีใน library ประเภทเดียวกันอยู่แล้ว แม้ชื่อไฟล์ต่างกัน

สองกรณีหลังเลือก **Download anyway** ได้ หลังโหลดเสร็จและจับคู่แล้ว ชุดอื่นจะแสดงเป็น *⚠ Also in the library*

## rtorrent {#rtorrent}

ส่วนใหญ่ Delos หา rtorrent เจอเอง (อ่าน `~/.rtorrent.rc` และเช็ค socket path ที่ใช้กันบ่อย) ถ้าหาไม่เจอ ใส่ address เองที่ **Downloads → rtorrent** — socket path, `127.0.0.1:5000` หรือ URL ของ ruTorrent เช่น `https://user:pass@host/rutorrent/plugins/httprpc/action.php` — แล้วกด **Test**

Docker image มี rtorrent ในตัว ตัวติดตั้งบน seedbox จะใช้ตัวที่รันอยู่หรือเสนอติดตั้งแบบ static ให้ การโหลด http และ YouTube ใช้ได้แม้ไม่มี rtorrent

## จัดการ torrent {#managing-torrents}

แต่ละ torrent แสดงสถานะ (Downloading, Seeding, Paused, Stopped, Finished, Checking) ratio ปริมาณที่อัปโหลด ความเร็ว และ peer เจ้าของหรือ admin กด **⏸ Pause / ▶ Resume**, **⏹ Stop seeding** และ **🌱 Seed** ใหม่ได้ **🔁 Recheck files** ดู **Trackers & files** และ **Remove** — ลบเฉพาะ torrent (ไฟล์ยังอยู่) หรือลบ torrent **พร้อมไฟล์**

### สำหรับ admin: rtorrent ทั้งหมด {#for-admins-all-of-rtorrent}

**Torrents** แสดง *ทุกอย่าง* ใน rtorrent รวม torrent ที่เพิ่มจากที่อื่น มีตัวกรองและปุ่มเหมือนกัน พร้อม:

- **Seeding rule** — หยุดเมื่อถึง ratio และ/หรือหลัง seed ครบ N ชั่วโมง แล้ว *หยุด seed* หรือ *ลบ torrent (เก็บไฟล์ไว้)* แต่ละ torrent ตั้งค่าของตัวเองแทนได้ ดู [กฎการ seed และ hit-and-run](#seeding-rules)
- **Speed limits** — จำกัดความเร็ว ↓ / ↑ KB/s รวม (มีผลจนกว่า rtorrent จะรีสตาร์ท ถ้าอยากให้ถาวรใส่ `throttle.global_down.max_rate` / `throttle.global_up.max_rate` ใน `.rtorrent.rc`)
- **🧹 Find unused files** — แสดงไฟล์และโฟลเดอร์ในโฟลเดอร์ดาวน์โหลดของ rtorrent (หรือโฟลเดอร์ไหนก็ได้) ที่ไม่มี torrent ไหนใช้แล้ว พร้อมขนาด เลือกว่าจะลบอะไร ระบบจะเช็คแต่ละรายการซ้ำก่อนลบ library และโฟลเดอร์ของ Delos จะไม่ถูกเสนอให้ลบทั้งโฟลเดอร์

*Remove with data* ลบเฉพาะไฟล์ของ torrent นั้น ไม่มีวันลบโฟลเดอร์ library หรือ home ของคุณ

### กฎการ seed และ hit-and-run {#seeding-rules}

Private tracker มักกำหนดให้ seed แต่ละเรื่องไว้ระยะหนึ่ง (*hit and run* หรือ HnR) Delos seed ให้แต่ละ torrent ครบเงื่อนไขพอดีแล้วหยุด ประหยัด bandwidth

**torrent จะได้ limit ไหน** — ใช้อันแรกที่มี:

1. **ของตัวเอง** — **⋯ → Seeding limit for this torrent**: *Custom* ratio / ชั่วโมง หรือ *No limit*
2. **กฎของ tracker** — **Tracker rules → ＋ Add rule**: ชื่อ tracker (`bearbit.org` หรือวาง announce URL ก็ได้ subdomain นับด้วย) ratio ชั่วโมงที่ต้อง seed — ตั้ง **ตามขนาดไฟล์** ได้ — และทำอะไรเมื่อครบ
3. **ค่าเริ่มต้น** — บรรทัด **Seeding rule**

หยุดเมื่อถึง ratio **หรือ** ครบชั่วโมง แล้วแต่อย่างไหนถึงก่อน ตัวอย่างเงื่อนไขของ BearBit: ratio **1** และ **ต่ำกว่า 1 GB → 12 ชม.**, **ต่ำกว่า 5 GB → 24 ชม.**, **ใหญ่กว่านั้น → 48 ชม.**

วิธีนับ เพื่อไม่ให้หยุดเร็วเกิน:

- **ชั่วโมง = เวลาที่ seed จริง**: โหลดเสร็จ เริ่มอยู่ ไม่ได้ pause ช่วงที่ pause, rtorrent ล่ม หรือ server ปิดไม่นับ
- เผื่อไว้นิดหน่อย: เกินชั่วโมงไปอีก 15 นาที และ ratio +0.01
- ขนาด: 1 GB = 1,000,000,000 bytes ไฟล์ที่ขนาดก้ำกึ่งจะได้เวลาขั้นที่นานกว่า
- แต่ละ torrent แสดง **🌱 seeded X of Y h** และ limit ที่ใช้อยู่ พอหยุดจะขึ้น *auto-stopped: …* กด **🌱 Seed** เพื่อเริ่มใหม่เองได้ แล้วจะ seed ต่อไปเรื่อยๆ

**also torrents added outside Delos** — ติ๊กเพื่อให้กฎคุม torrent ที่ใส่เข้า rtorrent / ruTorrent ตรงๆ ด้วย ค่าเริ่มต้นปิดไว้ ไม่อย่างนั้น torrent ที่ตั้งใจ seed ไว้จะหยุดทันทีที่ ratio เกินค่าเริ่มต้น เวลา seed นับให้ทุก torrent อยู่แล้วไม่ว่าจะติ๊กหรือไม่ โดยเริ่มนับตั้งแต่เวอร์ชันนี้เห็น torrent นั้นครั้งแรก

## Library ส่วนตัว {#personal-libraries}

downloader สร้าง **library ของตัวเอง** ได้ที่ *Downloads → My libraries*: ตั้งชื่อ เลือกประเภท (Movies / TV / Music / Other videos) และเลือกว่าจะ **แชร์ให้ทุกคน** หรือไม่

- โฟลเดอร์จะถูกสร้างที่ `<personal libraries folder>/<user>/<library>` — ตั้งโฟลเดอร์หลักได้ที่ **⬇ Downloads → Personal libraries folder** (ค่าเริ่มต้น `~/streammkv-libraries`)
- library **ส่วนตัว** เห็นแค่เจ้าของและ admin library **แชร์** ทุกคนเห็น พร้อมป้าย *from bob*
- เจ้าของลบไฟล์ใน library ของตัวเองได้ ไม่มีใครลบใน library ของคนอื่นได้
- **ลิมิต** รายคน (*Users → Limits*): จำนวนรายการสูงสุดและ/หรือ GB สูงสุด ดาวน์โหลดที่จะเกินจะถูกปฏิเสธ และผู้ใช้ที่มีลิมิตโหลดเข้าได้เฉพาะ library ของตัวเอง
- เจ้าของ **🎁 Give** library ให้ทุกคนได้ ส่วน admin เปลี่ยนเจ้าของ library ไหนก็ได้ด้วย **Owner…**

## กฎสำหรับ downloader {#rules-for-downloaders}

downloader เห็นเฉพาะ library ที่ตัวเองมีสิทธิ์ เฉพาะเจ้าของหรือ admin ที่ยกเลิกหรือลบการดาวน์โหลดได้ และโหลดจาก address ในเครือข่ายส่วนตัวหรือ local ไม่ได้
