# Snapshot และการย้าย server

**Snapshot** คือข้อมูลทั้งหมดของ Delos รวมเป็นไฟล์เดียว — เหมือน snapshot ของ VM ทำไว้ก่อนเปลี่ยนอะไรใหญ่ๆ ตั้งให้ทำอัตโนมัติเป็น backup คืนค่าจากอันไหนก็ได้ หรือหอบไปลง server ใหม่

อยู่ที่ **⚙ Settings → 💾 Snapshots** ในหน้า admin

## ใน snapshot มีอะไร {#whats-in-a-snapshot}

| มี | ไม่มี |
|---|---|
| user และ role (hash ของ password), การตั้งค่า, library, ตำแหน่งที่ดูค้างและ track ที่เลือก, volume boost | **ไฟล์สื่อของคุณ** |
| แชทและไฟล์ในแชท, playlist, watchlist, party, คำขอหนัง, ประกาศ, สถิติอันดับ | แคชที่สร้างใหม่ได้ (subtitle, ภาพตัวอย่างบนแถบเลื่อน, เนื้อเพลง, trailer) |
| การแก้ไขข้อมูลหนังและการจับคู่ (index ของ library), รูปโปรไฟล์, โลโก้หน้า login | ffmpeg, yt-dlp, Deno ที่ Delos โหลดมาเอง |
| ใบรับรอง HTTPS, การตั้งค่า Let's Encrypt, key ที่ใช้ sign การ login | session ของ rtorrent ใน Docker image, snapshot อื่นๆ |
| โปสเตอร์และปก — เฉพาะเมื่อเลือก *with artwork* | |

ไฟล์เป็น `.tar.gz` ธรรมดา: มี `manifest.json` (ทำเมื่อไหร่ ที่ไหน Delos เวอร์ชันอะไร มี library และโฟลเดอร์อะไรบ้าง) และโฟลเดอร์ `data/`

!!! warning "เก็บ snapshot เป็นความลับ"
    snapshot มี hash ของ password แชท key และใบรับรอง ให้ดูแลเหมือนเป็น password

## สร้าง snapshot {#make-one}

กด **📸 Make a snapshot** ติ๊ก **with artwork** ถ้าต้องการรวมโปสเตอร์และปก (ไฟล์ใหญ่ขึ้น แต่หลัง restore ไม่ต้องโหลดภาพใหม่) ไฟล์จะเก็บไว้บน server และขึ้นในรายการ

แต่ละ snapshot ในรายการบอกเวลาที่สร้าง ประเภท server และเวอร์ชัน Delos ที่มา สิ่งที่อยู่ข้างใน และขนาด พร้อมปุ่ม:

