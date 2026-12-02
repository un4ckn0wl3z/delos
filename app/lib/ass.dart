// ASS/SSA subtitles: the script and its events, with the override tags the app draws
// (ass_view.dart). The same rules as the web player (app.js, assParse/assEvent): styles,
// colours, outline, shadow, \pos, \move, \an/\a, \fad/\fade, \frz, \org, \fscx/\fscy, \b \i \u
// \s, \fn \fs \fsp, \bord \shad, \c \1c \3c \4c, \alpha \1a…\4a, \r. Drawings (\p) are left out.
import 'dart:ui' show Color;

class AssStyle {
  AssStyle({
    this.font = 'Arial',
    this.size = 20,
    this.c1 = const Color(0xFFFFFFFF),
    this.c2 = const Color(0xFFFF0000),
    this.c3 = const Color(0xFF000000),
    this.c4 = const Color(0x80000000),
    this.bold = 0,
    this.italic = false,
    this.under = false,
    this.strike = false,
    this.sx = 100,
    this.sy = 100,
    this.sp = 0,
    this.angle = 0,
    this.borderStyle = 1,
    this.bord = 2,
    this.shad = 0,
    this.an = 2,
    this.ml = 10,
    this.mr = 10,
    this.mv = 10,
  });
  String font;
  double size;
  Color c1, c2, c3, c4;
  double bold; // 0 / 1 / -1, or a weight (100–900)
  bool italic, under, strike;
  double sx, sy, sp, angle;
  int borderStyle;
  double bord, shad;
  int an;
  double ml, mr, mv;

  AssStyle copy() => AssStyle(
      font: font, size: size, c1: c1, c2: c2, c3: c3, c4: c4, bold: bold, italic: italic, under: under, strike: strike,
      sx: sx, sy: sy, sp: sp, angle: angle, borderStyle: borderStyle, bord: bord, shad: shad, an: an, ml: ml, mr: mr, mv: mv);
}

class AssRun {
  AssRun(this.text, this.style);
  final String text;
  final AssStyle style;
}

/// One event, ready to place: its runs and the line's placement.
class AssLine {
  int an = 2;
  List<double>? pos, move, fad, org;
  double frz = 0;
  final runs = <AssRun>[];
}

class AssEvent {
  AssEvent(this.id, this.start, this.end, this.layer, this.style, this.ml, this.mr, this.mv, this.text);
  final int id;
  final int start, end; // ms
  final int layer;
  final String style;
  final double ml, mr, mv;
  final String text;
  AssLine? _line;
}

class AssScript {
  double resX = 0, resY = 0;
  int wrap = 0;
  final styles = <String, AssStyle>{};
  final events = <AssEvent>[];

  AssStyle get defaultStyle => styles['Default'] ?? styles.values.firstOrNull ?? AssStyle();
  AssStyle styleOf(AssEvent e) => styles[e.style] ?? defaultStyle;

  /// Adds Dialogue lines ("Dialogue: …" or Matroska's "ReadOrder,Layer,Style,…" block form).
  void addEvent(AssEvent e) => events.add(e);

  void sort() => events.sort((a, b) => a.start != b.start ? a.start.compareTo(b.start) : a.id.compareTo(b.id));

  /// Events showing at [ms].
  List<AssEvent> at(int ms) => [for (final e in events) if (e.start <= ms && ms < e.end) e];

  /// The placement and runs of [e] (worked out once).
  AssLine line(AssEvent e) => e._line ??= _parseLine(this, e);
}

double _num(String? v, [double d = 0]) => double.tryParse((v ?? '').trim()) ?? d;

int assTime(String s) {
  final m = RegExp(r'(\d+):(\d+):(\d+)(?:[.:](\d+))?').firstMatch(s);
  if (m == null) return 0;
  final frac = double.parse('0.${m[4] ?? '0'}');
  return ((int.parse(m[1]!) * 60 + int.parse(m[2]!)) * 60 + int.parse(m[3]!)) * 1000 + (frac * 1000).round();
}

/// "&HAABBGGRR" (alpha 00 = opaque) → Color.
Color assColor(String v) {
  v = v.trim();
  int? n;
  if (RegExp(r'^&?h', caseSensitive: false).hasMatch(v)) {
    n = int.tryParse(v.replaceFirst(RegExp(r'^&?h', caseSensitive: false), '').replaceAll('&', ''), radix: 16);
  } else {
    n = int.tryParse(v);
  }
  n ??= 0xffffff;
  final r = n & 255, g = (n >> 8) & 255, b = (n >> 16) & 255, a = 255 - ((n >> 24) & 255);
  return Color.fromARGB(a, r, g, b);
}

