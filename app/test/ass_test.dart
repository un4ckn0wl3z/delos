import 'dart:ui' show Color;

import 'package:flutter_test/flutter_test.dart';
import 'package:streammkv/ass.dart';

const _script = r'''[Script Info]
ScriptType: v4.00+
PlayResX: 1920
PlayResY: 1080
WrapStyle: 0

[V4+ Styles]
Format: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding
Style: Default,Arial,72,&H00FFFFFF,&H000000FF,&H00000000,&H80000000,0,0,0,0,100,100,0,0,1,4,2,2,60,60,60,1
Style: Sign,Arial,60,&H0000FFFF,&H000000FF,&H00400000,&H00000000,-1,0,0,0,100,100,0,0,1,3,0,8,10,10,40,1

[Events]
Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text
Dialogue: 0,0:00:01.00,0:00:05.00,Default,,0,0,0,,สวัสดีครับ\NSecond line with {\i1}italic{\i0} and {\c&H0000FF&}red{\r} text, ok
Dialogue: 1,0:00:01.00,0:00:05.00,Sign,,0,0,0,,{\pos(400,500)\frz15\c&HFF8000&}Rotated sign
Dialogue: 0,0:00:06.00,0:00:09.00,Default,,0,0,0,,{\fad(500,500)\an5\fs100\bord8\3c&H00FF00&\alpha&H80&}Middle
Dialogue: 0,0:00:10.00,0:00:12.00,Default,,0,0,0,,{\p1}m 0 0 l 100 0 100 100 0 100{\p0}
Dialogue: 0,0:00:10.00,0:00:12.00,Default,,0,0,0,,{\move(100,900,1800,900)}Moving
''';

void main() {
  final s = parseAss(_script);

  test('header and styles', () {
    expect([s.resX, s.resY], [1920, 1080]);
    expect(s.styles.keys, ['Default', 'Sign']);
    final sign = s.styles['Sign']!;
    expect(sign.c1, const Color(0xFFFFFF00)); // &H0000FFFF: yellow
    expect(sign.bold, -1);
    expect(sign.an, 8);
    expect(s.styles['Default']!.c4.a, closeTo(0x7f / 255, .01)); // &H80…: half transparent
    expect(s.events.length, 5);
    expect([s.events[0].start, s.events[0].end], [1000, 5000]);
    expect(s.at(1500).length, 2);
  });

  test('runs and override tags', () {
    final l = s.line(s.events[0]);
    expect(l.runs.map((r) => r.text).toList(), ['สวัสดีครับ\nSecond line with ', 'italic', ' and ', 'red', ' text, ok']);
    expect(l.runs[1].style.italic, true);
    expect(l.runs[3].style.c1, const Color(0xFFFF0000)); // \c&H0000FF&: red
    expect(l.runs[4].style.c1, const Color(0xFFFFFFFF)); // \r: back to the style
    expect(l.an, 2);

    final sign = s.line(s.events[1]);
    expect(sign.pos, [400, 500]);
    expect(sign.frz, 15);
    expect(sign.runs.single.style.c1, const Color(0xFF0080FF));

    final mid = s.line(s.events[2]);
    expect(mid.an, 5);
    expect(mid.fad, [500, 500]);
    expect(mid.runs.single.style.size, 100);
    expect(mid.runs.single.style.bord, 8);
    expect(mid.runs.single.style.c3, const Color(0x7F00FF00)); // green, then \alpha&H80&: 255 − 0x80
    expect((mid.runs.single.style.c1.a * 255).round(), 0x7f);

    expect(s.line(s.events[3]).runs, isEmpty); // a drawing: not text
    expect(s.line(s.events[4]).move, [100, 900, 1800, 900]);
  });

  test('legacy SSA alignment and missing PlayRes', () {
    final ssa = parseAss('[Script Info]\n[V4 Styles]\nFormat: Name, Fontname, Fontsize, Alignment\nStyle: Default,Arial,20,6\n');
    expect([ssa.resX, ssa.resY], [384, 288]);
    expect(ssa.styles['Default']!.an, 8); // SSA 6 = top centre
  });
}
