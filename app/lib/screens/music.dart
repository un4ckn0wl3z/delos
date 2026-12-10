import 'package:flutter/material.dart';

import '../audio.dart';
import '../fast_scroll.dart';
import '../library.dart';
import '../widgets.dart';
import 'home_screen.dart';
import 'playlists.dart';
import 'music_save.dart';
import '../offline/store.dart';

class MusicView extends StatefulWidget {
  const MusicView({super.key, required this.app, required this.lib});
  final AppCtx app;
  final LibraryInfo lib;
  @override
  State<MusicView> createState() => _MusicViewState();
}

class _MusicViewState extends State<MusicView> {
  LibData? d;
  String q = '';
  /// Other people's public playlists (Listen now → Playlists from others).
  List<Map> pub = const [];

  @override
  void initState() {
    super.initState();
    if (widget.app.features['publicPlaylists'] != false) {
      widget.app.api.publicPlaylists().then((v) {
        if (mounted) setState(() => pub = v);
      }).catchError((_) {});
    }
    widget.app.repo.lib(widget.lib).then((v) {
      if (mounted) setState(() => d = v);
    });
  }

  bool _match(List<String> fields) {
    final words = q.toLowerCase().split(RegExp(r'\s+')).where((w) => w.isNotEmpty);
    final hay = fields.join(' ').toLowerCase();
    return words.every(hay.contains);
  }

  @override
  Widget build(BuildContext context) {
    if (d == null) return const Center(child: CircularProgressIndicator());
    final app = widget.app;
    final albums = albumsOf(d!.items)..sort((a, b) => b.added.compareTo(a.added));
    final artists = <String, List<Album>>{};
    for (final a in albums) {
      artists.putIfAbsent(a.artist, () => []).add(a);
    }
    final genres = <String, List<Album>>{};
    for (final a in albums) {
      for (final g in (a.genres.isEmpty ? {'Unknown'} : a.genres)) {
        genres.putIfAbsent(g, () => []).add(a);
      }
    }
    final sortBy = app.api.settings.songSort;
    final songs = d!.items.where((t) => _match([t.title, t.artist, t.album])).toList()..sort(songOrder(sortBy));
    final artistNames = artists.keys.where((n) => _match([n])).toList()..sort((a, b) => a.toLowerCase().compareTo(b.toLowerCase()));
    final genreNames = genres.keys.where((n) => _match([n])).toList()..sort();

    return DefaultTabController(
      length: 6,
      child: Column(children: [
        SearchField(onChanged: (v) => setState(() => q = v), trailing: [
          const SizedBox(width: 8),
          IconButton(
            tooltip: 'Shuffle all',
            icon: const Icon(Icons.shuffle),
            onPressed: () => app.audio.playQueue(d!.items, 0, shuffled: true),
          ),
        ]),
        const TabBar(isScrollable: true, tabs: [Tab(text: 'Listen now'), Tab(text: 'Albums'), Tab(text: 'Artists'), Tab(text: 'Genres'), Tab(text: 'Songs'), Tab(text: 'Playlists')]),
        Expanded(
          child: TabBarView(children: [
            _listenNow(context, albums, artists, genres),
            Builder(builder: (context) {
              final shown = albums.where((a) => _match([a.title, a.artist, '${a.year}'])).toList();
              return Column(children: [
                CountLine(shown.length, albums.length, 'album', 'albums', extra: '${fmtCount(d!.items.length)} songs'),
                Expanded(child: AlbumGrid(app: app, data: d!, albums: shown)),
              ]);
            }),
            Column(children: [
              CountLine(artistNames.length, artists.length, 'artist', 'artists'),
              Expanded(child: CardGrid(aspect: 1, minWidth: 150, labels: [for (final n in artistNames) indexLetter(n)], children: [
              for (final n in artistNames)
                PosterCard(
                  title: n,
                  subtitle: '${artists[n]!.length} albums',
                  image: app.api.coverUrl(artists[n]!.first.cover),
                  headers: app.api.authHeaders,
                  aspect: 1,
                  round: true,
                  onTap: () => Navigator.push(context, MaterialPageRoute(builder: (_) => ArtistScreen(app: app, data: d!, artist: n))),
                ),
            ])),
            ]),
            ListView(children: [
              CountLine(genreNames.length, genres.length, 'genre', 'genres'),
              for (final g in genreNames)
                ListTile(
                  leading: const Icon(Icons.label_outline),
                  title: Text(g),
                  trailing: Text('${genres[g]!.length}'),
                  onTap: () => Navigator.push(
                    context,
                    MaterialPageRoute(builder: (_) => Scaffold(appBar: AppBar(title: Text(g)), body: AlbumGrid(app: app, data: d!, albums: genres[g]!))),
                  ),
                ),
            ]),
            Column(children: [
              Padding(
                padding: const EdgeInsets.fromLTRB(16, 4, 8, 0),
                child: Row(children: [
                  Text(countText(songs.length, d!.items.length, 'song', 'songs'), style: const TextStyle(fontSize: 12, color: Color(0xFF7D8696))),
                  const Spacer(),
                  const Text('Sort ', style: TextStyle(fontSize: 13, color: Color(0xFF7D8696))),
                  DropdownButton<String>(
                    value: songSorts.containsKey(sortBy) ? sortBy : 'artist',
                    underline: const SizedBox(),
                    items: [for (final e in songSorts.entries) DropdownMenuItem(value: e.key, child: Text(e.value))],
                    onChanged: (v) => setState(() => app.api.settings.songSort = v ?? 'artist'),
                  ),
                ]),
              ),
              Expanded(
                child: TrackList(
                  key: ValueKey('songs-$sortBy'), // back to the top in a new order
                  app: app,
                  tracks: songs,
                  showAlbum: true,
                  labels: songLabels(songs, sortBy),
                ),
              ),
            ]),
            PlaylistsTab(app: app, data: d!),
          ]),
        ),
      ]),
    );
  }
}