int assLegacyAlign(int a) {
  final v = (a & 3) + ((a & 8) != 0 ? 3 : ((a & 4) != 0 ? 6 : 0));
  return v == 0 ? 2 : v;
}

/// Parses a whole script, or just its header (Matroska keeps the events in blocks).
AssScript parseAss(String txt) {
  final s = AssScript();
  var sec = '';
  List<String>? fmt;
  var v4 = false;
  for (final raw in txt.replaceFirst('\ufeff', '').split(RegExp(r'\r?\n'))) {
    final line = raw.trim();
    if (line.isEmpty || line.startsWith(';')) continue;
    if (line.startsWith('[')) {
      sec = line.toLowerCase();
      fmt = null;
      v4 = sec == '[v4 styles]';
      continue;
    }
    final i = line.indexOf(':');
    if (i < 0) continue;
    final key = line.substring(0, i).trim().toLowerCase(), val = line.substring(i + 1).trim();
    if (sec == '[script info]') {
      if (key == 'playresx') s.resX = _num(val);
      if (key == 'playresy') s.resY = _num(val);
      if (key == 'wrapstyle') s.wrap = _num(val).toInt();
    } else if (key == 'format') {
      fmt = val.split(',').map((f) => f.trim().toLowerCase()).toList();
    } else if (key == 'style' && fmt != null) {
      final f = val.split(',');
      String g(String n, String d) {
        final k = fmt!.indexOf(n);
        return k >= 0 && k < f.length ? f[k].trim() : d;
      }

      var an = _num(g('alignment', '2'), 2).toInt();
      if (v4) an = assLegacyAlign(an);
      s.styles[g('name', 'Default')] = AssStyle(
        font: g('fontname', 'Arial'),
        size: _num(g('fontsize', '20'), 20),
        c1: assColor(g('primarycolour', '&H00FFFFFF')),
        c2: assColor(g('secondarycolour', '&H000000FF')),
        c3: assColor(g('outlinecolour', g('tertiarycolour', '&H00000000'))),
        c4: assColor(g('backcolour', '&H80000000')),
        bold: _num(g('bold', '0')),
        italic: _num(g('italic', '0')) != 0,
        under: _num(g('underline', '0')) != 0,
        strike: _num(g('strikeout', '0')) != 0,
        sx: _num(g('scalex', '100'), 100),
        sy: _num(g('scaley', '100'), 100),
        sp: _num(g('spacing', '0')),
        angle: _num(g('angle', '0')),
        borderStyle: _num(g('borderstyle', '1'), 1).toInt(),
        bord: _num(g('outline', '2'), 2),
        shad: _num(g('shadow', '0')),
        an: an,
        ml: _num(g('marginl', '10'), 10),
        mr: _num(g('marginr', '10'), 10),
        mv: _num(g('marginv', '10'), 10),
      );
    } else if (key == 'dialogue' && fmt != null) {
      final e = _dialogue(fmt, val, s.events.length);
      if (e != null) s.events.add(e);
    }
  }
  if (s.resX == 0 && s.resY == 0) {
    s.resX = 384;
    s.resY = 288;
  } else if (s.resY == 0) {
    s.resY = s.resX == 1280 ? 1024 : (s.resX * 3 / 4).roundToDouble();
  } else if (s.resX == 0) {
    s.resX = s.resY == 1024 ? 1280 : (s.resY * 4 / 3).roundToDouble();
  }
  s.sort();
  return s;
}

AssEvent? _dialogue(List<String> fmt, String val, int id, {int? start, int? end}) {
  final n = fmt.length;
  final f = val.split(',');
  if (f.length < n) return null;
  final head = f.sublist(0, n - 1), text = f.sublist(n - 1).join(',');
  String g(String name, String d) {
    final k = fmt.indexOf(name);
    return k >= 0 && k < n - 1 ? head[k].trim() : d;
  }

  return AssEvent(id, start ?? assTime(g('start', '0')), end ?? assTime(g('end', '0')), _num(g('layer', '0')).toInt(),
      g('style', 'Default').replaceFirst(RegExp(r'^\*'), ''), _num(g('marginl', '0')), _num(g('marginr', '0')), _num(g('marginv', '0')), text);
}

const _mkvFormat = ['readorder', 'layer', 'style', 'name', 'marginl', 'marginr', 'marginv', 'effect', 'text'];

