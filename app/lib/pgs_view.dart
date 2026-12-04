// Draws PGS picture subtitles over the video in Flutter (see pgs.dart). The track is fetched
// from the server a few minutes at a time around the playing position — cut out of the file
// with no re-encoding — so it works the same in Direct and Transcode modes on every platform.
import 'dart:async';
import 'dart:convert';
import 'dart:math' as math;
import 'dart:typed_data';
import 'dart:ui' as ui;

import 'package:flutter/material.dart';

import 'api.dart';
import 'mkv.dart';
import 'models.dart';
import 'pgs.dart';
import 'vobsub.dart';

bool isPgs(SubInfo s) => !s.text && s.codec.toLowerCase().contains('pgs');

/// Picture subtitles the app draws itself: 'pgs', 'vobsub', or null.
String? picKind(SubInfo s) => isPgs(s) ? 'pgs' : (s.codec == 'dvd_subtitle' ? 'vobsub' : null);

typedef PicFetch = Future<List<PgsEvent>> Function(double from, double dur);

/// One picture-subtitle track (PGS or VobSub) of one file, loaded in stretches as playback moves:
/// from the server, or straight out of a Matroska file on this device.
class PgsTrack {
  PgsTrack(this.sub, this._fetch);

  /// From the server (api/pgs, api/vobsub): cut out of the file there, nothing re-encoded.
  factory PgsTrack.server(Api api, String path, int sub, String kind) => PgsTrack(sub, (from, dur) async {
        if (kind != 'vobsub') return parsePgs(await api.pgs(path, sub, from, dur));
        final j = await api.vobsub(path, sub, from, dur);
        final pal = [for (final c in (j['palette'] as List? ?? const [])) (c as num).toInt()];
        return spuEvents([
          for (final p in (j['packets'] as List? ?? const []))
            ((((p as List)[0] as num) * 1000).round(), base64Decode(p[1] as String)),
        ], pal, (j['width'] as num?)?.toInt() ?? 0, (j['height'] as num?)?.toInt() ?? 0);
      });

  /// From a Matroska file on this device, like VLC: no server involved.
  factory PgsTrack.file(String file, MkvTrack t) {
    final idx = t.codec == 'S_VOBSUB' ? parseIdx(utf8.decode(t.private ?? Uint8List(0), allowMalformed: true)) : null;
    return PgsTrack(t.number, (from, dur) async {
      final blocks = await mkvBlocks(file, {t.number}, (from * 1000).round(), ((from + dur) * 1000).round());
      if (idx != null) return spuEvents([for (final b in blocks) (b.time, b.data)], idx.palette, idx.width, idx.height);
      return parsePgs(pgsBlocksToSup(blocks));
    });
  }

  final int sub;
  final PicFetch _fetch;
  // The server cuts each stretch out of the file, reading everything in it (video too), so on a
  // high-bitrate remux a long one is slow: a minute at a time, what's on screen first.
  static const _win = 60; // seconds per request
  static const _back = 10; // each request starts this much earlier, for captions spanning the edge
  final _events = <PgsEvent>[];
  final _loaded = <int>{}, _done = <int>{};
  bool _ahead = false;
  final changed = ValueNotifier<int>(0);
  bool _disposed = false;

  /// Makes sure the captions around [t] seconds are (being) loaded.
  void need(double t) {
    if (t < 0) t = 0;
    final i = t ~/ _win;
    _load(i); // what's on screen: straight away
    if (_ahead || !_done.contains(i)) return; // then the next two, one at a time
    final j = [i + 1, i + 2].where((n) => !_loaded.contains(n)).firstOrNull;
    if (j == null) return;
    _ahead = true;
    _load(j).whenComplete(() => _ahead = false);
  }

  Future<void> _load(int i) async {
    if (_disposed || !_loaded.add(i)) return;
    try {
      final from = math.max(0, i * _win - _back).toDouble();
      final evs = await _fetch(from, (i * _win + _win - from).toDouble());
      if (_disposed) return;
      _merge(evs);
      _done.add(i);
    } catch (e) {
      debugPrint('picture subtitles #$sub @${i * _win}s: $e');
      Timer(const Duration(seconds: 15), () => _loaded.remove(i)); // try again later
    }
  }

