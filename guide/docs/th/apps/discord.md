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

!!! warning
    เว็บแอปต้องเปิดผ่าน **https** (หรือ `localhost`) — เบราว์เซอร์ไม่ยอมให้หน้า http ธรรมดาเชื่อมต่อ bridge

## สำหรับ admin {#for-admins}

**⚙ Settings → Discord** ในหน้า admin ตั้ง **Application ID**, **ปุ่ม** 2 ปุ่มที่คนอื่นเห็นบนโปรไฟล์ (*Open this film / song on the web*, *Visit the web app*, *Get Delos*, *Join our Discord* หรือไม่มี) และลิงก์เชิญ **Join our Discord** ที่จะโชว์ให้ผู้ใช้ **Turn off for everyone** ปิดสถานะบน server นี้ ดู[การตั้งค่า](../admin/settings.md#discord)
