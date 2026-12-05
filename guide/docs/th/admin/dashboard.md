# หน้า admin

เปิด `https://<server>:<port>/admin` (หรือ **🛡** ในแถบเมนูของเว็บแอป) ผู้ใช้ที่ไม่ใช่ admin จะเห็นแค่หน้า *My account* สำหรับเปลี่ยน password

ด้านบนมี **กล่องเวอร์ชัน** (เวอร์ชันปัจจุบัน **Auto-update**, **Check now** และ **Update now** เมื่อมีเวอร์ชันใหม่) และปุ่ม **↻ Restart** (เมื่อ server รีสตาร์ทตัวเองได้) **Change password** และ **Log out**

หน้า admin มี 6 แท็บ และจำแท็บล่าสุดไว้ (`/admin#users` เปิดแท็บนั้นได้ตรงๆ):

| แท็บ | มีอะไร |
|---|---|
| 📊 **Overview** | การ์ดสรุป ประกาศ ใครกำลังดู การเชื่อมต่อและลิมิต รายการที่ดูล่าสุด |
| 📚 **Libraries** | [Library](libraries.md) และ [Metadata (TMDB)](libraries.md#metadata-tmdb) |
| 🙋 **Requests** | [คำขอหนัง](../together/requests.md)ของทุกคน พร้อมสถานะ โน้ต โหวต และตัวกรอง |
| ⬇ **Downloads** | [การดาวน์โหลด rtorrent torrent กฎการ seed และลิมิตความเร็ว](downloads.md) |
| 👥 **Users & roles** | [Role และผู้ใช้](users-roles.md) |
| ⚙ **Settings** | [Open house](open-house.md), [snapshot](snapshots.md), [หน้า login, tools, features, ไฟล์ในแชท, ข้อมูลอันดับ, FTP, Discord, HTTPS](settings.md) |

## Overview {#overview}

### การ์ด {#cards}

| การ์ด | แสดง |
|---|---|
| **Users** | จำนวน account |
| **Library** | จำนวนไฟล์และขนาดรวม |
| **Disk** | พื้นที่ว่างบนดิสก์สื่อ |
| **Streams** | stream ที่เปิดอยู่ และ slot transcode / light ที่ใช้ไป |
| **Uptime** | server ทำงานมานานเท่าไหร่ และหน่วยความจำ |
| **Traffic** | ความเร็วอัปโหลด ↑ และดาวน์โหลด ↓ สดๆ ข้อมูลที่ส่งไปตั้งแต่เปิด server กราฟช่วงนาทีที่ผ่านมา และค่าสูงสุด |
| **ffmpeg** | เวอร์ชัน ffmpeg และขนาดแคช subtitle |

!!! info "เกี่ยวกับ traffic monitor"
    Traffic นับจากการเชื่อมต่อของ server เอง จึงเป็นข้อมูลที่วิ่งผ่านเครือข่ายจริง (ทั้งเว็บแอป แอป และ API — ไม่รวม FTP) แทบไม่กินทรัพยากร: แค่บวกตัวนับทุกครั้งที่อ่านหรือเขียน และคำนวณความเร็วทุก 2 วินาที (แสดงเป็นค่าเฉลี่ย 6 วินาที)

### 📣 ประกาศ {#announcements}

โพสต์ข้อความถึงผู้ใช้ — ดู[การตั้งค่า → ประกาศ](settings.md#announcements)

### Watching now {#watching-now}

ทุกคนที่เปิดตัวเล่นอยู่: ใคร ดูอะไร (🎬 / 🎵) ตำแหน่ง ▶ กำลังเล่นหรือ ⏸ หยุดไว้ และใช้แอปอะไร แขก [Open house](open-house.md#seeing-what-guests-watch) ก็ขึ้นที่นี่ด้วย แยกแถวตาม browser (*🎪 guest 1 · address · browser*)

### Connections {#connections}

stream ที่เปิดอยู่: ผู้ใช้ ไฟล์ **โหมด** (`direct`, `copy`, `transcode`, `audio-transcode`, `download`…) **Speed** ของการเชื่อมต่อนั้นตอนนี้ (ชี้เมาส์เพื่อดูข้อมูลที่ส่งไปแล้ว) แอปที่ใช้ และเริ่มมานานเท่าไหร่

**Limits** (มีผลทันที ไม่ต้องรีสตาร์ท):

| ลิมิต | นับอะไร | ค่าเริ่มต้น |
|---|---|---|
| **Transcodes** | การเข้ารหัสวิดีโอใหม่ (โหมด Transcode, การฝัง subtitle DVB) — กิน CPU หนัก seedbox ทั่วไปรับได้ 1–2 ตัวที่ 1080p | 3 |
| **Light streams** | งาน ffmpeg ที่ไม่เข้ารหัสวิดีโอใหม่: server remux และการแปลงเพลงสดๆ | 10 |
| **Per user** | จำนวนวิดีโอต่างเรื่องที่คนหนึ่งดูพร้อมกันได้ ทุกโหมด (รวม Direct ของแอป) เพลงไม่นับ admin ไม่ถูกจำกัด แขกใน [Open house](open-house.md) นับแยกกันคนละโควต้า | 0 = ไม่จำกัด |

เมื่อชนลิมิต ตัวเล่นจะบอกเหตุผล (เช่น *"The server is busy: 2 of 2 transcodes running — try Direct mode"*)

### Traffic history {#traffic-history}

ข้อมูลที่ server ส่งออกไป **แยกตาม user** และแยกเป็น **video** (ดูวิดีโอ ซับ ภาพตัวอย่าง), **music**, **download** (เซฟไฟล์) และ **other** (รูป ข้อมูล library ตัวเว็บแอป) เลือกช่วงได้ **Today**, **7 days**, **30 days**, **This month**, **Last month** หรือ **13 months** (รายเดือน): มีกราฟแท่งรายวัน (หรือรายเดือน) และตารางยอดรวมกับสัดส่วนของแต่ละ user บนมือถือจะแสดงรายละเอียดแต่ละประเภทใต้ยอดรวม

- นับระหว่างที่ส่ง (บวกตัวเลขครั้งเดียวต่อการเขียน) เก็บใน memory และบันทึกลง `traffic_history.json` ทุกนาที — เก็บย้อนหลัง 13 เดือน วันที่ใช้เวลาของ server
- แขก Open house นับรวมใน account แขก ส่วน **—** คือข้อมูลที่ส่งก่อน login (ตัวเว็บแอป หน้า login)
- นับสิ่งที่ Delos ส่งหลังบีบอัดแล้ว — ไม่รวม FTP และสิ่งที่ torrent client อัปโหลด การ์ด **Traffic** แบบ live ด้านบนนับทั้งการเชื่อมต่อ ตัวเลขสองที่จึงต่างกันได้เล็กน้อย
- **🗑 Clear history…** เริ่มนับใหม่จากตอนนี้

### Recently watched {#recently-watched}

สิ่งที่ทุกคนดูล่าสุด
