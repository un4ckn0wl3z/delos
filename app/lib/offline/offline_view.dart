import 'dart:io';

import 'package:file_picker/file_picker.dart';
import 'package:flutter/material.dart';
import 'package:path_provider/path_provider.dart';
import 'package:permission_handler/permission_handler.dart';

import '../api.dart';
import '../audio.dart';
import '../settings.dart';
import '../util.dart';
import '../widgets.dart';
import 'local_player.dart';
import 'offline_music.dart';
import 'select.dart';
import 'store.dart';

const _typeNames = {'movies': 'Movies', 'tv': 'TV series', 'videos': 'Other videos'};

/// The offline library: ☁️ files downloaded from a server, and 📁 the user's
/// own folders on this device — two clearly separate sections.
class OfflineView extends StatefulWidget {
  const OfflineView({super.key, this.api, required this.settings, this.audio});
  final Api? api;
  final Settings settings;
  /// Plays saved songs (the app's music player when signed in).
  final AudioController? audio;
  @override
  State<OfflineView> createState() => _OfflineViewState();
}

class _OfflineViewState extends State<OfflineView> {
  OfflineStore get store => OfflineStore.instance;
  String folderFilter = '';
  // Select → several at once (downloads / my folders)
  final _selDl = OfflineSelection(), _selFo = OfflineSelection();

  @override
  void dispose() {
    _selDl.dispose();
    _selFo.dispose();
    _qDl.dispose();
    _qFo.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return DefaultTabController(
      length: 3,
      child: Column(children: [
        const TabBar(isScrollable: true, tabs: [
          Tab(icon: Icon(Icons.cloud_download_outlined), text: 'Videos from server'),
          Tab(icon: Icon(Icons.library_music_outlined), text: 'Music'),
          Tab(icon: Icon(Icons.folder_outlined), text: 'My folders'),
        ]),
        Expanded(
          child: ListenableBuilder(
            listenable: Listenable.merge([store, _selDl, _selFo]),
            builder: (context, _) => TabBarView(children: [_downloaded(context), OfflineMusicTab(audio: widget.audio), _folders(context)]),
          ),
        ),
      ]),
    );
  }

  // ---------------------------------------------------------------- downloaded
  Widget _downloaded(BuildContext context) {
    final all = store.downloads.where((i) => !i.isMusic).toList();
    final active = all.where((i) => i.status != 'done').toList();
    final saved = all.where((i) => i.status == 'done').toList();
    if (_kindDl != 'all' && !saved.any((i) => _filter([i], '', _kindDl).isNotEmpty)) _kindDl = 'all';
    final done = _filter(saved, _qDl.text, _kindDl);
    if (_selDl.on && saved.isEmpty) _selDl.on = false;
    return Column(children: [
      if (_selDl.on) SelectBar(sel: _selDl, items: done, files: false),
      Expanded(
        child: ListView(padding: const EdgeInsets.only(bottom: 32), children: [
          if (!_selDl.on)
            Padding(
              padding: const EdgeInsets.fromLTRB(16, 4, 8, 0),
              child: Row(children: [
                Expanded(
                  child: Text(
                    done.isEmpty && active.isEmpty
                        ? (widget.api == null
                            ? 'Movies you save from a Delos server appear here. Sign in to a server to download.'
                            : 'Long-press a movie or episode → "Download to this device" to watch it without internet.')
                        : '${saved.length} saved · ${fmtSize(store.downloadedBytes)} on this device${active.isNotEmpty ? ' · ${active.length} in progress' : ''}',
                    style: const TextStyle(color: Color(0xFF8B95A5)),
                  ),
                ),
                if (done.isNotEmpty) TextButton.icon(onPressed: _selDl.start, icon: const Icon(Icons.checklist), label: const Text('Select')),
              ]),
            ),
          if (!_selDl.on) for (final it in active) _progressTile(it),
          if (saved.length > 1) _filterBar(_qDl, _kindDl, (k) => _kindDl = k, saved),
          if (done.isNotEmpty) _grid(context, done, _selDl),
          if (done.isEmpty && saved.isNotEmpty)
            const Padding(padding: EdgeInsets.all(24), child: Center(child: Text('Nothing matches', style: TextStyle(color: Color(0xFF8B95A5))))),
        ]),
      ),
    ]);
  }