extension on _MusicViewState {
  Widget _listenNow(BuildContext context, List<Album> albums, Map<String, List<Album>> artists, Map<String, List<Album>> genres) {
    final app = widget.app;
    final names = artists.keys.toList()..sort((a, b) => a.toLowerCase().compareTo(b.toLowerCase()));
    final gs = genres.keys.where((g) => g != 'Unknown').toList()..sort((a, b) => genres[b]!.length.compareTo(genres[a]!.length));
    final byPath = pub.isEmpty ? const <String, Item>{} : {for (final t in d!.items) t.path: t};
    return ListView(padding: const EdgeInsets.only(bottom: 24), children: [
      ListenableBuilder(
        listenable: app.audio,
        builder: (context, _) {
          final t = app.audio.current;
          if (t == null) return const SizedBox.shrink();
          return Card(
            margin: const EdgeInsets.fromLTRB(16, 12, 16, 0),
            color: const Color(0xFF2A1622),
            child: ListTile(
              leading: ClipRRect(
                borderRadius: BorderRadius.circular(6),
                child: SizedBox(width: 48, height: 48, child: NetImage(app.api.coverUrl(t.cover), headers: app.api.authHeaders, placeholder: t.album)),
              ),
              title: Text(t.title.isNotEmpty ? t.title : t.name, maxLines: 1, overflow: TextOverflow.ellipsis),
              subtitle: Text(app.audio.playing ? 'Now playing · ${t.artist}' : 'Paused · ${t.artist}', maxLines: 1, overflow: TextOverflow.ellipsis),
              trailing: IconButton(icon: Icon(app.audio.playing ? Icons.pause : Icons.play_arrow), onPressed: app.audio.toggle),
              onTap: () => showModalBottomSheet(context: context, isScrollControlled: true, useSafeArea: true, builder: (_) => NowPlaying(audio: app.audio)),
            ),
          );
        },
      ),
      const SectionTitle('Recently added'),
      HRow(itemWidth: 140, aspect: 1, children: [
        for (final a in albums.take(18))
          PosterCard(
            title: a.title,
            subtitle: a.artist,
            image: app.api.coverUrl(a.cover),
            headers: app.api.authHeaders,
            aspect: 1,
            badge: LibOwners.badge(a.owners),
            onTap: () => Navigator.push(context, MaterialPageRoute(builder: (_) => AlbumScreen(app: app, data: d!, album: a))),
          ),
      ]),
      if (pub.isNotEmpty) ...[
        const SectionTitle('Playlists from others'),
        HRow(itemWidth: 140, aspect: 1, children: [
          for (final p in pub.take(18))
            Builder(builder: (context) {
              final cover = [for (final x in (p['first'] as List? ?? const [])) byPath['$x']].whereType<Item>().where((t) => t.cover.isNotEmpty).firstOrNull;
              return PosterCard(
                title: '${p['name']}',
                subtitle: 'by ${p['owner']} · ${p['count']} songs',
                image: cover == null ? '' : app.api.coverUrl(cover.cover),
                headers: app.api.authHeaders,
                aspect: 1,
                onTap: () => Navigator.push(context, MaterialPageRoute(builder: (_) => PlaylistScreen(app: app, id: '${p['id']}'))),
              );
            }),
        ]),
      ],
      const SectionTitle('Artists'),
      HRow(itemWidth: 120, aspect: 1, children: [
        for (final n in names.take(24))
          PosterCard(
            title: n,
            image: app.api.coverUrl(artists[n]!.first.cover),
            headers: app.api.authHeaders,
            aspect: 1,
            round: true,
            onTap: () => Navigator.push(context, MaterialPageRoute(builder: (_) => ArtistScreen(app: app, data: d!, artist: n))),
          ),
      ]),
      if (gs.isNotEmpty) ...[
        const SectionTitle('Genres'),
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: 16),
          child: Wrap(spacing: 8, runSpacing: 8, children: [
            for (final g in gs.take(30))
              ActionChip(
                label: Text(g),
                onPressed: () => Navigator.push(
                  context,
                  MaterialPageRoute(builder: (_) => Scaffold(appBar: AppBar(title: Text(g)), body: AlbumGrid(app: app, data: d!, albums: genres[g]!))),
                ),
              ),
          ]),
        ),
      ],
    ]);
  }
}

