import 'dart:async';
import 'dart:io';
import 'dart:ui' as ui;

import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:media_kit/media_kit.dart';
import 'package:path_provider/path_provider.dart';

import 'settings.dart';

/// Picture enhancement done by mpv on this device, while the video plays (nothing on the server):
///
/// * Anime4K (MIT, github.com/bloc97/Anime4K) — GLSL shaders that clean up compression and blur
///   in drawn animation and upscale it. Any GPU; the heavier levels want a stronger one.
/// * RTX Video Super Resolution — Windows with an NVIDIA RTX card: mpv hands the picture to the
///   D3D11 video processor and the driver upscales it (needs "Super resolution" on in the NVIDIA
///   App; on other cards it's an ordinary scale).
/// * Smooth motion — mpv's interpolation: frames are blended to the screen's refresh rate, so pans
///   don't judder. It makes no new frames (that's frame generation, which this isn't).
/// * Picture — brightness, contrast, colour, sharpness and colour temperature (Standard, Vivid,
///   Cinema or Custom): a small shader on mpv's output, the same formula as the web player
///   (web/enhance.mjs picUniform).

/// The modes this device can offer, in menu order.
List<String> enhanceModes() => ['off', 'light', 'balanced', 'quality', if (Platform.isWindows) 'vsr'];

String enhanceLabel(String m) => switch (m) {
      'light' => 'Anime · light',
      'balanced' => 'Anime · balanced',
      'quality' => 'Anime · quality',
      'vsr' => 'RTX Super Resolution',
      _ => 'Off',
    };

String enhanceHint(String m) => switch (m) {
      'light' => 'Anime4K: cleans up and sharpens drawn animation. Light enough for phones.',
      'balanced' => 'Anime4K: stronger clean-up and upscale. Wants a decent GPU.',
      'quality' => 'Anime4K: the strongest — a desktop GPU. If playback stutters, step down.',
      'vsr' => 'NVIDIA RTX only: turn on "Super resolution" in the NVIDIA App. Best for live action.',
      _ => 'The picture as it is.',
    };

/// The Anime4K chains: the author's mpv presets (Mode A and its HQ version) and a lighter one.
@visibleForTesting
const anime4kChains = <String, List<String>>{
  'light': ['Clamp_Highlights', 'Restore_CNN_S', 'Upscale_CNN_x2_S', 'AutoDownscalePre_x2'],
  'balanced': ['Clamp_Highlights', 'Restore_CNN_M', 'Upscale_CNN_x2_M', 'AutoDownscalePre_x2', 'AutoDownscalePre_x4', 'Upscale_CNN_x2_S'],
  'quality': ['Clamp_Highlights', 'Restore_CNN_VL', 'Upscale_CNN_x2_VL', 'AutoDownscalePre_x2', 'AutoDownscalePre_x4', 'Upscale_CNN_x2_M'],
};

/// mpv reads shaders from files: copy the bundled ones out once (a new folder per shader version).
Future<String> _shaderDir(List<String> names) async {
  final dir = Directory('${(await getApplicationSupportDirectory()).path}${Platform.pathSeparator}anime4k-4.0.1');
  if (!dir.existsSync()) dir.createSync(recursive: true);
  for (final n in names) {
    final f = File('${dir.path}${Platform.pathSeparator}Anime4K_$n.glsl');
    if (f.existsSync() && f.lengthSync() > 0) continue;
    final data = await rootBundle.load('assets/shaders/anime4k/Anime4K_$n.glsl');
    await f.writeAsBytes(data.buffer.asUint8List(data.offsetInBytes, data.lengthInBytes), flush: true);
  }
  return dir.path;
}

// ---------------------------------------------------------------- picture

/// The picture adjustments, in menu order: key, label, lowest, highest.
const picKnobs = <(String, String, int, int)>[
  ('b', 'Brightness', -50, 50),
  ('c', 'Contrast', -50, 50),
  ('s', 'Colour', -100, 100),
  ('sh', 'Sharpness', 0, 100),
  ('t', 'Temperature', -50, 50),
];

