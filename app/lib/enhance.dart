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

  /// Start following the player; applies the settings now.
  Future<void> attach() async {
    _sub ??= player.stream.height.listen((h) {
      if (h == null || h <= 0 || h == _height) return;
      _height = h;
      if (mode == 'vsr') apply();
    });
    await apply();
  }

  Future<void> set({String? mode, bool? smooth}) async {
    if (mode != null) settings?.enhance = mode;
    if (smooth != null) settings?.smoothMotion = smooth;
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

    // Anime4K
    final chain = anime4kChains[m];
    if (chain != null) {
      try {
        final dir = await _shaderDir(chain);
        final sep = Platform.isWindows ? ';' : ':'; // mpv's path-list separator
        await _mpv('glsl-shaders', chain.map((n) => '$dir${Platform.pathSeparator}Anime4K_$n.glsl').join(sep));
      } catch (e) {
        debugPrint('enhance: shaders: $e');
      }
    } else {
      await _mpv('glsl-shaders', '');
    }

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
  ];
}
