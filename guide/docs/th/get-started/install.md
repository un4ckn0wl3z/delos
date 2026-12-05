# ติดตั้ง server

เลือกวิธีที่เหมาะกับเครื่องของคุณ ทุกวิธีได้ Delos ตัวเดียวกัน

| Platform | ไฟล์ server |
|---|---|
| Linux x64 / ARM64 (seedbox, VPS, Raspberry Pi, NAS) | `streammkv-linux-amd64` / `streammkv-linux-arm64` หรือ Docker image |
| Windows 10/11 (x64 / ARM) | `delos-server-windows-amd64.exe` / `delos-server-windows-arm64.exe` |
| macOS 11+ (Apple Silicon / Intel) | `delos-server-macos-arm64` / `delos-server-macos-amd64` |
| อะไรก็ได้ที่มี Docker | `ghcr.io/un4ckn0wl3z/delos` (linux/amd64, linux/arm64) |

!!! note "Torrent บน Windows และ macOS"
    rtorrent เป็นโปรแกรมของ Linux บน Windows และ macOS การโหลด http และ YouTube ใช้ได้ตามปกติ ส่วน torrent ให้ชี้ Delos ไปที่ rtorrent บนเครื่องอื่น (*Downloads → rtorrent*)

=== "🐳 Docker"

    Image นี้มี server, ffmpeg และ rtorrent ในตัว รองรับ `linux/amd64` และ `linux/arm64`

    ```bash
    curl -O https://raw.githubusercontent.com/un4ckn0wl3z/delos/main/docker-compose.yml
    # แก้: /path/to/media → โฟลเดอร์สื่อของคุณ, PUID/PGID → user ของคุณ (ดูด้วยคำสั่ง `id`)
    docker compose up -d
    docker compose logs delos          # รันครั้งแรกจะพิมพ์ password ของ admin ออกมา
    ```

    จากนั้นเปิด `http://<host>:8090`

    ถ้าไม่ใช้ compose:

    ```bash
    docker run -d --name delos -p 8090:8090 -p 50000:50000 -p 6881:6881/udp \
      -e PUID=$(id -u) -e PGID=$(id -g) -e TZ=Asia/Bangkok \
      -v ./data:/data -v /path/to/media:/media ghcr.io/un4ckn0wl3z/delos:latest
    ```

    | | |
    |---|---|
    | `/media` | สื่อของคุณ — library แรกจะชี้มาที่นี่ เพิ่ม library อื่นได้ในหน้า admin (ที่ไหนก็ได้ใต้ `/media` หรือ mount โฟลเดอร์เพิ่ม) |
    | `/data` | user การตั้งค่า ตำแหน่งที่ดูค้างไว้ แชท แคช และ session ของ rtorrent ในตัว |
    | `PUID` / `PGID` | ไฟล์ที่ Delos และ rtorrent เขียนจะเป็นของ user นี้ |
    | `STREAMMKV_USER` / `STREAMMKV_PASS` | admin คนแรก (ใช้เฉพาะตอนที่ยังไม่มี user เลย ไม่อย่างนั้นจะสุ่ม password แล้วพิมพ์ไว้ใน log) |
    | `RTORRENT=0` | ไม่ใช้ rtorrent ในตัว ส่วน `STREAMMKV_RTORRENT=scgi://host:5000` (หรือ socket path / http URL) ใช้ตัวอื่นแทน |
    | port | `8090` เว็บแอป + API · `50000` และ `6881/udp` สำหรับ peer ของ rtorrent ในตัว |

    **อัปเดต:** `docker compose pull && docker compose up -d` (ใน Docker การอัปเดตตัวเองจากหน้า admin จะปิดไว้)

