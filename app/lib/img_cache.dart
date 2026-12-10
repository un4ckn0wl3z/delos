import 'dart:io';
import 'dart:typed_data';

import 'package:flutter/foundation.dart';
import 'package:cached_network_image/cached_network_image.dart';
import 'package:flutter/painting.dart';
import 'package:flutter_cache_manager/flutter_cache_manager.dart';
import 'package:http/http.dart' as http;
import 'package:path_provider/path_provider.dart';

import 'api.dart';
import 'pic_files.dart';

/// TMDB pictures (posters, backdrops, cast photos, episode pictures).
///
/// On screen they come straight from the server's copy ([netImageProvider], like the web app).
/// Files on this device are only made for offline downloads' artwork ([file]): from the
/// server's copy, or TMDB itself when the server is too old or can't be reached.
class TmdbImages {
  static const tmdb = 'https://image.tmdb.org/t/p/';

  /// The signed-in connection to the server the library comes from. Set by the home screen
  /// (an Api made only to check another server, or for the offline player, must not take it).
  static Api? api;

  static void _note(String? err) {
    if (err != null) debugPrint('pictures: $err');
  }

  /// Pictures typed into an edit (from another site), kept on the server: "api/img/ext/<file>".
  static const ext = 'api/img/ext/';

  /// "w342/abc.jpg" for a TMDB picture's URL, "ext/<file>" for an edit's picture, null for any other URL.
  static String? keyOf(String url) {
    if (url.startsWith(ext)) {
      final f = url.substring(ext.length);
      return RegExp(r'^[A-Za-z0-9_-]+\.(jpg|jpeg|png|webp|svg)$').hasMatch(f) ? 'ext/$f' : null;
    }
    if (!url.startsWith(tmdb)) return null;
    final k = url.substring(tmdb.length);
    return RegExp(r'^[a-z0-9]+/[A-Za-z0-9_-]+\.(jpg|jpeg|png|webp|svg)$').hasMatch(k) ? k : null;
  }

  static Future<Directory?>? _dir;

  /// The folder pictures are kept in; null when there's none (then they're only fetched, and
  /// it's tried again next time — a failure must never stop every picture from showing).
  static Future<Directory?> _folder() => _dir ??= () async {
        try {
          final d = Directory('${(await getApplicationCacheDirectory()).path}${Platform.pathSeparator}tmdb-images');
          await d.create(recursive: true);
          return d;
        } catch (e) {
          debugPrint('pictures: no cache folder ($e)');
          _dir = null;
          return null;
        }
      }();

  static final _loading = <String, Future<Uint8List?>>{};

  /// The picture's bytes: from this device, else downloaded (and kept). Null when it can't be had.
  static Future<Uint8List?> bytes(String key) =>
      _loading[key] ??= _load(key).whenComplete(() => _loading.remove(key));

  /// The file on this device, downloading it first if needed ('' when it can't be had).
  static Future<String> file(String key) async {
    if (await bytes(key) == null) return '';
    final d = await _folder();
    return d == null ? '' : _path(d, key);
  }

  static String _path(Directory d, String key) => '${d.path}${Platform.pathSeparator}${key.replaceAll('/', '_')}';

  static Future<Uint8List?> _load(String key) async {
    final d = await _folder();
    final f = d == null ? null : File(_path(d, key));
    try {
      if (f != null && await f.exists() && await f.length() > 0) {
        return await f.readAsBytes();
      }
    } catch (_) {}
    final a = api;
    final why = <String>[];
    final tries = <(Uri, Map<String, String>?)>[
      if (a != null && a.settings.server.isNotEmpty) (Uri.parse(a.settings.server).resolve('api/img/$key'), a.authHeaders),
      if (!key.startsWith('ext/')) (Uri.parse('$tmdb$key'), null), // TMDB itself, for an older server
    ];
    for (final (u, h) in tries) {
      try {
        final r = await http.get(u, headers: h).timeout(const Duration(seconds: 20));
        final ct = r.headers['content-type'] ?? 'image/';
        if (r.statusCode != 200 || r.bodyBytes.isEmpty || !ct.startsWith('image/')) {
          why.add('${u.host}: ${r.statusCode != 200 ? 'HTTP ${r.statusCode}' : 'not a picture ($ct)'}');
          continue;
        }
        if (f != null) {
          try {
            final tmp = File('${f.path}.part');
            await tmp.writeAsBytes(r.bodyBytes, flush: true);
            await tmp.rename(f.path);
          } catch (_) {
            _dir = null; // the folder went (cache cleared while running): made again next time
          }
        }
        _note(null);
        return r.bodyBytes;
      } catch (e) {
        why.add('${u.host}: $e');
      }
    }
    _note('$key — ${why.isEmpty ? 'no server to ask' : why.join('; ')}');
    return null;
  }
}

