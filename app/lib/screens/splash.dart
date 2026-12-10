import 'dart:async';
import 'dart:math';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../autotest.dart';
import '../img_cache.dart';
import '../update.dart' show appVersion;
import 'home_screen.dart';
import 'movies.dart';
import 'shows.dart';

/// Splash screen when the app opens (the server's /admin → Settings → Splash screen;
/// splash.go): a film or series from the library — its backdrop, title and tagline — or one of
/// Delos's own intros (a computer booting, hyperspace, an action title, a horror glitch), for a
/// moment while the app loads underneath. Never waits on its picture: if that isn't here in
/// 1.5 s, an intro (or nothing) instead. A tap or a key skips it.
class Splash {
  static bool _shown = false; // once per start of the app

  static Future<void> maybe(BuildContext context, AppCtx app, Object? cfg) async {
    if (_shown || AutoTest.config != null || cfg is! Map || cfg['apps'] != true) return;
    final s = app.api.settings;
    if (s.splashOff) return;
    final today = DateTime.now().toIso8601String().substring(0, 10);
    if (cfg['every'] == 'day' && s.splashDay == today) return;
    _shown = true;
    final secs = ((cfg['secs'] as num?) ?? 3).toInt().clamp(1, 10);
    final intro = '${cfg['intro'] ?? ''}';
    final p = cfg['pick'];
    Widget? body;
    if (p is Map && '${p['backdrop'] ?? ''}'.isNotEmpty) {
      final img = netImageProvider('${p['backdrop']}');
      var ok = true;
      try {
        await precacheImage(img, context, onError: (_, __) => ok = false).timeout(const Duration(milliseconds: 1500));
      } catch (_) {
        ok = false;
      }
      if (ok) body = _FilmSplash(pick: Map<String, dynamic>.from(p), image: img, app: app);
    }
    final dur = body != null ? secs : max(3, secs);
    body ??= switch (intro) {
      'terminal' => _Terminal(user: '${cfg['user'] ?? ''}', secs: dur),
      'hyperspace' => _Hyperspace(secs: dur),
      'action' => _Action(secs: dur),
      'horror' => _Horror(secs: dur),
      _ => null,
    };
    if (body == null) return;
    if (!context.mounted) return;
    s.splashDay = today;
    unawaited(Navigator.of(context).push(PageRouteBuilder(
      opaque: false,
      transitionDuration: const Duration(milliseconds: 350),
      reverseTransitionDuration: const Duration(milliseconds: 400),
      pageBuilder: (_, __, ___) => _SplashFrame(secs: dur, app: app, child: body!),
      transitionsBuilder: (_, a, __, child) => FadeTransition(opacity: a, child: child),
    )));
  }
}

/// The layer every splash uses: gone after [secs], at a tap or a key; a thin bar shows the time.
class _SplashFrame extends StatefulWidget {
  const _SplashFrame({required this.secs, required this.app, required this.child});
  final int secs;
  final AppCtx app;
  final Widget child;
  @override
  State<_SplashFrame> createState() => _SplashFrameState();
}

class _SplashFrameState extends State<_SplashFrame> with SingleTickerProviderStateMixin {
  late final AnimationController _bar = AnimationController(vsync: this, duration: Duration(seconds: widget.secs))..forward();
  Timer? _t;
  bool _closed = false;

  @override
  void initState() {
    super.initState();
    _t = Timer(Duration(seconds: widget.secs), close);
  }

  void close() {
    if (_closed || !mounted) return;
    _closed = true;
    Navigator.of(context).maybePop();
  }

  @override
  void dispose() {
    _t?.cancel();
    _bar.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return PopScope(
      onPopInvokedWithResult: (_, __) => _closed = true,
      child: Focus(
        autofocus: true,
        onKeyEvent: (_, e) {
          if (e is KeyDownEvent) close();
          return KeyEventResult.handled;
        },
        child: GestureDetector(
          behavior: HitTestBehavior.opaque,
          onTap: close,
          child: Material(
            color: Colors.black,
            child: Stack(fit: StackFit.expand, children: [
              _SplashScope(close: close, child: widget.child),
              Positioned(
                right: 6,
                bottom: 8,
                child: TextButton(
                  onPressed: () {
                    widget.app.api.settings.splashOff = true;
                    close();
                    ScaffoldMessenger.maybeOf(context)?.showSnackBar(const SnackBar(content: Text('The splash screen won\'t show on this device (Settings turns it back on)')));
                  },
                  child: const Text("Don't show on this device", style: TextStyle(fontSize: 12, color: Color(0xFF8B95A5))),
                ),
              ),
              Positioned(
                left: 0,
                right: 0,
                bottom: 0,
                height: 3,
                child: AnimatedBuilder(
                  animation: _bar,
                  builder: (_, __) => FractionallySizedBox(alignment: Alignment.centerLeft, widthFactor: _bar.value, child: const ColoredBox(color: Color(0xFF4A9EFF))),
                ),
              ),
            ]),
          ),
        ),
      ),
    );
  }
}

