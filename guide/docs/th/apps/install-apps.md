# ติดตั้งแอป

โหลดได้จากหน้า login ของ server, จากเมนู **📲 Get the app** ในเว็บแอป หรือจาก [release ล่าสุด](https://github.com/un4ckn0wl3z/delos/releases/latest):

| แพลตฟอร์ม | ไฟล์ | วิธีติดตั้ง |
|---|---|---|
| 🤖 **Android** | `streammkv-android-arm64-v8a.apk` | เปิดไฟล์ แล้วอนุญาตให้ติดตั้งจากเบราว์เซอร์ / ตัวจัดการไฟล์ ใช้ได้กับมือถือเกือบทุกรุ่น (มือถือรุ่นเก่า: `armeabi-v7a`, emulator / Chromebook: `x86_64`) |
| 📱 **iPhone / iPad** | `streammkv-ios.ipa` | sideload ผ่าน SideStore หรือ AltStore — ดูด้านล่าง |
| 🪟 **Windows 10/11** | `streammkv-windows-x64.zip` | แตกไฟล์แล้วเปิด `Delos.exe` |
| 🍎 **macOS 11+** (Intel และ Apple Silicon) | `streammkv-macos.zip` | แตกไฟล์แล้วย้าย `Delos.app` ไปไว้ใน Applications แอปยังไม่ได้ notarize: รัน `xattr -dr com.apple.quarantine /Applications/Delos.app` ครั้งเดียว หรืออนุญาตที่ *System Settings → Privacy & Security → Open Anyway* |
| 🐧 **Linux x64** | `streammkv-linux-x64.tar.gz` | ติดตั้ง libmpv ก่อน (`sudo apt install libmpv2`) แตกไฟล์แล้วรัน `Delos/streammkv` มีไฟล์ `.desktop` มาให้ |

## iPhone / iPad ผ่าน SideStore หรือ AltStore {#iphone-ipad-with-sidestore-or-altstore}

Apple ไม่อนุญาตให้ติดตั้งแอปนอก App Store ถ้าไม่มี developer account จึงต้องติดตั้ง Delos ด้วย Apple ID ฟรี:

1. ตั้งค่า [SideStore](https://sidestore.io) หรือ [AltStore](https://altstore.io) ครั้งเดียวตามคู่มือของเขา (ครั้งแรกต้องใช้คอม)
2. ใน SideStore / AltStore เปิด **Sources → +** แล้วเพิ่ม:

    ```
    https://github.com/un4ckn0wl3z/delos/releases/latest/download/altstore-source.json
    ```

3. ติดตั้ง **Delos** จาก source นั้น เวอร์ชันใหม่จะขึ้นเป็นอัปเดตในนั้น

!!! warning "ข้อจำกัดของ Apple ID ฟรี"
    แอปที่ sign ด้วย Apple ID ฟรีจะหมดอายุใน **7 วัน** และลงได้สูงสุด 3 แอป ให้ refresh Delos ใน SideStore ก่อนหมดอายุ (SideStore ทำบนมือถือได้ หรือใช้ Shortcut สำหรับ refresh อัตโนมัติ)

## Login {#sign-in}

เปิดแอปแล้วกรอก:

- **Server URL** — address เดียวกับที่ใช้ในเบราว์เซอร์ เช่น `https://media.example.com:26480`
- **Name for this server** (ไม่บังคับ) — เช่น *ของฉัน*, *ของแอน*
- **username** และ **password** ของคุณ

หรือเลือก **Use offline — without a server** เพื่อใช้เฉพาะสิ่งที่อยู่ในเครื่อง ([Offline](offline.md))

## การอัปเดต {#updates}

แอปจะเช็ค release ใหม่ตอนเปิด (และเมื่อกด *Settings → Check for app updates*) แล้วบอกว่ามีอะไรใหม่:

- **Android:** APK สำหรับมือถือของคุณจะถูกดาวน์โหลด — เปิดแล้วกด **Install** ถ้า Android ขึ้นว่า *"App not installed"* ให้ถอนแอปเก่าออกก่อน ตำแหน่งที่ดูค้างเก็บไว้บน server ไม่หาย
- **Windows และ Linux:** **Update and restart** — Delos โหลดเวอร์ชันใหม่ ปิดตัวเอง วางไฟล์ใหม่ แล้วเปิดขึ้นมาใหม่
- **macOS:** โหลด build ใหม่ ปิด Delos แล้วแทนที่ `Delos.app` ใน Applications
- **iPhone / iPad:** refresh ใน SideStore / AltStore (*My Apps*)
