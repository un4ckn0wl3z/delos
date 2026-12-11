import 'package:flutter/material.dart';

import '../audio.dart';
import '../util.dart';
import '../widgets.dart';
import 'select.dart';
import 'store.dart';

/// Songs saved on this device, by album. Plays without the server.
class OfflineMusicTab extends StatefulWidget {
  const OfflineMusicTab({super.key, required this.audio});
  final AudioController? audio;

  static List<(String, String, List<OfflineItem>)> albums(List<OfflineItem> songs) {
    final m = <String, List<OfflineItem>>{};
    for (final s in songs) {
      final artist = s.albumArtist.isNotEmpty ? s.albumArtist : (s.artist.isNotEmpty ? s.artist : 'Unknown artist');
      m.putIfAbsent('${artist.toLowerCase()}|${s.album.toLowerCase()}', () => []).add(s);
    }
    final out = [
      for (final v in m.values)
        (
          v.first.album.isNotEmpty ? v.first.album : 'Singles',
          v.first.albumArtist.isNotEmpty ? v.first.albumArtist : (v.first.artist.isNotEmpty ? v.first.artist : 'Unknown artist'),
          v..sort((a, b) => a.disc != b.disc ? a.disc.compareTo(b.disc) : (a.track != b.track ? a.track.compareTo(b.track) : a.label.compareTo(b.label)))
        )
    ]..sort((a, b) => a.$2.toLowerCase() != b.$2.toLowerCase() ? a.$2.toLowerCase().compareTo(b.$2.toLowerCase()) : a.$1.compareTo(b.$1));
    return out;
  }

  @override
  State<OfflineMusicTab> createState() => _OfflineMusicTabState();
}

class _OfflineMusicTabState extends State<OfflineMusicTab> {
  OfflineStore get store => OfflineStore.instance;
  AudioController? get audio => widget.audio;
  final _sel = OfflineSelection();

  @override
  void initState() {
    super.initState();
    _sel.addListener(_changed);
  }

  void _changed() {
    if (mounted) setState(() {});
  }

  @override
  void dispose() {
    _sel.dispose();
    _q.dispose();
    super.dispose();
  }

  Widget _albumRow(BuildContext context, String title, String artist, List<OfflineItem> songs) => ListTile(
          selected: _sel.on && _sel.has(songs),
          selectedTileColor: const Color(0x224A9EFF),
          leading: ClipRRect(
            borderRadius: BorderRadius.circular(6),
            child: SizedBox(
                width: 52,
                height: 52,
                child: selectable(
                    selecting: _sel.on,
                    selected: _sel.has(songs),
                    radius: 6,
                    child: NetImage(songs.firstWhere((s) => s.poster.isNotEmpty, orElse: () => songs.first).poster, placeholder: '♪'))),
          ),
          title: Text(title, maxLines: 1, overflow: TextOverflow.ellipsis),
          subtitle: Text('$artist · ${songs.length} song${songs.length > 1 ? 's' : ''} · ${fmtSize(songs.fold<int>(0, (s, i) => s + i.size))}',
              maxLines: 1, overflow: TextOverflow.ellipsis),
          trailing: _sel.on || audio == null ? null : IconButton(icon: const Icon(Icons.play_arrow), onPressed: () => _play(songs, 0)),
          onTap: _sel.on
              ? () => _sel.toggle(songs)
              : () => Navigator.push(context, MaterialPageRoute(builder: (_) => _OfflineAlbum(title: title, artist: artist, audio: audio))),
        );

  // ---- Albums / Artists / Songs / Playlists, filtered by the search
  static String _mode = 'albums';
  static String _sort = 'artist';
  static const _sorts = {'artist': 'Artist', 'albumArtist': 'Album artist', 'title': 'Title', 'added': 'Recently saved'};
  final _q = TextEditingController();

  bool _match(List<String> fields) {
    final words = _q.text.toLowerCase().split(RegExp(r'\s+')).where((w) => w.isNotEmpty);
    final hay = fields.join(' ').toLowerCase();
    return words.every(hay.contains);
  }