  Widget _progressTile(OfflineItem it) {
    final failed = it.status == 'failed';
    return ListTile(
      leading: ClipRRect(borderRadius: BorderRadius.circular(4), child: SizedBox(width: 40, height: 60, child: NetImage(it.poster, placeholder: '☁️'))),
      title: Text(it.label, maxLines: 1, overflow: TextOverflow.ellipsis),
      subtitle: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        const SizedBox(height: 4),
        LinearProgressIndicator(value: it.status == 'queued' ? null : it.progress, minHeight: 3, color: failed ? Colors.redAccent : null),
        const SizedBox(height: 3),
        Text(
          failed
              ? 'Failed: ${it.error}'
              : '${{'queued': 'Waiting', 'downloading': 'Downloading', 'paused': 'Paused'}[it.status] ?? it.status} · ${(it.progress * 100).toStringAsFixed(0)}%${it.size > 0 ? ' of ${fmtSize(it.size)}' : ''}',
          style: TextStyle(fontSize: 12, color: failed ? Colors.redAccent : const Color(0xFF9AA3B2)),
        ),
      ]),
      trailing: Row(mainAxisSize: MainAxisSize.min, children: [
        if (it.status == 'downloading')
          IconButton(tooltip: 'Pause', icon: const Icon(Icons.pause), onPressed: () => store.pause(it))
        else if (it.status == 'paused' || failed)
          IconButton(tooltip: failed ? 'Retry' : 'Resume', icon: Icon(failed ? Icons.refresh : Icons.play_arrow), onPressed: () => store.resume(it)),
        IconButton(tooltip: 'Cancel', icon: const Icon(Icons.close), onPressed: () => store.remove(it)),
      ]),
    );
  }

  // ---------------------------------------------------------------- my folders
  Widget _folders(BuildContext context) {
    final folders = store.folders.values.toList()..sort((a, b) => a.name.toLowerCase().compareTo(b.name.toLowerCase()));
    if (folderFilter.isNotEmpty && !store.folders.containsKey(folderFilter)) folderFilter = '';
    final inFolder = store.folderItems(folderFilter.isEmpty ? null : folderFilter);
    if (_kindFo != 'all' && !inFolder.any((i) => _filter([i], '', _kindFo).isNotEmpty)) _kindFo = 'all';
    final items = _filter(inFolder, _qFo.text, _kindFo);
    if (_selFo.on && inFolder.isEmpty) _selFo.on = false;
    return Column(children: [
      if (_selFo.on) SelectBar(sel: _selFo, items: items, files: true),
      Expanded(child: ListView(padding: const EdgeInsets.only(bottom: 32), children: [
      if (!_selFo.on) Padding(
        padding: const EdgeInsets.fromLTRB(16, 12, 8, 0),
        child: Row(children: [
          Expanded(
            child: Text(
              folders.isEmpty ? 'Add a folder of your own videos on this device.' : '${inFolder.length} videos in ${folders.length} folder${folders.length > 1 ? 's' : ''}',
              style: const TextStyle(color: Color(0xFF8B95A5)),
            ),
          ),
          if (inFolder.isNotEmpty) TextButton.icon(onPressed: _selFo.start, icon: const Icon(Icons.checklist), label: const Text('Select')),
          FilledButton.tonalIcon(onPressed: () => _addFolder(context), icon: const Icon(Icons.create_new_folder_outlined), label: const Text('Add folder')),
        ]),
      ),
      if (folders.isNotEmpty && !store.canScrape)
        const Card(
          margin: EdgeInsets.fromLTRB(16, 12, 16, 0),
          child: ListTile(
            leading: Icon(Icons.info_outline),
            title: Text('No posters yet'),
            subtitle: Text('Sign in to a server, or add your own TMDB key in Offline settings (⚙), to fetch posters and details for your folders.'),
          ),
        ),
      for (final f in folders) _folderTile(context, f),
      if (folders.length > 1)
        Padding(
          padding: const EdgeInsets.fromLTRB(16, 8, 16, 0),
          child: Wrap(spacing: 8, children: [
            ChoiceChip(label: const Text('All'), selected: folderFilter.isEmpty, onSelected: (_) => setState(() => folderFilter = '')),
            for (final f in folders) ChoiceChip(label: Text(f.name), selected: folderFilter == f.id, onSelected: (_) => setState(() => folderFilter = f.id)),
          ]),
        ),
      if (inFolder.length > 1) _filterBar(_qFo, _kindFo, (k) => _kindFo = k, inFolder),
      if (items.isNotEmpty) _grid(context, items, _selFo),
      if (items.isEmpty && inFolder.isNotEmpty)
        const Padding(padding: EdgeInsets.all(24), child: Center(child: Text('Nothing matches', style: TextStyle(color: Color(0xFF8B95A5))))),
    ])),
    ]);
  }

  Widget _folderTile(BuildContext context, LocalFolder f) {
    final n = store.folderItems(f.id).length;
    final busy = store.scanning.contains(f.id);
    return ListTile(
      leading: const Icon(Icons.folder),
      title: Text(f.name),
      subtitle: Text('${_typeNames[f.type] ?? f.type} · $n videos${busy ? ' · scanning…' : ''}\n${f.path}', maxLines: 2, overflow: TextOverflow.ellipsis, style: const TextStyle(fontSize: 12)),
      isThreeLine: true,
      trailing: busy
          ? const SizedBox(width: 20, height: 20, child: CircularProgressIndicator(strokeWidth: 2))
          : PopupMenuButton<String>(
              onSelected: (v) async {
                if (v == 'scan') store.scanFolder(f.id);
                if (v == 'refresh') store.scanFolder(f.id, refresh: true);
                if (v == 'remove') store.removeFolder(f);
                if (v.startsWith('type:')) store.setFolderType(f, v.substring(5));
              },
              itemBuilder: (_) => [
                const PopupMenuItem(value: 'scan', child: Text('Scan for new files')),
                const PopupMenuItem(value: 'refresh', child: Text('Rescan & refresh metadata')),
                for (final t in _typeNames.entries.where((e) => e.key != f.type)) PopupMenuItem(value: 'type:${t.key}', child: Text('Treat as ${t.value}')),
                const PopupMenuItem(value: 'remove', child: Text('Remove from app (files stay)')),
              ],
            ),
    );
  }

  Future<void> _addFolder(BuildContext context) async {
    final messenger = ScaffoldMessenger.of(context);
    String? path;
    if (Platform.isIOS) {
      // iOS: the app's own folder, visible in the Files app (On My iPhone → Delos)
      final docs = await getApplicationDocumentsDirectory();
      final d = Directory('${docs.path}/My Videos');
      await d.create(recursive: true);
      path = d.path;
      messenger.showSnackBar(const SnackBar(
        duration: Duration(seconds: 8),
        content: Text('Put videos in Files → On My iPhone → Delos → My Videos, then rescan.'),
      ));
    } else {
      if (Platform.isAndroid) {
        final st = await [Permission.videos, Permission.storage].request();
        if (!(st[Permission.videos]?.isGranted ?? false) && !(st[Permission.storage]?.isGranted ?? false)) {
          messenger.showSnackBar(const SnackBar(content: Text('Allow access to videos so the app can read your folder')));
          if (st.values.any((s) => s.isPermanentlyDenied)) openAppSettings();
          return;
        }
      }
      path = await FilePicker.platform.getDirectoryPath(dialogTitle: 'Choose a folder of videos');
    }
    if (path == null || path.isEmpty || !context.mounted) return;
    final type = await showDialog<String>(
      context: context,
      builder: (ctx) => SimpleDialog(
        title: const Text('What is in this folder?'),
        children: [
          for (final t in _typeNames.entries)
            SimpleDialogOption(onPressed: () => Navigator.pop(ctx, t.key), child: Padding(padding: const EdgeInsets.symmetric(vertical: 6), child: Text(t.value))),
        ],
      ),
    );
    if (type == null) return;
    await store.addFolder(path, type);
  }

  // ---------------------------------------------------------------- grid
  Widget _grid(BuildContext context, List<OfflineItem> items, OfflineSelection sel) {
    // episodes of a show become one card; cards in the chosen order
    final cards = <(String, int, int, int, Widget)>[]; // name, year, added, size, card
    final shows = <String, List<OfflineItem>>{};
    final singles = <OfflineItem>[];
    for (final it in items) {
      if (it.kind == 'episode' && it.show.isNotEmpty) {
        shows.putIfAbsent('${it.source}|${it.folderId}|${it.show.toLowerCase()}', () => []).add(it);
      } else {
        singles.add(it);
      }
    }
    for (final eps in shows.values) {
      eps.sort((a, b) => a.season != b.season ? a.season.compareTo(b.season) : a.episode.compareTo(b.episode));
      final first = eps.first;
      cards.add((
        first.show.toLowerCase(),
        first.year,
        eps.fold<int>(0, (m, e) => e.added > m ? e.added : m),
        eps.fold<int>(0, (s, e) => s + e.size),
        selectable(
        selecting: sel.on,
        selected: sel.has(eps),
        child: PosterCard(
          title: first.show,
          subtitle: '${eps.length} episode${eps.length > 1 ? 's' : ''}',
          image: first.poster,
          badge: first.isServer ? '📥' : '📁',
          onTap: sel.on
              ? () => sel.toggle(eps)
              : () => Navigator.push(context, MaterialPageRoute(builder: (_) => _ShowScreen(eps: eps, api: widget.api, settings: widget.settings))),
        ),
      )));
    }
    for (final it in singles) {
      cards.add((it.label.toLowerCase(), it.year, it.added, it.size, selectable(
        selecting: sel.on,
        selected: sel.has([it]),
        child: PosterCard(
          title: it.label,
          subtitle: [if (it.year > 0) '${it.year}', fmtSize(it.size)].join(' · '),
          image: it.poster,
          progress: it.fraction,
          badge: it.isServer ? '📥' : '📁',
          onTap: sel.on ? () => sel.toggle([it]) : () => playLocal(context, it, api: widget.api, settings: widget.settings),
          onLongPress: sel.on ? null : () => localItemMenu(context, it, api: widget.api, settings: widget.settings),
        ),
      )));
    }
    cards.sort((a, b) => switch (_sort) {
          'year' => b.$2 != a.$2 ? b.$2.compareTo(a.$2) : a.$1.compareTo(b.$1),
          'added' => b.$3.compareTo(a.$3),
          'size' => b.$4.compareTo(a.$4),
          _ => a.$1.compareTo(b.$1),
        });
    return CardGrid(shrink: true, children: [for (final c in cards) c.$5]);
  }

  // ---------------------------------------------------------------- search, kinds, order
  static String _sort = 'name';
  static const _sorts = {'name': 'Name', 'year': 'Year', 'added': 'Recently saved', 'size': 'Size'};
  final _qDl = TextEditingController(), _qFo = TextEditingController();
  String _kindDl = 'all', _kindFo = 'all';

  /// What a search, a kind (movies / series / continue watching) leaves.
  List<OfflineItem> _filter(List<OfflineItem> items, String q, String kind) {
    final words = q.toLowerCase().split(RegExp(r'\s+')).where((w) => w.isNotEmpty).toList();
    return items.where((i) {
      if (kind == 'movies' && i.kind == 'episode') return false;
      if (kind == 'series' && i.kind != 'episode') return false;
      if (kind == 'continue' && !(i.pos > 0 && i.fraction < .95)) return false;
      if (words.isEmpty) return true;
      final hay = '${i.label} ${i.show} ${i.title} ${i.episodeTitle} ${i.year > 0 ? i.year : ''} ${i.genres.join(' ')}'.toLowerCase();
      return words.every(hay.contains);
    }).toList();
  }

  Widget _filterBar(TextEditingController q, String kind, void Function(String) onKind, List<OfflineItem> all) {
    final hasEps = all.any((i) => i.kind == 'episode'), hasOther = all.any((i) => i.kind != 'episode');
    return Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
      Padding(
        padding: const EdgeInsets.fromLTRB(16, 4, 16, 4),
        child: TextField(
          controller: q,
          onChanged: (_) => setState(() {}),
          decoration: InputDecoration(
            isDense: true,
            hintText: 'Search saved videos',
            prefixIcon: const Icon(Icons.search, size: 20),
            suffixIcon: q.text.isEmpty ? null : IconButton(icon: const Icon(Icons.clear, size: 18), onPressed: () => setState(q.clear)),
            border: OutlineInputBorder(borderRadius: BorderRadius.circular(10)),
          ),
        ),
      ),
      SingleChildScrollView(
        scrollDirection: Axis.horizontal,
        padding: const EdgeInsets.fromLTRB(16, 2, 16, 4),
        child: Row(children: [
          for (final (k, label) in [
            ('all', 'All'),
            if (hasEps && hasOther) ('movies', 'Movies'),
            if (hasEps && hasOther) ('series', 'Series'),
            if (all.any((i) => i.pos > 0 && i.fraction < .95)) ('continue', 'Continue watching'),
          ])
            Padding(
              padding: const EdgeInsets.only(right: 8),
              child: ChoiceChip(label: Text(label), selected: kind == k, onSelected: (_) => setState(() => onKind(k))),
            ),
          const SizedBox(width: 4),
          const Icon(Icons.sort, size: 18, color: Color(0xFF8B95A5)),
          const SizedBox(width: 6),
          DropdownButton<String>(
            value: _sort,
            underline: const SizedBox(),
            items: [for (final e in _sorts.entries) DropdownMenuItem(value: e.key, child: Text(e.value))],
            onChanged: (v) => setState(() => _sort = v ?? 'name'),
          ),
        ]),
      ),
    ]);
  }
}