/// Lets a splash close itself (the film's Open button).
class _SplashScope extends InheritedWidget {
  const _SplashScope({required this.close, required super.child});
  final VoidCallback close;
  static VoidCallback? of(BuildContext c) => c.dependOnInheritedWidgetOfExactType<_SplashScope>()?.close;
  @override
  bool updateShouldNotify(_SplashScope old) => false;
}

/// One animation the length of the splash, for the intros (t: 0 → 1).
abstract class _Timed extends StatefulWidget {
  const _Timed({super.key, required this.secs});
  final int secs;
  Widget frame(BuildContext context, double t, double secs);
  @override
  State<_Timed> createState() => _TimedState();
}

class _TimedState extends State<_Timed> with SingleTickerProviderStateMixin {
  late final AnimationController _c = AnimationController(vsync: this, duration: Duration(seconds: widget.secs))..forward();
  @override
  void dispose() {
    _c.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) =>
      AnimatedBuilder(animation: _c, builder: (context, _) => widget.frame(context, _c.value, widget.secs.toDouble()));
}

double _seg(double t, double a, double b) => ((t - a) / (b - a)).clamp(0.0, 1.0);

// ---------------------------------------------------------------- a film or series

class _FilmSplash extends StatefulWidget {
  const _FilmSplash({required this.pick, required this.image, required this.app});
  final Map<String, dynamic> pick;
  final ImageProvider image;
  final AppCtx app;
  @override
  State<_FilmSplash> createState() => _FilmSplashState();
}

class _FilmSplashState extends State<_FilmSplash> with SingleTickerProviderStateMixin {
  late final AnimationController _c = AnimationController(vsync: this, duration: const Duration(seconds: 5))..forward();

  @override
  void dispose() {
    _c.dispose();
    super.dispose();
  }

  Future<void> _open(BuildContext context) async {
    final nav = Navigator.of(context);
    _SplashScope.of(context)?.call();
    final p = widget.pick, app = widget.app;
    try {
      final libs = await app.repo.libraries();
      final info = libs.where((l) => l.id == '${p['lib']}').firstOrNull;
      if (info == null) return;
      final d = await app.repo.lib(info);
      unawaited(nav.push(MaterialPageRoute(
          builder: (_) => p['kind'] == 'show' ? ShowScreen(app: app, data: d, show: '${p['key']}') : MovieScreen(app: app, data: d, groupKey: '${p['key']}'))));
    } catch (_) {}
  }