=== "🌱 Seedbox (ไม่มี root)"

    บน seedbox คำสั่งบรรทัดเดียวจะโหลด Delos กับ ffmpeg แบบ static หา port ว่าง สร้าง password เปิด server และตั้งให้เปิดเองตอนเครื่องรีสตาร์ท

    ```bash
    curl -fsSL https://raw.githubusercontent.com/un4ckn0wl3z/delos/main/deploy/install.sh | MEDIA_ROOT=~/torrents bash
    ```

    ตอนจบจะพิมพ์ address, username และ password ให้ ถ้ารันซ้ำจะอัปเกรดเป็นเวอร์ชันล่าสุดโดย port และ password เหมือนเดิม

    - สั่งงานด้วย `~/streammkv/run.sh start | stop | restart | status`
    - การตั้งค่าอยู่ใน `~/streammkv/streammkv.env`
    - **rtorrent:** ถ้า seedbox มี rtorrent อยู่แล้ว (เกือบทุกเจ้ามี) Delos จะหาเจอและใช้เอง ถ้าไม่มี ตัวติดตั้งจะเสนอติดตั้ง rTorrent แบบ static ที่ไม่ต้องใช้ root ให้ โหลดลง `<media>/downloads` และ `run.sh` จะเปิด/ปิด/คอยดูให้ ตอบล่วงหน้าได้ด้วย `INSTALL_RTORRENT=1` (หรือ `0`)

