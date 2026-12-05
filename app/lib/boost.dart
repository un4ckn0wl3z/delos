import 'dart:async';
import 'dart:math' as math;

import 'package:flutter/foundation.dart';
import 'package:media_kit/media_kit.dart';

/// Volume boost for films mixed too quietly: ×1.5 … ×3, through mpv's audio filters with a
/// limiter so loud scenes don't distort. Remembered per film (the server keeps it with the
/// film's progress, so the web and other devices get it too).
const boostSteps = [1.0, 1.5, 2.0, 2.5, 3.0];

String boostLabel(double g) => g > 1 ? '×${g == g.roundToDouble() ? g.toInt() : g}' : 'Off';

double boostNext(double g) => boostSteps[(boostSteps.indexOf(g) + 1) % boostSteps.length];

double boostOf(Object? v) {
  final g = v is num ? v.toDouble() : 1.0;
  return boostSteps.contains(g) ? g : 1.0;
}

Future<void> _set(NativePlayer p, String k, String v) async {
  try {
    await p.setProperty(k, v);
  } catch (e) {
    debugPrint('mpv $k=$v: $e');
  }
}

Future<String> _get(NativePlayer p, String k) async {
  try {
    return await p.getProperty(k);
  } catch (_) {
    return '';
  }
}

/// Before opening a file: no filters, so a filter is only ever tried against a running sound chain.
Future<void> clearBoost(Player player) async {
  final p = player.platform;
  if (p is! NativePlayer) return;
  if ((await _get(p, 'af')).isNotEmpty) await _set(p, 'af', '');
}

/// mpv's complaint when a filter it was given can't start (it keeps the old one and plays on).
/// While a boost is being tried that is expected, so players don't show it as a playback error.
bool isBoostProbeError(String e) => e.toLowerCase().contains('audio filter');

// which of the filter chains below this device's libmpv can run (found once, then reused, so the
// failing ones aren't tried — and their errors not raised — on every film)
int? _working;

String _chain(int i, String g) => [
      'lavfi=[volume=$g,alimiter=limit=0.95:level=0]', // a limiter, no auto-levelling (ffmpeg ≥ 4.4)
      'lavfi=[volume=$g,alimiter=limit=0.95]', // older ffmpeg: no level option (and no auto-levelling)
      'lavfi=[volume=$g]', // no alimiter in this build: plain gain
    ][i];

/// Sets the boost once the file's sound is playing. Tries the filter with a limiter first, then
/// without one (a libmpv whose ffmpeg lacks it), then mpv's own volume-gain. Returns false when
/// nothing took.
Future<bool> applyBoost(Player player, double gain) async {
  final p = player.platform;
  if (p is! NativePlayer) return false;
  if (gain <= 1.01) {
    await clearBoost(player);
    await _set(p, 'volume-gain', '0');
    return true;
  }
  // mpv refuses (and keeps the old list) a filter that fails on a running chain — wait for one
  for (var i = 0; i < 40 && (await _get(p, 'audio-out-params')).isEmpty; i++) {
    await Future<void>.delayed(const Duration(milliseconds: 250));
  }
  final g = gain.toStringAsFixed(2);
  for (final i in [if (_working != null) _working!, for (var j = 0; j < 3; j++) if (j != _working) j]) {
    await _set(p, 'af', _chain(i, g));
    if ((await _get(p, 'af')).contains('volume=$g')) {
      _working = i;
      await _set(p, 'volume-gain', '0');
      return true;
    }
  }
  await _set(p, 'af', '');
  final db = (20 * math.log(gain) / math.ln10).toStringAsFixed(1);
  await _set(p, 'volume-gain', db); // mpv 0.37+; no limiter
  return (await _get(p, 'volume-gain')).startsWith(db.split('.').first);
}
