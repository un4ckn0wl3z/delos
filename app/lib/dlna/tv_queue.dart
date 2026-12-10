import '../library.dart';

/// Songs on a TV one after the other: "Play on…" a song plays on through the list it was
/// started from (an album, a playlist, the songs of an artist), or else through its album.
/// The phone (direct_cast.dart) and the PC (cast_bridge.dart) move on to the next song when
/// the TV finishes one, and ⏮ / ⏭ on the remote step through it.
class TvQueue {
  TvQueue(this.paths, this.index, this.titles);
  final List<String> paths;

  /// path → song title, for "Next: …" on the remote.
  final Map<String, String> titles;
  final int index;

  String? get nextPath => index + 1 < paths.length ? paths[index + 1] : null;
  String? get prevPath => index > 0 ? paths[index - 1] : null;

  /// The same list, at [path] (null: it isn't in it).
  TvQueue? at(String path) {
    final i = paths.indexOf(path);
    return i < 0 ? null : TvQueue(paths, i, titles);
  }

  String titleOf(String path) {
    final t = titles[path];
    if (t != null && t.isNotEmpty) return t;
    final f = path.split('/').last;
    final dot = f.lastIndexOf('.');
    return dot > 0 ? f.substring(0, dot) : f;
  }

  /// The next song, as (path, title) for the remote's "Next: …".
  (String, String)? get next {
    final p = nextPath;
    return p == null ? null : (p, titleOf(p));
  }

  /// The list for [it]: [sent] (what the command came with) when it holds the song, else the
  /// album it is on ([all]: the songs of its library). Null for a single song.
  static TvQueue? of(Iterable<Item> all, Item it, List? sent) {
    List<String> paths;
    if (sent != null && sent.length > 1 && sent.contains(it.path)) {
      paths = [for (final p in sent.take(500)) '$p'];
    } else {
      final album = all.where((x) => x.albumKey == it.albumKey).toList()..sort(trackOrder);
      paths = [for (final x in album) x.path];
    }
    if (paths.length < 2) return null;
    final want = paths.toSet();
    final titles = {
      for (final x in all)
        if (want.contains(x.path)) x.path: x.title.isNotEmpty ? x.title : x.name,
    };
    return TvQueue(paths, paths.indexOf(it.path), titles);
  }

  /// The TV stopped by itself at the end of a song (or one that doesn't say how long it is):
  /// not someone pressing stop half way.
  static bool ended(double lastPos, double duration) => duration <= 0 || lastPos >= duration - 15;
}
