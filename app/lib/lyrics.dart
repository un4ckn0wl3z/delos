import 'dart:io';

import 'package:flutter/material.dart';

import 'audio.dart';
import 'library.dart';
import 'offline/store.dart';
import 'screens/find_lyrics.dart';

/// One timed line of an LRC file.
class LrcLine {
  LrcLine(this.time, this.text);
  final double time;
  final String text;
}

/// Parse LRC text (several stamps per line, [offset:] in ms).
List<LrcLine> parseLrc(String text) {
  var offset = 0.0;
  final out = <LrcLine>[];
  final stamp = RegExp(r'^\[(\d+):(\d+(?:[.:]\d+)?)\]');
  final off = RegExp(r'^\[offset:\s*([+-]?\d+)\]', caseSensitive: false);
  for (final raw in text.replaceAll('\r', '').split('\n')) {
    final om = off.firstMatch(raw);
    if (om != null) {
      offset = int.parse(om.group(1)!) / 1000;
      continue;
    }
    var rest = raw;
    final times = <double>[];
    RegExpMatch? m;
    while ((m = stamp.firstMatch(rest)) != null) {
      times.add(int.parse(m!.group(1)!) * 60 + double.parse(m.group(2)!.replaceAll(':', '.')));
      rest = rest.substring(m.group(0)!.length);
    }
    for (final t in times) {
      out.add(LrcLine((t - offset).clamp(0, double.infinity).toDouble(), rest.trim()));
    }
  }
  out.sort((a, b) => a.time.compareTo(b.time));
  return out;
}

class Lyrics {
  Lyrics(this.synced, this.plain, this.source, {this.trSynced = const [], this.trPlain = '', this.mode = 'orig', this.trLang = ''});
  final List<LrcLine> synced;
  final String plain;
  final String source;
  bool get empty => synced.isEmpty && plain.trim().isEmpty;

  /// A translation an admin had made (the server's subtr.go): the same times as [synced], so
  /// line i of one is line i of the other. [mode]: how the song shows by default —
  /// orig | both | tr; a listener can switch while it plays.
  final List<LrcLine> trSynced;
  final String trPlain;
  final String mode, trLang;
  bool get hasTr => (trSynced.isNotEmpty && trSynced.length == synced.length) || (synced.isEmpty && trPlain.trim().isNotEmpty);

  /// From the server's /api/lyrics answer (or what a saved song kept of it).
  factory Lyrics.fromServer(Map d, String source) {
    final synced = '${d['synced'] ?? ''}';
    final tr = d['tr'] is Map ? d['tr'] as Map : const {};
    final trSynced = '${tr['synced'] ?? ''}';
    return Lyrics(synced.isEmpty ? const [] : parseLrc(synced), '${d['plain'] ?? ''}', source,
        trSynced: trSynced.isEmpty ? const [] : parseLrc(trSynced), trPlain: '${tr['plain'] ?? ''}', mode: '${tr['mode'] ?? 'orig'}', trLang: '${tr['lang'] ?? ''}');
  }
}

final _cache = <String, Lyrics>{};

/// A song saved on this device: its kept lyrics, or the server's (kept now) when there are none
/// yet and the server can be asked — source 'offline' when it couldn't.
final _askedOnce = <String>{}; // saved songs whose lyrics were asked for again this run (a translation since)

Future<Lyrics> _savedLyrics(OfflineItem it, bool refresh) async {
  final online = OfflineStore.instance.api?.settings.server == it.server;
  if (refresh || (it.lyricsSynced.isEmpty && it.lyricsPlain.isEmpty) || (online && _askedOnce.add(it.id))) {
    final api = OfflineStore.instance.api;
    final asked = api != null && api.settings.server == it.server && await OfflineStore.instance.keepLyrics(api, it, refresh: refresh);
    if (!asked && it.lyricsSynced.isEmpty && it.lyricsPlain.isEmpty) return Lyrics(const [], '', 'offline');
  }
  return Lyrics.fromServer({'synced': it.lyricsSynced, 'plain': it.lyricsPlain, if (it.lyricsTr.isNotEmpty) 'tr': it.lyricsTr}, 'saved');
}