/// Where a picture comes from and where it's kept: one disk cache per server (the app can be
/// signed in to several), keyed without tokens so a new session finds the old copies.
class PicSource {
  const PicSource(this.url, this.key, this.headers, this.cache);
  final String url, key;
  final Map<String, String>? headers;
  final CacheManager cache;
}

/// Pictures (posters, backdrops, cast, album covers, episode pictures…) kept on this device —
/// fetched once, then shown from the disk even after the app restarts; a server's copy that
/// changes (album covers) is checked again when its server says it may have.
class PicCache {
  static final _caches = <String, CacheManager>{};

  /// Limits per server, from Settings ([setLimits]).
  static int maxPictures = 6000, keepDays = 365;

  /// New limits: the caches are made again with them (what's kept stays; the extra goes).
  static void setLimits(int max, int days) {
    if (max == maxPictures && days == keepDays) return;
    maxPictures = max;
    keepDays = days;
    for (final c in _caches.values) {
      c.dispose();
    }
    _caches.clear();
  }

  static String _keyOf(String origin) => 'delos-pics-${_hash(origin)}';

  /// How many pictures are kept and their size, for every server (Settings).
  static Future<(int, int)> usage() async {
    var n = 0, bytes = 0;
    try {
      final tmp = await KeptPicFiles.base();
      await for (final d in tmp.list()) {
        if (d is! Directory || !d.path.split(Platform.pathSeparator).last.startsWith('delos-pics-')) continue;
        await for (final f in d.list(recursive: true)) {
          if (f is File) {
            n++;
            bytes += await f.length();
          }
        }
      }
    } catch (_) {}
    return (n, bytes);
  }

  static String _hash(String s) {
    var h = 0x811c9dc5;
    for (final c in s.codeUnits) {
      h = ((h ^ c) * 0x01000193) & 0xffffffff;
    }
    return h.toRadixString(36);
  }

  /// The cache for one server ("https://host:port"), or 'web' for pictures from elsewhere.
  static CacheManager forOrigin(String origin) => _caches[origin] ??= () {
        final key = _keyOf(origin);
        return CacheManager(Config(key,
            stalePeriod: Duration(days: keepDays), // not shown for that long: dropped
            maxNrOfCacheObjects: maxPictures,
            fileSystem: KeptPicFiles(key), // the app's cache folder, not the temp folder (pic_files.dart)
            repo: JsonCacheInfoRepository(databaseName: key))); // no database plugin needed (desktop too)
      }();

  static String originOf(Uri u) => '${u.scheme}://${u.host}${u.hasPort ? ':${u.port}' : ''}';

  /// Forget every kept picture (Settings).
  static Future<void> clear() async {
    final a = TmdbImages.api;
    if (a != null && a.settings.server.isNotEmpty) await forOrigin(originOf(Uri.parse(a.settings.server))).emptyCache();
    for (final c in _caches.values) {
      await c.emptyCache();
    }
  }

  /// [url] as shown on screen → where to fetch it, its cache key and its cache. null: a file
  /// on this device (offline library) or nothing at all.
  static PicSource? of(String url, {Map<String, String>? headers}) {
    if (url.isEmpty) return null;
    final a = TmdbImages.api;
    final server = a == null || a.settings.server.isEmpty ? null : Uri.parse(a.settings.server);
    final k = TmdbImages.keyOf(url);
    if (k != null) {
      // TMDB pictures (and edits' pictures): from the server's copy, like the web app
      if (server != null) {
        return PicSource(server.resolve('api/img/$k').toString(), 'img/$k', a!.authHeaders, forOrigin(originOf(server)));
      }
      if (k.startsWith('ext/')) return null;
      return PicSource('${TmdbImages.tmdb}$k', 'tmdb/$k', null, forOrigin('web'));
    }
    if (!url.startsWith('http')) return null;
    final u = Uri.parse(url);
    final origin = originOf(u);
    final mine = server != null && origin == originOf(server);
    // a key without the session (?token=): the same picture after signing in again
    final q = Map.of(u.queryParameters)..remove('token');
    final key = '${u.path}${q.isEmpty ? '' : '?${Uri(queryParameters: q).query}'}';
    return PicSource(url, mine ? key : url, headers ?? (mine ? a!.authHeaders : null), forOrigin(mine ? origin : 'web'));
  }
}

/// The picture for a URL, kept on this device (see [PicCache]).
ImageProvider netImageProvider(String url, {Map<String, String>? headers}) {
  final p = PicCache.of(url, headers: headers);
  if (p == null) return FileImage(File(url));
  return CachedNetworkImageProvider(p.url, cacheKey: p.key, headers: p.headers, cacheManager: p.cache);
}