/// The looks. Keep in step with PIC_PRESETS in web/app.js.
const picPresets = <String, Map<String, int>>{
  'standard': {'b': 0, 'c': 0, 's': 0, 'sh': 0, 't': 0},
  'vivid': {'b': 4, 'c': 15, 's': 35, 'sh': 50, 't': 25}, // like a TV's Vivid: punchy, crisp, a cool white
  'cinema': {'b': -2, 'c': 5, 's': 0, 'sh': 0, 't': -20}, // calm, a warm white
};
const picModes = ['standard', 'vivid', 'cinema', 'custom'];

String picLabel(String m) => switch (m) {
      'vivid' => 'Vivid',
      'cinema' => 'Cinema',
      'custom' => 'Custom',
      _ => 'Standard',
    };

String picHint(String m) => switch (m) {
      'vivid' => 'Punchy colour and contrast, crisp, a cool white — like a TV\'s Vivid mode.',
      'cinema' => 'Calm, with a warm white.',
      'custom' => 'Your own brightness, contrast, colour, sharpness and temperature.',
      _ => 'The picture as it is.',
    };

bool picPlain(Map<String, int> p) => picKnobs.every((k) => (p[k.$1] ?? 0) == 0);

/// Settings → the shader's numbers: brightness, contrast, saturation, sharpness, red/green/blue gain.
/// The same as picUniform in web/enhance.mjs.
@visibleForTesting
List<double> picUniform(Map<String, int> p) {
  final t = (p['t'] ?? 0) / 50;
  final gain = t >= 0 ? [1 - 0.10 * t, 1 - 0.02 * t, 1 + 0.08 * t] : [1 - 0.08 * t, 1.0, 1 + 0.12 * t];
  return [(p['b'] ?? 0) / 250, 1 + (p['c'] ?? 0) / 100, 1 + (p['s'] ?? 0) / 100, (p['sh'] ?? 0) / 100, ...gain];
}

/// The mpv user shader for a look (on the final picture, in the screen's colours).
@visibleForTesting
String picShader(Map<String, int> p) {
  final u = picUniform(p).map((v) => v.toStringAsFixed(5)).toList();
  return '''//!HOOK OUTPUT
//!BIND HOOKED
//!DESC Delos picture
vec4 hook() {
    vec4 o = HOOKED_texOff(vec2(0.0, 0.0));
    vec3 c = o.rgb;
    vec3 blur = (HOOKED_texOff(vec2(1.0, 0.0)).rgb + HOOKED_texOff(vec2(-1.0, 0.0)).rgb +
                 HOOKED_texOff(vec2(0.0, 1.0)).rgb + HOOKED_texOff(vec2(0.0, -1.0)).rgb) * 0.25;
    vec3 x = c + ${u[3]} * (c - blur);
    x = x * vec3(${u[4]}, ${u[5]}, ${u[6]});
    x = (x - vec3(0.5)) * ${u[1]} + vec3(0.5 + ${u[0]});
    float l = dot(x, vec3(0.2126, 0.7152, 0.0722));
    x = mix(vec3(l), x, ${u[2]});
    return vec4(clamp(x, 0.0, 1.0), o.a);
}
''';
}

/// Writes the shader for [p] (one file per look; older ones removed) and returns its path.
Future<String> _picFile(Map<String, int> p) async {
  final dir = Directory('${(await getApplicationSupportDirectory()).path}${Platform.pathSeparator}picture');
  if (!dir.existsSync()) dir.createSync(recursive: true);
  final name = 'delos-picture_${[for (final k in picKnobs) p[k.$1] ?? 0].join('_')}.glsl';
  final f = File('${dir.path}${Platform.pathSeparator}$name');
  if (!f.existsSync()) {
    for (final old in dir.listSync()) {
      if (old is File && old.path.endsWith('.glsl')) {
        try {
          old.deleteSync();
        } catch (_) {}
      }
    }
    await f.writeAsString(picShader(p), flush: true);
  }
  return f.path;
}

/// How much RTX VSR should scale a picture [videoH] tall to fill a screen [screenH] tall.
@visibleForTesting
double vsrScale(int videoH, double screenH) {
  if (videoH <= 0 || screenH <= 0) return 1;
  final s = (screenH / videoH).clamp(1.0, 4.0);
  return (s * 10).round() / 10;
}

