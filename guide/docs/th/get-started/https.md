# HTTPS และโดเมน

Delos ตอบทั้ง **http และ https บน port เดียวกัน**: `http://box:8090` และ `https://box:8090` ใช้ได้ทั้งคู่ แอปไม่ต้องตั้งอะไรเพิ่ม แต่เบราว์เซอร์จะยอมให้เล่นไฟล์ในเบราว์เซอร์ (WebCodecs) เฉพาะบนหน้าที่ปลอดภัย https จึงสำคัญกับเว็บแอป ถ้าเปิดแบบ http เว็บแอปจะมีปุ่ม **Switch to https** ให้ และยัง login อยู่เหมือนเดิม

มี 3 ทางเลือก:

| | เหมาะกับ | มีคำเตือนในเบราว์เซอร์? |
|---|---|---|
| **ใบรับรองในตัว** (ค่าเริ่มต้น) | ลองใช้ ใช้ในบ้าน | ขึ้นครั้งแรก จนกว่าจะติดตั้งใบรับรองในแต่ละเครื่อง |
| **Let's Encrypt ผ่าน Cloudflare** | โดเมนของคุณเอง — ดีที่สุด | ไม่มี |
| **ใบรับรองของคุณเอง / reverse proxy** | server ที่มีใบรับรองอยู่แล้ว | ไม่มี |

## ใบรับรองในตัว {#built-in-certificate}

ถ้าไม่ได้ตั้งอะไรไว้ server จะสร้าง CA เล็กๆ ของตัวเองไว้ใน `<data>/tls`

- เข้าครั้งแรกเบราว์เซอร์จะเตือน: กด *Advanced → Proceed* ครั้งเดียว
- หรือติดตั้งใบรับรองเพื่อไม่ให้เตือนอีก: เปิด **`https://<server>:<port>/tls`** — หน้าช่วยเหลือที่มีปุ่มดาวน์โหลดและขั้นตอนสำหรับ Windows, macOS, iPhone/iPad, Android, Linux และ Firefox
- ใบรับรองนี้ **ใช้ได้เฉพาะชื่อและ IP ของ server นี้** จึงเอาไปใช้กับเว็บอื่นไม่ได้ ระบบรู้ชื่อจาก address ที่คุณใช้เปิด `/admin` และแก้ได้ที่ **⚙ Settings → HTTPS** (ถ้าเปลี่ยนชื่อจะได้ใบรับรองใหม่ ทุกเครื่องต้องติดตั้งใหม่)

## โดเมนของคุณกับ Let's Encrypt (Cloudflare DNS) {#your-own-domain-with-lets-encrypt-cloudflare-dns}

ถ้า DNS ของโดเมนอยู่บน Cloudflare Delos จะขอใบรับรองจริงที่เบราว์เซอร์เชื่อถือให้เอง — ไม่มีคำเตือน ไม่ต้องติดตั้งอะไร — และ **ไม่ต้องใช้ port 80 หรือ 443** จึงใช้กับ port ของ seedbox อย่าง `:26480` ได้ ใช้วิธี ACME **DNS-01**: เพิ่ม TXT record `_acme-challenge` ชั่วคราวผ่าน Cloudflare API ให้ Let's Encrypt ตรวจ แล้วลบทิ้ง

1. **DNS record** — ใน Cloudflare เพิ่ม `media` (ชื่ออะไรก็ได้) เป็น **CNAME** ชี้ไปที่ host ของ seedbox หรือเป็น **A** record ชี้ไปที่ IP โดย **ปิด proxy** (เมฆสีเทา) เพราะ proxy ของ Cloudflare ส่งต่อ port แปลกๆ ไม่ได้ และแพ็กเกจฟรีไม่อนุญาตให้สตรีมวิดีโอ
2. **API token** — Cloudflare → *My Profile → API Tokens → Create Token* → template **Edit zone DNS** เพิ่มสิทธิ์ **Zone · Zone · Read** และจำกัด *Zone Resources* ไว้ที่โดเมนของคุณ
3. **หน้า admin** — **⚙ Settings → HTTPS → Let's Encrypt**: ใส่โดเมนและ token แล้วกด **Save & get certificate** ใช้เวลาประมาณหนึ่งนาที
4. เปิด `https://media.example.com:26480` (port ของคุณ) ทั้งในเบราว์เซอร์และในแอป

ใบรับรองนี้ใช้กับชื่อของมันเท่านั้น ส่วน IP และชื่ออื่นยังใช้ใบรับรองในตัวเหมือนเดิม มันต่ออายุเองเมื่อเหลืออายุหนึ่งในสาม ใช้ wildcard (`*.example.com`) ได้ ถ้าอยากลองโดยไม่ไปชน rate limit ของ Let's Encrypt ให้ตั้ง `STREAMMKV_ACME_DIRECTORY=staging`

## ใบรับรองของคุณเอง {#your-own-certificate}

มีใบรับรองอยู่แล้ว (Let's Encrypt จากที่อื่น, Cloudflare origin certificate…)? ชี้ Delos ไปที่ไฟล์นั้น:

```bash
STREAMMKV_TLS_CERT=/path/fullchain.pem STREAMMKV_TLS_KEY=/path/privkey.pem
```

ถ้าไฟล์เปลี่ยน ระบบจะโหลดใหม่เอง ถ้าต้องการปิด https ทั้งหมดใช้ `-tls off`

## อยู่หลัง reverse proxy {#behind-a-reverse-proxy}

ถ้ามี nginx ที่มีใบรับรองอยู่แล้ว จะวาง Delos ไว้ใต้ path ก็ได้:

```nginx
location /streammkv/ {
    proxy_pass http://127.0.0.1:8090/;
    proxy_buffering off;              # จำเป็นสำหรับการสตรีม
    proxy_read_timeout 6h;
    proxy_set_header X-Forwarded-Proto $scheme;
}
```

แล้วเปิด `https://your.box/streammkv/`

!!! warning "Discord bridge ต้องใช้ https"
    [Delos Bridge](../apps/discord.md#in-the-browser-delos-bridge) ใช้ได้เฉพาะเมื่อเว็บแอปเปิดผ่าน https (หรือ `localhost`)
