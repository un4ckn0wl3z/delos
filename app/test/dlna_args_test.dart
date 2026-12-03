import 'package:flutter_test/flutter_test.dart';
import 'package:streammkv/dlna/dlna_server.dart';

DlnaEntry _e(int idx, List<({bool conv, int ch})> tracks) =>
    DlnaEntry(key: 'k', file: '/x.mkv', kind: 'movie', title: 'x', convert: true, audioIndex: idx, audioChannels: 6, audioTracks: tracks);

void main() {
  test('every audio track goes to the TV: the picked one first, only the ones it can\'t play converted', () {
    // Casino Royale: 1. THA DTS 5.1 (default) · 2. ENG AC3 5.1
    final a = DlnaServer.convertArgs(_e(0, [(conv: true, ch: 6), (conv: false, ch: 6)]), subs: true).join(' ');
    expect(a, contains('-map 0:v:0 -map 0:a:0 -map 0:a:1 -map 0:s? -c:s copy -c:v copy'));
    expect(a, contains('-c:a:0 ac3 -ac:a:0 6 -b:a:0 640k -disposition:a:0 default'));
    expect(a, contains('-c:a:1 copy -disposition:a:1 0'));
    // another track picked (Play on… → audio 2): it leads
    final b = DlnaServer.convertArgs(_e(1, [(conv: true, ch: 8), (conv: false, ch: 2)]), subs: false).join(' ');
    expect(b, startsWith('-map 0:v:0 -map 0:a:1 -map 0:a:0 -sn -c:v copy -c:a:0 copy -disposition:a:0 default -c:a:1 ac3 -ac:a:1 6 '));
  });

  test('tracks unknown (checked before 2.8.49): the one track, as before', () {
    final a = DlnaServer.convertArgs(_e(1, const []), subs: false).join(' ');
    expect(a, '-map 0:v:0 -map 0:a:1? -sn -c:v copy -c:a ac3 -ac 6 -b:a 640k -dn -avoid_negative_ts make_zero -max_muxing_queue_size 4096');
  });
}
