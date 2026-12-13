import 'package:flutter/material.dart';

import '../api.dart';
import '../library.dart';
import '../util.dart';

/// Admins / editors: search LRCLIB by hand for a song whose tags don't match the original
/// (a Thai or translated title, "Track 01", a typo) and keep the right lyrics for everyone.
/// Pops true when the song's lyrics changed.
class FindLyricsScreen extends StatefulWidget {
  const FindLyricsScreen({super.key, required this.api, required this.item, required this.seconds, this.current = ''});
  final Api api;
  final Item item;
  final double seconds; // the song's length: results of the same length come first
  final String current; // the song's lyrics source now ('picked' / 'manual' can be removed)

  @override
  State<FindLyricsScreen> createState() => _FindLyricsScreenState();
}

class _FindLyricsScreenState extends State<FindLyricsScreen> {
  late final _title = TextEditingController(text: widget.item.title.isNotEmpty ? widget.item.title : widget.item.name);
  late final _artist = TextEditingController(text: widget.item.artist.isNotEmpty ? widget.item.artist : widget.item.albumArtist);
  List<Map>? _res;
  String _err = '';
  bool _busy = false;
  int _open = -1;

  @override
  void initState() {
    super.initState();
    _search();
  }

  @override
  void dispose() {
    _title.dispose();
    _artist.dispose();
    super.dispose();
  }

  double _off(Map h) {
    final d = (h['duration'] as num?)?.toDouble() ?? 0;
    return widget.seconds > 0 && d > 0 ? (d - widget.seconds).abs() : 999;
  }

  bool _instr(Map h) => h['instrumental'] == true;
  bool _synced(Map h) => '${h['synced'] ?? ''}'.isNotEmpty;

  Future<void> _search() async {
    final title = _title.text.trim(), artist = _artist.text.trim();
    if (title.isEmpty && artist.isEmpty) return;
    FocusManager.instance.primaryFocus?.unfocus();
    setState(() {
      _busy = true;
      _err = '';
      _open = -1;
    });
    try {
      final list = await widget.api.lyricsSearch(widget.item.path, title, artist);
      // words before instrumentals, the same length as this song, synced before plain
      int b(bool v) => v ? 1 : 0;
      list.sort((a, c) {
        final x = b(_instr(a)) - b(_instr(c));
        if (x != 0) return x;
        final n = b(_off(c) <= 3) - b(_off(a) <= 3);
        if (n != 0) return n;
        final s = b(_synced(c)) - b(_synced(a));
        return s != 0 ? s : _off(a).compareTo(_off(c));
      });
      if (mounted) setState(() => _res = list);
    } catch (e) {
      if (mounted) setState(() => _err = '$e');
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _save(String text, {String pick = ''}) async {
    setState(() => _busy = true);
    try {
      await widget.api.lyricsEdit(widget.item.path, text, pick: pick);
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(text.isEmpty ? 'Back to the lyrics found automatically' : 'Lyrics saved')));
      Navigator.of(context).pop(true);
    } catch (e) {
      if (!mounted) return;
      setState(() => _busy = false);
      ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text('$e')));
    }
  }

  static String _plainOf(Map h) {
    final p = '${h['plain'] ?? ''}';
    if (p.isNotEmpty) return p;
    return '${h['synced'] ?? ''}'.split('\n').map((l) => l.replaceFirst(RegExp(r'^(\[[^\]]*\])+'), '').trim()).join('\n').trim();
  }

  @override
  Widget build(BuildContext context) {
    final res = _res;
    const dim = TextStyle(color: Color(0xFF8B95A5), fontSize: 12.5);
    return Scaffold(
      backgroundColor: const Color(0xFF0E1116),
      appBar: AppBar(
        backgroundColor: Colors.transparent,
        title: const Text('Find lyrics'),
        actions: [
          if (widget.current == 'picked' || widget.current == 'manual')
            TextButton(onPressed: _busy ? null : () => _save(''), child: const Text('Remove mine')),
        ],
      ),
      body: Column(children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(16, 4, 16, 8),
          child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
            Text('Search LRCLIB with the song\'s original title and artist. What you pick is kept by the server, for everyone.', style: dim),
            const SizedBox(height: 10),
            TextField(controller: _title, textInputAction: TextInputAction.next, decoration: const InputDecoration(labelText: 'Title', isDense: true)),
            const SizedBox(height: 8),
            TextField(controller: _artist, textInputAction: TextInputAction.search, onSubmitted: (_) => _search(), decoration: const InputDecoration(labelText: 'Artist', isDense: true)),
            const SizedBox(height: 10),
            FilledButton.icon(onPressed: _busy ? null : _search, icon: const Icon(Icons.search), label: const Text('Search')),
          ]),
        ),
        if (_busy) const LinearProgressIndicator(minHeight: 2),
        Expanded(
          child: _err.isNotEmpty
              ? Center(child: Padding(padding: const EdgeInsets.all(24), child: Text(_err, textAlign: TextAlign.center, style: dim)))
              : res == null
                  ? const SizedBox()
                  : res.isEmpty
                      ? Center(child: Text('Nothing found. Try the original title alone, or fewer words.', style: dim, textAlign: TextAlign.center))
                      : ListView.builder(
                          padding: const EdgeInsets.fromLTRB(12, 4, 12, 24),
                          itemCount: res.length,
                          itemBuilder: (context, i) {
                            final h = res[i];
                            final d = (h['duration'] as num?)?.toDouble() ?? 0;
                            final same = _off(h) <= 3;
                            final words = _plainOf(h);
                            final lines = words.split('\n');
                            return Card(
                              color: const Color(0xFF151A22),
                              margin: const EdgeInsets.symmetric(vertical: 4),
                              child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
                                ListTile(
                                  onTap: () => setState(() => _open = _open == i ? -1 : i),
                                  title: Text('${h['track'] ?? ''}', style: const TextStyle(fontWeight: FontWeight.w600)),
                                  subtitle: Text([h['artist'], h['album']].where((x) => '${x ?? ''}'.isNotEmpty).join(' · '), style: dim),
                                  trailing: Column(mainAxisAlignment: MainAxisAlignment.center, crossAxisAlignment: CrossAxisAlignment.end, children: [
                                    Row(mainAxisSize: MainAxisSize.min, children: [
                                      if (same) const Padding(padding: EdgeInsets.only(right: 4), child: Icon(Icons.check_circle, size: 14, color: Color(0xFF6FD08C))),
                                      Text(d > 0 ? fmtTime(d) : '', style: dim),
                                    ]),
                                    Text(_instr(h) ? 'instrumental' : _synced(h) ? 'synced' : 'plain', style: dim),
                                  ]),
                                ),
                                if (_open == i)
                                  Padding(
                                    padding: const EdgeInsets.fromLTRB(16, 0, 16, 12),
                                    child: _instr(h)
                                        ? Text('Instrumental — no words to use.', style: dim)
                                        : Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                                            Text(lines.take(14).join('\n') + (lines.length > 14 ? '\n…' : ''), style: const TextStyle(color: Color(0xFFCFD6E0), height: 1.55)),
                                            const SizedBox(height: 10),
                                            FilledButton(
                                              onPressed: _busy
                                                  ? null
                                                  : () => _save(_synced(h) ? '${h['synced']}' : '${h['plain']}',
                                                      pick: [h['artist'], h['track']].where((x) => '${x ?? ''}'.isNotEmpty).join(' – ')),
                                              child: const Text('Use these'),
                                            ),
                                          ]),
                                  ),
                              ]),
                            );
                          },
                        ),
        ),
      ]),
    );
  }
}
