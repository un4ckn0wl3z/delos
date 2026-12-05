# ผู้ใช้ role และสิทธิ์

**👥 Users & roles** ในหน้า admin ผู้ใช้แต่ละคนมีตำแหน่งที่ดูค้าง track ที่เลือก playlist watchlist และแชทเป็นของตัวเอง

## ผู้ใช้ {#users}

เพิ่มผู้ใช้ด้วยชื่อและ password (เว้น password ว่างเพื่อให้ระบบสร้างให้) แต่ละแถวแสดงป้าย (*admin*, *editor*, *downloader*, *offline*, *ftp*, role ของเขา — หรือ **Guest** ถ้าไม่มี role) ออนไลน์ล่าสุด ดูไปเท่าไหร่ stream ที่เปิดอยู่ อุปกรณ์ที่ใช้ และพื้นที่ที่ใช้สำหรับ library ส่วนตัว

สิ่งที่ทำกับผู้ใช้ได้:

| ปุ่ม | ทำอะไร |
|---|---|
| **Reset password** | ตั้ง password ใหม่ (หรือให้ระบบสร้าง) — ออกจากระบบทุกเครื่อง |
| **Make admin / Remove admin** | ควบคุมได้ทั้งหมด เห็นทุกอย่าง ไม่ถูกจำกัด |
| **Roles** | ให้หรือเอา role ออก |
| **Libraries** / **Extra libraries** | ถ้าไม่มี role: เห็น library ไหนบ้าง (ค่าเริ่มต้นทั้งหมด) ถ้ามี role: library *เพิ่มเติม* นอกเหนือจาก role |
| **Make editor** | แก้ชื่อเรื่อง โปสเตอร์ และข้อมูลได้ (✎ Edit, Identify…, Group as series) |
| **Make downloader** | สั่งดาวน์โหลดและสร้าง library ส่วนตัวได้ |
| **Allow offline** | เซฟหนังและเพลงลงเครื่องได้ (และ ⬇ Save ในเบราว์เซอร์) |
| **Save while playing: on / off** | ให้แอปเซฟระหว่างเล่นได้หรือไม่ (ต้องมีสิทธิ์ *offline*) |
| **FTP** | *No FTP*, *Download only* หรือ *Download and upload* — ดู [FTP](settings.md#ftp) |
| **Limits** | สำหรับ library ส่วนตัว: *Max items* และ/หรือ *Max storage (GB)* |
| **History** | ดูอะไรไปบ้างและหยุดตรงไหน — ล้างได้ |
| **Sign out** | ออกจากระบบทุก session ของผู้ใช้นั้นทุกเครื่อง |
| **Remove picture** | ลบรูปโปรไฟล์ |
| **Delete** | ลบ account |

## Role {#roles}

**Role** คือชุด library ที่ตั้งชื่อไว้ — เช่น *Family*: Movies + Series + Kids, *Music only*: Music หรือ **All libraries** (รวม library ที่เพิ่มทีหลัง) — และจะใส่สิทธิ์เพิ่มด้วยก็ได้: **editor**, **downloader**, **offline**

```mermaid
flowchart LR
  F["🏷 Family"] --> L1["🎬 Movies"]
  F --> L2["📺 Series"]
  MU["🏷 Music lovers"] --> L3["🎵 Music"]
  theo --> F
  theo --> MU
  ploy --> F
  sam["sam (Guest)"] -. "รายการของตัวเอง" .-> L1
  A["👑 admin"] ==> ALL["ทุกอย่าง"]
```

- ให้ role กับผู้ใช้ที่ **Users → Roles** ได้หลาย role ผู้ใช้เห็นทุก library ของทุก role ที่มี และสิทธิ์รวมกัน
- **Extra libraries** ให้ผู้ใช้คนหนึ่งเห็นเพิ่มนอกเหนือจาก role
- ลบ role แล้ว role นั้นจะหายจากสมาชิกทุกคน
- ผู้ใช้ที่ไม่มี role ใช้รายการ library ของตัวเองแบบเดิม และแสดงเป็น **Guest**
- admin เห็นทุกอย่างเสมอ

ทุกคนเห็น role ของตัวเองใต้ชื่อในเว็บแอปและแอป และเห็น role ของคนอื่นข้างชื่อใน People

!!! tip "ตั้งแบบง่ายๆ"
    1. สร้าง role **Family** แบบ *All libraries* และ *offline*
    2. สร้าง role **Friends** ที่เห็นแค่ Movies และ Series
    3. ให้สิทธิ์ **downloader** กับคนหนึ่งหรือสองคนที่เป็นคนหาหนังเข้า (ผ่าน role หรือรายคน)

สิทธิ์ทั้งหมดอธิบายไว้ที่ [สิทธิ์](../reference/permissions.md)

## ผ่าน command line {#from-the-command-line}

บน seedbox:

```bash
~/streammkv/run.sh user list
~/streammkv/run.sh user add NAME [--admin] [--password P]
~/streammkv/run.sh user passwd NAME
~/streammkv/run.sh user admin NAME on|off
~/streammkv/run.sh user revoke NAME      # ออกจากระบบทุกเครื่อง
~/streammkv/run.sh user del NAME
```

ไม่ใส่ password ระบบจะสร้างให้ server ที่รันอยู่จะเห็นการเปลี่ยนแปลงภายใน 2 วินาที ข้อมูลผู้ใช้เก็บใน `<data>/users.json` โดย hash password ด้วย PBKDF2-SHA256