  @override
  Widget build(BuildContext context) {
    final p = widget.pick;
    final w = MediaQuery.sizeOf(context).width;
    final genres = List<String>.from(p['genres'] as List? ?? const []).take(3);
    final meta = [if ((p['year'] ?? 0) != 0) '${p['year']}', ...genres, if ('${p['director'] ?? ''}'.isNotEmpty) 'dir. ${p['director']}'].join(' · ');
    final tagline = '${p['tagline'] ?? ''}';
    return AnimatedBuilder(
      animation: _c,
      builder: (context, _) {
        final t = Curves.easeOut.transform(_c.value);
        Widget up(double from, Widget child) {
          final v = Curves.easeOut.transform(_seg(_c.value, from, from + 0.15));
          return Opacity(opacity: v, child: Transform.translate(offset: Offset(0, 14 * (1 - v)), child: child));
        }

        return Stack(fit: StackFit.expand, children: [
          Transform.scale(scale: 1.12 - 0.12 * t, child: Image(image: widget.image, fit: BoxFit.cover)),
          const DecoratedBox(
              decoration: BoxDecoration(
                  gradient: LinearGradient(
                      begin: Alignment.bottomCenter,
                      end: Alignment.topCenter,
                      colors: [Color(0xEB000000), Color(0x59000000), Color(0x1A000000)],
                      stops: [0, .45, .7]))),
          Positioned(
            left: w < 600 ? 20 : 64,
            right: 20,
            bottom: w < 600 ? 56 : 90,
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, mainAxisSize: MainAxisSize.min, children: [
              up(.03, const Text('DELOS PRESENTS', style: TextStyle(fontSize: 11, letterSpacing: 4, color: Color(0xFFCFD6E2)))),
              const SizedBox(height: 6),
              up(.06, Text('${p['title'] ?? ''}',
                  style: TextStyle(fontSize: w < 600 ? 36 : 64, height: 1.05, fontWeight: FontWeight.w800, color: Colors.white, shadows: const [Shadow(blurRadius: 30, color: Colors.black54)]))),
              if (meta.isNotEmpty) ...[const SizedBox(height: 6), up(.09, Text(meta, style: const TextStyle(color: Color(0xFFD7DCE4), fontSize: 14)))],
              if (tagline.isNotEmpty) ...[
                const SizedBox(height: 10),
                up(.12, Text(tagline, style: TextStyle(fontStyle: FontStyle.italic, fontSize: w < 600 ? 16 : 21, color: const Color(0xFFF0E6C8)))),
              ],
              const SizedBox(height: 20),
              up(.15, Wrap(spacing: 10, children: [
                FilledButton.icon(
                  style: FilledButton.styleFrom(backgroundColor: Colors.white, foregroundColor: Colors.black),
                  onPressed: () => _open(context),
                  icon: const Icon(Icons.play_arrow),
                  label: Text(p['kind'] == 'show' ? 'Open the series' : 'Open the film'),
                ),
                OutlinedButton(
                  style: OutlinedButton.styleFrom(foregroundColor: Colors.white, side: const BorderSide(color: Colors.white38)),
                  onPressed: () => _SplashScope.of(context)?.call(),
                  child: const Text('Skip'),
                ),
              ])),
            ]),
          ),
        ]);
      },
    );
  }
}

// ---------------------------------------------------------------- intros

/// A ship's computer comes up, line by line, in amber — then the logo flickers on.
class _Terminal extends _Timed {
  const _Terminal({required this.user, required super.secs});
  final String user;

  @override
  Widget frame(BuildContext context, double t, double secs) {
    final who = (user.isEmpty ? 'guest' : user).toUpperCase();
    final text = [
      'DELOS MEDIA CORE · $appVersion',
      'DELOS SYSTEMS — SEEDBOX DIVISION',
      '',
      '> POWER ............... OK',
      '> MOUNTING ARCHIVE .... OK',
      '> CALIBRATING PROJECTOR OK',
      '> CREW: $who ... AUTHORIZED',
      '> OPENING THE VAULT',
    ].join('\n');
    final typed = (text.length * _seg(t, 0, .62)).round();
    final cursor = (t * secs * 2.5).floor().isEven ? '█' : ' ';
    final done = t >= .62;
    final logo = done ? [0.0, .8, .1, 1.0, .4, 1.0][(_seg(t, .62, .8) * 5).floor()] : 0.0;
    const amber = Color(0xFFFFB000);
    final w = MediaQuery.sizeOf(context).width;
    return Stack(fit: StackFit.expand, children: [
      const DecoratedBox(decoration: BoxDecoration(gradient: RadialGradient(colors: [Color(0xFF14100A), Colors.black], radius: .9))),
      Positioned(
        left: w < 600 ? 18 : 90,
        top: w < 600 ? 60 : 110,
        right: 16,
        child: Opacity(
          opacity: done ? .3 : 1,
          child: Text(text.substring(0, typed) + cursor,
              style: TextStyle(fontFamily: 'monospace', fontSize: w < 600 ? 12 : 17, height: 1.6, color: amber, shadows: const [Shadow(blurRadius: 8, color: Color(0x99FFB000))])),
        ),
      ),
      Center(
        child: Opacity(
          opacity: logo,
          child: Text('Delos',
              style: TextStyle(fontFamily: 'monospace', fontSize: w < 600 ? 60 : 120, fontWeight: FontWeight.w700, letterSpacing: 12, color: amber, shadows: const [Shadow(blurRadius: 24, color: Color(0xB3FFB000))])),
        ),
      ),
      const IgnorePointer(child: CustomPaint(painter: _Scanlines())),
    ]);
  }
}

class _Scanlines extends CustomPainter {
  const _Scanlines();
  @override
  void paint(Canvas c, Size s) {
    final p = Paint()..color = const Color(0x40000000);
    for (var y = 0.0; y < s.height; y += 3) {
      c.drawRect(Rect.fromLTWH(0, y, s.width, 1), p);
    }
  }

