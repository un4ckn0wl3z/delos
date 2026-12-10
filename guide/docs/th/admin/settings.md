# การตั้งค่า

ส่วนใหญ่อยู่ในแท็บ **⚙ Settings** ของหน้า admin มีผลทันที ไม่ต้องรีสตาร์ท

## Open house {#open-house}

เปิดให้ทุกคนดูบนเว็บได้โดยไม่ต้อง login ชั่วคราว มีหน้าแยก: [Open house](open-house.md)

## Snapshot {#snapshots}

backup และ restore ข้อมูลทั้งหมดของ Delos ตั้งเวลาอัตโนมัติได้ และใช้ย้าย server: [Snapshot และการย้าย server](snapshots.md)

## หน้า login {#sign-in-page}

สิ่งที่คนเห็นก่อน login เข้าเว็บแอป:

| การตั้งค่า | ค่าเริ่มต้น |
|---|---|
| **Logo** — *Upload logo…* (PNG, JPEG, GIF หรือ WebP ไม่เกิน 2 MB สี่เหลี่ยมจัตุรัสดีที่สุด) | โลโก้ Delos — *Use the Delos logo* กลับไปใช้โลโก้เดิม |
| **Motto** — ข้อความหนึ่งบรรทัดใต้ชื่อ | 🌙 Artemis for films · ☀️ Apollo for music |
| **Notice for this page** — เห็นเฉพาะคนที่ยังไม่ login ขึ้นบรรทัดใหม่ได้ ลิงก์กดได้ | ไม่มี |
| **App downloads** — Android, iPhone / iPad, Windows, macOS และ Linux: ใส่ลิงก์ของคุณเอง หรือเว้นว่าง เอาติ๊กออกเพื่อซ่อนแพลตฟอร์มนั้น | ว่าง = ไฟล์จาก release ล่าสุดของ Delos |

หน้านี้แสดง **เวอร์ชัน** ของ server ด้วย แพลตฟอร์มของคนที่เปิดจะขึ้นก่อนและไฮไลต์ไว้ ลิงก์ชุดเดียวกันนี้ขึ้นให้คนที่ login แล้วในเมนู **📲 Get the app** ลิงก์ *Open the web app ↗* ใช้เปิดดู (เปิดใน private window เพื่อดูแบบคนนอก)

## Tools {#tools}

โปรแกรมที่ Delos ใช้ — **ffmpeg / ffprobe**, **yt-dlp**, **Deno** (ที่ YouTube ต้องใช้ตอนนี้) และ **rtorrent** — พร้อมเวอร์ชันและที่มา (ของระบบ, copy ของ Delos ใน `<data>/bin` หรือตัวที่คุณตั้งเอง):

- **Check** หา release ใหม่ล่าสุด (ffmpeg จาก static build ของ BtbN, yt-dlp และ Deno จาก GitHub)
- **Update / Install** ลง `<data>/bin` — ไฟล์ใหม่ต้องรันได้ก่อนจะแทนของเดิม ffmpeg และ ffprobe อัปเดตไปพร้อมกัน ตัวที่คุณตั้งเองจะไม่ถูกแตะ
- **Test** ด้วยงานจริงเล็กๆ (ffmpeg สร้างและอ่านวิดีโอ 2 วินาที และบอกว่ามี MP3 encoder ไหม, yt-dlp อ่านชื่อวิดีโอ YouTube, Deno รัน JavaScript หนึ่งบรรทัด, rtorrent บอกเวอร์ชัน)
- **Use system copy** ลบ copy ของ Delos ออก

rtorrent แสดงและทดสอบได้ที่นี่ แต่อัปเดตผ่านระบบหรือ seedbox ของคุณ

## Features {#features}

| ฟีเจอร์ | ตัวเลือก |
|---|---|
| **Lyrics** | เปิด / ปิด *Look up online*: **LRCLIB (lrclib.net)**, **another LRCLIB server…** (LRCLIB เป็น open source — ชี้ไปที่ server ของคุณเองได้) หรือ **Don't — local files only** |
| **Seek-bar previews** | เปิด / ปิด — ปิดเพื่อประหยัด CPU |
| **Requests** | เปิด / ปิด |
| **Trailers** | เปิด / ปิด |

## Logs {#logs}

