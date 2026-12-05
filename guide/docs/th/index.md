---
hide:
  - navigation
  - toc
---

<div class="hero" markdown>
![Delos](../assets/logo.png)

# คู่มือ Delos

บริการสตรีมมิงของคุณเองบน seedbox — server ตัวเล็กตัวเดียว เว็บแอป และแอปครบทุกแพลตฟอร์ม
</div>

ชื่อ Delos มาจากเกาะที่เทพฝาแฝดถือกำเนิด: 🌙 **Artemis** ดูแลหนังและซีรีส์ ☀️ **Apollo** ดูแลเพลง Delos เล่นไฟล์ที่คุณมีอยู่แล้วได้ทันที — MKV ไฟล์ไหนก็ได้ ทุก audio track ทุก subtitle — ทั้งในเบราว์เซอร์ บนมือถือ บนคอม และบนทีวี

![หน้า Home](../assets/images/home.webp){ .shot }

## จะเริ่มจากตรงไหนดี?

<div class="grid cards" markdown>

-   :material-play-circle:{ .lg } **อยากดูหนังเลย**

    ---

    Login หาเรื่องที่อยากดู แล้วกดเล่น เรียนรู้เว็บแอป ตัวเล่นวิดีโอ และเพลง

    [:octicons-arrow-right-24: ดูหนังและฟังเพลง](watch/index.md)

-   :material-cellphone:{ .lg } **อยากใช้แอป**

    ---

    Android, iPhone/iPad, Windows, macOS, Linux — โหลดเก็บไว้ดู offline ส่งขึ้นทีวี และใช้มือถือเป็นรีโมท

    [:octicons-arrow-right-24: แอปและอุปกรณ์](apps/index.md)

-   :material-account-group:{ .lg } **อยากดูกับเพื่อน**

    ---

    ดูว่าใครออนไลน์ แชท Watch party โปรไฟล์ อันดับ และการขอหนัง

    [:octicons-arrow-right-24: ใช้งานร่วมกัน](together/index.md)

-   :material-server:{ .lg } **ฉันเป็นคนดูแล server**

    ---

    ติดตั้ง Delos เพิ่ม library และ user การดาวน์โหลด role HTTPS และทุกการตั้งค่าของ admin

    [:octicons-arrow-right-24: เริ่มต้นใช้งาน](get-started/index.md) · [:octicons-arrow-right-24: ดูแล server](admin/index.md)

</div>

## Delos ทำอะไรได้บ้าง

| | |
|---|---|
| 🎬 | **เล่นไฟล์ต้นฉบับในเบราว์เซอร์ได้เลย** — เสียง DTS, TrueHD และ AC-3 ถอดรหัสด้วย WebAssembly ส่วน server จะแปลงไฟล์ (transcode) เฉพาะตอนที่อุปกรณ์เล่นไม่ได้จริงๆ |
| 🗂️ | **หนัง ซีรีส์ เพลง และวิดีโออื่นๆ** พร้อมโปสเตอร์และข้อมูลจาก TMDB และ MusicBrainz แยกซีซัน มี *Next up* และ *Continue watching* |
| 🎤 | **เนื้อเพลงแบบ sync** **ภาพตัวอย่างบนแถบเลื่อน** **ตัวอย่างหนัง (trailer)** และ **ระบบขอหนัง** สำหรับเรื่องที่ยังไม่มี |
| ⬇️ | **ดาวน์โหลด** จากลิงก์ http, torrent (rtorrent) และ YouTube เข้า library โดยตรง พร้อมเช็คว่ามีซ้ำหรือไม่ |
| 📲 | **แอป** Android, iOS, Windows, macOS และ Linux (ข้างในคือ mpv) โหลดไว้ดู offline ใช้โฟลเดอร์ของตัวเอง และเชื่อมได้หลาย server |
| 📺 | **ทีวีของคุณ**: ทีวี DLNA ทุกยี่ห้อผ่านแอป desktop พร้อมแปลงเสียงสดๆ และใช้มือถือเป็น **รีโมท** |
| 🎉 | **Watch party** แชท โปรไฟล์ watchlist อันดับ และสถานะบน Discord |
| 🛡️ | **หลาย user** มี role, กำหนด library ที่เห็นได้รายคน, จำกัดการใช้งาน, ประกาศ, *Open house* และหน้า admin ครบชุด |

## ภาพรวมการทำงาน

```mermaid
flowchart LR
  subgraph Seedbox["🌱 Seedbox / server"]
    direction TB
    S["Delos server<br/>(Go โปรแกรมเดียว)"]
    FF["ffmpeg"]
    RT["rtorrent"]
    YT["yt-dlp"]
    LIB[("โฟลเดอร์สื่อ")]
    S --- FF
    S --- RT
    S --- YT
    RT --> LIB
    YT --> LIB
    S --> LIB
  end
  TMDB["🎞️ TMDB · 🎵 MusicBrainz"]
  S -->|โปสเตอร์และข้อมูล| TMDB
  W["🌐 เว็บแอป"] <--> S
  A["📱 แอปมือถือ"] <--> S
  D["💻 แอป desktop"] <--> S
  D -->|DLNA| TV["📺 ทีวี"]
  A -.->|รีโมท| D
```

ทุกอย่างทำงานเป็นโปรแกรมเดียวที่อยู่ข้างไฟล์ของคุณ เบราว์เซอร์จะได้เว็บแอปจาก address เดียวกัน และแอปก็คุยกับ server ตัวเดียวกันนี้

!!! tip "คำที่ใช้ในคู่มือนี้"
    - **Server** — โปรแกรม Delos ที่รันอยู่บน seedbox, VPS หรือคอมที่บ้าน
    - **เว็บแอป** — สิ่งที่เห็นเมื่อเปิด address ของ server ในเบราว์เซอร์
    - **แอป** — แอป Delos สำหรับ Android, iOS, Windows, macOS หรือ Linux
    - **Admin** — ผู้ใช้ที่แก้ไขได้ทุกอย่าง ผ่าน **หน้า admin (dashboard)** ที่ `/admin`
    - **Library** — โฟลเดอร์หนัง ซีรีส์ เพลง หรือวิดีโออื่นๆ ที่ admin เพิ่มไว้
