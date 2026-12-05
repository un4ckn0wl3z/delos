# Install the apps

Download from the server's sign-in page, from **📲 Get the app** in the web app's menu, or from the [latest release](https://github.com/un4ckn0wl3z/delos/releases/latest):

| Platform | File | How to install |
|---|---|---|
| 🤖 **Android** | `streammkv-android-arm64-v8a.apk` | Open the file and allow installing from your browser / file manager. Works on most phones. (Older phones: `armeabi-v7a`; emulators / Chromebooks: `x86_64`.) |
| 📱 **iPhone / iPad** | `streammkv-ios.ipa` | Sideload with SideStore or AltStore — see below. |
| 🪟 **Windows 10/11** | `streammkv-windows-x64.zip` | Unzip and run `Delos.exe`. |
| 🍎 **macOS 11+** (Intel & Apple Silicon) | `streammkv-macos.zip` | Unzip and move `Delos.app` to Applications. It isn't notarized: run `xattr -dr com.apple.quarantine /Applications/Delos.app` once, or allow it in *System Settings → Privacy & Security → Open Anyway*. |
| 🐧 **Linux x64** | `streammkv-linux-x64.tar.gz` | Install libmpv first (`sudo apt install libmpv2`), unpack and run `Delos/streammkv`. A `.desktop` file is included. |

## iPhone / iPad with SideStore or AltStore

Apple doesn't allow apps outside the App Store without a developer account, so Delos is installed with a free Apple ID:

1. Set up [SideStore](https://sidestore.io) or [AltStore](https://altstore.io) once, following their guide (the first setup needs a computer).
2. In SideStore / AltStore open **Sources → +** and add:

    ```
    https://github.com/un4ckn0wl3z/delos/releases/latest/download/altstore-source.json
    ```

3. Install **Delos** from that source. New versions show up there as updates.

!!! warning "Free Apple ID limits"
    Apps signed with a free Apple ID expire after **7 days** and you can have at most 3. Refresh Delos in SideStore before it expires (SideStore can do it on the phone, or with its auto-refresh Shortcut).

## Sign in

Open the app and enter:

- **Server URL** — the same address you use in the browser, e.g. `https://media.example.com:26480`.
- **Name for this server** (optional) — e.g. *Mine*, *Ann's*.
- Your **user name** and **password**.

Or choose **Use offline — without a server** to use only what's on the device ([Offline](offline.md)).

## Updates

The app checks for a new release when it starts (and with *Settings → Check for app updates*) and tells you what's new:

- **Android:** the APK for your phone downloads — open it and tap **Install**. If Android says *"App not installed"*, uninstall the old version first; your progress is kept on the server.
- **Windows and Linux:** **Update and restart** — Delos downloads the new version, closes, puts it in place and opens again.
- **macOS:** download the new build, quit Delos and replace `Delos.app` in Applications.
- **iPhone / iPad:** refresh it in SideStore / AltStore (*My Apps*).
