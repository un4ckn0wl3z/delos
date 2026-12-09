import 'package:flutter_test/flutter_test.dart';
import 'package:streammkv/dlna/dlna_server.dart';
import 'package:streammkv/dlna/video_conv.dart';

DlnaEntry _e(int idx, List<({bool conv, int ch})> tracks) =>
    DlnaEntry(key: 'k', file: '/x.mkv', kind: 'movie', title: 'x', convert: true, audioIndex: idx, audioChannels: 6, audioTracks: tracks);

void main() {
  videoTests();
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

DlnaEntry _v(VideoSpec v, {bool fixAudio = false, List<({bool conv, int ch})> tracks = const []}) => DlnaEntry(
    key: 'k', file: '/x.mkv', kind: 'movie', title: 'x', convert: true, fixAudio: fixAudio, video: v, audioTracks: tracks, audioChannels: 6);

void videoTests() {
  group('video', () {
    test('which videos a TV can\'t play', () {
      expect(VideoConv.kindOf('h264', 'High 10', 'yuv420p10le'), 'h264_10bit');
      expect(VideoConv.kindOf('h264', 'High', 'yuv420p'), '');
      expect(VideoConv.kindOf('mpeg4', 'Advanced Simple Profile', 'yuv420p'), 'mpeg4');
      expect(VideoConv.kindOf('msmpeg4v3', '', 'yuv420p'), 'mpeg4');
      expect(VideoConv.kindOf('hevc', 'Main 10', 'yuv420p10le'), 'hevc');
      expect(VideoConv.isBad('h264', 'High 10', 'yuv420p10le', VideoConv.defaultBad), isTrue);
      expect(VideoConv.isBad('hevc', 'Main 10', 'yuv420p10le', VideoConv.defaultBad), isFalse);
      expect(const VideoSpec(pixFmt: 'yuv420p10le').tenBit, isTrue);
      expect(const VideoSpec(pixFmt: 'yuv420p', profile: 'High').tenBit, isFalse);
    });

    test('burn picks the forced picture track, else the default one, never a text one', () {
      expect(VideoConv.pickBurn([('subrip', true, false), ('hdmv_pgs_subtitle', false, false), ('hdmv_pgs_subtitle', true, false)]), 2);
      expect(VideoConv.pickBurn([('hdmv_pgs_subtitle', true, false), ('hdmv_pgs_subtitle', false, true)]), 1);
      expect(VideoConv.pickBurn([('ass', true, true), ('hdmv_pgs_subtitle', false, false)]), -1);
    });

    test('burn filter: same rules as the server (subburn_test.go)', () {
      String f(int vw, int vh, int cw, int ch) => VideoConv.burnFilter(VideoSpec(width: vw, height: vh, burn: 0, subWidth: cw, subHeight: ch));
      expect(f(1920, 1080, 1920, 1080), '[0:v:0][0:s:0]overlay=0:0:eof_action=pass');
      expect(f(1920, 800, 1920, 1080), '[0:v:0]pad=1920:1080:0:140[pv];[pv][0:s:0]overlay=0:0:eof_action=pass');
      expect(f(2560, 1386, 1920, 1080), '[0:s:0]scale=2560:1440[ss];[0:v:0]pad=2560:1440:0:27[pv];[pv][ss]overlay=0:0:eof_action=pass');
      expect(f(3840, 2160, 1920, 1080), '[0:s:0]scale=3840:2160[ss];[0:v:0][ss]overlay=0:0:eof_action=pass');
      // canvas not known: the video's own size
      expect(f(1920, 1080, 0, 0), '[0:v:0][0:s:0]overlay=0:0:eof_action=pass');
    });

    test('10-bit H.264 on NVIDIA → HEVC Main 10, audio copied, decoded on the card', () {
      const v = VideoSpec(codec: 'h264', profile: 'High 10', pixFmt: 'yuv420p10le', width: 1920, height: 1080, reencode: true);
      const o = VideoOut(encoder: 'nvenc', codec: 'hevc', quality: 'balanced');
      expect(DlnaServer.inputArgs(_v(v), out: o), ['-hwaccel', 'cuda']);
      final a = DlnaServer.convertArgs(_v(v), subs: true, out: o).join(' ');
      expect(a, startsWith('-map 0:v:0 -vf format=p010le -c:v hevc_nvenc -preset p5 -tune hq -rc vbr -cq 23 -b:v 0 -maxrate 25M'));
      expect(a, contains('-profile:v main10'));
      expect(a, contains('-map 0:a? -map 0:s? -c:s copy -c:a copy'));
    });

    test('H.264 out stays 8-bit; the CPU always makes H.264', () {
      const v = VideoSpec(codec: 'h264', pixFmt: 'yuv420p10le', width: 1280, height: 720, reencode: true);
      final n = DlnaServer.convertArgs(_v(v), subs: false, out: const VideoOut(encoder: 'nvenc', codec: 'h264')).join(' ');
      expect(n, contains('-vf format=yuv420p -c:v h264_nvenc'));
      expect(n, contains('-profile:v high'));
      final c = DlnaServer.convertArgs(_v(v), subs: false, out: const VideoOut(encoder: 'cpu', codec: 'hevc')).join(' ');
      expect(c, contains('-vf format=yuv420p -c:v libx264 -preset veryfast -crf 21'));
      expect(DlnaServer.inputArgs(_v(v), out: const VideoOut(encoder: 'cpu')), isEmpty);
    });

    test('burned subtitle: drawn in and left out of the copied subtitles; audio still fixed', () {
      const v = VideoSpec(codec: 'hevc', pixFmt: 'yuv420p10le', width: 3840, height: 1600, burn: 1, subWidth: 1920, subHeight: 1080);
      final a = DlnaServer.convertArgs(_v(v, fixAudio: true, tracks: [(conv: true, ch: 8)]), subs: true, out: const VideoOut(encoder: 'nvenc')).join(' ');
      expect(a, startsWith('-filter_complex [0:s:1]scale=3840:2160[ss];[0:v:0]pad=3840:2160:0:280[pv];[pv][ss]overlay=0:0:eof_action=pass,format=p010le[v] -map [v] -c:v hevc_nvenc'));
      expect(a, contains('-maxrate 60M'));
      expect(a, contains('-map 0:s? -map -0:s:1 -c:s copy'));
      expect(a, contains('-c:a ac3 -ac 6'));
    });

    test('nothing to do with the picture: copied exactly as before', () {
      final a = DlnaServer.convertArgs(_v(const VideoSpec(codec: 'hevc')), subs: false, out: const VideoOut(encoder: 'nvenc')).join(' ');
      expect(a, '-map 0:v:0 -map 0:a? -sn -c:v copy -c:a copy -dn -avoid_negative_ts make_zero -max_muxing_queue_size 4096');
      expect(DlnaServer.inputArgs(_v(const VideoSpec(codec: 'hevc')), out: const VideoOut(encoder: 'nvenc')), isEmpty);
    });

    test('TV copies made another way are made again', () {
      expect(const VideoSpec().how, '');
      expect(const VideoSpec(reencode: true).how, 'v1b-1');
      expect(const VideoSpec(burn: 2).how, 'v0b2');
    });
  });
}