/// Applies the enhancement settings to one player and keeps them applied (RTX VSR follows the
/// picture's size). One per player; [dispose] with it.
class Enhancer {
  Enhancer(this.player, this.settings);
  final Player player;
  final Settings? settings;
  StreamSubscription? _sub;
  int _height = 0;
  bool _vsrOn = false, _smoothOn = false;
  String? _hwdec; // as media_kit set it, to put back when RTX VSR is turned off

  String get mode {
    final m = settings?.enhance ?? 'off';
    return enhanceModes().contains(m) ? m : 'off';
  }

  bool get smooth => settings?.smoothMotion ?? false;

  String get picMode {
    final m = settings?.picture ?? 'standard';
    return picModes.contains(m) ? m : 'standard';
  }

  /// The look in effect now.
  Map<String, int> get pic {
    final m = picMode;
    if (m != 'custom') return picPresets[m]!;
    return {...picPresets['standard']!, ...?settings?.pictureCustom};
  }

  /// Start following the player; applies the settings now.
  Future<void> attach() async {
    _sub ??= player.stream.height.listen((h) {
      if (h == null || h <= 0 || h == _height) return;
      _height = h;
      if (mode == 'vsr') apply();
    });
    await apply();
  }

  Future<void> set({String? mode, bool? smooth, String? picture, Map<String, int>? custom}) async {
    if (mode != null) settings?.enhance = mode;
    if (smooth != null) settings?.smoothMotion = smooth;
    if (picture != null) settings?.picture = picture;
    if (custom != null) settings?.pictureCustom = custom;
    await apply();
  }

  Future<bool> _mpv(String k, String v) async {
    final p = player.platform;
    if (p is! NativePlayer) return false;
    try {
      await p.setProperty(k, v);
      return true;
    } catch (e) {
      debugPrint('enhance: mpv $k=$v failed: $e');
      return false;
    }
  }

  Future<void> apply() async {
    final p = player.platform;
    if (p is! NativePlayer) return;
    final m = mode;

    // Anime4K, then the picture look
    final shaders = <String>[];
    final chain = anime4kChains[m];
    if (chain != null) {
      try {
        final dir = await _shaderDir(chain);
        shaders.addAll(chain.map((n) => '$dir${Platform.pathSeparator}Anime4K_$n.glsl'));
      } catch (e) {
        debugPrint('enhance: shaders: $e');
      }
    }
    final look = pic;
    if (!picPlain(look)) {
      try {
        shaders.add(await _picFile(look));
      } catch (e) {
        debugPrint('enhance: picture: $e');
      }
    }
    final sep = Platform.isWindows ? ';' : ':'; // mpv's path-list separator
    await _mpv('glsl-shaders', shaders.join(sep));

    // RTX Video Super Resolution (d3d11vpp needs D3D11 frames: hardware decoding through d3d11va)
    if (m == 'vsr' && Platform.isWindows) {
      final screenH = ui.PlatformDispatcher.instance.views.firstOrNull?.display.size.height ?? 0;
      final s = vsrScale(_height, screenH);
      // checked every time: media_kit sets hwdec itself when the video view starts
      String cur = '';
      try {
        cur = await p.getProperty('hwdec');
      } catch (_) {}
      if (cur != 'd3d11va') {
        if (cur.isNotEmpty) _hwdec ??= cur;
        await _mpv('hwdec', 'd3d11va');
      }
      _vsrOn = true;
      // nv12: 10-bit video isn't taken otherwise
      await _mpv('vf', s > 1.05 ? '@delos-vsr:d3d11vpp=format=nv12:scale=$s:scaling-mode=nvidia' : '');
    } else if (_vsrOn) {
      _vsrOn = false;
      await _mpv('vf', '');
      await _mpv('hwdec', _hwdec ?? 'auto');
    }

    // Smooth motion
    if (smooth) {
      final hz = ui.PlatformDispatcher.instance.views.firstOrNull?.display.refreshRate ?? 0;
      if (hz >= 30) {
        // the render API can't always tell mpv the screen's rate: say it (old and new option name)
        if (!await _mpv('display-fps-override', hz.toStringAsFixed(3))) await _mpv('override-display-fps', hz.toStringAsFixed(3));
      }
      await _mpv('video-sync', 'display-resample');
      await _mpv('interpolation', 'yes');
      await _mpv('tscale', 'oversample');
      _smoothOn = true;
    } else if (_smoothOn) {
      _smoothOn = false;
      await _mpv('interpolation', 'no');
      await _mpv('video-sync', 'audio');
    }
  }

