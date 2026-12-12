import 'dart:async';

import 'package:flutter/material.dart';

import '../api.dart';
import '../library.dart';
import 'home_screen.dart';

String _mmss(double t) {
  if (t <= 0) return '';
  final m = t ~/ 60, s = t - m * 60;
  final whole = s.floor();
  final tenth = ((s - whole) * 10).round();
  return '$m:${whole.toString().padLeft(2, '0')}${tenth > 0 && tenth < 10 ? '.$tenth' : ''}';
}

/// "1:05" / "65" / "1:05.5" → seconds; '' → 0; null when it can't be read.
double? _parse(String v) {
  v = v.trim();
  if (v.isEmpty) return 0;
  var t = 0.0;
  for (final p in v.split(':')) {
    final n = double.tryParse(p);
    if (n == null) return null;
    t = t * 60 + n;
  }
  return t;
}

/// ⏭ Skip intro for a series, for admins (the server's intro.go; as the web's "Find intros &
/// credits…"): find where each episode's intro and end credits are, follow it, fix by hand.
class IntroScreen extends StatefulWidget {
  const IntroScreen({super.key, required this.app, required this.data, required this.show, required this.title});
  final AppCtx app;
  final LibData data;
  final String show, title;
  @override
  State<IntroScreen> createState() => _IntroScreenState();
}

class _IntroScreenState extends State<IntroScreen> {
  late LibData data = widget.data;
  Map? job;
  bool redo = false, wasRunning = false;
  Timer? _t;

  Api get api => widget.app.api;
  bool get mine => job != null && job!['lib'] == data.info.id && job!['show'] == widget.show;
  bool get running => job != null && job!['finished'] != true;

  @override
  void initState() {
    super.initState();
    _poll();
  }

  @override
  void dispose() {
    _t?.cancel();
    super.dispose();
  }

  Future<void> _poll() async {
    _t?.cancel();
    try {
      job = await api.introStatus();
    } catch (_) {}
    if (!mounted) return;
    if (wasRunning && !(running && mine)) await _reload(); // it's done: the new times
    wasRunning = running && mine;
    setState(() {});
    _t = Timer(Duration(milliseconds: running ? 1500 : 4000), _poll);
  }

  Future<void> _reload() async {
    final fresh = await widget.app.repo.lib(data.info, force: true);
    if (mounted) setState(() => data = fresh);
  }

  Future<void> _start({String? path}) async {
    try {
      await api.introDetect(data.info.id, widget.show, path: path, redoManual: redo);
    } on ApiException catch (e) {
      _snack(e.message);
      return;
    }
    _poll();
  }

