# เริ่มต้นใช้งาน

ส่วนนี้สำหรับคนที่ดูแล Delos — ส่วนใหญ่คือคนเดียวที่ติดตั้งไว้บน seedbox, VPS หรือคอมที่บ้าน แล้วชวนครอบครัวและเพื่อนมาใช้

```mermaid
flowchart LR
  A["1 · ติดตั้ง server"] --> B["2 · Login เข้า /admin"]
  B --> C["3 · เพิ่ม library<br/>+ TMDB key"]
  C --> D["4 · เพิ่ม user / role"]
  D --> E["5 · HTTPS และโดเมน"]
  E --> F["6 · แชร์ address<br/>และแอป"]
```

1. **[ติดตั้ง server](install.md)** — Docker, คำสั่งบรรทัดเดียวสำหรับ seedbox ที่ไม่มีสิทธิ์ root หรือสคริปต์ที่รันจากคอมของคุณ
2. **[ขั้นแรกหลังติดตั้ง](first-steps.md)** — admin คนแรก library ของคุณ TMDB key สำหรับโปสเตอร์ และ account ของคนอื่นๆ
3. **[HTTPS และโดเมน](https.md)** — ใบรับรองในตัว, ใบรับรอง Let's Encrypt ฟรีผ่าน Cloudflare หรือ reverse proxy

!!! info "แค่อยากดูหนัง?"
    ถ้ามีคนเปิด Delos server ไว้ให้คุณแล้ว ข้ามส่วนนี้ไปได้เลย สิ่งที่ต้องมีคือ **address** ของ server, **username** และ **password** — แล้วไปที่ [ดูหนังและฟังเพลง](../watch/index.md) หรือ [ติดตั้งแอป](../apps/install-apps.md)

## สิ่งที่ต้องมี

| | |
|---|---|
| **คอมที่เปิดทิ้งไว้ตลอด** | Seedbox, VPS, server ที่บ้าน หรือคอมของคุณเอง — Linux, Windows หรือ macOS (x64 หรือ ARM) ส่วน Docker ใช้ได้ทุกที่ |
| **สื่อของคุณ** | โฟลเดอร์หนัง ซีรีส์ เพลง หรือวิดีโออื่นๆ บนเครื่องนั้น |
| **ffmpeg** | มีมาใน Docker image และตัวติดตั้งจะโหลดให้ หรือให้ Delos ติดตั้ง/อัปเดตให้ก็ได้ ([Tools](../admin/settings.md#tools)) |
| **ไม่บังคับ** | [TMDB](https://www.themoviedb.org/settings/api) API key ฟรี (โปสเตอร์และข้อมูล), rtorrent (โหลด torrent), โดเมนบน Cloudflare (ใบรับรอง HTTPS ที่เบราว์เซอร์เชื่อถือ) |
