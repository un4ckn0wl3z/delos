import 'dart:typed_data';

import 'package:flutter_test/flutter_test.dart';
import 'package:streammkv/pgs.dart';

// A .sup like a Blu-ray's: a caption (epoch start) and a clear, and a second caption whose
// picture is split over two ODS segments and cropped.
Uint8List _sup() {
  final b = BytesBuilder();
  void seg(int ms, int type, List<int> data) {
    final pts = ms * 90;
    b.add([0x50, 0x47, pts >> 24 & 255, pts >> 16 & 255, pts >> 8 & 255, pts & 255, 0, 0, 0, 0, type, data.length >> 8, data.length & 255]);
    b.add(data);
  }

  List<int> u16(int v) => [v >> 8, v & 255];
  List<int> pcs(int n, int state, List<List<int>> objs) => [...u16(1920), ...u16(1080), 0x10, ...u16(n), state, 0, 0, objs.length, for (final o in objs) ...o];
  // palette 0: index 1 = white, index 2 = red-ish at half alpha
  final pds = [0, 0, 1, 235, 128, 128, 255, 2, 81, 240, 90, 128]; // entries: index, Y, Cr, Cb, alpha
  // 6×2 picture: row 0 = 4 white + 2 transparent, row 1 = 3× colour 2 then 3× colour 0
  final rle = [1, 1, 1, 1, 0, 2, 0, 0, 0, 0x83, 2, 0, 3, 0, 0];
  List<int> ods(int id, int seq, List<int> part, {int? total}) =>
      [...u16(id), 0, seq, if (seq & 0x80 != 0) ...[(total! + 4) >> 16, (total + 4) >> 8 & 255, (total + 4) & 255, ...u16(6), ...u16(2)], ...part];

  seg(1000, 0x16, pcs(0, 0x80, [[...u16(7), 0, 0, ...u16(100), ...u16(900)]]));
  seg(1000, 0x14, pds);
  seg(1000, 0x15, ods(7, 0xC0, rle, total: rle.length));
  seg(1000, 0x80, []);
  seg(4000, 0x16, pcs(1, 0, []));
  seg(4000, 0x80, []);
  // second caption, cropped to x 1..4, y 0..1 (4×2), picture in two parts
  seg(10000, 0x16, pcs(2, 0x80, [[...u16(3), 0, 0x80, ...u16(50), ...u16(950), ...u16(1), ...u16(0), ...u16(4), ...u16(2)]]));
  seg(10000, 0x14, pds);
  seg(10000, 0x15, ods(3, 0x80, rle.sublist(0, 5), total: rle.length));
  seg(10000, 0x15, ods(3, 0x40, rle.sublist(5)));
  seg(10000, 0x80, []);
  return b.toBytes();
}

void main() {
  test('captions, times, clears and pictures', () {
    final ev = parsePgs(_sup());
    expect(ev.length, 2);
    expect(ev[0].start, 1000);
    expect(ev[0].end, 4000);
    expect(ev[0].width, 1920);
    expect(ev[0].height, 1080);
    expect(ev[1].start, 10000);
    expect(ev[1].end, null);

    final p = ev[0].pieces.single;
    expect([p.x, p.y, p.w, p.h], [100, 900, 6, 2]);
    final px = p.rgba;
    int a(int x, int y) => px[(y * 6 + x) * 4 + 3];
    expect([px[0], px[1], px[2], a(0, 0)], [255, 255, 255, 255]); // white, opaque
    expect(a(4, 0), 0); // colour 0: transparent
    expect(a(0, 1), 128); // colour 2 at half alpha
    expect(px[(1 * 6 + 0) * 4] > 200 && px[(1 * 6 + 0) * 4 + 2] < 80, true); // red-ish
    expect(a(3, 1), 0);

    final c = ev[1].pieces.single; // cropped, from two ODS parts
    expect([c.x, c.y, c.w, c.h], [50, 950, 4, 2]);
    final cp = c.rgba;
    int ca(int x, int y) => cp[(y * 4 + x) * 4 + 3];
    expect([ca(0, 0), ca(1, 0), ca(2, 0), ca(3, 0)], [255, 255, 255, 0]); // source x 1..4
    expect([ca(0, 1), ca(1, 1), ca(2, 1), ca(3, 1)], [128, 128, 0, 0]);
  });

  test('broken data stops cleanly', () {
    final b = _sup();
    expect(parsePgs(Uint8List.sublistView(b, 0, b.length - 7)).length, greaterThanOrEqualTo(1));
    expect(parsePgs(Uint8List.fromList([1, 2, 3])), isEmpty);
  });
}
