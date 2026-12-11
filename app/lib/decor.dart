import 'dart:math';
import 'dart:ui' as ui;

import 'package:flutter/material.dart';
import 'package:flutter/scheduler.dart';

import 'settings.dart';

/// Seasonal decorations, as on the web (the server's /admin → Settings → Seasonal decorations;
/// decor.go): snow at Christmas, fireworks at New Year, ghosts or blood at Halloween… over the
/// library screens, and the logo dressed for the day. Clicks go through; it isn't drawn in the
/// player or any screen on top of the library, stops when the app is in the background or
/// "remove animations" is on, runs at ~30 frames a second, and this device can turn it off.
class Decor {
  static final theme = ValueNotifier<DecorTheme?>(null);
  static double amount = 1;
  /// The server says: also on devices set to remove animations.
  static bool always = false;
  static Settings? settings;

  /// From /api/me's "decor".
  static void set(Object? cfg, Settings s) {
    settings = s;
    if (cfg is! Map || cfg['apps'] == false) {
      theme.value = null;
      return;
    }
    always = cfg['always'] == true;
    amount = switch ('${cfg['amount'] ?? ''}') { 'light' => .5, 'lots' => 1.8, _ => 1.0 };
    final now = DateTime.now();
    String p(int n) => n.toString().padLeft(2, '0');
    final md = '${p(now.month)}-${p(now.day)}', ymd = '${now.year}-$md';
    bool inside(Map t) {
      final from = '${t['from'] ?? ''}', to = '${t['to'] ?? ''}';
      if (from.isEmpty || to.isEmpty) return false;
      if (from.length == 10) return ymd.compareTo(from) >= 0 && ymd.compareTo(to) <= 0;
      if (from.compareTo(to) <= 0) return md.compareTo(from) >= 0 && md.compareTo(to) <= 0;
      return md.compareTo(from) >= 0 || md.compareTo(to) <= 0; // 12-31 → 01-02 goes over New Year
    }

    final hits = [for (final t in (cfg['themes'] as List? ?? const [])) if (t is Map && decorThemes.containsKey(t['id']) && inside(t)) t];
    hits.sort((a, b) => '${b['from']}'.length.compareTo('${a['from']}'.length)); // this year's dates first
    theme.value = hits.isEmpty ? null : decorThemes[hits.first['id']];
  }

  static bool get hidden => settings?.decorOff ?? false;
}

class DecorTheme {
  const DecorTheme(this.id, this.badge, this.hello, this.kind, this.logo, {this.em = const [], this.glow});
  final String id, badge, hello, kind;
  final List<String> em;
  final List<Color> logo;
  final Color? glow;
}

const decorThemes = {
  'newyear': DecorTheme('newyear', '🎆', 'Happy New Year!', 'fireworks', [Color(0xFFFFD76A), Color(0xFFFFF3C4), Color(0xFFFFB347)]),
  'cny': DecorTheme('cny', '🧧', 'Happy Chinese New Year!', 'rise', [Color(0xFFFF4D4D), Color(0xFFFFD24D)], em: ['🏮', '🏮', '🧧']),
  'valentine': DecorTheme('valentine', '💝', 'Happy Valentine’s Day!', 'rise', [Color(0xFFFF7EB3), Color(0xFFFF4D6D)], em: ['❤️', '💕', '💖', '🌹']),
  'songkran': DecorTheme('songkran', '💦', 'สุขสันต์วันสงกรานต์!', 'rain', [Color(0xFF5EE7FF), Color(0xFF3B8BFF)], em: ['💧']),
  'halloween': DecorTheme('halloween', '🎃', 'Happy Halloween!', 'fly', [Color(0xFFFF9A1F), Color(0xFFB45CFF)], em: ['👻', '🦇', '🦇', '🦇']),
  'horror': DecorTheme('horror', '🩸', 'Happy Halloween… 🔪', 'blood', [Color(0xFFFF6B6B), Color(0xFFFF1F1F), Color(0xFFB00000)], em: ['🦇', '🦇', '🦇', '💀']),
  'loykrathong': DecorTheme('loykrathong', '🪷', 'สุขสันต์วันลอยกระทง!', 'rise', [Color(0xFFFFD27A), Color(0xFFFF9F43)], em: ['🏮'], glow: Color(0xFFFFB84D)),
  'xmas': DecorTheme('xmas', '🎄', 'Merry Christmas!', 'snow', [Color(0xFFFF5E5E), Color(0xFFFFFFFF), Color(0xFF3DDC84)]),
};

