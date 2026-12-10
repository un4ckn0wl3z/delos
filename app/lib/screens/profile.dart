import 'package:file_picker/file_picker.dart';
import 'package:flutter/material.dart';

import '../api.dart';
import '../img_cache.dart';
import '../library.dart';
import '../widgets.dart';
import 'chat.dart';
import 'home_screen.dart';
import 'movies.dart';
import 'music.dart';
import 'ranking.dart';
import 'shows.dart';

/// My watchlist (keys "lib/m/<id>" / "lib/s/<show>"), shared by the buttons and the screens.
final watchlistKeys = ValueNotifier<Set<String>>({});
bool _wlLoaded = false;

String _wlKey(String lib, {int? movie, String? show}) => show != null ? '$lib/s/$show' : '$lib/m/$movie';

Future<void> loadWatchlist(Api api, {bool force = false}) async {
  if (_wlLoaded && !force) return;
  try {
    final d = await api.watchlist();
    watchlistKeys.value = {for (final k in d['keys'] as List? ?? const []) '$k'};
    _wlLoaded = true;
  } catch (_) {
    // older server: no watchlists
  }
}

/// ☆ Watchlist / ★ On watchlist, for a film (TMDB id) or a series (key).
class WatchlistButton extends StatefulWidget {
  const WatchlistButton({super.key, required this.app, required this.lib, this.movie, this.show});
  final AppCtx app;
  final String lib;
  final int? movie;
  final String? show;
  @override
  State<WatchlistButton> createState() => _WatchlistButtonState();
}

class _WatchlistButtonState extends State<WatchlistButton> {
  bool busy = false;

  @override
  void initState() {
    super.initState();
    loadWatchlist(widget.app.api);
  }

  Future<void> _toggle(bool on) async {
    setState(() => busy = true);
    final k = _wlKey(widget.lib, movie: widget.movie, show: widget.show);
    try {
      await widget.app.api.watchlistSet(widget.lib, movie: widget.movie, show: widget.show, on: !on);
      watchlistKeys.value = {...watchlistKeys.value}..removeWhere((x) => x == k);
      if (!on) watchlistKeys.value = {...watchlistKeys.value, k};
      if (mounted) ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(on ? 'Removed from your watchlist' : 'Added to your watchlist')));
    } on ApiException catch (e) {
      if (mounted) ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(e.message)));
    } finally {
      if (mounted) setState(() => busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    if (widget.lib == '_legacy' || (widget.movie == null && widget.show == null)) return const SizedBox.shrink();
    return ValueListenableBuilder<Set<String>>(
      valueListenable: watchlistKeys,
      builder: (context, keys, _) {
        final on = keys.contains(_wlKey(widget.lib, movie: widget.movie, show: widget.show));
        return Padding(
          padding: const EdgeInsets.only(top: 10),
          child: OutlinedButton.icon(
            style: on ? OutlinedButton.styleFrom(foregroundColor: const Color(0xFFF3C94C), side: const BorderSide(color: Color(0xFFD4A72C))) : null,
            icon: Icon(on ? Icons.star : Icons.star_border, size: 18),
            label: Text(on ? 'On watchlist' : 'Watchlist'),
            onPressed: busy ? null : () => _toggle(on),
          ),
        );
      },
    );
  }
}

/// Opens a profile / watchlist card: the film's or the series' page.
Future<void> openCard(BuildContext context, AppCtx app, Map c) async {
  final messenger = ScaffoldMessenger.of(context);
  final libs = await app.repo.libraries();
  final info = libs.where((l) => l.id == '${c['lib']}').firstOrNull;
  if (info == null) {
    messenger.showSnackBar(const SnackBar(content: Text("You don't have access to that library")));
    return;
  }
  final d = await app.repo.lib(info);
  if (!context.mounted) return;
  if (_isMusic(c)) {
    final album = albumsOf(d.items).where((a) => a.key == '${c['album']}').firstOrNull;
    if (album == null) {
      messenger.showSnackBar(const SnackBar(content: Text('That album is gone from the library')));
      return;
    }
    Navigator.push(context, MaterialPageRoute(builder: (_) => AlbumScreen(app: app, data: d, album: album)));
    return;
  }
  if (c['kind'] == 'show') {
    Navigator.push(context, MaterialPageRoute(builder: (_) => ShowScreen(app: app, data: d, show: '${c['show']}')));
  } else {
    final movie = (c['movie'] as num?)?.toInt() ?? 0;
    Navigator.push(context, MaterialPageRoute(builder: (_) => MovieScreen(app: app, data: d, groupKey: movie != 0 ? '$movie' : '${c['path']}')));
  }
}

