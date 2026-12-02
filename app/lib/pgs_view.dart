// Draws PGS picture subtitles over the video in Flutter (see pgs.dart). The track is fetched
// from the server a few minutes at a time around the playing position — cut out of the file
// with no re-encoding — so it works the same in Direct and Transcode modes on every platform.
import 'dart:async';
import 'dart:convert';
import 'dart:math' as math;
import 'dart:ui' as ui;

import 'package:flutter/material.dart';

import 'api.dart';
import 'models.dart';
import 'pgs.dart';
import 'vobsub.dart';

bool isPgs(SubInfo s) => !s.text && s.codec.toLowerCase().contains('pgs');

/// Picture subtitles the app draws itself: 'pgs', 'vobsub', or null.
String? picKind(SubInfo s) => isPgs(s) ? 'pgs' : (s.codec == 'dvd_subtitle' ? 'vobsub' : null);

/// One PGS track of one file, loaded in stretches as playback moves.
class PgsTrack {
  PgsTrack(this.api, this.path, this.sub, [this.kind = 'pgs']);
  final Api api;
  final String path;
  final int sub;
  final String kind; // 'pgs' or 'vobsub'
  static const _win = 300; // seconds per request
  static const _back = 20; // each request starts this much earlier, for captions spanning the edge
  final _events = <PgsEvent>[];
  final _loaded = <int>{};
  final changed = ValueNotifier<int>(0);
  bool _disposed = false;

  /// Makes sure the captions around [t] seconds are (being) loaded.
  void need(double t) {
    if (t < 0) t = 0;
    final i = t ~/ _win;
    _load(i);
    if (t - i * _win > _win - 90) _load(i + 1); // the next stretch before it's needed
  }

  Future<void> _load(int i) async {
    if (_disposed || !_loaded.add(i)) return;
    try {
      final from = math.max(0, i * _win - _back).toDouble();
      final dur = (i * _win + _win - from).toDouble();
      final List<PgsEvent> evs;
      if (kind == 'vobsub') {
        final j = await api.vobsub(path, sub, from, dur);
        final pal = [for (final c in (j['palette'] as List? ?? const [])) (c as num).toInt()];
        final w = (j['width'] as num?)?.toInt() ?? 0, h = (j['height'] as num?)?.toInt() ?? 0;
        evs = [];
        for (final p in (j['packets'] as List? ?? const [])) {
          final at = ((p as List)[0] as num) * 1000;
          final s = decodeSpu(base64Decode(p[1] as String), pal);
          if (s == null) continue;
          evs.add(PgsEvent(at.round() + s.start, w > 0 ? w : s.w, h > 0 ? h : s.h, [PgsPiece.decoded(s.x, s.y, s.w, s.h, s.rgba)])
            ..end = s.stop == null ? null : at.round() + s.stop!);
        }
        evs.sort((a, b) => a.start.compareTo(b.start));
      } else {
        evs = parsePgs(await api.pgs(path, sub, from, dur));
      }
      if (_disposed) return;
      _merge(evs);
    } catch (e) {
      debugPrint('pgs $path #$sub @${i * _win}s: $e');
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
    // the subtitle canvas spans the picture's width, centred on it (a cropped 1920×800
    // encode with a 1920×1080 canvas puts captions in the black bars, as players do)
    final s0 = pic.width / e.width;
    final h0 = e.height * s0;
    final f = s0 * scale;
    final left = pic.center.dx - e.width * f / 2;
    final bottom = pic.center.dy + h0 / 2 - raise / 100 * pic.height; // scaled about the bottom edge
    final top = bottom - e.height * f;
    final rects = [
      for (final p in e.pieces) Rect.fromLTWH(left + p.x * f, top + p.y * f, p.w * f, p.h * f),
    ];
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