class AlbumGrid extends StatelessWidget {
  const AlbumGrid({super.key, required this.app, required this.data, required this.albums});
  final AppCtx app;
  final LibData data;
  final List<Album> albums;
  @override
  Widget build(BuildContext context) => albums.isEmpty
      ? const Center(child: Text('No albums'))
      : CardGrid(aspect: 1, minWidth: 150, children: [
          for (final a in albums)
            PosterCard(
              title: a.title,
              subtitle: '${a.artist}${a.year > 0 ? ' · ${a.year}' : ''}',
              image: app.api.coverUrl(a.cover),
              headers: app.api.authHeaders,
              aspect: 1,
              badge: LibOwners.badge(a.owners),
              raw: rawOf(a.tracks.map((t) => t.name), a.tracks.isNotEmpty ? '${a.tracks.first.dir}/' : ''),
              onTap: () => Navigator.push(context, MaterialPageRoute(builder: (_) => AlbumScreen(app: app, data: data, album: a))),
            ),
        ]);
}

/// Orders for Music → Songs (Settings.songSort).
const songSorts = {'artist': 'Artist', 'albumArtist': 'Album artist', 'title': 'Title', 'added': 'Recently added'};

int Function(Item, Item) songOrder(String by) {
  int text(String a, String b) => a.toLowerCase().compareTo(b.toLowerCase());
  int thenAlbum(Item a, Item b) => a.album.compareTo(b.album) != 0 ? a.album.compareTo(b.album) : trackOrder(a, b);
  String title(Item t) => t.title.isNotEmpty ? t.title : t.name;
  return switch (by) {
    'albumArtist' => (a, b) => text(a.albumArtist, b.albumArtist) != 0 ? text(a.albumArtist, b.albumArtist) : thenAlbum(a, b),
    'title' => (a, b) => text(title(a), title(b)) != 0 ? text(title(a), title(b)) : text(a.artist, b.artist),
    'added' => (a, b) => b.added != a.added ? b.added.compareTo(a.added) : thenAlbum(a, b),
    _ => (a, b) => text(a.artist, b.artist) != 0 ? text(a.artist, b.artist) : thenAlbum(a, b),
  };
}