/// Lyrics for [t]: the server looks in the .lrc next to the song, its tags and LRCLIB.
/// Songs saved on this device use the lyrics kept with them (no server needed); songs of this
/// device's own folders use a .lrc next to the file.
Future<Lyrics> loadLyrics(AudioController audio, Item t, {bool refresh = false}) async {
  if (!refresh && _cache[t.path] != null) return _cache[t.path]!;
  Lyrics l = Lyrics(const [], '', '');
  final saved = t.path.startsWith('file:') ? null : OfflineStore.instance.downloaded(audio.api.settings.server, t.path);
  if (saved != null) {
    l = await _savedLyrics(saved, refresh);
  } else if (t.path.startsWith('file:')) {
    final f = t.path.substring(5);
    final dot = f.lastIndexOf('.');
    final lrc = File('${dot > 0 ? f.substring(0, dot) : f}.lrc');
    if (await lrc.exists()) {
      final txt = await lrc.readAsString();
      final lines = parseLrc(txt);
      l = Lyrics(lines, lines.isEmpty ? txt : '', 'file');
    } else {
      // a song saved from a server: its lyrics were kept with it (or are fetched now, once)
      final it = OfflineStore.instance.byFile(f);
      if (it != null && it.isServer) l = await _savedLyrics(it, refresh);
    }
  } else {
    try {
      final d = await audio.api.lyrics(t.path, refresh: refresh);
      l = Lyrics.fromServer(d, (d['source'] as String?) ?? '');
    } catch (_) {
      l = Lyrics(const [], '', 'offline'); // couldn't ask: try again next time
    }
  }
  if (l.source != 'offline') _cache[t.path] = l;
  return l;
}

/// Full-screen lyrics that follow the song; tap a line to jump there.
class LyricsView extends StatefulWidget {
  const LyricsView({super.key, required this.audio});
  final AudioController audio;

  @override
  State<LyricsView> createState() => _LyricsViewState();
}

class _LyricsViewState extends State<LyricsView> {
  String? _path;
  Lyrics? _lyr;
  String _mode = 'orig'; // the song's default (the admin's), switched here only while it plays
  bool _loading = false;
  int _idx = -1;
  final _scroll = ScrollController();
  final _keys = <int, GlobalKey>{};
  DateTime _userScroll = DateTime.fromMillisecondsSinceEpoch(0);

  AudioController get audio => widget.audio;

  @override
  void initState() {
    super.initState();
    audio.addListener(_onAudio);
    _onAudio();
  }

  @override
  void dispose() {
    audio.removeListener(_onAudio);
    _scroll.dispose();
    super.dispose();
  }

  void _onAudio() {
    final t = audio.current;
    if (t == null) return;
    if (t.path != _path) {
      _load(t);
      return;
    }
    _follow();
  }

  // a song of the server (or saved from it) whose lyrics this user may look up by hand
  bool _canFind(Item? t) => t != null && !t.path.startsWith('file:') && audio.canFindLyrics(t.path);

  Future<void> _find(Item t) async {
    final changed = await Navigator.of(context).push<bool>(MaterialPageRoute(
        builder: (_) => FindLyricsScreen(api: audio.api, item: t, seconds: audio.duration.inMilliseconds > 0 ? audio.duration.inMilliseconds / 1000 : t.duration, current: _lyr?.source ?? '')));
    if (changed == true && mounted && audio.current?.path == t.path) {
      _cache.remove(t.path);
      _load(t, refresh: true);
    }
  }

  Future<void> _load(Item t, {bool refresh = false}) async {
    _path = t.path;
    setState(() {
      _lyr = null;
      _loading = true;
      _idx = -1;
      _keys.clear();
    });
    final l = await loadLyrics(audio, t, refresh: refresh);
    if (!mounted || _path != t.path) return;
    setState(() {
      _lyr = l;
      _mode = l.hasTr ? l.mode : 'orig';
      _loading = false;
    });
    WidgetsBinding.instance.addPostFrameCallback((_) => _follow(jump: true));
  }