/// An event as Matroska stores it in a block: "ReadOrder,Layer,Style,Name,MarginL,MarginR,MarginV,Effect,Text",
/// timed by the block.
AssEvent? assBlockEvent(String block, int start, int end, int id) => _dialogue(_mkvFormat, block, id, start: start, end: end);

AssLine _parseLine(AssScript s, AssEvent e) {
  final base = s.styleOf(e);
  final l = AssLine()
    ..an = base.an
    ..frz = base.angle;
  var st = base.copy();
  var anSet = false, drawing = false;
  final tagRe = RegExp(r'\\(\d?[a-zA-Z]+)(\([^)]*\)|[^\\]*)');
  for (final part in e.text.split(RegExp(r'(?=\{)|(?<=\})'))) {
    if (part.isEmpty) continue;
    if (part.startsWith('{') && part.endsWith('}')) {
      for (final m in tagRe.allMatches(part)) {
        final tag = m[1]!.toLowerCase(), arg = m[2]!.trim().replaceAll('}', '');
        final args = arg.startsWith('(') ? arg.substring(1, arg.length - (arg.endsWith(')') ? 1 : 0)).split(',').map((x) => x.trim()).toList() : [arg];
        final n = double.tryParse(args[0]);
        List<double> nums() => [for (final a in args) double.tryParse(a) ?? 0];
        switch (tag) {
          case 'pos' when args.length >= 2 && l.pos == null:
            l.pos = nums().sublist(0, 2);
          case 'move' when args.length >= 4 && l.move == null:
            l.move = nums();
          case 'an' when n != null && !anSet:
            l.an = n.toInt();
            anSet = true;
          case 'a' when n != null && !anSet:
            l.an = assLegacyAlign(n.toInt());
            anSet = true;
          case 'fad' when args.length >= 2:
            l.fad = nums().sublist(0, 2);
          case 'fade' when args.length >= 7:
            l.fad = nums().sublist(0, 7);
          case 'frz' || 'fr' when n != null:
            l.frz = n;
          case 'org' when args.length >= 2:
            l.org = nums().sublist(0, 2);
          case 'p':
            drawing = n != null && n > 0;
          case 'r':
            st = (s.styles[arg] ?? base).copy();
          case 'b':
            st.bold = n ?? 0;
          case 'i':
            st.italic = n == 1;
          case 'u':
            st.under = n == 1;
          case 's':
            st.strike = n == 1;
          case 'fn':
            st.font = arg.isEmpty ? base.font : arg;
          case 'fs' when n != null:
            st.size = RegExp(r'^[+-]').hasMatch(arg) ? st.size * (1 + n / 10) : n;
          case 'fscx' when n != null:
            st.sx = n;
          case 'fscy' when n != null:
            st.sy = n;
          case 'fsp' when n != null:
            st.sp = n;
          case 'bord' || 'xbord' || 'ybord' when n != null:
            st.bord = n;
          case 'shad' || 'xshad' || 'yshad' when n != null:
            st.shad = n;
          case 'c' || '1c' when arg.isNotEmpty:
            st.c1 = assColor(arg).withAlpha(st.c1.a8);
          case '3c' when arg.isNotEmpty:
            st.c3 = assColor(arg).withAlpha(st.c3.a8);
          case '4c' when arg.isNotEmpty:
            st.c4 = assColor(arg).withAlpha(st.c4.a8);
          case 'alpha' || '1a' || '2a' || '3a' || '4a' when arg.isNotEmpty:
            final a = 255 - ((int.tryParse(arg.replaceAll(RegExp(r'[&hH]'), ''), radix: 16) ?? 0) & 255);
            if (tag == 'alpha' || tag == '1a') st.c1 = st.c1.withAlpha(a);
            if (tag == 'alpha' || tag == '2a') st.c2 = st.c2.withAlpha(a);
            if (tag == 'alpha' || tag == '3a') st.c3 = st.c3.withAlpha(a);
            if (tag == 'alpha' || tag == '4a') st.c4 = st.c4.withAlpha(a);
        }
      }
      continue;
    }
    if (drawing) continue;
    final text = part.replaceAll(r'\N', '\n').replaceAll(r'\n', s.wrap == 2 ? '\n' : ' ').replaceAll(r'\h', '\u00a0');
    if (text.isNotEmpty) l.runs.add(AssRun(text, st.copy()));
  }
  return l;
}

extension on Color {
  int get a8 => (a * 255).round() & 255;
}