Future<void> playLocal(BuildContext context, OfflineItem it, {Api? api, Settings? settings, bool startOver = false}) =>
    Navigator.push(context, MaterialPageRoute(builder: (_) => LocalPlayerScreen(item: it, api: api, settings: settings, startOver: startOver)));

Future<void> localItemMenu(BuildContext context, OfflineItem it, {Api? api, Settings? settings}) async {
  final store = OfflineStore.instance;
  final a = await showModalBottomSheet<String>(
    context: context,
    showDragHandle: true,
    isScrollControlled: true,
    useSafeArea: true,
    builder: (ctx) => SheetBody(
      child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.stretch, children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(20, 0, 20, 4),
          child: Text(it.label, maxLines: 2, overflow: TextOverflow.ellipsis, style: Theme.of(ctx).textTheme.titleMedium),
        ),
        Padding(
          padding: const EdgeInsets.fromLTRB(20, 0, 20, 8),
          child: Text(it.isServer ? '☁️ Downloaded from ${it.libName.isNotEmpty ? it.libName : 'the server'}' : '📁 ${it.file}',
              maxLines: 2, overflow: TextOverflow.ellipsis, style: const TextStyle(fontSize: 12, color: Color(0xFF8B95A5))),
        ),
        if (it.ready || !it.isServer)
          ListTile(leading: const Icon(Icons.play_arrow), title: Text(it.pos > 0 ? 'Resume from ${fmtDur(it.pos)}' : 'Play'), onTap: () => Navigator.pop(ctx, 'play')),
        if (it.pos > 0) ListTile(leading: const Icon(Icons.replay), title: const Text('Start over'), onTap: () => Navigator.pop(ctx, 'restart')),
        if (!it.isServer && it.kind != 'video')
          ListTile(leading: const Icon(Icons.refresh), title: const Text('Refresh metadata'), onTap: () => Navigator.pop(ctx, 'meta')),
        ListTile(
          leading: const Icon(Icons.delete_outline, color: Colors.redAccent),
          title: Text(it.isServer ? 'Remove from this device' : 'Delete the file…'),
          subtitle: Text(it.isServer ? 'Frees ${fmtSize(it.size)} — it stays on the server' : 'Deletes it from your folder (${fmtSize(it.size)})'),
          onTap: () => Navigator.pop(ctx, 'delete'),
        ),
      ]),
    ),
  );
  if (a == null || !context.mounted) return;
  switch (a) {
    case 'play':
      await playLocal(context, it, api: api, settings: settings);
    case 'restart':
      await playLocal(context, it, api: api, settings: settings, startOver: true);
    case 'meta':
      await store.refreshMeta(it);
    case 'delete':
      if (!it.isServer) {
        final ok = await showDialog<bool>(
          context: context,
          builder: (ctx) => AlertDialog(
            title: const Text('Delete the file?'),
            content: Text('${it.file}\nwill be deleted from this device. This cannot be undone.'),
            actions: [
              TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Cancel')),
              FilledButton(style: FilledButton.styleFrom(backgroundColor: Colors.redAccent), onPressed: () => Navigator.pop(ctx, true), child: const Text('Delete')),
            ],
          ),
        );
        if (ok != true) return;
      }
      await store.remove(it);
  }
}