/// An album / song / artist card (profile music): square cover, opens the album.
bool _isMusic(Map c) => c['album'] != null && c['kind'] != 'movie' && c['kind'] != 'show';

String _ago(int ts) {
  final s = DateTime.now().millisecondsSinceEpoch / 1000 - ts;
  if (s < 3600) return '${(s / 60).round().clamp(1, 59)} min ago';
  if (s < 86400) return '${(s / 3600).round()} h ago';
  if (s < 86400 * 30) return '${(s / 86400).round()} d ago';
  final d = DateTime.fromMillisecondsSinceEpoch(ts * 1000);
  return '${d.day}/${d.month}/${d.year}';
}

class _Poster extends StatelessWidget {
  const _Poster(this.app, this.c, {this.when = false});
  final AppCtx app;
  final Map c;
  final bool when;
  @override
  Widget build(BuildContext context) {
    final music = _isMusic(c);
    final cover = '${c['cover'] ?? ''}';
    final poster = music && cover.isNotEmpty ? app.api.coverUrl(cover) : '${c['poster'] ?? ''}';
    final pos = (c['pos'] as num?)?.toDouble() ?? 0, dur = (c['duration'] as num?)?.toDouble() ?? 0;
    final plays = (c['plays'] as num?)?.toInt() ?? 0;
    final sub = [
      if ('${c['sub'] ?? ''}'.isNotEmpty) '${c['sub']}',
      if (plays > 0) '$plays play${plays > 1 ? 's' : ''}',
      if (when && c['at'] != null) _ago((c['at'] as num).toInt()),
    ].join(' · ');
    return InkWell(
      borderRadius: BorderRadius.circular(8),
      onTap: () => openCard(context, app, c),
      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        AspectRatio(
          aspectRatio: music ? 1 : 2 / 3,
          child: ClipRRect(
            borderRadius: BorderRadius.circular(8),
            child: Stack(fit: StackFit.expand, children: [
              Container(color: const Color(0xFF1D2430)),
              if (poster.startsWith('http'))
                Image(image: netImageProvider(poster, headers: music ? app.api.authHeaders : null), fit: BoxFit.cover, errorBuilder: (_, __, ___) => const SizedBox.shrink())
              else
                Center(child: Padding(padding: const EdgeInsets.all(8), child: Text('${c['title']}', textAlign: TextAlign.center, style: const TextStyle(color: Color(0xFF8B95A5))))),
              if (pos > 0 && dur > 0)
                Align(alignment: Alignment.bottomCenter, child: LinearProgressIndicator(value: (pos / dur).clamp(0.0, 1.0), minHeight: 4)),
            ]),
          ),
        ),
        const SizedBox(height: 6),
        Text('${c['title']}', maxLines: 1, overflow: TextOverflow.ellipsis, style: const TextStyle(fontWeight: FontWeight.w600)),
        if (sub.isNotEmpty) Text(sub, maxLines: 1, overflow: TextOverflow.ellipsis, style: const TextStyle(fontSize: 12, color: Color(0xFF8B95A5))),
      ]),
    );
  }
}

Widget _row(AppCtx app, List list, {bool when = false, bool square = false}) => SizedBox(
      height: square ? 180 : 250,
      child: ListView.separated(
        scrollDirection: Axis.horizontal,
        padding: const EdgeInsets.symmetric(horizontal: 16),
        itemCount: list.length,
        separatorBuilder: (_, __) => const SizedBox(width: 12),
        itemBuilder: (_, i) => SizedBox(width: 130, child: _Poster(app, list[i] as Map, when: when)),
      ),
    );

Widget _grid(AppCtx app, List list, {bool when = false}) => GridView.builder(
      shrinkWrap: true,
      physics: const NeverScrollableScrollPhysics(),
      padding: const EdgeInsets.symmetric(horizontal: 16),
      gridDelegate: const SliverGridDelegateWithMaxCrossAxisExtent(maxCrossAxisExtent: 150, childAspectRatio: 0.52, crossAxisSpacing: 12, mainAxisSpacing: 12),
      itemCount: list.length,
      itemBuilder: (_, i) => _Poster(app, list[i] as Map, when: when),
    );

/// Someone's profile: what they're watching, what they've watched, their watchlist.
class ProfileScreen extends StatefulWidget {
  const ProfileScreen({super.key, required this.app, required this.name});
  final AppCtx app;
  final String name;
  @override
  State<ProfileScreen> createState() => _ProfileScreenState();
}