- **⬇** — ดาวน์โหลดลงคอม
- **↺ Restore…** — ดู[การ restore](#restore)
- **🗑** — ลบ

ประเภท: **📸 manual** (คุณสร้างเอง), **⏱ automatic**, **↺ before a restore** (Delos สร้างให้ก่อน restore), **⬆ uploaded**

## Snapshot อัตโนมัติ {#automatic-snapshots}

ในแถว **Automatic**:

- **every** — *off*, ทุก 6 ชั่วโมง, 12 ชั่วโมง, วันละครั้ง, 3 วัน หรือสัปดาห์ละครั้ง
- **keep the newest** — snapshot อัตโนมัติที่เก่ากว่านี้จะถูกลบ (ค่าเริ่มต้น 7)
- **with artwork**
- **in** — โฟลเดอร์ที่เก็บ เว้นว่าง = `<data>/backups` กด **Browse…** เลือกดิสก์อื่นเพื่อแยก backup ออกจากข้อมูลจริง

snapshot ที่คุณสร้างเองและที่อัปโหลดเข้ามาจะไม่ถูกลบอัตโนมัติ ส่วน *before a restore* Delos เก็บไว้ 3 อันล่าสุด

## Purge {#purge}

**🧹 Purge…** ลบหลายอันพร้อมกัน: snapshot *อัตโนมัติ* ทั้งหมด, *before a restore* ทั้งหมด หรือ *ทุกอัน* — จะเลือกเฉพาะที่เก่ากว่า N วันก็ได้

## การ restore {#restore}

กด **↺ Restore…** ที่ snapshot ที่ต้องการ:

1. **Where are the media folders on this server?** โฟลเดอร์ของแต่ละ library ใน snapshot จะแสดงพร้อม ✓ (มีอยู่ในเครื่องนี้) หรือ ⚠ (ไม่มี) ถ้าย้ายสื่อไปที่อื่น ให้พิมพ์หรือกด **Browse…** เลือกที่ใหม่ แถวเดียวครอบคลุมได้หลาย library (ทุกอย่างที่อยู่ใต้โฟลเดอร์นั้นจะตามไป) และ library ส่วนตัวจะตามโฟลเดอร์หลักของมัน
2. **Also restore the HTTPS certificates and keys** — ถ้าเป็น server เดิมให้ติ๊กไว้ ถ้าเป็น server ที่ใช้ address อื่นให้เอาติ๊กออก
3. กด **↺ Restore**

จากนั้น Delos จะ:

- เซฟสถานะปัจจุบันเป็น snapshot **before a restore** (จึงย้อนการ restore ได้)
- เช็คว่าโฟลเดอร์ของทุก library มีอยู่จริง (ถ้าไม่มี จะแสดงรายการและให้เลือก **Restore anyway**)
- รีสตาร์ทแล้ววาง snapshot เข้าที่ก่อนจะโหลดอะไรทั้งนั้น

หลังจากนั้น login ใหม่ด้วย account **ใน snapshot** ส่วน address ของ rtorrent และการตั้งค่า snapshot ของเครื่องนี้จะคงไว้เหมือนเดิม

!!! note
    บนระบบที่ server รีสตาร์ทตัวเองไม่ได้ snapshot จะถูกวางเข้าที่ตอนที่คุณเปิด server ครั้งถัดไป

## ย้ายไป server ใหม่ {#move-to-a-new-server}

```mermaid
flowchart LR
  A["server เก่า:<br/>📸 Make a snapshot<br/>⬇ ดาวน์โหลด"] --> B["server ใหม่:<br/>ติดตั้ง Delos"]
  B --> C["copy ไฟล์สื่อไป<br/>(rsync, FTP, ดิสก์…)"]
  C --> D["⬆ อัปโหลด snapshot"]
  D --> E["↺ Restore — map<br/>โฟลเดอร์เก่า → ใหม่"]
  E --> F["login ด้วย<br/>account เดิม ✓"]
```

1. **บน server เก่า:** กด **📸 Make a snapshot** (with artwork) แล้ว **⬇** ดาวน์โหลด
2. **ติดตั้ง Delos** บน server ใหม่ ([ติดตั้ง](../get-started/install.md)) แล้ว login ด้วย admin ที่ตัวติดตั้งสร้างให้
3. **copy ไฟล์สื่อ** ไปที่ server ใหม่ — `rsync`, FTP, ดิสก์ แล้วแต่สะดวก snapshot ไม่มีไฟล์สื่อ
4. **⚙ Settings → 💾 Snapshots → ⬆ Upload a snapshot…**
5. **↺ Restore…** — map โฟลเดอร์เก่าแต่ละอันไปยังที่ที่สื่ออยู่ตอนนี้ เช่น `/home/old/torrents/Movies` → `/srv/media/Movies` ถ้า server ใหม่ใช้ address อื่น ให้เอาติ๊กใบรับรองออก
6. หลังรีสตาร์ท login ด้วย account admin **เดิม** user ตำแหน่งที่ดู playlist แชท คำขอหนัง และการแก้ไขข้อมูลอยู่ครบ และชี้ไปที่โฟลเดอร์ใหม่แล้ว

ถ้า address ยังเหมือนเดิม (เช่น ย้ายโดเมนมาชี้ที่เครื่องใหม่) แอปของทุกคนจะใช้ต่อได้โดยไม่ต้อง login ใหม่