  static String artistOf(OfflineItem s) => s.albumArtist.isNotEmpty ? s.albumArtist : (s.artist.isNotEmpty ? s.artist : 'Unknown artist');

  List<Widget> _body(BuildContext context, List<OfflineItem> done) {
    const dim = TextStyle(color: Color(0xFF8B95A5));
    Widget none(String t) => Padding(padding: const EdgeInsets.all(24), child: Center(child: Text(t, style: dim)));
    switch (_mode) {
      case 'artists':
        final by = <String, List<OfflineItem>>{};
        for (final s in done) {
          by.putIfAbsent(artistOf(s), () => []).add(s);
        }
        final names = by.keys.where((n) => _match([n])).toList()..sort((a, b) => a.toLowerCase().compareTo(b.toLowerCase()));
        if (names.isEmpty) return [none(done.isEmpty ? '' : 'No artist matches')];
        return [
          for (final n in names)
            Builder(builder: (context) {
              final songs = by[n]!;
              final albums = OfflineMusicTab.albums(songs);
              return ListTile(
                selected: _sel.on && _sel.has(songs),
                selectedTileColor: const Color(0x224A9EFF),
                leading: ClipOval(
                  child: SizedBox(
                      width: 48,
                      height: 48,
                      child: selectable(
                          selecting: _sel.on,
                          selected: _sel.has(songs),
                          radius: 24,
                          child: NetImage(songs.firstWhere((s) => s.poster.isNotEmpty, orElse: () => songs.first).poster, placeholder: '♪'))),
                ),
                title: Text(n, maxLines: 1, overflow: TextOverflow.ellipsis),
                subtitle: Text('${albums.length} album${albums.length > 1 ? 's' : ''} · ${songs.length} song${songs.length > 1 ? 's' : ''}'),
                trailing: _sel.on || audio == null
                    ? null
                    : IconButton(icon: const Icon(Icons.play_arrow), onPressed: () => _play([for (final a in albums) ...a.$3], 0)),
                onTap: _sel.on
                    ? () => _sel.toggle(songs)
                    : () => Navigator.push(context, MaterialPageRoute(builder: (_) => _OfflineArtist(artist: n, audio: audio))),
              );
            }),
        ];
      case 'songs':
        final list = done.where((s) => _match([s.label, s.artist, s.album, s.albumArtist])).toList()..sort(_songOrder(_sort));
        if (list.isEmpty) return [none(done.isEmpty ? '' : 'No song matches')];
        return [
          for (var i = 0; i < list.length; i++)
            Builder(builder: (context) {
              final s = list[i];
              final on = audio?.current?.path == 'file:${s.file}';
              return ListTile(
                dense: true,
                selected: on || (_sel.on && _sel.has([s])),
                selectedTileColor: _sel.on ? const Color(0x224A9EFF) : null,
                leading: _sel.on
                    ? Icon(_sel.has([s]) ? Icons.check_circle : Icons.radio_button_unchecked, color: _sel.has([s]) ? const Color(0xFF4A9EFF) : null)
                    : ClipRRect(
                        borderRadius: BorderRadius.circular(4),
                        child: SizedBox(width: 40, height: 40, child: NetImage(s.poster, placeholder: '♪'))),
                title: Text(s.label, maxLines: 1, overflow: TextOverflow.ellipsis),
                subtitle: Text([s.artist.isNotEmpty ? s.artist : artistOf(s), s.album].where((e) => e.isNotEmpty).join(' · '),
                    maxLines: 1, overflow: TextOverflow.ellipsis),
                trailing: Text(s.duration > 0 ? fmtDur(s.duration) : '', style: const TextStyle(fontSize: 12, color: Color(0xFF7D8696))),
                onTap: _sel.on ? () => _sel.toggle([s]) : () => _play(list, i),
              );
            }),
        ];
      case 'playlists':
        final pls = [
          for (final p in store.keptPlaylists)
            (p, store.playlistSongs(p))
        ].where((x) => x.$2.isNotEmpty && _match(['${x.$1['name']}'])).toList();
        if (pls.isEmpty) {
          return [
            none(store.keptPlaylists.isEmpty
                ? 'Your playlists show here once the app has been online: those with songs saved on this device play without the server.'
                : 'None of your playlists has songs saved on this device yet${_q.text.isNotEmpty ? ' (or matches)' : ''}.')
          ];
        }
        return [
          for (final (p, songs) in pls)
            ListTile(
              selected: _sel.on && _sel.has(songs),
              selectedTileColor: const Color(0x224A9EFF),
              leading: ClipRRect(
                borderRadius: BorderRadius.circular(6),
                child: SizedBox(
                    width: 52,
                    height: 52,
                    child: selectable(
                        selecting: _sel.on,
                        selected: _sel.has(songs),
                        radius: 6,
                        child: NetImage(songs.firstWhere((s) => s.poster.isNotEmpty, orElse: () => songs.first).poster, placeholder: '♪'))),
              ),
              title: Text('${p['name']}', maxLines: 1, overflow: TextOverflow.ellipsis),
              subtitle: Text('${songs.length} of ${(p['tracks'] as List? ?? const []).length} songs on this device'),
              trailing: _sel.on || audio == null ? null : IconButton(icon: const Icon(Icons.play_arrow), onPressed: () => _play(songs, 0)),
              onTap: _sel.on
                  ? () => _sel.toggle(songs)
                  : () => Navigator.push(context, MaterialPageRoute(builder: (_) => _OfflineSongs(title: '${p['name']}', songs: () => store.playlistSongs(p), audio: audio))),
            ),
        ];
      default:
        final list = OfflineMusicTab.albums(done).where((a) => _match([a.$1, a.$2])).toList();
        if (list.isEmpty && done.isNotEmpty) return [none('No album matches')];
        return [for (final (title, artist, songs) in list) _albumRow(context, title, artist, songs)];
    }
  }

