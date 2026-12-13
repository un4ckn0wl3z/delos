# สถานะบน Discord

โชว์ **Watching …** / **Listening to …** พร้อมโปสเตอร์บนโปรไฟล์ Discord ระหว่างที่คุณเล่น

## ในแอป desktop {#in-the-desktop-app}

**Settings → Discord → Show on my Discord profile** ต้องเปิด Discord ไว้ในคอมเครื่องเดียวกัน ถ้าขึ้นว่า *Turned off on this server by the admin* ให้ถาม admin

## ในเบราว์เซอร์ (Delos Bridge) {#in-the-browser-delos-bridge}

หน้าเว็บคุยกับแอป Discord โดยตรงไม่ได้ เว็บแอปจึงต้องผ่าน **Delos Bridge** — โปรแกรมเล็กๆ (ประมาณ 9 MB ไม่มีหน้าต่าง) ที่รันบนคอมเครื่องเดียวกับ Discord และรับการเชื่อมต่อเฉพาะที่ `127.0.0.1:26481`

1. โหลด `delos-bridge-…` สำหรับระบบของคุณจาก [release ล่าสุด](https://github.com/un4ckn0wl3z/delos/releases/latest):
    - **Windows:** เปิดครั้งเดียว มันจะ copy ตัวเองไปที่ `%LOCALAPPDATA%\Programs\Delos Bridge` เปิดพร้อม Windows และทำงานค้างไว้ โหลดเวอร์ชันใหม่มาเปิดแบบเดียวกันเพื่ออัปเกรด
    - **macOS / Linux:** `chmod +x delos-bridge-*` (macOS เพิ่ม `xattr -d com.apple.quarantine delos-bridge-*`) แล้ว `./delos-bridge-… -install` — จะเปิดตอน login และเปิดทันที
2. ในเว็บแอป: **Chats → 🎮 Discord status** → เปิด → **Connect** Bridge จะเปิดหน้าของมันถามว่า *Let https://your-server set your Discord status?* → **Allow** Chrome / Edge อาจถามว่าจะให้เว็บเข้าถึงอุปกรณ์ในเครือข่ายไหม — อนุญาต (นั่นคือ bridge)

เฉพาะเว็บที่คุณอนุญาตเท่านั้นที่ตั้งสถานะได้ หน้าของ bridge ที่ `http://127.0.0.1:26481` แสดงสถานะ Discord และเว็บที่อนุญาตไว้ (มีปุ่ม **Remove**) เปิด/ปิดการเปิดพร้อมคอม และหยุด bridge ได้ คำสั่ง `delos-bridge -uninstall` หยุดและเอาออกจากการเปิดอัตโนมัติ

**อัปเดต:** bridge อัปเดตตัวเอง — หลังเปิด 1 นาทีและวันละครั้ง มันจะหา release ใหม่ของ Delos โหลดไฟล์ของตัวเอง เช็กกับ SHA-256 ที่ GitHub ระบุไว้ (ไม่ตรงก็ทิ้ง) สลับไฟล์แล้วเปิดใหม่ เว็บที่อนุญาตและการตั้งค่ายังอยู่ครบ ปิดได้หรือกด **Check now** ในหน้าของ bridge ส่วน bridge ที่เก่ากว่าฟีเจอร์นี้ต้องอัปเดตเองหนึ่งครั้ง: โหลดไฟล์ใหม่แล้วเปิด (Windows) หรือวางทับตัวเก่าแล้วรัน `-install` อีกครั้ง (macOS / Linux)

**บนทีวี:** สิ่งที่เล่นบนทีวีจาก Delos ก็ขึ้นบน Discord ด้วย พร้อม *📺 ชื่อทีวี* — จากแอป desktop (ทีวีที่ผ่าน DLNA ของมัน) และจากเว็บ (ทีวีที่ผ่าน Delos Bridge) เมื่อคอมเครื่องนั้นไม่ได้เล่นอะไรเอง

## สิ่งที่เล่นบนเครื่องอื่นของคุณ {#what-you-play-on-your-other-devices}

ตอนที่คอมเครื่องที่มี Discord ไม่ได้เล่นอะไร สถานะจะแสดงสิ่งที่คุณเล่น**ที่อื่น**: แอปบนมือถือ (เพลง หนัง ทีวีที่มือถือสั่ง) คอมเครื่องอื่น เบราว์เซอร์อื่น อันที่กำลังเล่นล่าสุดจะขึ้นก่อน ส่วนอันที่ pause ไว้จะขึ้นเฉพาะตอนไม่มีอะไรเล่นอยู่

- **แอป desktop:** *Settings → Discord → …and on my other devices* (เปิดเป็นค่าเริ่มต้น)
- **เบราว์เซอร์:** *Chats → 🎮 Discord status → …and what I play on my other devices* (เปิดเป็นค่าเริ่มต้น) Delos Bridge จะถาม server ของคุณเองทุก 15 วินาที จึงทำงานต่อได้**แม้ไม่ได้เปิดแท็บ Delos** มันได้ token ที่อ่านได้อย่างเดียวคือ *ตอนนี้คุณเล่นอะไร* (90 วัน; ใช้ไม่ได้ทันทีเมื่อเปลี่ยนรหัสผ่านหรือ sign out ทุกเครื่อง) หน้าของ bridge จะขึ้น *also what you play on your other devices* ข้างชื่อเว็บ

ถ้ารันทั้งแอป desktop และ Delos Bridge บนคอมเครื่องเดียวกัน bridge จะแสดงเครื่องอื่นๆ และข้ามสิ่งที่แอป desktop เครื่องนั้นเล่น (ซึ่งขึ้นเองอยู่แล้ว) — ไม่ขึ้นซ้ำ ปกเพลงจะเป็นโลโก้ Delos (ต้อง sign in ซึ่ง Discord ไม่มี) ส่วนโปสเตอร์หนังขึ้นปกติ

!!! warning
    เว็บแอปต้องเปิดผ่าน **https** (หรือ `localhost`) — เบราว์เซอร์ไม่ยอมให้หน้า http ธรรมดาเชื่อมต่อ bridge

## ทีวีจากเบราว์เซอร์ (Delos Bridge) {#tvs-from-the-browser-delos-bridge}

bridge ตัวเดียวกันนี้ยังให้เว็บแอปเล่นบน **ทีวีในเครือข่ายของคอมเครื่องนี้** ได้ — ไม่ต้องมีแอป PC ไม่ต้องมีมือถือ: *Play on…* → **📺 set up** → เปิด *Find the TVs through Delos Bridge* ทีวีจะขึ้นใน *Play on…* (และในรีโมทของเครื่องอื่นของคุณ) เป็น **ตรงจาก server ผ่านเบราว์เซอร์นี้** ทีวีดึงหนังจาก server เองด้วย token ที่ใช้ได้เฉพาะไฟล์นั้น หน้าเว็บส่งคำสั่ง pause / กรอ / เสียง ต่อให้ตราบที่ยังเปิดอยู่ เสียงที่ทีวีเล่นไม่ได้ส่งเป็นสตรีม AC3 จาก server ส่วนภาพที่ทีวีเล่นไม่ได้ต้องใช้ PC ที่บ้าน (รายการเดียวกับในแอป ตั้งได้ในหน้าต่างนั้น) เว็บส่งให้ทีวีได้เฉพาะไฟล์ของตัวเองเท่านั้น

## แปล subtitle บน PC {#subtitle-translation-on-your-pc}

admin ให้ Bridge แปล subtitle ด้วย Ollama บนคอมเครื่องเดียวกันได้ด้วย ดู[แปล subtitle → เชื่อม PC](../admin/subtitles.md#pc) หน้าของ Bridge จะขึ้นว่า *translates its subtitles with Ollama on this computer* ใต้เว็บนั้น

## สำหรับ admin {#for-admins}

**⚙ Settings → Discord** ในหน้า admin ตั้ง **Application ID**, **ปุ่ม** 2 ปุ่มที่คนอื่นเห็นบนโปรไฟล์ (*Open this film / song on the web*, *Visit the web app*, *Get Delos*, *Join our Discord* หรือไม่มี) และลิงก์เชิญ **Join our Discord** ที่จะโชว์ให้ผู้ใช้ **Turn off for everyone** ปิดสถานะบน server นี้ ดู[การตั้งค่า](../admin/settings.md#discord)