  void dispose() {
    _sub?.cancel();
    _sub = null;
  }
}

/// The "Picture" part of a player's settings sheet.
List<Widget> enhanceTiles(BuildContext context, Enhancer e, StateSetter setSheet) {
  final cur = e.mode;
  return [
    Padding(
      padding: const EdgeInsets.symmetric(horizontal: 16),
      child: Wrap(spacing: 8, runSpacing: 8, children: [
        for (final m in enhanceModes())
          ChoiceChip(
            label: Text(enhanceLabel(m)),
            selected: cur == m,
            onSelected: (_) async {
              await e.set(mode: m);
              setSheet(() {});
            },
          ),
      ]),
    ),
    Padding(
      padding: const EdgeInsets.fromLTRB(16, 6, 16, 0),
      child: Text(enhanceHint(cur), style: const TextStyle(fontSize: 12.5, color: Color(0xFF8B95A5))),
    ),
    SwitchListTile(
      title: const Text('Smooth motion'),
      subtitle: const Text("Blends frames to the screen's refresh rate: smoother pans, no judder. Not frame generation."),
      value: e.smooth,
      onChanged: (v) async {
        await e.set(smooth: v);
        setSheet(() {});
      },
    ),
    const Padding(
      padding: EdgeInsets.fromLTRB(16, 4, 16, 8),
      child: Text('Look', style: TextStyle(fontWeight: FontWeight.w600)),
    ),
    Padding(
      padding: const EdgeInsets.symmetric(horizontal: 16),
      child: Wrap(spacing: 8, runSpacing: 8, children: [
        for (final m in picModes)
          ChoiceChip(
            label: Text(picLabel(m)),
            selected: e.picMode == m,
            onSelected: (_) async {
              await e.set(picture: m);
              setSheet(() {});
            },
          ),
      ]),
    ),
    Padding(
      padding: const EdgeInsets.fromLTRB(16, 6, 16, 0),
      child: Text(picHint(e.picMode), style: const TextStyle(fontSize: 12.5, color: Color(0xFF8B95A5))),
    ),
    if (e.picMode == 'custom')
      PictureSliders(
        value: e.pic,
        onChanged: (v) => e.set(custom: v),
      ),
  ];
}

/// Sliders for the Custom look. [onChanged] fires when a slider is let go.
class PictureSliders extends StatefulWidget {
  const PictureSliders({super.key, required this.value, required this.onChanged});
  final Map<String, int> value;
  final ValueChanged<Map<String, int>> onChanged;

  @override
  State<PictureSliders> createState() => _PictureSlidersState();
}

class _PictureSlidersState extends State<PictureSliders> {
  late Map<String, int> _v = {...picPresets['standard']!, ...widget.value};

  void _done() => widget.onChanged({..._v});

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 4, 8, 0),
      child: Column(children: [
        for (final (k, name, lo, hi) in picKnobs)
          Row(children: [
            SizedBox(width: 96, child: Text(name, style: const TextStyle(fontSize: 13))),
            Expanded(
              child: Slider(
                value: (_v[k] ?? 0).clamp(lo, hi).toDouble(),
                min: lo.toDouble(),
                max: hi.toDouble(),
                divisions: hi - lo,
                onChanged: (x) => setState(() => _v[k] = x.round()),
                onChangeEnd: (_) => _done(),
              ),
            ),
            SizedBox(
              width: 40,
              child: Text((_v[k] ?? 0) > 0 ? '+${_v[k]}' : '${_v[k] ?? 0}',
                  textAlign: TextAlign.right, style: const TextStyle(fontSize: 12.5, color: Color(0xFF8B95A5))),
            ),
          ]),
        Align(
          alignment: Alignment.centerRight,
          child: TextButton(
            onPressed: () {
              setState(() => _v = {...picPresets['standard']!});
              _done();
            },
            child: const Text('Reset'),
          ),
        ),
      ]),
    );
  }
}