class _ProfileScreenState extends State<ProfileScreen> {
  Map? p;
  String? error;
  bool _avBusy = false;

  int get _avatar => widget.app.social?.avatarOf(widget.name) ?? 0;

  Future<void> _pickAvatar() async {
    final messenger = ScaffoldMessenger.of(context);
    final r = await FilePicker.platform.pickFiles(type: FileType.custom, allowedExtensions: ['jpg', 'jpeg', 'png', 'gif'], withData: true);
    final f = r?.files.firstOrNull;
    if (f == null || f.bytes == null) return;
    if (f.size > 10 * 1024 * 1024) {
      messenger.showSnackBar(const SnackBar(content: Text('Pictures can be up to 10 MB')));
      return;
    }
    setState(() => _avBusy = true);
    try {
      final v = await widget.app.api.uploadAvatar(f.bytes!, f.name);
      widget.app.social?.setMyAvatar(v);
      messenger.showSnackBar(const SnackBar(content: Text('Profile picture updated')));
    } on ApiException catch (e) {
      messenger.showSnackBar(SnackBar(content: Text(e.message)));
    } finally {
      if (mounted) setState(() => _avBusy = false);
    }
  }

  /// Takes the ✓ off everything you watched.
  Future<void> _clearWatched() async {
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('Clear all ✓ watched?'),
        content: const Text('Films and episodes show as not watched again — your “Watched” list empties, and badges for finished titles go too. '
            'Where you stopped in unfinished ones stays.'),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Cancel')),
          FilledButton(onPressed: () => Navigator.pop(ctx, true), child: const Text('Clear all')),
        ],
      ),
    );
    if (ok != true || !mounted) return;
    final messenger = ScaffoldMessenger.of(context);
    try {
      final n = await widget.app.api.clearWatched();
      widget.app.repo.invalidate();
      messenger.showSnackBar(SnackBar(content: Text('Cleared $n ✓')));
      await _load();
    } on ApiException catch (e) {
      messenger.showSnackBar(SnackBar(content: Text(e.message)));
    }
  }

  Future<void> _removeAvatar() async {
    setState(() => _avBusy = true);
    try {
      await widget.app.api.deleteAvatar();
      widget.app.social?.setMyAvatar(0);
    } on ApiException catch (e) {
      if (mounted) ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(e.message)));
    } finally {
      if (mounted) setState(() => _avBusy = false);
    }
  }

  void _avatarMenu() {
    showModalBottomSheet(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      builder: (ctx) => SheetBody(
        child: Column(mainAxisSize: MainAxisSize.min, children: [
          ListTile(
            leading: const Icon(Icons.photo_library_outlined),
            title: Text(_avatar > 0 ? 'Change picture' : 'Add a picture'),
            onTap: () {
              Navigator.pop(ctx);
              _pickAvatar();
            },
          ),
          if (_avatar > 0)
            ListTile(
              leading: const Icon(Icons.delete_outline),
              title: const Text('Remove picture'),
              onTap: () {
                Navigator.pop(ctx);
                _removeAvatar();
              },
            ),
        ]),
      ),
    );
  }

  Widget _avatarWidget() {
    final s = widget.app.social;
    final av = s != null ? UserAvatar(s, widget.name, radius: 36) : CircleAvatar(radius: 36, child: Text(widget.name[0].toUpperCase()));
    if (p?['me'] != true) return av;
    return Tooltip(
      message: 'Change your picture',
      child: InkWell(
        customBorder: const CircleBorder(),
        onTap: _avBusy ? null : _avatarMenu,
        child: Stack(clipBehavior: Clip.none, children: [
          av,
          if (_avBusy) const Positioned.fill(child: Center(child: CircularProgressIndicator(strokeWidth: 2))),
          Positioned(
            right: -2,
            bottom: -2,
            child: Container(
              padding: const EdgeInsets.all(5),
              decoration: BoxDecoration(color: const Color(0xFF1D2430), shape: BoxShape.circle, border: Border.all(color: const Color(0xFF2F3746))),
              child: const Icon(Icons.photo_camera_outlined, size: 15),
            ),
          ),
        ]),
      ),
    );
  }

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    try {
      final r = await widget.app.api.profile(widget.name);
      if (!mounted) return;
      setState(() => p = r);
      if (r['me'] == true) {
        watchlistKeys.value = {for (final c in r['watchlist'] as List? ?? const []) _wlKey('${c['lib']}', movie: (c['movie'] as num?)?.toInt(), show: c['show'] == null ? null : '${c['show']}')};
      }
    } on ApiException catch (e) {
      if (mounted) setState(() => error = e.message);
    }
  }

  Widget _head(String t, int n) => Padding(
        padding: const EdgeInsets.fromLTRB(16, 20, 16, 10),
        child: Text(n > 0 ? '$t  ·  $n' : t, style: const TextStyle(fontSize: 17, fontWeight: FontWeight.w600)),
      );

  Widget _empty(String t) => Padding(padding: const EdgeInsets.symmetric(horizontal: 16), child: Text(t, style: const TextStyle(color: Color(0xFF8B95A5))));

  /// Music: listening now, recently played albums, and this month's top artists / albums / songs.
  List<Widget> _music(Map p) {
    final now = p['nowPlaying'] as Map?;
    final recent = p['listening'] as List? ?? const [];
    final top = p['topMusic'] as Map? ?? const {};
    final songs = top['songs'] as List? ?? const [];
    const months = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December'];
    final m = int.tryParse('${top['month'] ?? ''}'.split('-').last) ?? 0;
    final month = m >= 1 && m <= 12 ? months[m - 1] : 'this month';
    const dim = TextStyle(fontSize: 13, color: Color(0xFF8B95A5));
    return [
      if (now != null) ...[_head('🎧 Listening now', 0), _row(widget.app, [now], square: true)],
      _head('🎵 Recently played', recent.length),
      if (recent.isEmpty) _empty('Nothing played yet (songs count from Delos 2.8.54 on).') else _row(widget.app, recent, when: true, square: true),
      if (songs.isNotEmpty) ...[
        _head('🏆 Top of $month', 0),
        if ((top['artists'] as List? ?? const []).isNotEmpty) ...[
          const Padding(padding: EdgeInsets.fromLTRB(16, 4, 16, 6), child: Text('Artists', style: dim)),
          _row(widget.app, top['artists'] as List, square: true),
        ],
        if ((top['albums'] as List? ?? const []).isNotEmpty) ...[
          const Padding(padding: EdgeInsets.fromLTRB(16, 4, 16, 6), child: Text('Albums', style: dim)),
          _row(widget.app, top['albums'] as List, square: true),
        ],
        const Padding(padding: EdgeInsets.fromLTRB(16, 4, 16, 2), child: Text('Songs', style: dim)),
        for (var i = 0; i < songs.length; i++) _songTile(i, songs[i] as Map),
      ],
    ];
  }

  Widget _songTile(int i, Map c) {
    final cover = '${c['cover'] ?? ''}';
    final plays = (c['plays'] as num?)?.toInt() ?? 0;
    return ListTile(
      dense: true,
      leading: SizedBox(
        width: 74,
        child: Row(children: [
          SizedBox(width: 22, child: Text('${i + 1}', textAlign: TextAlign.right, style: const TextStyle(color: Color(0xFF8B95A5), fontWeight: FontWeight.w600))),
          const SizedBox(width: 10),
          ClipRRect(
            borderRadius: BorderRadius.circular(6),
            child: Container(
              width: 40,
              height: 40,
              color: const Color(0xFF1D2430),
              child: cover.isEmpty
                  ? const Icon(Icons.music_note, size: 20, color: Color(0xFF8B95A5))
                  : Image(image: netImageProvider(widget.app.api.coverUrl(cover), headers: widget.app.api.authHeaders), fit: BoxFit.cover, errorBuilder: (_, __, ___) => const SizedBox.shrink()),
            ),
          ),
        ]),
      ),
      title: Text('${c['title']}', maxLines: 1, overflow: TextOverflow.ellipsis),
      subtitle: Text('${c['sub'] ?? ''}', maxLines: 1, overflow: TextOverflow.ellipsis),
      trailing: Text('$plays play${plays > 1 ? 's' : ''}', style: const TextStyle(fontSize: 12, color: Color(0xFF8B95A5))),
      onTap: () => openCard(context, widget.app, c),
    );
  }

  @override
  Widget build(BuildContext context) {
    final p = this.p;
    return Scaffold(
      appBar: AppBar(title: Text(widget.name)),
      body: error != null
          ? Center(child: Text(error!))
          : p == null
              ? const Center(child: CircularProgressIndicator())
              : RefreshIndicator(
                  onRefresh: _load,
                  child: ListView(padding: const EdgeInsets.only(bottom: 32), children: [
                    Padding(
                      padding: const EdgeInsets.fromLTRB(16, 16, 16, 0),
                      child: Row(children: [
                        _avatarWidget(),
                        const SizedBox(width: 16),
                        Expanded(
                          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                            Row(children: [
                              Flexible(child: Text(widget.name, style: const TextStyle(fontSize: 22, fontWeight: FontWeight.bold), overflow: TextOverflow.ellipsis)),
                              if (p['admin'] == true) const Padding(padding: EdgeInsets.only(left: 8), child: Text('admin', style: TextStyle(color: Color(0xFF8B95A5)))),
                            ]),
                            if (p['private'] != true) ...[
                              BadgeIcons(List<Map>.from(p['badges'] as List? ?? const []), size: 18),
                              const SizedBox(height: 4),
                              Text(
                                [
                                  '🎬 ${fmtHours(((p['totals'] as Map?)?['video'] as num?) ?? 0)}',
                                  '${(p['counts'] as Map?)?['films'] ?? 0} films',
                                  '${(p['counts'] as Map?)?['episodes'] ?? 0} episodes',
                                  '🎵 ${fmtHours(((p['totals'] as Map?)?['music'] as num?) ?? 0)}',
                                  if (((p['streak'] as num?) ?? 0) > 0) '🔥 ${p['streak']} days',
                                ].join(' · '),
                                style: const TextStyle(color: Color(0xFF9AA3B2)),
                              ),
                            ],
                          ]),
                        ),
                      ]),
                    ),
                    if (p['private'] == true)
                      Padding(padding: const EdgeInsets.all(24), child: Text('🔒 ${widget.name} keeps what they watch private.', style: const TextStyle(color: Color(0xFF8B95A5))))
                    else ...[
                      _head('▶ Watching now', (p['watching'] as List).length),
                      if ((p['watching'] as List).isEmpty) _empty('Nothing started.') else _row(widget.app, p['watching'] as List, when: true),
                      ..._music(p),
                      _head('⭐ Watchlist', (p['watchlist'] as List).length),
                      if ((p['watchlist'] as List).isEmpty)
                        _empty(p['me'] == true ? 'Add films and series with ☆ Watchlist on their page.' : 'Empty.')
                      else
                        _row(widget.app, p['watchlist'] as List),
                      _head('✓ Watched', (p['watched'] as List).length),
                      if ((p['watched'] as List).isEmpty) _empty('Nothing watched to the end yet.') else _grid(widget.app, p['watched'] as List, when: true),
                      if (p['me'] == true && (p['watched'] as List).isNotEmpty)
                        Padding(
                          padding: const EdgeInsets.fromLTRB(12, 4, 12, 0),
                          child: Align(
                            alignment: Alignment.centerLeft,
                            child: TextButton.icon(icon: const Icon(Icons.remove_done, size: 18), label: const Text('Clear all ✓ watched…'), onPressed: _clearWatched),
                          ),
                        ),
                      if (p['me'] == true)
                        const Padding(
                          padding: EdgeInsets.fromLTRB(16, 24, 16, 0),
                          child: Text(
                              "Everyone on this server can see this page (titles in libraries they can't open are left out). "
                              "To keep it private, turn on “Hide what I'm watching” at the bottom of Chat.",
                              style: TextStyle(fontSize: 12, color: Color(0xFF8B95A5))),
                        ),
                    ],
                  ]),
                ),
    );
  }
}