  static int Function(OfflineItem, OfflineItem) _songOrder(String by) {
    int t(OfflineItem a, OfflineItem b) => a.label.toLowerCase().compareTo(b.label.toLowerCase());
    int al(OfflineItem a, OfflineItem b) {
      final c = a.album.toLowerCase().compareTo(b.album.toLowerCase());
      if (c != 0) return c;
      return a.disc != b.disc ? a.disc.compareTo(b.disc) : (a.track != b.track ? a.track.compareTo(b.track) : t(a, b));
    }

    return switch (by) {
      'title' => t,
      'added' => (a, b) => b.added.compareTo(a.added),
      'albumArtist' => (a, b) {
          final c = artistOf(a).toLowerCase().compareTo(artistOf(b).toLowerCase());
          return c != 0 ? c : al(a, b);
        },
      _ => (a, b) {
          final c = (a.artist.isNotEmpty ? a.artist : artistOf(a)).toLowerCase().compareTo((b.artist.isNotEmpty ? b.artist : artistOf(b)).toLowerCase());
          return c != 0 ? c : al(a, b);
        },
    };
  }

  void _play(List<OfflineItem> songs, int i, {bool shuffled = false}) {
    final a = audio;
    if (a == null) return;
    a.playQueue([for (final s in songs) s.toTrack()], i, shuffled: shuffled);
  }