  @override
  bool shouldRepaint(_Scanlines old) => false;
}

/// Stars, then streaks into hyperspace, a flash — and the logo.
class _Hyperspace extends _Timed {
  const _Hyperspace({required super.secs});
  @override
  Widget frame(BuildContext context, double t, double secs) {
    const jump = .55;
    final flash = t < jump ? 0.0 : (1 - _seg(t, jump + .02, jump + .25)) * (t < jump + .02 ? _seg(t, jump, jump + .02) : 1);
    final logo = Curves.easeOut.transform(_seg(t, jump + .05, jump + .3));
    return Stack(fit: StackFit.expand, children: [
      CustomPaint(painter: _Stars(t, jump)),
      IgnorePointer(child: ColoredBox(color: Colors.white.withValues(alpha: flash * .95))),
      Center(
        child: Opacity(
          opacity: logo,
          child: Transform.scale(
            scale: .4 + .6 * logo,
            child: Text('Delos',
                style: TextStyle(
                    fontSize: MediaQuery.sizeOf(context).width < 600 ? 64 : 130,
                    fontWeight: FontWeight.w800,
                    color: Colors.white,
                    shadows: const [Shadow(blurRadius: 30, color: Color(0xFF4A9EFF)), Shadow(blurRadius: 80, color: Color(0xFF4A9EFF))])),
          ),
        ),
      ),
    ]);
  }
}

class _Stars extends CustomPainter {
  _Stars(this.t, this.jump);
  final double t, jump;
  static final _r = Random(7);
  static final _stars = List.generate(300, (_) => (_r.nextDouble() * 2 * pi, _r.nextDouble(), _r.nextDouble()));

  @override
  void paint(Canvas c, Size s) {
    c.drawRect(Offset.zero & s, Paint()..color = const Color(0xFF000008));
    final cx = s.width / 2, cy = s.height / 2, R = sqrt(cx * cx + cy * cy);
    // how far everything has travelled: slow, then faster and faster
    final travel = t < jump ? .15 * t + 1.6 * pow(t / jump, 4) : 1.75 + (t - jump) * 9;
    final streak = t < jump ? .01 + .25 * pow(t / jump, 3) : .5;
    final p = Paint()..strokeCap = StrokeCap.round;
    for (final (a, d0, z) in _stars) {
      final d = ((d0 + travel * (.4 + z)) % 1.15) + .02;
      final d1 = max(.02, d - streak * d);
      p
        ..color = Color.fromRGBO((200 + 55 * z).round(), (220 + 35 * z).round(), 255, min(1, d * 1.6))
        ..strokeWidth = .6 + d * 2.4;
      c.drawLine(Offset(cx + cos(a) * d1 * R, cy + sin(a) * d1 * R), Offset(cx + cos(a) * d * R + .1, cy + sin(a) * d * R + .1), p);
    }
  }

  @override
  bool shouldRepaint(_Stars old) => old.t != t;
}

/// Three titles slam in, the screen shakes, sparks fly.
class _Action extends _Timed {
  const _Action({required super.secs});
  @override
  Widget frame(BuildContext context, double t, double secs) {
    const words = ['ONE SERVER.', 'EVERY STORY.', 'DELOS'];
    final w = MediaQuery.sizeOf(context).width;
    final i = min(2, (t * 4).floor());
    final local = t * 4 - i; // 0 → 1 within this word's step
    final last = i == 2;
    final slam = Curves.easeOutBack.transform(_seg(local, 0, .25));
    final fade = last ? 1.0 : 1 - _seg(local, .8, 1);
    final shake = local < .2 ? (1 - local / .2) * 9 : 0.0;
    final rnd = Random((t * 60).floor());
    return Stack(fit: StackFit.expand, children: [
      const DecoratedBox(decoration: BoxDecoration(gradient: RadialGradient(center: Alignment(0, 1.4), radius: 1.3, colors: [Color(0xFF5A1D00), Color(0xFF160600), Colors.black], stops: [0, .5, .8]))),
      CustomPaint(painter: _Sparks(t * secs)),
      Center(
        child: Transform.translate(
          offset: Offset((rnd.nextDouble() - .5) * shake * 2, (rnd.nextDouble() - .5) * shake * 2),
          child: Opacity(
            opacity: (slam.clamp(0.0, 1.0)) * fade,
            child: Transform.scale(
              scale: 3.2 - 2.2 * slam,
              child: Text(words[i],
                  style: TextStyle(
                      fontSize: (last ? 1.6 : 1) * (w < 600 ? 40 : 96),
                      fontWeight: FontWeight.w900,
                      fontStyle: FontStyle.italic,
                      color: last ? const Color(0xFFFFD27A) : Colors.white,
                      shadows: const [Shadow(blurRadius: 30, color: Color(0xCCFF7800)), Shadow(offset: Offset(4, 4), color: Color(0xFFFF5A00))])),
            ),
          ),
        ),
      ),
    ]);
  }
}