  void _follow({bool jump = false}) {
    final l = _lyr;
    if (l == null || l.synced.isEmpty) return;
    final t = audio.position.inMilliseconds / 1000 + .25;
    var i = -1;
    for (var k = 0; k < l.synced.length && l.synced[k].time <= t; k++) {
      i = k;
    }
    if (i == _idx && !jump) return;
    setState(() => _idx = i);
    if (DateTime.now().difference(_userScroll).inSeconds < 4) return;
    final ctx = _keys[i]?.currentContext;
    if (ctx != null) {
      Scrollable.ensureVisible(ctx, alignment: .4, duration: jump ? Duration.zero : const Duration(milliseconds: 350), curve: Curves.easeOut);
    } else if (_scroll.hasClients && i >= 0) {
      // not built yet (far away): get close first, the next tick lines it up
      final to = (i * 50.0).clamp(0, _scroll.position.maxScrollExtent).toDouble();
      _scroll.jumpTo(to);
      WidgetsBinding.instance.addPostFrameCallback((_) {
        final c = _keys[i]?.currentContext;
        if (c != null && mounted) Scrollable.ensureVisible(c, alignment: .4);
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final t = audio.current;
    final l = _lyr;
    Widget body;
    if (_loading || l == null) {
      body = const Center(child: Text('Looking for lyrics…', style: TextStyle(color: Colors.white54)));
    } else if (l.empty) {
      body = Center(
        child: Column(mainAxisSize: MainAxisSize.min, children: [
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 32),
            child: Text(
                l.source == 'offline'
                    ? 'No lyrics saved with this song yet.\nDelos looks for them the next time the server can be reached.'
                    : 'No lyrics found for this song.',
                textAlign: TextAlign.center,
                style: const TextStyle(color: Colors.white54, height: 1.5)),
          ),
          if (t != null && (!t.path.startsWith('file:') || OfflineStore.instance.byFile(t.path.substring(5))?.isServer == true))
            TextButton(onPressed: () => _load(t, refresh: true), child: Text(l.source == 'offline' ? 'Try again' : 'Search again')),
          if (_canFind(t) && l.source != 'offline')
            TextButton.icon(onPressed: () => _find(t!), icon: const Icon(Icons.manage_search, size: 18), label: const Text('Find lyrics')),
        ]),
      );
    } else if (l.synced.isNotEmpty) {
      body = NotificationListener<UserScrollNotification>(
        onNotification: (_) {
          _userScroll = DateTime.now();
          return false;
        },
        child: ShaderMask(
          shaderCallback: (r) => const LinearGradient(
            begin: Alignment.topCenter,
            end: Alignment.bottomCenter,
            colors: [Colors.transparent, Colors.white, Colors.white, Colors.transparent],
            stops: [0, .15, .8, 1],
          ).createShader(r),
          blendMode: BlendMode.dstIn,
          child: ListView.builder(
            controller: _scroll,
            padding: EdgeInsets.symmetric(horizontal: 24, vertical: MediaQuery.of(context).size.height * .3),
            itemCount: l.synced.length,
            itemBuilder: (context, i) {
              final line = l.synced[i];
              final on = i == _idx;
              final tr = l.hasTr && i < l.trSynced.length ? l.trSynced[i].text : '';
              final main = _mode == 'tr' && tr.isNotEmpty ? tr : line.text;
              return InkWell(
                key: _keys.putIfAbsent(i, () => GlobalKey()),
                borderRadius: BorderRadius.circular(8),
                onTap: () => audio.seek(Duration(milliseconds: (line.time * 1000).round() + 50)),
                child: Padding(
                  padding: const EdgeInsets.symmetric(vertical: 7, horizontal: 4),
                  child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                    AnimatedDefaultTextStyle(
                      duration: const Duration(milliseconds: 250),
                      style: TextStyle(
                        fontSize: main.isEmpty ? 16 : 24,
                        height: 1.3,
                        fontWeight: FontWeight.w700,
                        color: on ? Colors.white : Colors.white30,
                      ),
                      child: Text(main.isEmpty ? '♪' : main),
                    ),
                    if (_mode == 'both' && tr.isNotEmpty)
                      Padding(
                        padding: const EdgeInsets.only(top: 2),
                        child: Text(tr, style: TextStyle(fontSize: 16, height: 1.3, fontWeight: FontWeight.w500, color: on ? Colors.white70 : Colors.white24)),
                      ),
                  ]),
                ),
              );
            },
          ),
        ),
      );
    } else {
      final orig = l.plain.split('\n');
      final tr = l.hasTr ? l.trPlain.split('\n') : const <String>[];
      final paired = tr.length == orig.length;
      body = SingleChildScrollView(
        padding: const EdgeInsets.all(24),
        child: _mode == 'orig' || !l.hasTr
            ? Text(l.plain, style: const TextStyle(fontSize: 17, height: 1.7, color: Color(0xFFD6DBE3)))
            : _mode == 'tr' || !paired
                ? Text(l.trPlain, style: const TextStyle(fontSize: 17, height: 1.7, color: Color(0xFFD6DBE3)))
                : Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                    for (var i = 0; i < orig.length; i++) ...[
                      Text(orig[i], style: const TextStyle(fontSize: 17, height: 1.5, color: Color(0xFFD6DBE3))),
                      if (tr[i].trim().isNotEmpty) Text(tr[i], style: const TextStyle(fontSize: 14, height: 1.4, color: Color(0xFF8B95A5))),
                      const SizedBox(height: 6),
                    ],
                  ]),
      );
    }
    final src = l == null || l.empty
        ? ''
        : '${l.hasTr ? 'Translated (${l.trLang}) · ' : ''}${switch (l.source) { 'lrclib' => 'Lyrics from LRCLIB', 'picked' => 'Lyrics from LRCLIB, chosen by hand', 'manual' => 'Lyrics added by hand', 'file' => 'Lyrics from a .lrc file', _ => 'Lyrics from the file' }}${l.synced.isNotEmpty ? ' · synced' : ''}';
    return Scaffold(
      backgroundColor: const Color(0xFF0E1116),
      appBar: AppBar(
        backgroundColor: Colors.transparent,
        title: t == null
            ? const Text('Lyrics')
            : Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                Text(t.title.isNotEmpty ? t.title : t.name, style: const TextStyle(fontSize: 16)),
                Text(t.artist, style: const TextStyle(fontSize: 12, color: Color(0xFF8B95A5))),
              ]),
        actions: [
          if (l != null && l.hasTr)
            PopupMenuButton<String>(
              icon: const Icon(Icons.translate),
              tooltip: 'Translation',
              initialValue: _mode,
              onSelected: (m) => setState(() {
                _mode = m;
                _idx = -1;
                WidgetsBinding.instance.addPostFrameCallback((_) => _follow(jump: true));
              }),
              itemBuilder: (_) => [
                for (final (k, n) in [('orig', 'Original'), ('both', 'Original + translation'), ('tr', 'Translation only')])
                  CheckedPopupMenuItem(value: k, checked: _mode == k, child: Text(n)),
              ],
            ),
          if (_canFind(t) && l != null && !l.empty)
            IconButton(icon: const Icon(Icons.manage_search), tooltip: 'Wrong lyrics? Find them', onPressed: () => _find(t!)),
          IconButton(icon: Icon(audio.playing ? Icons.pause : Icons.play_arrow), onPressed: audio.toggle),
          IconButton(icon: const Icon(Icons.skip_next), onPressed: audio.next),
        ],
      ),
      body: Column(children: [
        Expanded(child: body),
        if (src.isNotEmpty) Padding(padding: const EdgeInsets.all(8), child: Text(src, style: const TextStyle(fontSize: 11, color: Color(0xFF6F7988)))),
      ]),
    );
  }
}