class _ShowScreen extends StatelessWidget {
  const _ShowScreen({required this.eps, this.api, required this.settings});
  final List<OfflineItem> eps;
  final Api? api;
  final Settings settings;
  @override
  Widget build(BuildContext context) {
    final first = eps.first;
    return Scaffold(
      appBar: AppBar(title: Text(first.show)),
      body: ListenableBuilder(
        listenable: OfflineStore.instance,
        builder: (context, _) {
          final live = eps.where((e) => OfflineStore.instance.items.containsKey(e.id)).toList();
          return ListView(children: [
            if (first.overview.isNotEmpty) Padding(padding: const EdgeInsets.all(16), child: Text(first.overview, style: const TextStyle(height: 1.5))),
            for (final e in live)
              InkWell(
                onTap: () => playLocal(context, e, api: api, settings: settings),
                onLongPress: () => localItemMenu(context, e, api: api, settings: settings),
                child: Padding(
                  padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 8),
                  child: Row(children: [
                    ClipRRect(
                      borderRadius: BorderRadius.circular(6),
                      child: SizedBox(
                        width: 140,
                        height: 79,
                        child: Stack(fit: StackFit.expand, children: [NetImage(e.still.isNotEmpty ? e.still : e.backdrop, placeholder: 'E${e.episode}'), ProgressStrip(e.fraction)]),
                      ),
                    ),
                    const SizedBox(width: 12),
                    Expanded(
                      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                        Text('S${e.season}E${e.episode}${e.episodeTitle.isNotEmpty ? ' · ${e.episodeTitle}' : ''}', style: const TextStyle(fontWeight: FontWeight.w500)),
                        Text('${e.isServer ? '📥 downloaded' : '📁 my folder'} · ${fmtSize(e.size)}', style: const TextStyle(fontSize: 12, color: Color(0xFF7D8696))),
                      ]),
                    ),
                  ]),
                ),
              ),
          ]);
        },
      ),
    );
  }
}

