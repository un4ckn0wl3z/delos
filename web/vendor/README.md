# Vendored: Mediabunny 1.66.1

Used by `web/player-wasm.mjs` (the in-browser player). Copied from npm, unmodified:

| File | Package | License |
|---|---|---|
| `mediabunny.min.mjs` | `mediabunny@1.66.1` — demuxing (MKV/MP4/…), WebCodecs decoding | MPL-2.0 (`LICENSE-mediabunny.txt`) |
| `mediabunny-ac3.min.mjs` | `@mediabunny/ac3@1.66.1` — AC-3 / E-AC-3 decoder (FFmpeg → WebAssembly) | MPL-2.0; FFmpeg parts LGPL-2.1+ (`licenses/`) |
| `mediabunny-dts.min.mjs` | `@mediabunny/dts@1.66.1` — DTS decoder (FFmpeg → WebAssembly) | MPL-2.0; FFmpeg parts LGPL-2.1+ (`licenses/`) |
| `mediabunny-truehd.min.mjs` | `@mediabunny/truehd@1.66.1` — Dolby TrueHD decoder (FFmpeg → WebAssembly) | MPL-2.0; FFmpeg parts LGPL-2.1+ (`licenses/`) |

The codec extensions are only downloaded when a file needs them.

Update: `npm pack mediabunny @mediabunny/ac3 @mediabunny/dts @mediabunny/truehd` and copy `dist/bundles/*.min.mjs` here.

## Anime4K for WebGPU

`anime4k-webgpu.min.mjs` — used by `web/enhance.mjs` (the player's "Enhance" option). Built from
[Anime4K-WebGPU](https://github.com/Anime4KWebBoost/Anime4K-WebGPU) at `ad1ef0c` (MIT, `anime4k-webgpu.LICENSE.md`),
which ports [Anime4K](https://github.com/bloc97/Anime4K) (MIT) to WebGPU. Only the classes the player uses are bundled
(the npm build has every network: 3.6 MB → 425 KB):

```sh
git clone https://github.com/Anime4KWebBoost/Anime4K-WebGPU && cd Anime4K-WebGPU
printf "export { ClampHighlights, Downscale } from './src/pipelines/helpers';\nexport { CNNM, CNNVL } from './src/pipelines/restore';\nexport { CNNx2M, CNNx2VL } from './src/pipelines/upscale';\n" > entry.ts
npx esbuild entry.ts --bundle --format=esm --minify --loader:.wgsl=text --target=es2020 --legal-comments=none --outfile=anime4k-webgpu.min.mjs
```

Downloaded only when Enhance is turned on.
