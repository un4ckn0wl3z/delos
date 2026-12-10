import 'package:flutter/material.dart';

import '../library.dart';
import '../offline/store.dart';
import '../widgets.dart';
import 'home_screen.dart';
import 'playlists.dart';
import 'remote.dart';

/// Save songs to this device (needs the "offline" permission).
Future<void> saveMusic(BuildContext context, AppCtx app, List<Item> tracks) async {
  final messenger = ScaffoldMessenger.of(context);
  final n = await OfflineStore.instance.downloadMusic(app.api, tracks);
  messenger.showSnackBar(SnackBar(
    content: Text(n == 0 ? 'Already on this device' : 'Saving $n song${n > 1 ? 's' : ''} — see Offline → Music'),
  ));
}

bool isSaved(AppCtx app, Item t) => OfflineStore.instance.downloaded(app.api.settings.server, t.path) != null;

/// Play next / add to queue, for several songs (album, artist, playlist).
Future<void> queueMenu(BuildContext context, AppCtx app, List<Item> tracks) async {
  if (tracks.isEmpty) return;
  final a = await showModalBottomSheet<String>(
    context: context,
    showDragHandle: true,
    isScrollControlled: true,
    useSafeArea: true,
    builder: (ctx) => SheetBody(
      child: Column(mainAxisSize: MainAxisSize.min, children: [
        ListTile(leading: const Icon(Icons.queue_play_next), title: const Text('Play next'), onTap: () => Navigator.pop(ctx, 'next')),
        ListTile(leading: const Icon(Icons.queue_music), title: const Text('Add to queue'), onTap: () => Navigator.pop(ctx, 'end')),
        if (app.remote != null)
          ListTile(
            leading: const Icon(Icons.cast),
            title: const Text('Play on…'),
            subtitle: const Text('Another device or a TV — it plays them one after the other'),
            onTap: () => Navigator.pop(ctx, 'playon'),
          ),
      ]),
    ),
  );
  if (a == null || !context.mounted) return;
  if (a == 'playon') return playOnDevice(context, app, tracks.first, queue: tracks);
  await enqueue(context, app, tracks, next: a == 'next');
}

Future<void> enqueue(BuildContext context, AppCtx app, List<Item> tracks, {bool next = false}) async {
  final messenger = ScaffoldMessenger.of(context);
  final playing = app.audio.current != null;
  await app.audio.enqueue(tracks, next: next);
  final what = tracks.length > 1 ? '${tracks.length} songs' : (tracks.first.title.isNotEmpty ? tracks.first.title : tracks.first.name);
  messenger.showSnackBar(SnackBar(content: Text(!playing ? 'Playing $what' : (next ? 'Playing next: $what' : 'Added to queue: $what'))));
}

/// Long-press menu of a song. [list] / [index]: the list it is in, for "Play and save"
/// (that song is saved; the list plays on after it as usual).
Future<void> songMenu(BuildContext context, AppCtx app, Item t, {List<Item>? list, int index = 0}) async {
  final store = OfflineStore.instance;
  final saved = store.byServer(app.api.settings.server, t.path);
  final a = await showModalBottomSheet<String>(
    context: context,
    showDragHandle: true,
    isScrollControlled: true,
    useSafeArea: true,
    builder: (ctx) => SheetBody(
      child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.stretch, children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(20, 0, 20, 8),
          child: Text(t.title.isNotEmpty ? t.title : t.name, maxLines: 2, overflow: TextOverflow.ellipsis, style: Theme.of(ctx).textTheme.titleMedium),
        ),
        if (app.playSave && saved == null)
          ListTile(
            leading: const Icon(Icons.play_for_work),
            title: const Text('Play and save offline'),
            subtitle: const Text('Saves this song to this device while it plays'),
            onTap: () => Navigator.pop(ctx, 'playsave'),
          ),
        ListTile(leading: const Icon(Icons.queue_play_next), title: const Text('Play next'), onTap: () => Navigator.pop(ctx, 'next')),
        ListTile(leading: const Icon(Icons.queue_music), title: const Text('Add to queue'), onTap: () => Navigator.pop(ctx, 'queue')),
        ListTile(leading: const Icon(Icons.playlist_add), title: const Text('Add to playlist…'), onTap: () => Navigator.pop(ctx, 'playlist')),
        if (app.remote != null)
          ListTile(leading: const Icon(Icons.cast), title: const Text('Play on…'), onTap: () => Navigator.pop(ctx, 'playon')),
        if (app.offline && saved == null)
          ListTile(leading: const Icon(Icons.download_for_offline_outlined), title: const Text('Save to this device'), onTap: () => Navigator.pop(ctx, 'save')),
        if (saved != null)
          ListTile(
            leading: const Icon(Icons.offline_pin, color: Color(0xFF1F9D63)),
            title: Text(saved.ready ? 'Remove from this device' : 'Cancel saving'),
            subtitle: saved.ready ? const Text('It stays on the server') : null,
            onTap: () => Navigator.pop(ctx, 'unsave'),
          ),
      ]),
    ),
  );
  if (a == null || !context.mounted) return;
  switch (a) {
    case 'playsave':
      await app.audio.playQueue(list ?? [t], list == null ? 0 : index, saveFirst: true);
    case 'next':
      await enqueue(context, app, [t], next: true);
    case 'queue':
      await enqueue(context, app, [t]);
    case 'playlist':
      await addToPlaylist(context, app, [t]);
    case 'playon':
      // the list it is in plays on after it (else a TV plays on through its album)
      final l = list;
      await playOnDevice(context, app, t, queue: l != null && l.length > 1 && index < l.length && l[index].path == t.path ? l.sublist(index) : null);
    case 'save':
      await saveMusic(context, app, [t]);
    case 'unsave':
      if (saved != null) await store.remove(saved);
  }
}
