# Crash reports

เวลาแอป Delos เด้งหรือเจอ error แอปจะส่งรายงานไปที่ server ของมัน admin ดูได้ที่ **⚙ Settings → 🐞 Crash reports** ในหน้า admin

## ส่งอะไรมาบ้าง {#what-gets-sent}

| ประเภท | จาก | มาถึงเมื่อไหร่ |
|---|---|---|
| 💥 **native crash** — ตัวเล่น (libmpv) หรือ engine ของแอปพัง แล้ว Android ปิดแอป | Android 11+ | **ตอนเปิดแอปครั้งถัดไป** เพราะตอนกำลังเด้งส่งอะไรไม่ได้ Android จะเก็บบันทึกไว้ให้ แล้วแอปส่งตอนเปิดใหม่ บน **Android 12+** มี **backtrace** เต็มของทุก thread และ log บรรทัดท้ายๆ ของแอป |
| ☕ **Java crash** | Android | ตอนเปิดแอปครั้งถัดไป พร้อม stack |
| ⏳ **not responding** (ANR — ที่ Android ขึ้นว่า *"Delos ไม่ตอบสนอง"*) | Android 11+ | ตอนเปิดแอปครั้งถัดไป พร้อม stack ของทุก thread |
| 🎯 **app error** — error ในโค้ดของแอปเอง (ส่วนใหญ่แอปยังทำงานต่อ) | ทุกแอป: Android, iPhone/iPad, Windows, macOS, Linux | ทันที (หรือเมื่อ login แล้ว) |

ทุกรายงานมีเวอร์ชันแอป, platform, รุ่นเครื่องและเวอร์ชัน OS และชื่อ user ที่ login อยู่

!!! note "ครั้งแรก"
    แอปที่เพิ่งอัปเดตมามีระบบนี้ จะส่งสิ่งที่ Android เก็บไว้ใน**สัปดาห์ที่ผ่านมา** (3 อันล่าสุด) crash ที่เกิดก่อนอัปเดตก็จะขึ้นมาด้วย

## การอ่านรายงาน {#reading-them}

crash แบบเดียวกัน — signal เดียวกันและ stack ส่วนบนเหมือนกัน หรือ error เดียวกันจากจุดเดียวกัน — จะเป็น**แถวเดียวพร้อมจำนวนครั้ง** crash ที่เกิดซ้ำๆ จะไม่ท่วมรายการ แต่ละแถวบอกว่าเห็นล่าสุดและครั้งแรกเมื่อไหร่ เป็นอะไร (*SIGSEGV in libmpv.so (…) — thread mpv/vo*) เกิดตรงไหน กี่ครั้ง และใครเจอ

- **View** — รายงานล่าสุดแบบเต็ม: signal และ fault address, backtrace ของ thread ที่พัง (`#00 pc … libmpv.so (function+offset) (BuildId: …)`), thread อื่นๆ, log บรรทัดท้ายๆ และทุกครั้งที่เกิด กด **Copy** หรือ **⬇ Download** ไปแนบกับ bug report ได้
- **🗑** ลบทีละอัน, **🗑 Clear all…** ลบทั้งหมด

server เก็บได้ 300 แบบ (แบบที่ไม่เห็นนานที่สุดถูกลบก่อน) และรับได้ไม่เกิน 40 รายงานต่อชั่วโมงต่อ user รายงานอยู่ใน `crashes/` ใน[โฟลเดอร์ data](maintenance.md) และรวมอยู่ใน [snapshot](snapshots.md) ด้วย

## ปิดการส่ง {#turning-it-off}

user แต่ละคนปิดได้ในแอป: **Settings → About → Send crash reports** รายงานมี error, log บรรทัดท้ายๆ ของแอป, เวอร์ชันแอป และรุ่นเครื่อง