แท็บ **📜 Logs** แสดงสิ่งที่ server เขียนแบบสดๆ: การสแกน ดาวน์โหลด error และบรรทัด **audit** — ทุกครั้งที่มีคน sign in (และ sign in ไม่ผ่าน) พร้อม IP และแอปที่ใช้ และทุกการเปลี่ยนแปลงที่ admin ทำใน dashboard นี้ (ใคร ทำอะไร ช่องไหน — ไม่เก็บค่า — และสำเร็จไหม) ค้นหา, *Audit only* และ *Problems only* ช่วยกรอง หน้าเว็บแสดง 5000 บรรทัดล่าสุด ส่วน server เก็บไฟล์วันละไฟล์ใน `<data>/logs` — ดาวน์โหลดทีละวัน หรือทั้งหมดเป็น .zip ได้ *Keep* ตั้งว่าจะเก็บไฟล์กี่วัน (ค่าเริ่มต้น 14) snapshot ไม่รวม log

## แอปเก่าสุดที่ยอมให้ใช้ {#oldest-app}

เปิด **Turn away apps older than** แล้วใส่เวอร์ชัน (เช่น `2.9.0`) เพื่อไม่ให้แอปที่เก่ากว่าใช้ server นี้ได้ แอปเหล่านั้นจะ sign in หรือโหลดอะไรไม่ได้ และจะขึ้นหน้า **Update Delos** พร้อมปุ่ม Update (แอปที่ออกก่อนมีตั้งค่านี้จะขึ้นข้อความจาก server: *needs the app 2.9.0 or newer — update the app*) ส่วนหน้าเว็บที่เปิดค้างไว้ตั้งแต่ก่อนอัปเดต server จะ reload ตัวเอง ตัวเล่นวิดีโอ ทีวี Delos Bridge และสคริปต์ที่ไม่ได้บอกว่าเป็นแอปอะไร ไม่โดนผลกระทบ หน้า admin นี้ก็ไม่โดน

ใต้ตั้งค่าจะแสดงแอปทุกตัวที่ใช้ใน 60 วันที่ผ่านมาพร้อมเวอร์ชัน และตัวไหนจะโดนกันถ้าใช้เวอร์ชันที่พิมพ์ — ก่อนกด Save เวอร์ชันต้องไม่ใหม่กว่าเวอร์ชันของ server เอง (ยังไม่มีแอปเวอร์ชันนั้น) ปิดเพื่อให้ทุกแอปกลับมาใช้ได้

## ของตกแต่งตามเทศกาล {#decorations}

แต่ง **เว็บ** ในวันที่ตั้งไว้: พลุวันปีใหม่ โคมตรุษจีน หัวใจวันวาเลนไทน์ น้ำวันสงกรานต์ ผีกับค้างคาววันฮาโลวีน (หรือ **Halloween, gory**: เลือดไหลจากขอบบนจอแล้วหยดสาดทั่วหน้า มีค้างคาวกับหัวกะโหลก) โคมลอยวันลอยกระทง หิมะวันคริสต์มาส — และโลโก้ **Delos** เปลี่ยนสีตามเทศกาลพร้อม badge เล็กๆ เปิด **Decorate the web app on these days** ติ๊กอันที่ต้องการแล้วใส่วัน:

- `12-20` ถึง `12-26` = **ทุกปี** (`12-31` ถึง `01-02` ข้ามปีใหม่ได้)
- `2027-02-05` ถึง `2027-02-08` = **ปีนั้นปีเดียว** — สำหรับเทศกาลที่วันเปลี่ยนทุกปี เช่น ตรุษจีน ลอยกระทง

**How many** = น้อย / ปกติ / เยอะ **Preview** เปิดเว็บด้วยธีมนั้นได้เลยไม่ต้องรอถึงวัน **Today** บอกว่าวันนี้คนดูเห็นธีมไหน (ตามวันที่ในเครื่องของคนดู)

วาดในเบราว์เซอร์ของคนดูเอง server ไม่ต้องทำอะไรเพิ่ม และมีแค่บนเว็บ (ไม่มีใน app มือถือ ทีวี desktop) ไม่บังตอนเล่นหนัง/ซีรีส์ หยุดเองเมื่อแท็บไม่ได้เปิดดู ไม่มีใครขยับเมาส์ 3 นาที หรือเครื่องตั้ง reduce motion ไว้ คนดูแต่ละคนกด badge ข้างโลโก้เพื่อซ่อน/แสดงได้ หน้าที่เปิดค้างไว้จะเห็นการเปลี่ยนแปลงหลัง reload

