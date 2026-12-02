// VobSub (DVD picture subtitles) decoder: one SPU per packet — a 2-bit run-length picture
// stored as two interlaced fields, 4 colours picked from the track's 16-colour palette, and
// start/stop delays in its control sequence. Drawn by pgs_view.dart like PGS.
import 'dart:typed_data';

class SpuPicture {
  SpuPicture(this.start, this.stop, this.x, this.y, this.w, this.h, this.rgba);
  final int start; // ms after the packet's time
  final int? stop; // ms after the packet's time, if given
  final int x, y, w, h;
  final Uint8List rgba;
}

/// Decodes one SPU; [palette] holds 16 × 0xRRGGBB. Null if it holds no picture.
SpuPicture? decodeSpu(Uint8List b, List<int> palette) {
  if (b.length < 4) return null;
  int u16(int o) => o + 1 < b.length ? b[o] << 8 | b[o + 1] : 0;
  var ctrl = u16(2);
  int? start, stop;
  var cols = [0, 1, 2, 3], alpha = [0, 15, 15, 15];
  var x1 = 0, x2 = -1, y1 = 0, y2 = -1;
  var off = [4, 4];
  for (var n = 0; ctrl + 4 <= b.length && n < 32; n++) {
    final delay = u16(ctrl), next = u16(ctrl + 2);
    var p = ctrl + 4;
    var done = false;
    while (p < b.length && !done) {
      final c = b[p++];
      switch (c) {
        case 0x00 || 0x01:
          start ??= delay;
        case 0x02:
          stop = delay;
        case 0x03 when p + 1 < b.length:
          cols = [b[p + 1] & 15, b[p + 1] >> 4, b[p] & 15, b[p] >> 4];
          p += 2;
        case 0x04 when p + 1 < b.length:
          alpha = [b[p + 1] & 15, b[p + 1] >> 4, b[p] & 15, b[p] >> 4];
          p += 2;
        case 0x05 when p + 5 < b.length:
          x1 = b[p] << 4 | b[p + 1] >> 4;
          x2 = (b[p + 1] & 15) << 8 | b[p + 2];
          y1 = b[p + 3] << 4 | b[p + 4] >> 4;
          y2 = (b[p + 4] & 15) << 8 | b[p + 5];
          p += 6;
        case 0x06 when p + 3 < b.length:
          off = [u16(p), u16(p + 2)];
          p += 4;
        default:
          done = true; // 0xff: end of this sequence
      }
    }
    if (next <= ctrl) break;
    ctrl = next;
  }
  final w = x2 - x1 + 1, h = y2 - y1 + 1;
  if (w <= 0 || h <= 0 || w > 4096 || h > 4096) return null;
  final px = Uint8List(w * h * 4);
  final rgba = [
    for (var i = 0; i < 4; i++)
      [
        (palette.length > cols[i] ? palette[cols[i]] : 0) >> 16 & 255,
        (palette.length > cols[i] ? palette[cols[i]] : 0) >> 8 & 255,
        (palette.length > cols[i] ? palette[cols[i]] : 0) & 255,
        alpha[i] * 17,
      ]
  ];
  for (var field = 0; field < 2; field++) {
    var pos = off[field] * 2; // in nibbles
    int nib() {
      final byte = b[pos >> 1];
      final v = pos & 1 == 1 ? byte & 15 : byte >> 4;
      pos++;
      return v;
    }

    for (var y = field; y < h && (pos >> 1) < b.length; y += 2) {
      var x = 0;
      while (x < w && (pos >> 1) < b.length) {
        var v = nib();
        if (v < 0x4 && (pos >> 1) < b.length) {
          v = v << 4 | nib();
          if (v < 0x10 && (pos >> 1) < b.length) {
            v = v << 4 | nib();
            if (v < 0x40 && (pos >> 1) < b.length) {
              v = v << 4 | nib();
              if (v < 4) v |= (w - x) << 2; // run 0: to the end of the line
            }
          }
        }
        final len = (v >> 2) < w - x ? v >> 2 : w - x;
        final c = rgba[v & 3];
        if (c[3] != 0) {
          for (var k = 0; k < len; k++) {
            final o = (y * w + x + k) * 4;
            px[o] = c[0];
            px[o + 1] = c[1];
            px[o + 2] = c[2];
            px[o + 3] = c[3];
          }
        }
        if (len == 0) break;
        x += len;
      }
      if (pos & 1 == 1) pos++; // each line starts on a byte
    }
  }
  int ms(int d) => (d * 1024 / 90).round(); // delays count 1024/90000 s
  return SpuPicture(ms(start ?? 0), stop == null ? null : ms(stop), x1, y1, w, h, px);
}
