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

  test('picture looks: the same numbers as the web player', () {
    expect(picPlain(picPresets['standard']!), isTrue);
    expect(picPlain(picPresets['vivid']!), isFalse);
    final v = picUniform(picPresets['vivid']!);
    // web/enhance.mjs picUniform({b:4,c:15,s:35,sh:50,t:25})
    const want = [0.016, 1.15, 1.35, 0.5, 0.95, 0.99, 1.04];
    for (var i = 0; i < want.length; i++) {
      expect(v[i], closeTo(want[i], 1e-9), reason: 'value $i');
    }
    final warm = picUniform({'t': -50});
    for (final (i, w) in [(4, 1.08), (5, 1.0), (6, 0.88)]) { // warm: more red, less blue
      expect(warm[i], closeTo(w, 1e-9));
    }
    final sh = picShader(picPresets['vivid']!);
    expect(sh, contains('//!HOOK OUTPUT'));
    expect(sh, contains('vec3(0.95000, 0.99000, 1.04000)'));
  });
}