/// The A–Z rail's letters for that order (none for Recently added).
List<String>? songLabels(List<Item> songs, String by) => switch (by) {
      'albumArtist' => [for (final t in songs) indexLetter(t.albumArtist)],
      'title' => [for (final t in songs) indexLetter(t.title.isNotEmpty ? t.title : t.name)],
      'added' => null,
      _ => [for (final t in songs) indexLetter(t.artist)],
    };

class TrackList extends StatefulWidget {
  const TrackList({super.key, required this.app, required this.tracks, this.showAlbum = false, this.shrink = false, this.labels});
  final AppCtx app;
  final List<Item> tracks;
  final bool showAlbum, shrink;

  /// Each song's letter when the list is in alphabetical order: an A–Z rail (fast_scroll.dart).
  final List<String>? labels;

  @override
  State<TrackList> createState() => _TrackListState();
}

class _TrackListState extends State<TrackList> {
  final _scroll = ScrollController();

  @override
  void dispose() {
    _scroll.dispose();
    super.dispose();
  }

  AppCtx get app => widget.app;
  List<Item> get tracks => widget.tracks;
  bool get showAlbum => widget.showAlbum;
  bool get shrink => widget.shrink;

  @override
  Widget build(BuildContext context) => ListenableBuilder(
        listenable: Listenable.merge([app.audio, OfflineStore.instance]),
        builder: (context, _) => _fast(ListView.builder(
          controller: shrink ? null : _scroll,
          shrinkWrap: shrink,
          physics: shrink ? const NeverScrollableScrollPhysics() : null,
          padding: const EdgeInsets.only(bottom: 24),
          itemCount: tracks.length,
          // every row the same height: a jump far down the list (the A–Z rail) goes straight there.
          // Without it the list laid out every song in between first — thousands of them, which
          // froze the app (Android: "not responding")
          prototypeItem: shrink || tracks.isEmpty ? null : _row(context, 0),
          itemBuilder: _row,
        )),
      );

  Widget _row(BuildContext context, int i) {
            final t = tracks[i];
            final on = app.audio.current?.path == t.path;
            return ValueListenableBuilder<bool>(valueListenable: RawNames.on, builder: (context, raw, _) => ListTile(
              dense: true,
              selected: on,
              leading: SizedBox(
                width: 28,
                child: on
                    ? const Icon(Icons.graphic_eq, size: 18)
                    : Text(t.track > 0 ? '${t.track}' : '', textAlign: TextAlign.right, style: const TextStyle(color: Color(0xFF7D8696))),
              ),
              title: Text(t.title.isNotEmpty ? t.title : t.name, maxLines: 1, overflow: TextOverflow.ellipsis),
              subtitle: showAlbum || raw
                  ? Column(crossAxisAlignment: CrossAxisAlignment.start, mainAxisSize: MainAxisSize.min, children: [
                      if (showAlbum)
                        Text([t.artist, t.album, if (LibOwners.of(t.path).isNotEmpty) '👤 ${LibOwners.of(t.path)}'].where((e) => e.isNotEmpty).join(' · '),
                            maxLines: 1, overflow: TextOverflow.ellipsis),
                      if (raw) RawText('${t.dir.isNotEmpty ? '${t.dir}/' : ''}${t.name}', maxLines: shrink ? 2 : 1),
                    ])
                  : null,
              trailing: Row(mainAxisSize: MainAxisSize.min, children: [
                if (isSaved(app, t)) const Padding(padding: EdgeInsets.only(right: 6), child: Icon(Icons.offline_pin, size: 15, color: Color(0xFF1F9D63))),
                Text(t.duration > 0 ? fmtDur(t.duration) : '', style: const TextStyle(fontSize: 12, color: Color(0xFF7D8696))),
                IconButton(
                  tooltip: 'Play next · add to queue · playlist · save',
                  visualDensity: VisualDensity.compact,
                  icon: const Icon(Icons.more_vert, size: 20, color: Color(0xFF8B95A5)),
                  onPressed: () => songMenu(context, app, t, list: tracks, index: i),
                ),
              ]),
              onTap: () => app.audio.playQueue(tracks, i),
              onLongPress: () => songMenu(context, app, t, list: tracks, index: i),
            ));
  }