  void _snack(String t) => ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(t)));

  Future<void> _edit(Item e) async {
    final a = TextEditingController(text: e.introEnd > 0 ? (_mmss(e.introStart).isEmpty ? '0:00' : _mmss(e.introStart)) : '');
    final b = TextEditingController(text: _mmss(e.introEnd));
    final c = TextEditingController(text: _mmss(e.creditsStart));
    final r = await showDialog<String>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Text('S${e.season}${e.epLabel.isEmpty ? '' : e.epLabel}${e.episodeTitle.isNotEmpty ? ' · ${e.episodeTitle}' : ''}'),
        content: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.start, children: [
          const Text('Minutes:seconds, like 1:05. Empty: none.', style: TextStyle(color: Color(0xFF8B95A5), fontSize: 13)),
          const SizedBox(height: 8),
          Row(children: [
            Expanded(child: TextField(controller: a, decoration: const InputDecoration(labelText: 'Intro from'))),
            const SizedBox(width: 12),
            Expanded(child: TextField(controller: b, decoration: const InputDecoration(labelText: 'to'))),
          ]),
          TextField(controller: c, decoration: const InputDecoration(labelText: 'Credits from')),
        ]),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, 'again'), child: const Text('Find again')),
          TextButton(onPressed: () => Navigator.pop(ctx, 'clear'), child: const Text('Clear')),
          FilledButton(onPressed: () => Navigator.pop(ctx, 'save'), child: const Text('Save')),
        ],
      ),
    );
    if (r == null || !mounted) return;
    if (r == 'again') return _start(path: e.path);
    var x = 0.0, y = 0.0, z = 0.0;
    if (r == 'save') {
      final p = _parse(a.text), q = _parse(b.text), w = _parse(c.text);
      if (p == null || q == null || w == null) return _snack('Use minutes:seconds, like 1:05');
      if (q > 0 && q <= p) return _snack('The intro has to end after it starts');
      (x, y, z) = (p, q, w);
    }
    try {
      await api.introSet(e.path, x, y, z);
      await _reload();
      _snack('Saved');
    } on ApiException catch (err) {
      _snack(err.message);
    }
  }

  @override
  Widget build(BuildContext context) {
    final eps = data.items.where((e) => e.show == widget.show).toList()..sort(episodeOrder);
    final found = eps.where((e) => e.introEnd > 0).length, credits = eps.where((e) => e.creditsStart > 0).length;
    final j = job;
    const dim = TextStyle(color: Color(0xFF8B95A5));
    Widget status = const SizedBox.shrink();
    if (j != null && !mine && running) {
      status = Text('Busy with ${j['title']} — this one can start when it\'s done.', style: dim);
    } else if (j != null && mine) {
      final done = (j['done'] as num? ?? 0).toInt(), total = (j['total'] as num? ?? 0).toInt();
      final phase = '${j['phase'] ?? ''}';
      final log = List<String>.from(j['log'] as List? ?? const []);
      status = Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        Text(
            phase == 'reading'
                ? 'Reading $done of $total${(j['current'] ?? '') != '' ? ' — ${j['current']}' : ''}'
                : phase == 'comparing'
                    ? 'Comparing…'
                    : phase == 'done'
                        ? 'Done'
                        : phase,
            style: dim),
        if (running) Padding(padding: const EdgeInsets.symmetric(vertical: 6), child: LinearProgressIndicator(value: total > 0 ? done / total : null)),
        if (log.isNotEmpty)
          ExpansionTile(
            tilePadding: EdgeInsets.zero,
            title: const Text('Log', style: TextStyle(fontSize: 13)),
            children: [
              Container(
                constraints: const BoxConstraints(maxHeight: 180),
                child: SingleChildScrollView(child: SelectableText(log.join('\n'), style: const TextStyle(fontFamily: 'monospace', fontSize: 11.5))),
              ),
            ],
          ),
      ]);
    }
    return Scaffold(
      appBar: AppBar(title: Text('⏭ Skip intro — ${widget.title}')),
      body: ListView(padding: const EdgeInsets.fromLTRB(16, 8, 16, 32), children: [
        const Text(
            'Finds where each episode\'s intro and end credits are by comparing the sound of the episodes: the theme they share near the start is the intro, near the end the credits. It runs on the server, one series at a time; you can leave this screen.',
            style: dim),
        const SizedBox(height: 8),
        Text(found + credits == 0 ? 'Not looked for yet' : 'Intro in $found of ${eps.length} · credits in $credits'),
        const SizedBox(height: 8),
        Wrap(spacing: 8, runSpacing: 4, crossAxisAlignment: WrapCrossAlignment.center, children: [
          FilledButton.icon(onPressed: running ? null : () => _start(), icon: const Icon(Icons.search), label: const Text('Find intros & credits')),
          if (running && mine) OutlinedButton(onPressed: () async {
            await api.introCancel().catchError((_) {});
            _poll();
          }, child: const Text('Cancel')),
          Row(mainAxisSize: MainAxisSize.min, children: [
            Checkbox(value: redo, onChanged: (v) => setState(() => redo = v ?? false)),
            const Text('also redo the ones set by hand'),
          ]),
        ]),
        status,
        const Divider(height: 24),
        for (final e in eps)
          ListTile(
            dense: true,
            contentPadding: EdgeInsets.zero,
            title: Text('S${e.season}${e.epLabel}${e.episodeTitle.isNotEmpty ? ' · ${e.episodeTitle}' : ''}', maxLines: 1, overflow: TextOverflow.ellipsis),
            subtitle: Text([
              e.introEnd > 0 ? 'intro ${_mmss(e.introStart).isEmpty ? '0:00' : _mmss(e.introStart)}–${_mmss(e.introEnd)}' : 'no intro',
              e.creditsStart > 0 ? 'credits ${_mmss(e.creditsStart)}' : 'no credits',
              if (e.introSource == 'manual') 'set by hand',
            ].join(' · ')),
            trailing: const Icon(Icons.edit_outlined, size: 18),
            onTap: running ? null : () => _edit(e),
          ),
      ]),
    );
  }
}