/// "Delos" in the day's colours (the drawer's logo).
class DecorLogo extends StatelessWidget {
  const DecorLogo({super.key, required this.style});
  final TextStyle? style;
  @override
  Widget build(BuildContext context) => ValueListenableBuilder<DecorTheme?>(
        valueListenable: Decor.theme,
        builder: (_, t, __) {
          final text = Text('Delos', style: style);
          if (t == null) return text;
          return Row(mainAxisSize: MainAxisSize.min, children: [
            ShaderMask(
              blendMode: BlendMode.srcIn,
              shaderCallback: (r) => LinearGradient(colors: t.logo).createShader(r),
              child: text,
            ),
            const SizedBox(width: 6),
            const DecorBadge(),
          ]);
        },
      );
}

/// The day's badge; a tap hides / shows the decorations on this device.
class DecorBadge extends StatefulWidget {
  const DecorBadge({super.key});
  @override
  State<DecorBadge> createState() => _DecorBadgeState();
}

class _DecorBadgeState extends State<DecorBadge> {
  @override
  Widget build(BuildContext context) => ValueListenableBuilder<DecorTheme?>(
        valueListenable: Decor.theme,
        builder: (_, t, __) => t == null
            ? const SizedBox.shrink()
            : Tooltip(
                message: '${t.hello} — tap to ${Decor.hidden ? 'show' : 'hide'} the decorations',
                child: InkWell(
                  borderRadius: BorderRadius.circular(12),
                  onTap: () {
                    final s = Decor.settings;
                    if (s == null) return;
                    s.decorOff = !s.decorOff;
                    Decor.theme.value = null; // tell the layer (and badges) to look again
                    Decor.theme.value = t;
                    setState(() {});
                  },
                  child: Padding(padding: const EdgeInsets.all(4), child: Text(t.badge, style: const TextStyle(fontSize: 18))),
                ),
              ),
      );
}

/// The layer itself: put over the library screens with [IgnorePointer].
class DecorLayer extends StatefulWidget {
  const DecorLayer({super.key});
  @override
  State<DecorLayer> createState() => _DecorLayerState();
}

class _DecorLayerState extends State<DecorLayer> with SingleTickerProviderStateMixin {
  late final Ticker _ticker = createTicker(_tick);
  final _repaint = ValueNotifier<int>(0);
  _Sim? _sim;
  Duration _last = Duration.zero;

  @override
  void initState() {
    super.initState();
    Decor.theme.addListener(_changed);
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    _changed();
  }

  void _changed() {
    if (!mounted) return;
    final t = Decor.theme.value;
    final run = t != null && !Decor.hidden && (Decor.always || !MediaQuery.disableAnimationsOf(context));
    if (!run) {
      _sim = null;
      if (_ticker.isActive) _ticker.stop();
      _repaint.value++;
      return;
    }
    if (_sim?.theme != t) _sim = _Sim(t);
    if (!_ticker.isActive) {
      _last = Duration.zero;
      _ticker.start();
    }
  }

  void _tick(Duration now) {
    // ~30 frames a second is plenty
    if (_last != Duration.zero && now - _last < const Duration(milliseconds: 32)) return;
    final dt = _last == Duration.zero ? .016 : min(.1, (now - _last).inMicroseconds / 1e6);
    _last = now;
    _sim?.step(dt);
    _repaint.value++;
  }

  @override
  void dispose() {
    Decor.theme.removeListener(_changed);
    _ticker.dispose();
    _repaint.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => RepaintBoundary(child: CustomPaint(painter: _Painter(this), size: Size.infinite));
}

class _Painter extends CustomPainter {
  _Painter(this.s) : super(repaint: s._repaint);
  final _DecorLayerState s;
  @override
  void paint(Canvas c, Size size) {
    final sim = s._sim;
    if (sim == null) return;
    sim.size = size;
    sim.paint(c);
  }