  Widget _fast(Widget list) => shrink ? list : FastScroll(controller: _scroll, count: tracks.length, labels: widget.labels, child: list);
}

class AlbumScreen extends StatelessWidget {
  const AlbumScreen({super.key, required this.app, required this.data, required this.album});
  final AppCtx app;
  final LibData data;
  final Album album;
  @override
  Widget build(BuildContext context) {
    final total = album.tracks.fold<double>(0, (s, t) => s + t.duration);
    return Scaffold(
      appBar: AppBar(title: Text(album.title)),
      body: Column(children: [
        Expanded(
          child: ListView(children: [
            Padding(
              padding: const EdgeInsets.all(16),
              child: Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
                ClipRRect(
                  borderRadius: BorderRadius.circular(8),
                  child: SizedBox(width: 140, height: 140, child: NetImage(app.api.coverUrl(album.cover), headers: app.api.authHeaders, placeholder: album.title)),
                ),
                const SizedBox(width: 16),
                Expanded(
                  child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                    Text(album.title, style: Theme.of(context).textTheme.titleLarge),
                    InkWell(
                      onTap: () => Navigator.push(context, MaterialPageRoute(builder: (_) => ArtistScreen(app: app, data: data, artist: album.artist))),
                      child: Text(album.artist, style: TextStyle(color: Theme.of(context).colorScheme.primary)),
                    ),
                    Text('${album.year > 0 ? '${album.year} · ' : ''}${album.tracks.length} songs · ${fmtDur(total)}', style: const TextStyle(color: Color(0xFF8B95A5))),
                    if (album.owners.isNotEmpty)
                      Text('📦 from ${album.owners.map((o) => o == 'you' ? 'your library' : "$o's library").join(', ')}',
                          style: const TextStyle(fontSize: 12.5, color: Color(0xFF9DB7D8))),
                    const SizedBox(height: 8),
                    Chips(album.genres.toList()),
                  ]),
                ),
              ]),
            ),
            // the actions get the whole width under the cover (beside it, on a phone, they stacked one per line)
            Padding(
              padding: const EdgeInsets.fromLTRB(16, 0, 16, 8),
              child: _AlbumActions(app: app, album: album),
            ),
            TrackList(app: app, tracks: album.tracks, shrink: true),
          ]),
        ),
        MiniPlayer(audio: app.audio),
      ]),
    );
  }
}

