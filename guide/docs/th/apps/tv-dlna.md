# ทีวี (DLNA)

**แอป desktop** (Windows, macOS, Linux) ทำตัวเป็น **DLNA media server** ได้: สมาร์ททีวีในเครือข่ายบ้านเดียวกันเล่นสิ่งที่อยู่ในคอมเครื่องนั้นได้ — และถ้าต้องการ ก็เล่นทุกอย่างบน Delos server ได้ด้วย เหมาะกับคอมหรือเครื่องพกพา (เช่น ROG Ally) ที่วางไว้ข้างทีวี

```mermaid
flowchart LR
  TV["📺 ทีวี<br/>media player"] -- "เลือก / เล่น" --> DA["💻 แอป desktop<br/>DLNA server"]
  DA --> LF[("ไฟล์ที่โหลดไว้<br/>+ โฟลเดอร์ของคุณ")]
  DA -. "โฟลเดอร์ Online" .-> SV["🌱 Delos server"]
  DA --> Q{"ทีวีเล่นเสียง<br/>แบบนี้ไม่ได้?"}
  Q -->|"เล่นได้"| D1["ส่งไปตามเดิม"]
  Q -->|"ไม่ได้"| D2["ใช้ TV copy หรือ<br/>แปลงเป็น Dolby Digital สดๆ"]
```

## เปิดใช้งาน {#turn-it-on}

1. **Settings → Share to TV (DLNA)** (หรือ 📺 ในแท็บ Offline) → เปิด
2. **Windows:** อนุญาต Delos บน *Private networks* เมื่อถูกถาม **Linux** ที่มี firewall: เปิด UDP 1900 และ TCP 58200
3. บนทีวี เปิด media player แล้วเลือก **Delos (ชื่อคอม)**:
    - **LG:** Media Player / Photo & Video
    - **Samsung:** Connected devices
    - **Android TV:** VLC หรือ Kodi (UPnP)

ข้างในมี *Recently added*, *Movies*, *TV shows* → ซีซัน → ตอน, *Videos* และ *Music* (อัลบั้ม ศิลปิน เพลงทั้งหมด) พร้อมโปสเตอร์ เปลี่ยนชื่อ server ได้ในหน้าเดียวกัน ทำงานตอนที่แอปเปิดอยู่

ไฟล์ส่งไปตามต้นฉบับ กรอได้ ถ้ามีไฟล์ `.srt` ข้างวิดีโอ จะส่งให้ทีวีเป็น subtitle ด้วย

## เสียงที่ทีวีเล่นไม่ได้ {#audio-the-tv-cant-play}

ทีวีหลายรุ่นเล่น **DTS** หรือ **TrueHD / Atmos** ไม่ได้ (คุณเลือกได้ว่าแบบไหน) track เหล่านั้นจะถูกแปลงเป็น **Dolby Digital 5.1** สดๆ — ภาพไม่ถูกแตะต้อง — และกรอได้ตามเวลา ต้องใช้ ffmpeg ซึ่งหน้านี้จะโหลดให้ (≈ 150 MB)

## TV copy (แปลงล่วงหน้า) {#tv-copies-convert-ahead}

สร้างไฟล์ที่แปลงแล้วไว้ล่วงหน้า — ทีละไฟล์ ทั้งหมด หรืออัตโนมัติสำหรับไฟล์ใหม่ — จะได้ไม่ต้องแปลงระหว่างดู และกรอได้บนทีวีทุกรุ่น ไฟล์ copy เก็บในโฟลเดอร์ของแอป ลบเมื่อไหร่ก็ได้ ไฟล์ online ก็สร้าง copy ได้

## Online library (passthrough) {#online-library-passthrough}

เปิดโฟลเดอร์ **Online** เพื่อแสดง library ของ server บนทีวีด้วย ไฟล์จะสตรีมจาก server ผ่านคอม (กรอได้) สำหรับไฟล์ที่ต้องแปลง เลือกได้ว่าจะแปลงที่ไหน: **This PC** (ffmpeg บนคอม) หรือ **Server** (seedbox แปลงให้ ใช้ CPU ของ seedbox)

## ข้อควรรู้ {#good-to-know}

- คอมจะไม่เข้าโหมด sleep ระหว่างที่ทีวีเล่นจากมัน (หรือหยุดไว้ไม่กี่นาที) หรือระหว่างแปลงไฟล์ บนเครื่องที่ใช้ *Modern Standby* (ROG Ally, โน้ตบุ๊กส่วนใหญ่) หน้าจอจะเปิดค้างไว้ เพราะปิดจอเท่ากับ sleep ปิดฟีเจอร์นี้ได้
- ทีวีที่คอมเครื่องนี้เห็นจะขึ้นใน **Play on…** และ Remote บนมือถือ — ดู[มือถือเป็นรีโมท](remote.md#tvs-without-delos)
