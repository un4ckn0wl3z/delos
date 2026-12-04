// PGS (Blu-ray "HDMV PGS" picture subtitles) decoder, so the app draws them itself instead of
// relying on mpv — media_kit's mpv shows nothing for them, and burning them in costs the
// server a full re-encode.
//
// A .sup is a run of segments: "PG", PTS (90 kHz), DTS, type, size, data. A display set is
// PCS (what to show where) [WDS] [PDS palettes] [ODS pictures] END. A PCS with no objects
// clears the screen. Pictures are run-length coded 8-bit indexes into a YCbCr+alpha palette.
import 'dart:typed_data';

/// One picture of a caption, placed on the PGS canvas.
class PgsPiece {
  PgsPiece(this.x, this.y, this.w, this.h, this._rle, this._srcW, this._cropX, this._cropY, this._palette);

  /// A picture that is already decoded (VobSub).
  PgsPiece.decoded(this.x, this.y, this.w, this.h, Uint8List rgba)
      : _rle = Uint8List(0),
        _srcW = w,
        _cropX = 0,
        _cropY = 0,
        _palette = Uint32List(0),
        _rgba = rgba;
  final int x, y, w, h; // where on the canvas, and its size (after cropping)
  final Uint8List _rle;
  final int _srcW, _cropX, _cropY;
  final Uint32List _palette; // index → 0xAARRGGBB
  Uint8List? _rgba;

  /// The picture as RGBA bytes (w × h × 4), decoded on first use.
  Uint8List get rgba => _rgba ??= _decode();

  Uint8List _decode() {
    final out = Uint8List(w * h * 4);
    var x = 0, y = 0, i = 0;
    final b = _rle;
    void put(int color, int count) {
      final c = _palette[color];
      for (var k = 0; k < count; k++, x++) {
        final px = x - _cropX, py = y - _cropY;
        if (px < 0 || py < 0 || px >= w || py >= h) continue;
        final o = (py * w + px) * 4;
        out[o] = (c >> 16) & 0xff;
        out[o + 1] = (c >> 8) & 0xff;
        out[o + 2] = c & 0xff;
        out[o + 3] = (c >> 24) & 0xff;
      }
    }

    while (i < b.length && y < _cropY + h) {
      final v = b[i++];
      if (v != 0) {
        put(v, 1);
        continue;
      }
      if (i >= b.length) break;
      final f = b[i++];
      if (f == 0) {
        x = 0; // end of line
        y++;
        continue;
      }
      var len = f & 0x3f;
      if (f & 0x40 != 0) {
        if (i >= b.length) break;
        len = (len << 8) | b[i++];
      }
      var color = 0;
      if (f & 0x80 != 0) {
        if (i >= b.length) break;
        color = b[i++];
      }
      put(color, len);
      if (x > _srcW + 64) x = _srcW + 64; // broken data: don't run away
    }
    return out;
  }
}

/// A caption: shown from [start] until [end] (ms; null = until the next one).
class PgsEvent {
  PgsEvent(this.start, this.width, this.height, this.pieces, {this.dvd = false});
  final int start;
  int? end;
  final int width, height; // the canvas, usually the video's size
  /// A DVD's (VobSub) canvas: 720×576/480 shown 16:9 (or 4:3) — its pixels aren't square.
  final bool dvd;
  final List<PgsPiece> pieces;
}

class _Obj {
  int w = 0, h = 0, len = 0;
  final BytesBuilder data = BytesBuilder(copy: false);
}

class _Comp {
  _Comp(this.id, this.x, this.y, this.crop);
  final int id, x, y;
  final List<int>? crop; // x, y, w, h
}

