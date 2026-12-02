import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:streammkv/ass.dart';
import 'package:streammkv/mkv.dart';
import 'package:streammkv/pgs.dart';
import 'package:streammkv/pgs_view.dart';

// test/fixtures/subs.mkv (made with ffmpeg): 60 s, video + PGS (tha) + VobSub + ASS ("Signs")
// + SRT; captions every 10 s; clusters of ≤4 s, with Cues.
const _file = 'test/fixtures/subs.mkv';

void main() {
  test('tracks', () async {
    final t = await mkvTracks(_file);
    final subs = t.where((x) => x.isSubtitle).toList();
    expect(subs.map((x) => x.codec).toList(), ['S_HDMV/PGS', 'S_VOBSUB', 'S_TEXT/ASS', 'S_TEXT/UTF8']);
    expect(subs.map((x) => x.number).toList(), [2, 3, 4, 5]);
    expect(subs[0].lang, 'tha');
    expect(subs[2].name, 'Signs');
    expect(utf8.decode(subs[2].private!), contains('[V4+ Styles]'));
  });

  test('a stretch of blocks, from the middle of the file', () async {
    final b = await mkvBlocks(_file, {2, 3, 4}, 18000, 42000);
    List<int> times(int track) => [for (final x in b) if (x.track == track) x.time];
    expect(times(2), [20000, 23000, 30000, 33000, 40000]);
    expect(times(3), [20000, 30000, 40000]);
    expect(times(4), [21000, 31000, 41000]);
    expect(b.where((x) => x.track == 4).first.duration, 4500);
    expect(b.where((x) => x.track == 2 && x.time == 20000).single.data.length, 422);
  });

  test('PGS, VobSub and ASS out of the file', () async {
    final tracks = (await mkvTracks(_file)).where((x) => x.isSubtitle).toList();
    final b = await mkvBlocks(_file, {2, 3, 4}, 0, 60000);

    final pgs = parsePgs(pgsBlocksToSup([for (final x in b) if (x.track == 2) x]));
    expect(pgs.map((e) => e.start).toList(), [0, 10000, 20000, 30000, 40000, 50000]);
    expect(pgs[2].end, 23000);
    expect([pgs[0].pieces.single.w, pgs[0].pieces.single.h], [300, 60]);

    final idx = parseIdx(utf8.decode(tracks[1].private!));
    expect([idx.width, idx.height, idx.palette.length, idx.palette[7]], [1920, 1080, 16, 0xffffff]);
    final vob = spuEvents([for (final x in b) if (x.track == 3) (x.time, x.data)], idx.palette, idx.width, idx.height);
    expect(vob.map((e) => e.start).toList(), [0, 10000, 20000, 30000, 40000, 50000]);
    final p = vob.first.pieces.single;
    expect([p.x, p.y, p.w, p.h], [810, 900, 300, 60]);
    expect(p.rgba.sublist(0, 4), [255, 255, 255, 255]);

    final script = parseAss(utf8.decode(tracks[2].private!));
    final ass = [
      for (final x in b)
        if (x.track == 4) assBlockEvent(utf8.decode(x.data), x.time, x.time + x.duration!, 0)!,
    ];
    expect(ass.length, 6);
    expect(ass[2].start, 21000);
    expect(ass[2].end, 25500);
    expect(ass[2].text, contains('Line 3, with comma'));
    final line = script.line(ass[2]);
    expect(line.runs.map((r) => r.text).join(), 'Line 3, with comma\nสวัสดี');
    expect(line.runs.last.style.italic, true);
    expect(script.resY, 1080);
  });
}