/// My watchlist.
class WatchlistScreen extends StatefulWidget {
  const WatchlistScreen({super.key, required this.app});
  final AppCtx app;
  @override
  State<WatchlistScreen> createState() => _WatchlistScreenState();
}

class _WatchlistScreenState extends State<WatchlistScreen> {
  List? items;
  String? error;

  @override
  void initState() {
    super.initState();
    _load();
    watchlistKeys.addListener(_changed);
  }

  @override
  void dispose() {
    watchlistKeys.removeListener(_changed);
    super.dispose();
  }

  void _changed() => _load();

  Future<void> _load() async {
    try {
      final d = await widget.app.api.watchlist();
      if (mounted) setState(() => items = d['items'] as List? ?? const []);
    } on ApiException catch (e) {
      if (mounted) setState(() => error = e.message);
    }
  }

  @override
  Widget build(BuildContext context) => Scaffold(
        appBar: AppBar(title: const Text('Watchlist')),
        body: error != null
            ? Center(child: Text(error!))
            : items == null
                ? const Center(child: CircularProgressIndicator())
                : items!.isEmpty
                    ? const Center(
                        child: Padding(
                            padding: EdgeInsets.all(24),
                            child: Text('Nothing yet — open a film or a series and press ☆ Watchlist.', textAlign: TextAlign.center)))
                    : RefreshIndicator(onRefresh: _load, child: ListView(padding: const EdgeInsets.only(top: 16, bottom: 32), children: [_grid(widget.app, items!)])),
      );
}
