import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:streammkv/enhance.dart';

void main() {
  test('every Anime4K shader a chain names is bundled', () {
    for (final chain in anime4kChains.values) {
      for (final n in chain) {
        final f = File('assets/shaders/anime4k/Anime4K_$n.glsl');
        expect(f.existsSync(), isTrue, reason: f.path);
        expect(f.readAsStringSync(), contains('//!HOOK'));
      }
    }
  });

  test('RTX VSR scales to the screen, within 1–4×', () {
    expect(vsrScale(1080, 2160), 2.0);
    expect(vsrScale(720, 1440), 2.0);
    expect(vsrScale(480, 2160), 4.0); // capped
    expect(vsrScale(2160, 1080), 1.0); // never down
    expect(vsrScale(1080, 1440), 1.3);
    expect(vsrScale(0, 1080), 1.0);
  });

  test('menu: the anime modes everywhere, RTX VSR on Windows only', () {
    final m = enhanceModes();
    expect(m.take(4), ['off', 'light', 'balanced', 'quality']);
    expect(m.contains('vsr'), Platform.isWindows);
  });
}