  @override
  Widget build(BuildContext context) {
    final all = store.music;
    final done = all.where((i) => i.ready).toList();
    final active = all.where((i) => i.status != 'done').toList();
    final failed = active.where((i) => i.status == 'failed').toList();
    final going = active.length - failed.length;
    final size = done.fold<int>(0, (s, i) => s + i.size);
    final albumList = OfflineMusicTab.albums(done);
    if (_sel.on && done.isEmpty) _sel.on = false;
    return Column(children: [
      if (_sel.on) SelectBar(sel: _sel, items: done, files: false),
      Expanded(child: ListView(padding: const EdgeInsets.only(bottom: 32), children: [
      if (!_sel.on) Padding(
        padding: const EdgeInsets.fromLTRB(16, 12, 16, 4),
        child: Row(children: [
          Expanded(
            child: Text(
              done.isEmpty && active.isEmpty
                  ? 'Songs you save appear here and play without internet. In Music, long-press a song or use ⬇ on an album, artist or playlist.'
                  : '${done.length} songs · ${fmtSize(size)}',
              style: const TextStyle(color: Color(0xFF8B95A5)),
            ),
          ),
          if (done.isNotEmpty) IconButton(tooltip: 'Select', icon: const Icon(Icons.checklist), onPressed: _sel.start),
          if (done.isNotEmpty && audio != null) ...[
            IconButton(tooltip: 'Shuffle all', icon: const Icon(Icons.shuffle), onPressed: () => _play(done, 0, shuffled: true)),
            IconButton(tooltip: 'Play all', icon: const Icon(Icons.play_arrow), onPressed: () => _play([for (final a in albumList) ...a.$3], 0)),
          ],
        ]),
      ),
      if (going > 0 && !_sel.on)
        ListTile(
          leading: const SizedBox(width: 24, height: 24, child: CircularProgressIndicator(strokeWidth: 2)),
          title: Text('Saving $going song${going > 1 ? 's' : ''}…'),
          subtitle: LinearProgressIndicator(
              value: active.where((i) => i.status != 'failed').fold<double>(0, (s, i) => s + i.progress) / going, minHeight: 3),
          trailing: IconButton(
            tooltip: 'Cancel',
            icon: const Icon(Icons.close),
            onPressed: () async {
              for (final i in active.where((i) => i.status != 'failed').toList()) {
                await store.remove(i);
              }
            },
          ),
        ),
      for (final f in failed)
        ListTile(
          dense: true,
          leading: const Icon(Icons.error_outline, color: Colors.redAccent),
          title: Text(f.label, maxLines: 1, overflow: TextOverflow.ellipsis),
          subtitle: Text('Failed: ${f.error}', style: const TextStyle(color: Colors.redAccent, fontSize: 12)),
          trailing: Row(mainAxisSize: MainAxisSize.min, children: [
            IconButton(tooltip: 'Retry', icon: const Icon(Icons.refresh), onPressed: () => store.resume(f)),
            IconButton(tooltip: 'Remove', icon: const Icon(Icons.close), onPressed: () => store.remove(f)),
          ]),
        ),
      Padding(
        padding: const EdgeInsets.fromLTRB(16, 4, 16, 4),
        child: TextField(
          controller: _q,
          onChanged: (_) => setState(() {}),
          decoration: InputDecoration(
            isDense: true,
            hintText: 'Search saved songs',
            prefixIcon: const Icon(Icons.search, size: 20),
            suffixIcon: _q.text.isEmpty ? null : IconButton(icon: const Icon(Icons.clear, size: 18), onPressed: () => setState(_q.clear)),
            border: OutlineInputBorder(borderRadius: BorderRadius.circular(10)),
          ),
        ),
      ),
      SingleChildScrollView(
        scrollDirection: Axis.horizontal,
        padding: const EdgeInsets.fromLTRB(16, 4, 16, 4),
        child: Row(children: [
          for (final (k, label) in const [('albums', 'Albums'), ('artists', 'Artists'), ('songs', 'Songs'), ('playlists', 'Playlists')])
            Padding(
              padding: const EdgeInsets.only(right: 8),
              child: ChoiceChip(label: Text(label), selected: _mode == k, onSelected: (_) => setState(() => _mode = k)),
            ),
          if (_mode == 'songs') ...[
            const SizedBox(width: 8),
            DropdownButton<String>(
              value: _sort,
              underline: const SizedBox(),
              items: [for (final e in _sorts.entries) DropdownMenuItem(value: e.key, child: Text(e.value))],
              onChanged: (v) => setState(() => _sort = v ?? 'artist'),
            ),
          ],
        ]),
      ),
      ..._body(context, done),
    ])),
    ]);
  }
}

class _OfflineAlbum extends StatelessWidget {
  const _OfflineAlbum({required this.title, required this.artist, required this.audio});
  final String title, artist;
  final AudioController? audio;

