// Draws ASS/SSA subtitles as they were made (see ass.dart), the same way as the web player:
// a stage the size of the script's PlayRes, stretched over the picture; ordinary lines stack
// by alignment and margins (newer lines further from the edge, as libass does), lines with
// \pos or \move sit at their point. The user's size and position apply to ordinary lines only,
// so signs stay where they belong.
import 'dart:convert';
import 'dart:math' as math;
import 'dart:typed_data';

import 'package:flutter/material.dart';

import 'api.dart';
import 'ass.dart';
import 'mkv.dart';
import 'models.dart';

bool isAss(SubInfo s) => s.codec == 'ass' || s.codec == 'ssa';

/// An ASS track: the whole script from the server, or a file's header plus its events read a
/// stretch at a time.
class AssTrack {
  /// From the server, in one go.
  AssTrack.server(Api api, String path, this.sub) {
    api.ass(path, sub).then((txt) {
      if (_disposed) return;
      script = parseAss(txt);
      changed.value++;
    }).catchError((Object e) {
      debugPrint('ass $path #$sub: $e');
    });
  }

  /// From a Matroska file on this device.
  AssTrack.file(this._file, MkvTrack t) : sub = t.number {
    _track = t;
    script = parseAss(utf8.decode(t.private ?? Uint8List(0), allowMalformed: true));
  }

  final int sub;
  AssScript? script;
  final changed = ValueNotifier<int>(0);
  String? _file;
  MkvTrack? _track;
  final _loaded = <int>{};
  final _ids = <int>{};
  bool _disposed = false;
  static const _win = 300;

  /// Makes sure the events around [t] seconds are (being) read (files only).
  void need(double t) {
    if (_file == null) return;
    if (t < 0) t = 0;
    final i = t ~/ _win;
    _load(i);
    if (t - i * _win > _win - 90) _load(i + 1);
  }

  Future<void> _load(int i) async {
    if (_disposed || !_loaded.add(i)) return;
    try {
      final from = math.max(0, i * _win - 60) * 1000; // ASS lines can be long: start a minute early
      final blocks = await mkvBlocks(_file!, {_track!.number}, from, (i + 1) * _win * 1000);
      final s = script;
      if (_disposed || s == null) return;
      for (final b in blocks) {
        final text = utf8.decode(b.data, allowMalformed: true);
        final order = int.tryParse(text.split(',').first.trim()) ?? b.time;
        if (!_ids.add(order)) continue;
        final e = assBlockEvent(text, b.time, b.time + (b.duration ?? 5000), order);
        if (e != null) s.addEvent(e);
      }
      s.sort();
      changed.value++;
    } catch (e) {
      debugPrint('ass ${_file!} @${i * _win}s: $e');
      _loaded.remove(i);
    }
  }

  void dispose() {
    _disposed = true;
    changed.dispose();
  }
}

class AssOverlay extends StatelessWidget {
  const AssOverlay({
    super.key,
    required this.track,
    required this.seconds,
    required this.videoSize,
    required this.fit,
    this.scale = 1,
    this.raise = 0,
  });
  final AssTrack track;
  final double seconds; // playing position, delay already applied
  final Size? videoSize;
  final BoxFit fit;
  final double scale; // the user's size, 1 = as authored
  final double raise; // the user's position: % of the picture height up

  @override
  Widget build(BuildContext context) {
    track.need(seconds);
    return ValueListenableBuilder<int>(
      valueListenable: track.changed,
      builder: (context, _, __) {
        final sc = track.script;
        if (sc == null) return const SizedBox.expand();
        final ms = (seconds * 1000).round();
        final act = sc.at(ms);
        if (act.isEmpty) return const SizedBox.expand();
        return IgnorePointer(child: LayoutBuilder(builder: (context, box) => _stage(sc, act, ms, box.biggest)));
      },
    );
  }