## ไฟล์ในแชท {#chat-files}

**Largest file** (MB ค่าเริ่มต้น 25, 0 = ห้ามส่งไฟล์) และ **Keep for days** (ค่าเริ่มต้น 30, 0 = เก็บตลอด) หลังจากนั้นข้อความยังอยู่แต่บอกว่าไฟล์หมดอายุแล้ว

## ข้อมูลอันดับ {#ranking-data}

เวลาที่ดูและฟังซึ่งใช้คำนวณ Ranking, badge, streak และ *Recently played* บรรทัดสรุปบอกว่ามีข้อมูลกี่คน กี่วัน กี่เพลง และขนาดเท่าไหร่ **Clear** ข้อมูลที่ *เก่ากว่า 3 เดือน*, *6 เดือน*, *1 ปี* หรือ **ทั้งหมด** (ทุกคนเริ่มจากศูนย์) ส่วนเรื่องที่ดูจบแล้วและตำแหน่งที่ดูค้างจะยังอยู่ ย้อนกลับไม่ได้

## FTP {#ftp}

**FTPS** server ในตัวสำหรับย้ายไฟล์ด้วยมือผ่าน FileZilla หรือ WinSCP โดย login ด้วย account ของ Delos

- **Port** (เช่น port เว็บ + 1), **Passive ports** (ช่วงเล็กๆ เช่น `26490-26499` ถ้า seedbox มี firewall), **Public IP** (เมื่อระบบเดาเองไม่ได้), **Allow plain FTP** (ไม่แนะนำ — password และไฟล์จะไม่ถูกเข้ารหัส)
- **ใคร:** admin และผู้ใช้ที่คุณให้ FTP ใน *Users → FTP*: **Download only** หรือ **Download and upload** (ไฟล์และโฟลเดอร์ใหม่ แก้หรือลบได้เฉพาะที่ตัวเองอัปโหลด)
- **อะไร:** โฟลเดอร์บนสุดคือ library ที่ผู้ใช้นั้นเห็น การอัปโหลด เปลี่ยนชื่อ และลบจะเริ่มสแกนใหม่
- **FileZilla:** host = server ของคุณ, port = port FTP, *Require explicit FTP over TLS*, username และ password ของ Delos ใช้ใบรับรองเดียวกับ https
- ลิมิตของ library ส่วนตัวใช้กับการอัปโหลดด้วย ใส่ password ผิด 8 ครั้งจาก address เดียวจะถูกล็อค 15 นาที

## Discord {#discord}

สำหรับสถานะ *Watching … / Listening to …* ในแอป desktop และในเบราว์เซอร์ผ่าน Delos Bridge ([สถานะบน Discord](../apps/discord.md)):

- **Application ID** — แอป Discord ที่แสดงเป็นกิจกรรม (ค่าเริ่มต้นคือของ Delos) และ **Turn off for everyone**
- **Button 1 / Button 2** — *Open this film / song on the web*, *Visit the web app*, *Get Delos (project page)*, *Join our Discord (invite link)* หรือไม่มี ปุ่มจะเห็นโดยคนที่ดูโปรไฟล์ ปุ่มเว็บใช้ address ของ server นี้
- **Invite link** และ **Show a "Join our Discord" button to users** — เพิ่ม 💬 *Join our Discord* ในเว็บแอปและแอป

### โพสต์ลงห้อง Discord {#discord-posts}

Delos โพสต์ลงห้องในเซิร์ฟเวอร์ Discord ของคุณได้ ทั้งหนังเข้าใหม่ watch party คำขอหนัง และแจ้งเตือนสำหรับ admin

1. ใน Discord: ⚙ ของห้อง → **Integrations → Webhooks → New Webhook → Copy Webhook URL** ทำห้องละอัน เช่น `#new-films` และห้องส่วนตัว `#admin`
2. ที่นี่: ตั้งชื่อ วาง URL กด **＋ Add webhook** แล้วกด **Test** จะมีข้อความทดสอบขึ้นในห้อง
3. แต่ละเหตุการณ์: ติ๊ก เลือก webhook ใส่ **mention** และ **ข้อความ** ของคุณเองได้ แล้วกด Save