=== "💻 จากคอมของคุณ"

    สคริปต์ deploy จะถาม host ของ seedbox, user และ port ของ SSH, โฟลเดอร์สื่อ และ port ที่อยากใช้ (ไม่บังคับ) แล้วติดตั้งหรืออัปเกรดผ่าน SSH ให้ คุณแค่พิมพ์ password ของ SSH และมันจะจำคำตอบไว้ครั้งหน้า

    - **Windows 10/11:** โหลด [`deploy.cmd`](https://github.com/un4ckn0wl3z/delos/blob/main/deploy/deploy.cmd) แล้วดับเบิลคลิก (ใช้ OpenSSH ที่มากับ Windows)
    - **Linux / macOS:** โหลด [`deploy.sh`](https://github.com/un4ckn0wl3z/delos/blob/main/deploy/deploy.sh) แล้วรัน `bash deploy.sh`

    ตอนจบจะพิมพ์ address, username และ password ให้ รันซ้ำเมื่อไหร่ก็ได้เพื่ออัปเกรด

=== "🪟 Windows"

    1. โหลด `delos-server-windows-amd64.exe` (หรือ `-arm64.exe` สำหรับ Windows on ARM) จาก [release ล่าสุด](https://github.com/un4ckn0wl3z/delos/releases/latest) Windows อาจเตือนว่าไม่รู้จักผู้พัฒนา: กด *More info → Run anyway*
    2. วางไว้ในโฟลเดอร์ของมันเองแล้วเปิด อนุญาตเมื่อ Windows Firewall ถาม
    3. หน้าต่างจะแสดง **password ของ admin คนแรก** — login ที่ `http://localhost:8090/admin` โฟลเดอร์ **Videos** ของคุณจะเป็น library แรก
    4. **⚙ Settings → Tools → ffmpeg → Install** โหลด ffmpeg ให้

    ข้อมูลเก็บที่ `%AppData%\Delos` ใส่ตัวเลือกต่อท้ายชื่อไฟล์ได้ เช่น `delos-server-windows-amd64.exe -root D:\Movies -listen :8090`

    **เปิดพร้อม Windows:** Task Scheduler → *Create Task* → *Run whether user is logged on or not* ตั้ง trigger เป็น *At startup* และ action เป็นไฟล์ `.exe` (พร้อมตัวเลือก) การอัปเดตและ **↻ Restart** ใช้จากหน้า admin ได้

=== "🍎 macOS"

    1. โหลด `delos-server-macos-arm64` (Apple Silicon) หรือ `delos-server-macos-amd64` (Intel) จาก [release ล่าสุด](https://github.com/un4ckn0wl3z/delos/releases/latest)
    2. ใน Terminal:

        ```bash
        brew install ffmpeg                       # Delos ต้องใช้ ffmpeg
        chmod +x delos-server-macos-arm64
        xattr -d com.apple.quarantine delos-server-macos-arm64   # ยังไม่ได้ notarize
        ./delos-server-macos-arm64
        ```

    3. จะพิมพ์ **password ของ admin คนแรก** ออกมา — login ที่ `http://localhost:8090/admin` โฟลเดอร์ **Movies** ของคุณจะเป็น library แรก

    ข้อมูลเก็บที่ `~/Library/Application Support/Delos` **เปิดตอน login:** ใช้ LaunchAgent เช่น `~/Library/LaunchAgents/dev.delos.server.plist` ที่ตั้ง `ProgramArguments` เป็นไฟล์ server และ `RunAtLoad` / `KeepAlive` เป็น true แล้วรัน `launchctl load ~/Library/LaunchAgents/dev.delos.server.plist` การอัปเดตและ **↻ Restart** ใช้จากหน้า admin ได้

=== "🛠️ ติดตั้งเอง"

    ```bash
    mkdir -p ~/bin ~/streammkv && cd ~/streammkv
    # 1) ตัว server: streammkv-linux-amd64 (หรือ -arm64) จาก release ล่าสุด
    curl -LO https://github.com/un4ckn0wl3z/delos/releases/latest/download/streammkv-linux-amd64
    chmod +x streammkv-linux-amd64

    # 2) ffmpeg + ffprobe แบบ static
    curl -L -o ffmpeg.tar.xz https://johnvansickle.com/ffmpeg/releases/ffmpeg-release-amd64-static.tar.xz
    tar xf ffmpeg.tar.xz && cp ffmpeg-*-static/ffmpeg ffmpeg-*-static/ffprobe ~/bin/ && rm -rf ffmpeg-*-static ffmpeg.tar.xz

    # 3) รัน
    STREAMMKV_PASS='change-me' ./streammkv-linux-amd64 \
      -root ~/downloads -user me -listen :8090 \
      -ffmpeg ~/bin/ffmpeg -ffprobe ~/bin/ffprobe
    ```

    ถ้าไม่มี systemd ให้รันค้างไว้ด้วย `nohup … &` หรือ `screen` และใส่ `@reboot …` ใน `crontab -e` เพื่อให้เปิดเองหลังรีบูต ดูตัวเลือกทั้งหมดได้ที่ [ตัวเลือกของ server](../reference/server-options.md)

## หลังติดตั้ง

1. เปิด address ที่พิมพ์ออกมา — `http://<server>:<port>` — แล้ว login ด้วย username และ password ของ admin
2. ไปต่อที่ **[ขั้นแรกหลังติดตั้ง](first-steps.md)**

!!! tip "http และ https ใช้ port เดียวกัน"
    Delos ตอบทั้ง `http://` และ `https://` บน port เดียวกัน เบราว์เซอร์ต้องใช้ https จึงจะเล่นไฟล์ในเบราว์เซอร์ได้ ไปอ่าน [HTTPS และโดเมน](https.md) ต่อเลย

## การอัปเดต

- **Seedbox / ติดตั้งเอง:** server เช็ค GitHub ทุก 6 ชั่วโมง ถ้าเปิด *Auto-update* ไว้ (ค่าเริ่มต้น อยู่ในหน้า admin) จะโหลดเวอร์ชันใหม่ ตรวจกับ `SHA256SUMS` สลับไฟล์ แล้วรีสตาร์ทตัวเอง — เฉพาะตอนที่ไม่มีใครสตรีมอยู่ ปุ่ม **Update now** ในหน้า admin ใช้อัปเดตทันที
- **Docker:** `docker compose pull && docker compose up -d`
- **เว็บแอป:** เป็นส่วนหนึ่งของ server จึงอัปเดตไปพร้อมกัน
- **แอป:** ดูที่ [ติดตั้งแอป](../apps/install-apps.md#updates)