/// Play and Shuffle side by side across the width on a phone (one row with the rest on a wide
/// screen), then the other actions as compact buttons that wrap.
class _AlbumActions extends StatelessWidget {
  const _AlbumActions({required this.app, required this.album});
  final AppCtx app;
  final Album album;
  @override
  Widget build(BuildContext context) {
    final tracks = album.tracks;
    final play = FilledButton.icon(icon: const Icon(Icons.play_arrow), label: const Text('Play'), onPressed: () => app.audio.playQueue(tracks, 0));
    final shuffle =
        OutlinedButton.icon(icon: const Icon(Icons.shuffle), label: const Text('Shuffle'), onPressed: () => app.audio.playQueue(tracks, 0, shuffled: true));
    const dense = ButtonStyle(visualDensity: VisualDensity.compact);
    final more = <Widget>[
      TextButton.icon(style: dense, icon: const Icon(Icons.queue_music, size: 20), label: const Text('Queue'), onPressed: () => queueMenu(context, app, tracks)),
      TextButton.icon(style: dense, icon: const Icon(Icons.playlist_add, size: 20), label: const Text('Playlist'), onPressed: () => addToPlaylist(context, app, tracks)),
      if (app.playSave)
        TextButton.icon(
            style: dense, icon: const Icon(Icons.play_for_work, size: 20), label: const Text('Play & save'), onPressed: () => app.audio.playQueue(tracks, 0, save: true)),
      if (app.offline)
        TextButton.icon(
            style: dense, icon: const Icon(Icons.download_for_offline_outlined, size: 20), label: const Text('Save'), onPressed: () => saveMusic(context, app, tracks)),
    ];
    return LayoutBuilder(builder: (context, c) {
      if (c.maxWidth >= 600) return Wrap(spacing: 8, runSpacing: 4, crossAxisAlignment: WrapCrossAlignment.center, children: [play, shuffle, ...more]);
      return Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
        Row(children: [Expanded(child: play), const SizedBox(width: 10), Expanded(child: shuffle)]),
        const SizedBox(height: 4),
        Wrap(alignment: WrapAlignment.spaceEvenly, children: more),
      ]);
    });
  }
}

class ArtistScreen extends StatelessWidget {
  const ArtistScreen({super.key, required this.app, required this.data, required this.artist});
  final AppCtx app;
  final LibData data;
  final String artist;
  @override
  Widget build(BuildContext context) {
    final albums = albumsOf(data.items).where((a) => a.artist == artist).toList()..sort((a, b) => b.year.compareTo(a.year));
    final songs = data.items.where((t) => t.artist == artist || t.albumArtist == artist).toList()
      ..sort((a, b) => a.album.compareTo(b.album) != 0 ? a.album.compareTo(b.album) : trackOrder(a, b));
    return Scaffold(
      appBar: AppBar(title: Text(artist), actions: [
        IconButton(tooltip: 'Play next / add to queue', icon: const Icon(Icons.queue_music), onPressed: () => queueMenu(context, app, songs)),
        IconButton(tooltip: 'Add to playlist', icon: const Icon(Icons.playlist_add), onPressed: () => addToPlaylist(context, app, songs)),
        if (app.offline)
          IconButton(tooltip: 'Save to this device', icon: const Icon(Icons.download_for_offline_outlined), onPressed: () => saveMusic(context, app, songs)),
        IconButton(icon: const Icon(Icons.shuffle), onPressed: () => app.audio.playQueue(songs, 0, shuffled: true)),
        IconButton(icon: const Icon(Icons.play_arrow), onPressed: () => app.audio.playQueue(songs, 0)),
      ]),
      body: Column(children: [
        Expanded(
          child: ListView(children: [
            const SectionTitle('Albums'),
            HRow(itemWidth: 140, aspect: 1, children: [
              for (final a in albums)
                PosterCard(
                  title: a.title,
                  subtitle: a.year > 0 ? '${a.year}' : '',
                  image: app.api.coverUrl(a.cover),
                  headers: app.api.authHeaders,
                  aspect: 1,
                  badge: LibOwners.badge(a.owners),
                  onTap: () => Navigator.push(context, MaterialPageRoute(builder: (_) => AlbumScreen(app: app, data: data, album: a))),
                ),
            ]),
            const SectionTitle('Songs'),
            TrackList(app: app, tracks: songs, showAlbum: true, shrink: true),
          ]),
        ),
        MiniPlayer(audio: app.audio),
      ]),
    );
  }
}
