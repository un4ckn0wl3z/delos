# Offline

แอปเล่นได้โดยไม่ต้องใช้ server จากสองที่ที่แยกกันชัดเจนในแท็บ **Offline**

## ☁️ โหลดจาก server {#downloaded-from-the-server}

ถ้า admin ให้สิทธิ์ **offline** (admin มีอยู่แล้ว):

- **หนังและตอน:** กดค้าง → **Download to this device** โหลดอยู่เบื้องหลังพร้อมการแจ้งเตือน หยุดชั่วคราวและโหลดต่อได้ โปสเตอร์ที่โหลดแล้วจะมีป้าย 📥
- **เพลง:** กดค้างที่เพลง → **Save to this device** หรือ **Save** ที่อัลบั้ม ศิลปิน หรือ playlist เพลงที่เซฟแล้วจะมี ✓
- **เซฟระหว่างเล่น:** **Play and save offline** (เมนูกดค้าง หรือ ⤓ ข้างปุ่ม Play) จะเซฟไฟล์ไปพร้อมกับเล่น ครั้งหน้าก็เล่นจากในเครื่องเลย *Offline → ⚙ → Save while playing* ทำแบบนี้กับทุกอย่างที่เล่น (ปิดไว้เป็นค่าเริ่มต้น) admin ปิดฟีเจอร์นี้รายคนได้

สิ่งที่เซฟไว้จะเล่นจากในเครื่องแม้ตอนออนไลน์ (ตัวเล่นขึ้นว่า **LOCAL**) และตำแหน่งที่ดูจะส่งกลับ server เมื่อเชื่อมต่อได้ **Remove from this device** ลบออกจากเครื่องเพื่อคืนพื้นที่ — ไฟล์ยังอยู่บน server

## 📁 โฟลเดอร์ของฉัน {#my-folders}

เพิ่มโฟลเดอร์วิดีโอของคุณเองในเครื่องได้ — เป็น *Movies*, *TV series* หรือ *Other videos* Delos อ่านชื่อไฟล์แบบเดียวกับ server และหาโปสเตอร์จาก TMDB: ผ่าน server ตอนที่ login อยู่ (ไม่ต้องมี key) หรือใช้ TMDB key ของคุณเอง (*Offline → ⚙*) ตอนที่ไม่ได้ login

บน iPhone / iPad โฟลเดอร์คือ *Files → On My iPhone → Delos → My Videos* ของแอป

ตัวเล่นแบบ offline อ่าน subtitle PGS, VobSub และ ASS จากไฟล์ MKV โดยตรง — ไม่ต้องใช้ server

## หาวิดีโอที่ save ไว้ {#find}

**Videos from server** และ **My folders** มีช่องค้นหา, ชิป **All · Movies · Series · Continue watching** และเลือกเรียงลำดับได้ตาม ชื่อ, ปี, ที่ save ล่าสุด หรือขนาดไฟล์ (ใหญ่สุดก่อน ช่วยเวลาจะหาอะไรลบให้ที่ว่างพอ)

## เพลงที่ save ไว้ {#music}

**Offline → Music** มีช่องค้นหาและแบ่งเป็น **Albums**, **Artists**, **Songs** (เรียงตามศิลปิน, album artist, ชื่อเพลง หรือที่ save ล่าสุด) และ **Playlists** (playlist ของเรา แอปเก็บไว้ทุกครั้งที่ออนไลน์ แสดงเฉพาะเพลงที่ save ไว้ในเครื่อง เรียงตามลำดับใน playlist) ทั้งหมดเล่นได้โดยไม่ต้องต่อ server

## ลบทีละหลายอัน {#select}

กด **Select** (☑) ในแท็บ **Videos from server**, **Music** หรือ **My folders** แล้วแตะอันที่จะลบ (หนัง, ทั้งซีรีส์, ทั้งอัลบั้ม) หรือกด **Select all** แล้ว **Remove** ของที่โหลดมาจะหายจากเครื่องอย่างเดียว ยังอยู่บน server ส่วนใน **My folders** ปุ่ม **Delete** จะลบไฟล์จริงออกจากเครื่อง (ถามยืนยันก่อน)

## ไฟล์ที่โหลดไปอยู่ที่ไหน {#where-downloads-go}

*Offline → ⚙ Offline settings*:

- **ในแอป** (ส่วนตัว เป็นค่าเริ่มต้น)
- **Android:** โฟลเดอร์ของแอปในหน่วยความจำเครื่องหรือ SD card (`Android/data/dev.un4ckn0wl3z.streammkv/files/Delos` — เห็นผ่าน USB และในแอปจัดการไฟล์ แต่ Android จะลบทิ้งเมื่อถอนแอป)
- **iPhone / iPad:** โฟลเดอร์ของแอปใน Files
- **Windows, macOS, Linux:** โฟลเดอร์ไหนก็ได้

ไฟล์ที่โหลดใหม่จะไปที่ใหม่ ส่วนไฟล์เดิมอยู่ที่เดิม

## โหมด offline {#offline-mode}

ที่หน้า login เลือก **Use offline — without a server** แล้วแอปจะเปิดเข้า offline library ทันทีตั้งแต่ครั้งต่อไป ถ้า login อยู่แต่ต่อ server ไม่ได้ หน้า error จะมีปุ่ม **Offline library** ให้ เพลงเล่นแบบ offline พร้อมปุ่มคุมบนหน้าล็อคจอได้ด้วย