  Widget _stage(AssScript sc, List<AssEvent> act, int ms, Size size) {
    final v = videoSize;
    final vs = v == null || v.isEmpty ? Size(sc.resX, sc.resY) : v;
    final fitted = applyBoxFit(fit, vs, size).destination;
    final pic = Alignment.center.inscribe(fitted, Offset.zero & size);
    final lift = raise / 100 * sc.resY;
    final groups = <String, List<(AssEvent, Widget)>>{};
    final groupAt = <String, (int an, double ml, double mr, double mv)>{};
    final placed = <(int, Widget)>[];
    for (final e in act) {
      final l = sc.line(e);
      if (l.runs.isEmpty) continue;
      final base = sc.styleOf(e);
      final ml = e.ml != 0 ? e.ml : base.ml, mr = e.mr != 0 ? e.mr : base.mr, mv = e.mv != 0 ? e.mv : base.mv;
      final free = l.pos == null && l.move == null;
      final h = (l.an - 1) % 3;
      var w = _line(l, free ? scale : 1, math.max(10, sc.resX - ml - mr), h);
      final o = _opacity(l, e, ms);
      if (o < 1) w = Opacity(opacity: o.clamp(0, 1), child: w);
      if (free) {
        final k = '${l.an}|$ml|$mr|$mv';
        (groups[k] ??= []).add((e, w));
        groupAt[k] = (l.an, ml, mr, mv);
      } else {
        var x = 0.0, y = 0.0;
        if (l.move != null && l.move!.length >= 4) {
          final m = l.move!;
          final d = ms - e.start, len = e.end - e.start;
          final t1 = m.length >= 6 && m[5] > m[4] ? m[4] : 0.0, t2 = m.length >= 6 && m[5] > m[4] ? m[5] : len.toDouble();
          final p = t2 > t1 ? ((d - t1) / (t2 - t1)).clamp(0.0, 1.0) : 1.0;
          x = m[0] + (m[2] - m[0]) * p;
          y = m[1] + (m[3] - m[1]) * p;
        } else {
          x = l.pos![0];
          y = l.pos![1];
        }
        final dy = l.an >= 7 ? 0.0 : (l.an >= 4 ? -.5 : -1.0);
        Widget at = FractionalTranslation(translation: Offset([0.0, -.5, -1.0][h], dy), child: w);
        if (l.frz != 0) at = Transform.rotate(angle: -l.frz * math.pi / 180, alignment: Alignment.topLeft, child: at);
        placed.add((e.layer, Positioned(left: x, top: y, child: at)));
      }
    }
    final children = <(int, Widget)>[];
    for (final k in groups.keys) {
      final (an, ml, mr, mv) = groupAt[k]!;
      final items = groups[k]!..sort((a, b) => a.$1.start != b.$1.start ? a.$1.start.compareTo(b.$1.start) : a.$1.id.compareTo(b.$1.id));
      final h = (an - 1) % 3;
      final col = Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: [CrossAxisAlignment.start, CrossAxisAlignment.center, CrossAxisAlignment.end][h],
        verticalDirection: an <= 3 ? VerticalDirection.up : VerticalDirection.down, // older lines nearest the edge
        children: [for (final i in items) i.$2],
      );
      final layer = items.map((i) => i.$1.layer).reduce(math.min);
      if (an <= 3) {
        children.add((layer, Positioned(left: ml, right: mr, bottom: mv + lift, child: col)));
      } else if (an >= 7) {
        children.add((layer, Positioned(left: ml, right: mr, top: mv, child: col)));
      } else {
        children.add((layer, Positioned(left: ml, right: mr, top: 0, bottom: 0, child: Center(child: col))));
      }
    }
    children.addAll(placed);
    children.sort((a, b) => a.$1.compareTo(b.$1));
    return Stack(children: [
      Positioned(
        left: pic.left,
        top: pic.top,
        child: Transform(
          transform: Matrix4.diagonal3Values(pic.width / sc.resX, pic.height / sc.resY, 1),
          child: SizedBox(
            width: sc.resX,
            height: sc.resY,
            child: Stack(clipBehavior: Clip.none, children: [for (final c in children) c.$2]),
          ),
        ),
      ),
    ]);
  }

  double _opacity(AssLine l, AssEvent e, int ms) {
    final f = l.fad;
    if (f == null) return 1;
    final d = (ms - e.start).toDouble(), len = (e.end - e.start).toDouble();
    if (f.length == 2) {
      var o = 1.0;
      if (f[0] > 0 && d < f[0]) o = d / f[0];
      if (f[1] > 0 && d > len - f[1]) o = math.min(o, (len - d) / f[1]);
      return o;
    }
    double lerp(double a, double b, double p) => a + (b - a) * p.clamp(0, 1);
    final al = d < f[3]
        ? f[0]
        : d < f[4]
            ? lerp(f[0], f[1], (d - f[3]) / math.max(1, f[4] - f[3]))
            : d < f[5]
                ? f[1]
                : d < f[6]
                    ? lerp(f[1], f[2], (d - f[5]) / math.max(1, f[6] - f[5]))
                    : f[2];
    return 1 - al / 255;
  }

  Widget _line(AssLine l, double k, double wrapW, int h) {
    TextSpan spans(bool stroke) => TextSpan(children: [
          for (final r in l.runs)
            TextSpan(
              text: r.text,
              style: _style(r.style, k, stroke),
            ),
        ]);
    final hasStroke = l.runs.any((r) => r.style.borderStyle != 3 && r.style.bord > 0);
    final align = [TextAlign.left, TextAlign.center, TextAlign.right][h];
    Widget text(bool stroke) => Text.rich(spans(stroke), textAlign: align, textScaler: TextScaler.noScaling, softWrap: true);
    Widget w = ConstrainedBox(
      constraints: BoxConstraints(maxWidth: wrapW),
      child: hasStroke ? Stack(children: [text(true), text(false)]) : text(false),
    );
    final r0 = l.runs.first.style;
    if (r0.sx != 100 || r0.sy != 100) {
      w = Transform(
        alignment: Alignment.center,
        transform: Matrix4.diagonal3Values(r0.sx / 100, r0.sy / 100, 1),
        child: w,
      );
    }
    return w;
  }

  TextStyle _style(AssStyle st, double k, bool stroke) {
    final bord = st.bord * k, shad = st.shad * k;
    final weight = st.bold == 1 || st.bold == -1
        ? FontWeight.w700
        : st.bold > 1
            ? FontWeight.values[((st.bold / 100).round() - 1).clamp(0, 8)]
            : FontWeight.w400;
    final shadows = shad > 0 ? [Shadow(offset: Offset(shad, shad), color: st.c4)] : null;
    final deco = [if (st.under) TextDecoration.underline, if (st.strike) TextDecoration.lineThrough];
    final base = TextStyle(
      fontFamily: st.font,
      fontSize: st.size * k,
      height: 1.2,
      fontWeight: weight,
      fontStyle: st.italic ? FontStyle.italic : FontStyle.normal,
      letterSpacing: st.sp == 0 ? null : st.sp * k,
      decoration: deco.isEmpty ? TextDecoration.none : TextDecoration.combine(deco),
    );
    if (stroke) {
      // the outline layer, under the fill (and carrying the shadow, as libass draws it)
      return base.copyWith(
        foreground: Paint()
          ..style = PaintingStyle.stroke
          ..strokeWidth = bord * 2
          ..strokeJoin = StrokeJoin.round
          ..color = st.borderStyle == 3 || bord <= 0 ? Colors.transparent : st.c3,
        shadows: shadows,
      );
    }
    return base.copyWith(
      color: st.c1,
      shadows: st.bord > 0 && st.borderStyle != 3 ? null : shadows,
      background: st.borderStyle == 3 ? (Paint()..color = st.c3) : null,
    );
  }
}