  @override
  bool shouldRepaint(_Painter old) => false;
}

/// An emoji drawn once into a picture.
final _sprites = <String, ui.Image>{};
ui.Image _sprite(String e, [Color? glow]) => _sprites.putIfAbsent('$e$glow', () {
      const s = 64.0;
      final rec = ui.PictureRecorder();
      final c = Canvas(rec);
      final tp = TextPainter(
        text: TextSpan(text: e, style: TextStyle(fontSize: s * .7, shadows: glow == null ? null : [Shadow(color: glow, blurRadius: 14)])),
        textDirection: TextDirection.ltr,
      )..layout();
      tp.paint(c, Offset((s - tp.width) / 2, (s - tp.height) / 2));
      return rec.endRecording().toImageSync(s.toInt(), s.toInt());
    });

class _P {
  double x = 0, y = 0, vx = 0, vy = 0, r = 2, a = 1, ph = 0, sw = 0, life = 1, age = 0, stop = 0, max = 0, w = 0, next = 0, grow = 0;
  ui.Image? img;
  bool bat = false, rocket = false;
  int dir = 1;
  double hue = 0;
  List<(double, double, double)> dots = const [];
}

class _Sim {
  _Sim(this.theme);
  final DecorTheme theme;
  final _r = Random();
  Size size = Size.zero;
  final parts = <_P>[];
  final drips = <_P>[], drops = <_P>[], splats = <_P>[];
  bool filled = false;
  double boom = 0, clock = 0;
  final _paint = Paint()..filterQuality = FilterQuality.low;

  double rnd(double a, double b) => a + _r.nextDouble() * (b - a);
  int count(double base) => max(3, (base * Decor.amount * min(1.4, size.width * size.height / (1600 * 900))).round());

  _P make(String kind, bool fresh) {
    final W = size.width, H = size.height, em = theme.em;
    final e = em.isEmpty ? '' : em[_r.nextInt(em.length)];
    final p = _P();
    switch (kind) {
      case 'snow':
        final flake = _r.nextDouble() < .12;
        p
          ..x = rnd(0, W)
          ..y = fresh ? rnd(-H, 0) : rnd(0, H)
          ..r = flake ? rnd(12, 18) : rnd(1.2, 3.2)
          ..vy = rnd(18, 55)
          ..ph = rnd(0, 6.3)
          ..sw = rnd(.4, 1.2)
          ..a = rnd(.5, .95)
          ..img = flake ? _sprite('❄️') : null;
      case 'rain':
        p
          ..x = rnd(-40, W)
          ..y = fresh ? rnd(-H, -20) : rnd(0, H)
          ..r = rnd(10, 16)
          ..vy = rnd(220, 360)
          ..vx = rnd(30, 60)
          ..a = rnd(.55, .9)
          ..img = _sprite(e);
      case 'rise':
        p
          ..x = rnd(0, W)
          ..y = fresh ? H + rnd(10, H * .6) : rnd(0, H)
          ..r = rnd(15, 26)
          ..vy = -rnd(14, 34)
          ..ph = rnd(0, 6.3)
          ..sw = rnd(.3, .8)
          ..a = rnd(.6, .95)
          ..img = _sprite(e, theme.glow);
      default: // fly
        p.bat = e == '🦇';
        p.dir = _r.nextBool() ? 1 : -1;
        p
          ..x = fresh ? (p.dir > 0 ? -60 : W + 60) : rnd(0, W)
          ..y = rnd(H * .08, H * .85)
          ..r = p.bat ? rnd(13, 20) : rnd(20, 32)
          ..vx = p.dir * (p.bat ? rnd(70, 130) : rnd(22, 45))
          ..ph = rnd(0, 6.3)
          ..a = p.bat ? .85 : .7
          ..img = _sprite(e);
    }
    return p;
  }

  void step(double dt) {
    if (size.isEmpty) return;
    clock += dt;
    switch (theme.kind) {
      case 'fireworks':
        _fireworks(dt);
      case 'blood':
        _blood(dt);
      default:
        _drift(dt);
    }
  }

  void _drift(double dt) {
    final kind = theme.kind, W = size.width, H = size.height;
    final want = count(switch (kind) { 'snow' => 60, 'rain' => 35, 'rise' => 12, _ => 6 });
    while (parts.length < want) {
      parts.add(make(kind, filled));
    }
    filled = true;
    if (parts.length > want) parts.removeRange(want, parts.length);
    for (var i = 0; i < parts.length; i++) {
      final p = parts[i];
      p.ph += dt;
      if (kind == 'fly') {
        p.x += p.vx * dt;
        p.y += sin(p.ph * (p.bat ? 6 : 1.4)) * (p.bat ? 30 : 14) * dt;
      } else {
        p.y += p.vy * dt;
        p.x += p.vx * dt + (p.sw > 0 ? sin(p.ph * p.sw) * 12 * dt : 0);
      }
      final gone = kind == 'fly' ? (p.dir > 0 ? p.x > W + 80 : p.x < -80) : kind == 'rise' ? p.y < -p.r * 2 : p.y > H + p.r * 2;
      if (gone) parts[i] = make(kind, true);
    }
  }