  void _merge(List<PgsEvent> evs) {
    for (final e in evs) {
      final k = _first(e.start);
      if (k < _events.length && _events[k].start == e.start) {
        if (e.end != null && (_events[k].end == null || e.end! < _events[k].end!)) _events[k].end = e.end;
        continue;
      }
      _events.insert(k, e);
    }
    for (var k = 0; k + 1 < _events.length; k++) {
      final next = _events[k + 1].start;
      if (_events[k].end == null || _events[k].end! > next) _events[k].end = next;
    }
    changed.value++;
  }

  int _first(int ms) {
    var lo = 0, hi = _events.length;
    while (lo < hi) {
      final m = (lo + hi) >> 1;
      if (_events[m].start < ms) {
        lo = m + 1;
      } else {
        hi = m;
      }
    }
    return lo;
  }

  /// The caption showing at [ms], if any.
  PgsEvent? at(int ms) {
    final k = _first(ms + 1) - 1;
    if (k < 0) return null;
    final e = _events[k];
    return ms < (e.end ?? e.start + 10000) ? e : null;
  }

  void dispose() {
    _disposed = true;
    changed.dispose();
  }
}

/// Paints the caption of [track] at [seconds] where it belongs on the video.
class PgsOverlay extends StatefulWidget {
  const PgsOverlay({
    super.key,
    required this.track,
    required this.seconds,
    required this.videoSize,
    required this.fit,
    this.scale = 1,
    this.raise = 0,
  });
  final PgsTrack track;
  final double seconds; // playing position, delay already applied
  final Size? videoSize; // the video's pixel size (for its place on screen)
  final BoxFit fit;
  final double scale; // 1 = as authored
  final double raise; // % of the picture height to move up

  @override
  State<PgsOverlay> createState() => _PgsOverlayState();
}

class _PgsOverlayState extends State<PgsOverlay> {
  PgsEvent? _event; // what is decoded in _images
  List<ui.Image>? _images;
  PgsEvent? _decoding;

  @override
  void initState() {
    super.initState();
    widget.track.changed.addListener(_refresh);
  }

  @override
  void didUpdateWidget(PgsOverlay old) {
    super.didUpdateWidget(old);
    if (old.track != widget.track) {
      old.track.changed.removeListener(_refresh);
      widget.track.changed.addListener(_refresh);
    }
  }

  @override
  void dispose() {
    widget.track.changed.removeListener(_refresh);
    _free();
    super.dispose();
  }

  void _refresh() {
    if (mounted) setState(() {});
  }

  void _free() {
    for (final i in _images ?? const <ui.Image>[]) {
      i.dispose();
    }
    _images = null;
    _event = null;
  }

  Future<void> _decode(PgsEvent e) async {
    _decoding = e;
    final images = <ui.Image>[];
    for (final p in e.pieces) {
      final c = Completer<ui.Image>();
      ui.decodeImageFromPixels(p.rgba, p.w, p.h, ui.PixelFormat.rgba8888, c.complete);
      images.add(await c.future);
    }
    if (!mounted || _decoding != e) {
      for (final i in images) {
        i.dispose();
      }
      return;
    }
    setState(() {
      _free();
      _event = e;
      _images = images;
      _decoding = null;
    });
  }

  @override
  Widget build(BuildContext context) {
    widget.track.need(widget.seconds);
    final e = widget.track.at((widget.seconds * 1000).round());
    if (e == null) {
      if (_event != null) {
        _free();
        _decoding = null;
      }
      return const SizedBox.expand();
    }
    if (e != _event && e != _decoding) _decode(e);
    final images = _images;
    final shown = _event;
    final video = widget.videoSize;
    if (images == null || shown == null || video == null || video.isEmpty) return const SizedBox.expand();
    return IgnorePointer(
      child: CustomPaint(
        size: Size.infinite,
        painter: _PgsPainter(shown, images, video, widget.fit, widget.scale, widget.raise),
      ),
    );
  }
}

/// Where [e]'s pieces go on screen, for a picture at [pic]. The subtitle canvas spans the picture's
/// width, centred on it (a cropped 1920×800 encode with a 1920×1080 canvas puts captions in the
/// black bars, as players do). A DVD canvas is shown 16:9 (4:3 for a 4:3 film), not at its
/// 720×576 pixel shape — else every caption is ~1.4× too tall and too low.
@visibleForTesting
List<Rect> picSubRects(PgsEvent e, Rect pic, Size video, double scale, double raise) {
  final sx = pic.width / e.width;
  final ar = video.height > 0 ? video.width / video.height : 16 / 9;
  final sy = e.dvd ? pic.width / (ar > 1.5 ? 16 / 9 : 4 / 3) / e.height : sx;
  final h0 = e.height * sy;
  final fx = sx * scale, fy = sy * scale;
  final left = pic.center.dx - e.width * fx / 2;
  final bottom = pic.center.dy + h0 / 2 - raise / 100 * pic.height; // scaled about the bottom edge
  final top = bottom - e.height * fy;
  return [for (final p in e.pieces) Rect.fromLTWH(left + p.x * fx, top + p.y * fy, p.w * fx, p.h * fy)];
}