class _Sparks extends CustomPainter {
  _Sparks(this.sec);
  final double sec;
  @override
  void paint(Canvas c, Size s) {
    final p = Paint()..blendMode = BlendMode.plus;
    // each spark is born at a known time, so the picture needs no state
    for (var k = 0; k < 140; k++) {
      final r = Random(k);
      final life = 1 + r.nextDouble() * 1.6, born = r.nextDouble() * life, age = (sec + born) % life;
      final x = r.nextDouble() * s.width + (r.nextDouble() - .5) * 120 * age;
      final y = s.height + 10 - (150 + r.nextDouble() * 380) * age + 70 * age * age;
      final f = 1 - age / life;
      p.color = Color.fromRGBO(255, (150 + 80 * f).round(), 40, f);
      c.drawRect(Rect.fromLTWH(x, y, 2.2, 2.2), p);
    }
  }

  @override
  bool shouldRepaint(_Sparks old) => old.sec != sec;
}

/// Static, a flicker, a red glitch… something's in the library.
class _Horror extends _Timed {
  const _Horror({required super.secs});
  @override
  Widget frame(BuildContext context, double t, double secs) {
    final s = t * secs;
    final w = MediaQuery.sizeOf(context).width;
    final ph = (s % 2.2) / 2.2;
    final flicker = (ph > .47 && ph < .49) ? .15 : (ph > .08 && ph < .1 ? .7 : 1.0);
    final jitter = (ph > .08 && ph < .1) ? 4.0 : (ph > .73 && ph < .75 ? -6.0 : 0.0);
    final style = TextStyle(fontFamily: 'serif', fontSize: w < 600 ? 72 : 150, fontWeight: FontWeight.w900, letterSpacing: 4);
    return Stack(fit: StackFit.expand, children: [
      const ColoredBox(color: Colors.black),
      Opacity(opacity: .3, child: CustomPaint(painter: _Noise((s * 20).floor()))),
      const DecoratedBox(decoration: BoxDecoration(gradient: RadialGradient(colors: [Colors.transparent, Color(0x735A0000), Colors.black], stops: [.4, .8, 1]))),
      Center(
        child: Opacity(
          opacity: flicker * _seg(t, 0, .3),
          child: Transform.translate(
            offset: Offset(jitter, 0),
            child: Stack(children: [
              Transform.translate(offset: const Offset(-6, 0), child: Text('Delos', style: style.copyWith(color: const Color(0x4000FFFF)))),
              Transform.translate(offset: const Offset(5, 0), child: Text('Delos', style: style.copyWith(color: const Color(0x99FF0000)))),
              Text('Delos', style: style.copyWith(color: const Color(0xFFD40000))),
            ]),
          ),
        ),
      ),
      Align(
        alignment: const Alignment(0, .55),
        child: Opacity(
          opacity: _seg(t, .3, .55),
          child: Text('it was in the library all along…',
              style: TextStyle(fontFamily: 'serif', fontStyle: FontStyle.italic, letterSpacing: 3, fontSize: w < 600 ? 14 : 19, color: const Color(0xFF9A1B1B))),
        ),
      ),
    ]);
  }
}

class _Noise extends CustomPainter {
  _Noise(this.seed);
  final int seed;
  @override
  void paint(Canvas c, Size s) {
    final r = Random(seed), p = Paint();
    final cell = max(6.0, s.width / 110); // ~110 grains across: cheap at any size
    for (var y = 0.0; y < s.height; y += cell) {
      for (var x = 0.0; x < s.width; x += cell) {
        final v = r.nextInt(90);
        if (v < 30) continue; // fewer rectangles: dark grains are left as they are
        p.color = Color.fromRGBO(v + 20, (v * .4).round(), (v * .4).round(), 1);
        c.drawRect(Rect.fromLTWH(x, y, cell, cell), p);
      }
    }
  }

  @override
  bool shouldRepaint(_Noise old) => old.seed != seed;
}