  Future<void> _removeAll(BuildContext context, List<OfflineItem> songs) async {
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('Remove from this device?'),
        content: Text('${songs.length} songs (${fmtSize(songs.fold<int>(0, (s, i) => s + i.size))}) — they stay on the server.'),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Cancel')),
          FilledButton(onPressed: () => Navigator.pop(ctx, true), child: const Text('Remove')),
        ],
      ),
    );
    if (ok != true) return;
    for (final s in songs) {
      await OfflineStore.instance.remove(s);
    }
    if (context.mounted) Navigator.pop(context);
  }

  @override
  Widget build(BuildContext context) => ListenableBuilder(
        listenable: Listenable.merge([OfflineStore.instance, if (audio != null) audio!]),
        builder: (context, _) {
          final songs = OfflineMusicTab.albums(OfflineStore.instance.music.where((i) => i.ready).toList())
                  .where((a) => a.$1 == title && a.$2 == artist)
                  .firstOrNull
                  ?.$3 ??
              const <OfflineItem>[];
          final tracks = [for (final s in songs) s.toTrack()];
          return Scaffold(
            appBar: AppBar(title: Text(title), actions: [
              if (songs.isNotEmpty) IconButton(tooltip: 'Remove from this device', icon: const Icon(Icons.delete_outline), onPressed: () => _removeAll(context, songs)),
            ]),
            body: Column(children: [
              Padding(
                padding: const EdgeInsets.all(16),
                child: Row(children: [
                  Expanded(child: Text('$artist · ${songs.length} songs', style: const TextStyle(color: Color(0xFF8B95A5)))),
                  if (audio != null && songs.isNotEmpty) ...[
                    FilledButton.icon(icon: const Icon(Icons.play_arrow), label: const Text('Play'), onPressed: () => audio!.playQueue(tracks, 0)),
                    const SizedBox(width: 8),
                    OutlinedButton.icon(icon: const Icon(Icons.shuffle), label: const Text('Shuffle'), onPressed: () => audio!.playQueue(tracks, 0, shuffled: true)),
                  ],
                ]),
              ),
              Expanded(
                child: ListView.builder(
                  itemCount: songs.length,
                  itemBuilder: (_, i) {
                    final s = songs[i];
                    final on = audio?.current?.path == 'file:${s.file}';
                    return ListTile(
                      dense: true,
                      selected: on,
                      leading: SizedBox(
                        width: 28,
                        child: on
                            ? const Icon(Icons.graphic_eq, size: 18)
                            : Text(s.track > 0 ? '${s.track}' : '', textAlign: TextAlign.right, style: const TextStyle(color: Color(0xFF7D8696))),
                      ),
                      title: Text(s.label, maxLines: 1, overflow: TextOverflow.ellipsis),
                      subtitle: s.artist.isNotEmpty && s.artist != artist ? Text(s.artist) : null,
                      trailing: Text(s.duration > 0 ? fmtDur(s.duration) : '', style: const TextStyle(fontSize: 12, color: Color(0xFF7D8696))),
                      onTap: audio == null ? null : () => audio!.playQueue(tracks, i),
                      onLongPress: () async {
                        final ok = await showDialog<bool>(
                          context: context,
                          builder: (ctx) => AlertDialog(
                            title: const Text('Remove from this device?'),
                            content: Text('${s.label} — it stays on the server.'),
                            actions: [
                              TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Cancel')),
                              FilledButton(onPressed: () => Navigator.pop(ctx, true), child: const Text('Remove')),
                            ],
                          ),
                        );
                        if (ok == true) await OfflineStore.instance.remove(s);
                      },
                    );
                  },
                ),
              ),
              if (audio != null) MiniPlayer(audio: audio!),
            ]),
          );
        },
      );
}

/// An artist's saved albums.
class _OfflineArtist extends StatelessWidget {
  const _OfflineArtist({required this.artist, required this.audio});
  final String artist;
  final AudioController? audio;