| เหตุการณ์ | โพสต์เมื่อ |
|---|---|
| New films & episodes | มีไฟล์ใหม่ใน library — รวบไว้จนเงียบไปสักพัก (*post after N quiet minutes*) แล้วโพสต์ครั้งเดียว มีโปสเตอร์ของแต่ละเรื่อง และตอนใหม่ของแต่ละซีรีส์ |
| New music | มีเพลงใหม่ใน library เพลง — รวบแบบเดียวกัน โพสต์ครั้งเดียว แยกเป็นอัลบั้ม (ศิลปิน ปี เพลงใหม่ และลิงก์ไปที่อัลบั้ม) เลือก library ได้ที่ *New music from* (ไม่ติ๊ก = library เพลงที่แชร์) ไม่ส่งปกอัลบั้ม เพราะต้อง sign in เข้า server ของคุณ |
| Watch party started | มีคนเปิดหรือนัด party แบบ **public** (มี 🔒 ถ้าตั้งรหัส) |
| New request / Request available | มีคนขอหนัง / หนังที่ขอมาถึงแล้ว |
| Announcement | ประกาศที่ส่งถึงทุกคน |
| Download finished · Seeding rule stopped a torrent · New crash in the apps · Disk almost full | สำหรับห้องของ admin; *disk*: เหลือพื้นที่ต่ำกว่า *N GB* บนดิสก์ของ library หรือโฟลเดอร์ data แจ้งครั้งเดียวจนกว่าพื้นที่จะกลับมา |

- **Mention** — `@here`, `@everyone`, role `<@&role id>` หรือคน `<@user id>` (Discord: เปิด Developer Mode → คลิกขวา → Copy ID) มีแค่ช่องนี้ที่ ping คน ชื่อหรือชื่อเรื่องในข้อความจะไม่ ping ใคร
- **Text** — ข้อความของคุณเอง ใส่ค่าในวงเล็บปีกกาตามที่แสดงใต้ช่อง เช่น `🍿 {count} new: {titles}` เว้นว่าง = ใช้ข้อความที่แสดงอยู่
- **New films from** — เลือก library ถ้าไม่ติ๊กเลย = library หลักและ library ที่แชร์ (library ส่วนตัวของใครจะโพสต์ก็ต่อเมื่อติ๊กเลือก) เพลงไม่โพสต์ การสแกนครั้งแรกของ library ก็ไม่โพสต์
- ลิงก์ในโพสต์ไปที่ **Link address** ด้านบน ถ้าเว้นว่าง โพสต์จะไม่มีลิงก์ โปสเตอร์มาจาก TMDB Discord จึงแสดงได้

URL ของ webhook เป็นความลับ (ใครมี URL ก็โพสต์ลงห้องนั้นได้) เฉพาะ admin เห็น และเห็นไม่ครบ

## HTTPS {#https}

ใบรับรองที่ใช้อยู่ ชื่อที่ครอบคลุม และ **Let's Encrypt** ผ่าน Cloudflare DNS ดู [HTTPS และโดเมน](../get-started/https.md)

## ประกาศ {#announcements}

ที่ **📊 Overview → 📣 Announcements** กด **+ New announcement**:

- **หัวข้อ** และ **ข้อความ** (ลิงก์กดได้)
- **ระดับ** — *Info* และ *Warning* ขึ้นเป็นแถบด้านบนของเว็บแอป (และแถบในแอป) *Important* เด้งขึ้นมา
- **ส่งถึงใคร** — ทุกคนหรือเลือกเฉพาะบางคน
- **วันหมดอายุ** (หรือไม่หมด) และ **Pin** เพื่อให้ยังอยู่ในรายการ 📣 หลังอ่านแล้ว

ประกาศส่งถึงทุกคนที่เปิด Delos อยู่ทันที และถึงคนที่เหลือตอนเปิดครั้งถัดไป รายการแสดงว่ามีกี่คนอ่านแล้ว (ชี้เมาส์เพื่อดูชื่อ) ตอนแก้ไขเลือก **show it again to everyone** ได้ ส่วนการลบจะลบออกจากทุกที่

## ลิมิต stream {#stream-limits}

ที่ **📊 Overview → Connections → Limits** — ดู[หน้า admin](dashboard.md#connections)