  void _fireworks(double dt) {
    final W = size.width, H = size.height;
    if (clock > boom) {
      boom = clock + rnd(.7, 1.7) / Decor.amount;
      parts.add(_P()
        ..rocket = true
        ..x = rnd(W * .1, W * .9)
        ..y = H + 5
        ..vx = rnd(-25, 25)
        ..vy = -rnd(H * .75, H * 1.05)
        ..stop = rnd(H * .12, H * .45)
        ..hue = rnd(0, 360));
    }
    final born = <_P>[];
    parts.removeWhere((p) {
      p.x += p.vx * dt;
      p.y += p.vy * dt;
      if (p.rocket) {
        p.vy += H * .35 * dt;
        if (p.y <= p.stop || p.vy >= -30) {
          final n = (rnd(40, 64) * min(1.3, Decor.amount)).round(), sp = rnd(110, 200), two = _r.nextDouble() < .35;
          for (var k = 0; k < n; k++) {
            final ang = k / n * 2 * pi + rnd(-.05, .05), v = sp * rnd(.6, 1);
            born.add(_P()
              ..x = p.x
              ..y = p.y
              ..vx = cos(ang) * v
              ..vy = sin(ang) * v
              ..life = rnd(1.2, 2)
              ..hue = two && k.isOdd ? (p.hue + 150) % 360 : p.hue);
          }
          return true;
        }
        return false;
      }
      p.age += dt;
      p.vy += 70 * dt;
      p.vx *= .985;
      p.vy *= .985;
      return p.age >= p.life;
    });
    parts.addAll(born);
  }

  void _blood(double dt) {
    final W = size.width, H = size.height;
    while (drips.length < count(12)) {
      drips.add(_P()
        ..x = rnd(0, W)
        ..max = rnd(30, H * .3)
        ..vy = rnd(8, 26)
        ..w = rnd(3, 8)
        ..a = .95
        ..next = rnd(.5, 3));
    }
    while (parts.length < count(4)) {
      parts.add(make('fly', filled));
    }
    filled = true;
    drips.removeWhere((d) {
      if (d.y < d.max) {
        d.y = min(d.max, d.y + d.vy * dt * (1 - d.y / (d.max * 1.15)));
      } else {
        d.a -= dt * .06;
      }
      d.next -= dt;
      if (d.next <= 0 && d.y > 20 && d.a > .5) {
        d.next = rnd(1.5, 5);
        drops.add(_P()
          ..x = d.x
          ..y = d.y + d.w
          ..vy = 20
          ..r = d.w * .8
          ..stop = rnd(H * .35, H * .97));
      }
      return d.a <= 0;
    });
    drops.removeWhere((p) {
      p.vy += 900 * dt;
      p.y += p.vy * dt;
      if (p.y < p.stop) return false;
      if (splats.length < count(7)) {
        final R = p.r * rnd(2.5, 4.5);
        splats.add(_P()
          ..x = p.x
          ..y = p.y
          ..r = R
          ..life = rnd(4, 8)
          ..dots = [
            for (var k = 0, n = 6 + _r.nextInt(10); k < n; k++)
              (() {
                final ang = rnd(0, 2 * pi), dist = R * rnd(.9, 2.6);
                return (cos(ang) * dist, sin(ang) * dist * .8, rnd(.8, R * .32));
              })()
          ]);
      }
      return true;
    });
    splats.removeWhere((s) {
      s.age += dt;
      s.grow = min(1, s.grow + dt * 9);
      return s.age >= s.life;
    });
    for (var i = 0; i < parts.length; i++) {
      final p = parts[i];
      p.ph += dt;
      p.x += p.vx * dt;
      p.y += sin(p.ph * (p.bat ? 6 : 1.4)) * (p.bat ? 30 : 14) * dt;
      if (p.dir > 0 ? p.x > W + 80 : p.x < -80) parts[i] = make('fly', true);
    }
  }