/// Parses a .sup into captions in time order. A broken tail is ignored.
List<PgsEvent> parsePgs(Uint8List b) {
  final events = <PgsEvent>[];
  final objects = <int, _Obj>{};
  final palettes = <int, Uint32List>{};
  var comps = <_Comp>[];
  var paletteId = 0, cw = 0, ch = 0, pts = 0;
  var p = 0;
  int u16(int o) => b[o] << 8 | b[o + 1];

  while (p + 13 <= b.length) {
    if (b[p] != 0x50 || b[p + 1] != 0x47) break; // "PG"
    final segPts = (b[p + 2] << 24 | b[p + 3] << 16 | b[p + 4] << 8 | b[p + 5]) & 0xffffffff;
    final type = b[p + 10];
    final size = u16(p + 11);
    final d = p + 13;
    if (d + size > b.length) break;
    switch (type) {
      case 0x16: // PCS
        if (size < 11) break;
        pts = segPts;
        cw = u16(d);
        ch = u16(d + 2);
        final state = b[d + 7];
        if (state & 0x80 != 0) {
          objects.clear(); // epoch start: everything before is gone
          palettes.clear();
        }
        paletteId = b[d + 9];
        final n = b[d + 10];
        comps = [];
        var o = d + 11;
        for (var k = 0; k < n && o + 8 <= d + size; k++) {
          final id = u16(o), flags = b[o + 3], x = u16(o + 4), y = u16(o + 6);
          o += 8;
          List<int>? crop;
          if (flags & 0x80 != 0 && o + 8 <= d + size) {
            crop = [u16(o), u16(o + 2), u16(o + 4), u16(o + 6)];
            o += 8;
          }
          comps.add(_Comp(id, x, y, crop));
        }
      case 0x14: // PDS: palette entries (updates keep the others)
        if (size < 2) break;
        final pal = palettes.putIfAbsent(b[d], () => Uint32List(256));
        final bt709 = ch == 0 || ch > 576;
        for (var o = d + 2; o + 5 <= d + size; o += 5) {
          pal[b[o]] = _argb(b[o + 1], b[o + 3], b[o + 2], b[o + 4], bt709); // Y, Cb, Cr, A
        }
      case 0x15: // ODS: a picture, maybe in several parts
        if (size < 4) break;
        final id = u16(d), seq = b[d + 3];
        var o = d + 4;
        if (seq & 0x80 != 0) {
          if (size < 11) break;
          final fresh = objects[id] = _Obj();
          fresh.len = (b[o] << 16 | b[o + 1] << 8 | b[o + 2]) - 4;
          fresh.w = u16(o + 3);
          fresh.h = u16(o + 5);
          o += 7;
        }
        final obj = objects[id];
        if (obj != null) obj.data.add(Uint8List.sublistView(b, o, d + size));
      case 0x80: // END: the display set is complete
        final ms = pts ~/ 90;
        if (events.isNotEmpty && (events.last.end == null || events.last.end! > ms)) events.last.end = ms;
        if (comps.isEmpty) break; // a clear
        final pal = palettes[paletteId];
        if (pal == null) break;
        final pieces = <PgsPiece>[];
        for (final c in comps) {
          final obj = objects[c.id];
          if (obj == null || obj.w == 0 || obj.h == 0) continue;
          final crop = c.crop;
          final w = crop == null ? obj.w : crop[2].clamp(1, obj.w);
          final h = crop == null ? obj.h : crop[3].clamp(1, obj.h);
          final rle = obj.data.toBytes();
          pieces.add(PgsPiece(c.x, c.y, w, h, rle, obj.w, crop?[0] ?? 0, crop?[1] ?? 0, Uint32List.fromList(pal)));
        }
        if (pieces.isNotEmpty) events.add(PgsEvent(ms, cw, ch, pieces));
    }
    p = d + size;
  }
  return events;
}

int _argb(int y, int cb, int cr, int a, bool bt709) {
  final yy = 1.164 * (y - 16), u = cb - 128.0, v = cr - 128.0;
  double r, g, bl;
  if (bt709) {
    r = yy + 1.793 * v;
    g = yy - 0.213 * u - 0.533 * v;
    bl = yy + 2.112 * u;
  } else {
    r = yy + 1.596 * v;
    g = yy - 0.392 * u - 0.813 * v;
    bl = yy + 2.017 * u;
  }
  int c(double x) => x < 0 ? 0 : (x > 255 ? 255 : x.round());
  return a << 24 | c(r) << 16 | c(g) << 8 | c(bl);
}