/// Offline settings: own TMDB key (for folders when not signed in), Wi-Fi only.
Future<void> offlineSettings(BuildContext context, Settings s) async {
  final key = TextEditingController(text: s.tmdbKey);
  final lang = TextEditingController(text: s.tmdbLang);
  var wifi = s.wifiOnly;
  var dir = s.offlineDir;
  var playSave = s.playSaveAll;
  final choices = await OfflineStore.downloadDirChoices();
  final desktop = Platform.isWindows || Platform.isLinux || Platform.isMacOS;
  if (!context.mounted) return;
  await showDialog(
    context: context,
    builder: (ctx) => StatefulBuilder(
      builder: (ctx, set) => AlertDialog(
        title: const Text('Offline settings'),
        content: SingleChildScrollView(
          child: Column(mainAxisSize: MainAxisSize.min, children: [
            SwitchListTile(
              contentPadding: EdgeInsets.zero,
              value: wifi,
              onChanged: (v) => set(() => wifi = v),
              title: const Text('Download on Wi-Fi only'),
            ),
            if (s.playSaveAllowed)
              SwitchListTile(
                contentPadding: EdgeInsets.zero,
                value: playSave,
                onChanged: (v) => set(() => playSave = v),
                title: const Text('Save while playing'),
                subtitle: const Text('Everything you play from the server is also saved to this device, '
                    'so the next time it plays from here. Or use "Play and save offline" on one film or album.'),
              ),
            const SizedBox(height: 4),
            const Align(alignment: Alignment.centerLeft, child: Text('Save downloads to', style: TextStyle(fontSize: 12, color: Color(0xFF8B95A5)))),
            for (final (label, path) in choices)
              ListTile(
                dense: true,
                contentPadding: EdgeInsets.zero,
                leading: Icon(dir == path ? Icons.radio_button_checked : Icons.radio_button_off, size: 20),
                title: Text(label),
                subtitle: path.isEmpty ? null : Text(path, style: const TextStyle(fontSize: 11)),
                onTap: () => set(() => dir = path),
              ),
            if (desktop || (dir.isNotEmpty && !choices.any((c) => c.$2 == dir)))
              ListTile(
                dense: true,
                contentPadding: EdgeInsets.zero,
                leading: Icon(dir.isNotEmpty && !choices.any((c) => c.$2 == dir) ? Icons.radio_button_checked : Icons.radio_button_off, size: 20),
                title: const Text('Another folder…'),
                subtitle: dir.isNotEmpty && !choices.any((c) => c.$2 == dir) ? Text(dir, style: const TextStyle(fontSize: 11)) : null,
                onTap: desktop
                    ? () async {
                        final p = await FilePicker.platform.getDirectoryPath(dialogTitle: 'Save downloads to');
                        if (p != null && p.isNotEmpty) set(() => dir = p);
                      }
                    : null,
              ),
            const Text('New downloads go here; ones already saved stay where they are.', style: TextStyle(fontSize: 11, color: Color(0xFF8B95A5))),
            const SizedBox(height: 8),
            const SizedBox(height: 8),
            TextField(
              controller: key,
              decoration: const InputDecoration(
                labelText: 'TMDB API key (optional)',
                helperText: 'For posters of your own folders when you are not signed in to a server.',
                helperMaxLines: 3,
              ),
            ),
            TextField(controller: lang, decoration: const InputDecoration(labelText: 'Metadata language (e.g. th-TH)')),
          ]),
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx), child: const Text('Cancel')),
          FilledButton(
            onPressed: () {
              s.tmdbKey = key.text;
              s.tmdbLang = lang.text.isEmpty ? 'en-US' : lang.text;
              s.wifiOnly = wifi;
              s.playSaveAll = playSave;
              s.offlineDir = dir;
              Navigator.pop(ctx);
            },
            child: const Text('Save'),
          ),
        ],
      ),
    ),
  );
  key.dispose();
  lang.dispose();
}
