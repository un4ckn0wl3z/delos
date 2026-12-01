# Renders every Delos icon (web, Android/iOS/desktop launcher, tray) from the "Isle's Eye" mark.
# Usage: python3 tools/icon/gen.py <scratch dir> <repo root>   (needs rsvg-convert and ImageMagick)
import subprocess, sys
OUT = sys.argv[1]
BG = "#0D0F1E"
STARS = '''<circle cx="96" cy="104" r="3" fill="#F3E9DC" opacity="0.7"/><circle cx="408" cy="92" r="2.5" fill="#F3E9DC" opacity="0.7"/><circle cx="436" cy="172" r="2" fill="#F3E9DC" opacity="0.6"/><circle cx="72" cy="196" r="2" fill="#F3E9DC" opacity="0.6"/>'''
ISLE = '''<path d="M196 216 C180 182 172 150 178 108 C202 138 220 170 228 206 Z" fill="#241B3A"/><path d="M316 216 C332 182 340 150 334 108 C310 138 292 170 284 206 Z" fill="#241B3A"/><path d="M36 392 C92 300 168 206 256 200 C344 206 420 300 476 392 Z" fill="#241B3A"/><path d="M150 312 Q256 226 362 312 Q256 398 150 312 Z" fill="#E5383B"/><circle cx="256" cy="312" r="54" fill="#FFB13B"/><polygon points="240,282 240,342 286,312" fill="#0D0F1E"/>'''
WATER = '''<rect x="0" y="392" width="512" height="120" fill="#090A15"/>'''
RIPPLES = '''<rect x="176" y="414" width="160" height="6" rx="3" fill="#E5383B" opacity="0.45"/><rect x="206" y="432" width="100" height="5" rx="2.5" fill="#E5383B" opacity="0.3"/>'''
def svg(body, clip=False):
    c = '<defs><clipPath id="c"><rect width="512" height="512" rx="112"/></clipPath></defs><g clip-path="url(#c)">' if clip else '<g>'
    return f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 512 512">{c}{body}</g></svg>'
def scaled(inner, k, cy=272):
    # scale content by k around its centre (256, cy) and put that centre at (256, 256)
    return f'<g transform="translate(256 256) scale({k}) translate(-256 -{cy})">{inner}</g>'
full = f'<rect width="512" height="512" fill="{BG}"/>{STARS}{ISLE}{WATER}{RIPPLES}'
# maskable / adaptive: whole art inside the safe zone, sea runs edge to edge
k = 0.8; wy = 256 + (392 - 272) * k
mask = f'<rect width="512" height="512" fill="{BG}"/><rect x="0" y="{wy}" width="512" height="{512-wy}" fill="#090A15"/>' + scaled(STARS + ISLE + RIPPLES, k)
fg = scaled(ISLE + RIPPLES, 0.6)
variants = {
  "full": svg(full), "round": svg(full, True), "mask": svg(mask), "fg": svg(fg),
}
for n, s in variants.items():
    open(f"{OUT}/{n}.svg", "w").write(s)
def png(src, size, dst, alpha=True):
    subprocess.run(["rsvg-convert", "-w", str(size), "-h", str(size), f"{OUT}/{src}.svg", "-o", dst], check=True)
    if not alpha:
        subprocess.run(["convert", dst, "-background", BG, "-alpha", "remove", "-alpha", "off", dst], check=True)
R = sys.argv[2]
png("full", 1024, f"{R}/app/assets/icon.png", False)
png("fg", 1024, f"{R}/app/assets/icon_fg.png")
png("round", 64, f"{R}/app/assets/tray.png")
png("full", 512, f"{R}/web/icon-512.png", False)
png("full", 192, f"{R}/web/icon-192.png", False)
png("full", 180, f"{R}/web/apple-touch-icon.png", False)
png("mask", 512, f"{R}/web/icon-maskable-512.png", False)
png("round", 48, f"{R}/web/favicon.png")
# Windows: one .ico with every size Explorer, the taskbar and the title bar ask for
sizes = [16, 20, 24, 32, 40, 48, 64, 128, 256]
for n in sizes:
    png("round", n, f"{OUT}/ico-{n}.png")  # Windows doesn't round icons itself
subprocess.run(["convert", *[f"{OUT}/ico-{n}.png" for n in sizes], f"{R}/app/icons/app_icon.ico"], check=True)