class _PgsPainter extends CustomPainter {
  _PgsPainter(this.e, this.images, this.video, this.fit, this.scale, this.raise);
  final PgsEvent e;
  final List<ui.Image> images;
  final Size video;
  final BoxFit fit;
  final double scale, raise;

  @override
  void paint(Canvas canvas, Size size) {
    if (e.width == 0 || e.height == 0) return;
    // the picture's place on screen, as the Video widget lays it out
    final fitted = applyBoxFit(fit, video, size).destination;
    final pic = Alignment.center.inscribe(fitted, Offset.zero & size);
    final rects = picSubRects(e, pic, video, scale, raise);
    // keep the caption on screen
    var dy = 0.0;
    final low = rects.map((r) => r.bottom).reduce(math.max), high = rects.map((r) => r.top).reduce(math.min);
    if (low > size.height - 4) dy = size.height - 4 - low;
    if (high + dy < 4) dy = 4 - high;
    final paint = Paint()..filterQuality = FilterQuality.medium;
    for (var i = 0; i < images.length && i < rects.length; i++) {
      final img = images[i];
      canvas.drawImageRect(img, Rect.fromLTWH(0, 0, img.width.toDouble(), img.height.toDouble()), rects[i].shift(Offset(0, dy)), paint);
    }
  }

  @override
  bool shouldRepaint(_PgsPainter o) =>
      o.e != e || o.images != images || o.video != video || o.fit != fit || o.scale != scale || o.raise != raise;
}

/// VobSub packets (time in ms, SPU) → captions on a [w]×[h] canvas.
List<PgsEvent> spuEvents(List<(int, Uint8List)> packets, List<int> palette, int w, int h) {
  final evs = <PgsEvent>[];
  for (final (at, data) in packets) {
    final s = decodeSpu(data, palette);
    if (s == null) continue;
    evs.add(PgsEvent(at + s.start, w > 0 ? w : s.x + s.w, h > 0 ? h : s.y + s.h, [PgsPiece.decoded(s.x, s.y, s.w, s.h, s.rgba)], dvd: true)
      ..end = s.stop == null ? null : at + s.stop!);
  }
  evs.sort((a, b) => a.start.compareTo(b.start));
  return evs;
}

/// Matroska keeps PGS segments without their "PG" + time headers: put them back for parsePgs.
Uint8List pgsBlocksToSup(List<MkvBlock> blocks) {
  final out = BytesBuilder(copy: false);
  for (final b in blocks) {
    final pts = b.time * 90;
    final d = b.data;
    for (var p = 0; p + 3 <= d.length;) {
      final size = d[p + 1] << 8 | d[p + 2];
      if (p + 3 + size > d.length) break;
      out.add([0x50, 0x47, pts >> 24 & 255, pts >> 16 & 255, pts >> 8 & 255, pts & 255, 0, 0, 0, 0]);
      out.add(Uint8List.sublistView(d, p, p + 3 + size));
      p += 3 + size;
    }
  }
  return out.toBytes();
}

/// A VobSub track's .idx header (Matroska CodecPrivate): frame size and 16-colour palette.
({int width, int height, List<int> palette}) parseIdx(String idx) {
  var w = 0, h = 0;
  final m = RegExp(r'size:\s*(\d+)x(\d+)').firstMatch(idx);
  if (m != null) {
    w = int.parse(m[1]!);
    h = int.parse(m[2]!);
  }
  final pal = <int>[];
  final p = RegExp(r'palette:\s*([0-9a-fA-F, ]+)').firstMatch(idx);
  if (p != null) {
    for (final c in p[1]!.split(',')) {
      final v = int.tryParse(c.trim(), radix: 16);
      if (v != null) pal.add(v);
    }
  }
  while (pal.length < 16) {
    final g = pal.length * 17;
    pal.add(g << 16 | g << 8 | g);
  }
  return (width: w, height: h, palette: pal);
}
