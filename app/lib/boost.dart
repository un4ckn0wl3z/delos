import 'dart:async';
import 'dart:io' show Platform;
import 'dart:math' as math;

import 'package:flutter/foundation.dart';
import 'package:media_kit/media_kit.dart';

/// Volume boost for films mixed too quietly: ×1.5 … ×5, through mpv's audio filters with a
/// limiter so loud scenes don't distort. Remembered per film (the server keeps it with the
/// film's progress, so the web and other devices get it too).
const boostSteps = [1.0, 1.5, 2.0, 2.5, 3.0, 4.0, 5.0];

String boostLabel(double g) => g > 1 ? '×${g == g.roundToDouble() ? g.toInt() : g}' : 'Off';

double boostNext(double g) => boostSteps[(boostSteps.indexOf(g) + 1) % boostSteps.length];

double boostOf(Object? v) {
  final g = v is num ? v.toDouble() : 1.0;
  return boostSteps.contains(g) ? g : 1.0;
}

Future<void> _set(NativePlayer p, String k, String v) async {
  if (p.disposed) return;
  try {
    await p.setProperty(k, v);
  } catch (e) {
    debugPrint('mpv $k=$v: $e');
  }
}

Future<String> _get(NativePlayer p, String k) async {
  if (p.disposed) return '';
  try {
    return await p.getProperty(k);
  } catch (_) {
    return '';
  }
}

/// media_kit's libmpv for Android, iOS and macOS is mpv 0.36 (no volume-gain) on an ffmpeg built
/// with just two filters (overlay, equalizer — no volume, no alimiter): any `af` fails there, and
/// a failed one leaves mpv's sound chain broken (the app could crash on leaving the player). So
/// those only ever use mpv's own software volume, above 100 %. Windows and Linux have a full ffmpeg.
final _noFilters = Platform.isAndroid || Platform.isIOS || Platform.isMacOS;

// players whose boost is mpv's volume above 100 (set back to 100 when the boost goes off)
final _soft = Expando<bool>('softBoost');

/// Before opening a file: no filters, so a filter is only ever tried against a running sound chain.
Future<void> clearBoost(Player player) async {
  final p = player.platform;
  if (p is! NativePlayer || _noFilters) return;
  if ((await _get(p, 'af')).isNotEmpty) await _set(p, 'af', '');
}

/// mpv's software volume past 100 %: needs no filter, so it works with every libmpv (no limiter).
/// mpv's volume is cubic (gain = (volume / 100)³), so ×2 is volume 126, ×3 is 144, ×5 is 171.
Future<bool> _softBoost(Player player, NativePlayer p, double gain) async {
  final v = 100 * math.pow(gain, 1 / 3);
  await _set(p, 'volume-max', '${math.max(130, v.ceil() + 1)}');
  await _set(p, 'volume', v.toStringAsFixed(2));
  _soft[player] = true;
  return ((double.tryParse(await _get(p, 'volume')) ?? 0) - v).abs() < 0.5;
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
    if (!_noFilters) await _set(p, 'volume-gain', '0');
    if (_soft[player] == true) {
      _soft[player] = null;
      if ((double.tryParse(await _get(p, 'volume')) ?? 100) > 100) await _set(p, 'volume', '100');
    }
    return true;
  }
  if (_noFilters) return _softBoost(player, p, gain);
  if (_soft[player] == true) {
    _soft[player] = null;
    await _set(p, 'volume', '100');
  }
  // mpv refuses (and keeps the old list) a filter that fails on a running chain — wait for one
  for (var i = 0; i < 40 && !p.disposed && (await _get(p, 'audio-out-params')).isEmpty; i++) {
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
  if ((await _get(p, 'volume-gain')).startsWith(db.split('.').first)) return true;
  await _set(p, 'volume-gain', '0');
  return _softBoost(player, p, gain); // an older mpv: its own volume past 100 %
}