  void paint(Canvas c) {
    final H = size.height;
    switch (theme.kind) {
      case 'fireworks':
        for (final p in parts) {
          if (p.rocket) {
            _paint.color = HSLColor.fromAHSL(1, p.hue, 1, .8).toColor();
            c.drawRect(Rect.fromCenter(center: Offset(p.x, p.y), width: 4, height: 4), _paint);
            // a short trail
            _paint.color = _paint.color.withValues(alpha: .4);
            c.drawRect(Rect.fromLTWH(p.x - 1, p.y, 2, 18), _paint);
            continue;
          }
          final f = 1 - p.age / p.life;
          _paint.color = HSLColor.fromAHSL(min(1, f * 1.4), p.hue, 1, .62 + .25 * f).toColor();
          c.drawRect(Rect.fromCenter(center: Offset(p.x, p.y), width: 3.2, height: 3.2), _paint);
          _paint.color = _paint.color.withValues(alpha: _paint.color.a * .35);
          c.drawRect(Rect.fromCenter(center: Offset(p.x - p.vx * .05, p.y - p.vy * .05), width: 2.4, height: 2.4), _paint);
        }
        return;
      case 'blood':
        // dark red edges
        c.drawRect(
            Offset.zero & size,
            Paint()
              ..shader = ui.Gradient.radial(size.center(Offset.zero), size.longestSide * .62, const [Color(0x00000000), Color(0x8C6E0000)], const [.55, 1]));
        for (final d in drips) {
          final blood = Paint()..color = Color.fromRGBO(143, 0, 6, d.a.clamp(0, 1));
          final path = Path()
            ..moveTo(d.x - d.w * 1.6, 0)
            ..quadraticBezierTo(d.x - d.w * .5, d.y * .25, d.x - d.w * .45, d.y)
            ..arcToPoint(Offset(d.x + d.w * .45, d.y), radius: Radius.circular(d.w * .9), clockwise: false)
            ..quadraticBezierTo(d.x + d.w * .5, d.y * .25, d.x + d.w * 1.6, 0)
            ..close();
          c.drawPath(path, blood);
          c.drawCircle(Offset(d.x, d.y), d.w * .9, blood);
          c.drawCircle(Offset(d.x - d.w * .3, d.y - d.w * .2), d.w * .25, Paint()..color = Color.fromRGBO(255, 120, 120, .35 * d.a.clamp(0, 1)));
        }
        final red = Paint()..color = const Color(0xF2960006);
        for (final p in drops) {
          c.drawOval(Rect.fromCenter(center: Offset(p.x, p.y), width: p.r * 2, height: p.r * 3), red);
        }
        for (final s in splats) {
          final sp = Paint()..color = Color.fromRGBO(125, 0, 5, .85 * min(1, (s.life - s.age) / 2));
          c.drawOval(Rect.fromCenter(center: Offset(s.x, s.y), width: s.r * 2 * s.grow, height: s.r * 1.5 * s.grow), sp);
          for (final (dx, dy, r) in s.dots) {
            c.drawCircle(Offset(s.x + dx * s.grow, s.y + dy * s.grow), r, sp);
          }
        }
        _flyers(c);
        return;
      default:
        if (theme.kind == 'fly') {
          _flyers(c);
          return;
        }
        for (final p in parts) {
          var a = p.a;
          if (theme.kind == 'rise') a *= min(1, p.y / (H * .25)); // lanterns fade away near the top
          a = a.clamp(0, 1);
          if (p.img == null) {
            c.drawCircle(Offset(p.x, p.y), p.r, Paint()..color = Color.fromRGBO(255, 255, 255, a));
          } else {
            _paint.color = Color.fromRGBO(0, 0, 0, a);
            c.drawImageRect(p.img!, const Rect.fromLTWH(0, 0, 64, 64), Rect.fromCircle(center: Offset(p.x, p.y), radius: p.r), _paint);
          }
        }
    }
  }

  void _flyers(Canvas c) {
    for (final p in parts) {
      _paint.color = Color.fromRGBO(0, 0, 0, p.a);
      c.save();
      c.translate(p.x, p.y);
      c.scale(p.dir < 0 ? -1 : 1, p.bat ? .55 + .45 * sin(p.ph * 12).abs() : 1);
      c.drawImageRect(p.img!, const Rect.fromLTWH(0, 0, 64, 64), Rect.fromCircle(center: Offset.zero, radius: p.r), _paint);
      c.restore();
    }
  }
}