  @override
  Widget build(BuildContext context) => ListenableBuilder(
        listenable: OfflineStore.instance,
        builder: (context, _) {
          final songs = OfflineStore.instance.music.where((i) => i.ready && _OfflineMusicTabState.artistOf(i) == artist).toList();
          final albums = OfflineMusicTab.albums(songs);
          final all = [for (final a in albums) ...a.$3];
          return Scaffold(
            appBar: AppBar(title: Text(artist)),
            body: Column(children: [
              Padding(
                padding: const EdgeInsets.all(16),
                child: Row(children: [
                  Expanded(child: Text('${albums.length} albums · ${all.length} songs', style: const TextStyle(color: Color(0xFF8B95A5)))),
                  if (audio != null && all.isNotEmpty) ...[
                    FilledButton.icon(
                        icon: const Icon(Icons.play_arrow),
                        label: const Text('Play'),
                        onPressed: () => audio!.playQueue([for (final s in all) s.toTrack()], 0)),
                    const SizedBox(width: 8),
                    OutlinedButton.icon(
                        icon: const Icon(Icons.shuffle),
                        label: const Text('Shuffle'),
                        onPressed: () => audio!.playQueue([for (final s in all) s.toTrack()], 0, shuffled: true)),
                  ],
                ]),
              ),
              Expanded(
                child: ListView(children: [
                  for (final (title, a, songs) in albums)
                    ListTile(
                      leading: ClipRRect(
                        borderRadius: BorderRadius.circular(6),
                        child: SizedBox(
                            width: 52, height: 52, child: NetImage(songs.firstWhere((s) => s.poster.isNotEmpty, orElse: () => songs.first).poster, placeholder: '♪')),
                      ),
                      title: Text(title, maxLines: 1, overflow: TextOverflow.ellipsis),
                      subtitle: Text('${songs.length} song${songs.length > 1 ? 's' : ''}${songs.first.year > 0 ? ' · ${songs.first.year}' : ''}'),
                      onTap: () => Navigator.push(context, MaterialPageRoute(builder: (_) => _OfflineAlbum(title: title, artist: a, audio: audio))),
                    ),
                ]),
              ),
              if (audio != null) MiniPlayer(audio: audio!),
            ]),
          );
        },
      );
}

/// A list of saved songs to play (a playlist's, offline).
class _OfflineSongs extends StatelessWidget {
  const _OfflineSongs({required this.title, required this.songs, required this.audio});
  final String title;
  final List<OfflineItem> Function() songs;
  final AudioController? audio;

  @override
  Widget build(BuildContext context) => ListenableBuilder(
        listenable: Listenable.merge([OfflineStore.instance, if (audio != null) audio!]),
        builder: (context, _) {
          final list = songs();
          final tracks = [for (final s in list) s.toTrack()];
          return Scaffold(
            appBar: AppBar(title: Text(title)),
            body: Column(children: [
              Padding(
                padding: const EdgeInsets.all(16),
                child: Row(children: [
                  Expanded(child: Text('${list.length} songs on this device', style: const TextStyle(color: Color(0xFF8B95A5)))),
                  if (audio != null && list.isNotEmpty) ...[
                    FilledButton.icon(icon: const Icon(Icons.play_arrow), label: const Text('Play'), onPressed: () => audio!.playQueue(tracks, 0)),
                    const SizedBox(width: 8),
                    OutlinedButton.icon(icon: const Icon(Icons.shuffle), label: const Text('Shuffle'), onPressed: () => audio!.playQueue(tracks, 0, shuffled: true)),
                  ],
                ]),
              ),
              Expanded(
                child: ListView.builder(
                  itemCount: list.length,
                  itemBuilder: (_, i) {
                    final s = list[i];
                    final on = audio?.current?.path == 'file:${s.file}';
                    return ListTile(
                      dense: true,
                      selected: on,
                      leading: on ? const Icon(Icons.graphic_eq, size: 18) : Text('${i + 1}', style: const TextStyle(color: Color(0xFF7D8696))),
                      title: Text(s.label, maxLines: 1, overflow: TextOverflow.ellipsis),
                      subtitle: Text([s.artist, s.album].where((e) => e.isNotEmpty).join(' · '), maxLines: 1, overflow: TextOverflow.ellipsis),
                      trailing: Text(s.duration > 0 ? fmtDur(s.duration) : '', style: const TextStyle(fontSize: 12, color: Color(0xFF7D8696))),
                      onTap: audio == null ? null : () => audio!.playQueue(tracks, i),
                    );
                  },
                ),
              ),
              if (audio != null) MiniPlayer(audio: audio!),
            ]),
          );
        },
      );
}
