import 'dart:async';
import 'dart:io';
import 'dart:typed_data';
import 'dart:ui' as ui;

import 'package:flutter/foundation.dart';
import 'package:flutter/painting.dart';
import 'package:http/http.dart' as http;
import 'package:path_provider/path_provider.dart';

import 'api.dart';

/// TMDB pictures (posters, backdrops, cast photos, episode pictures) kept on this device.
///
/// A TMDB file name never changes its picture, so once a picture is here it is used from
/// here, with no network at all. The first time it comes from the server's own copy
/// (/api/img, so it works when TMDB is down), or from TMDB itself when the server is too
/// old or can't be reached.
class TmdbImages {
  static const tmdb = 'https://image.tmdb.org/t/p/';

  /// The signed-in connection to the server the library comes from. Set by the home screen
  /// (an Api made only to check another server, or for the offline player, must not take it).
  static Api? api;

  /// How the pictures are doing, for Settings: fetched now / failed, and why the last one failed.
  static int fetched = 0, failed = 0, cached = 0, shown = 0;

  /// The latest pictures, decoded-ready, so a card scrolled back into view shows at once (and
  /// Flutter's image cache sees the same bytes again).
  static final _mem = <String, Uint8List>{};
  static Uint8List? peek(String key) {
    final b = _mem.remove(key);
    if (b != null) _mem[key] = b; // most recent last
    return b;
  }

  static void _keep(String key, Uint8List b) {
    _mem.remove(key);
    _mem[key] = b;
    while (_mem.length > 300) {
      _mem.remove(_mem.keys.first);
    }
  }

  /// A picture that came but doesn't show (it doesn't decode): why, for Settings.
  static void noteShowError(String key, Object error, Uint8List b) {
    final head = String.fromCharCodes(b.take(24).map((c) => c >= 32 && c < 127 ? c : 46));
    _mem.remove(key);
    scheduleMicrotask(() => _note('$key — doesn\'t show (${b.length} bytes, starts "$head"): $error'));
  }

  static void noteShown() => scheduleMicrotask(() {
        shown++;
        status.value++;
      });
  static String lastError = '';
  static final status = ValueNotifier<int>(0);
  static void _note(String? err) {
    if (err == null) {
      fetched++;
    } else {
      failed++;
      lastError = err;
      debugPrint('pictures: $err');
    }
    status.value++;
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
  static Future<Uint8List?> bytes(String key) {
    final m = peek(key);
    if (m != null) return SynchronousFuture<Uint8List?>(m);
    return _loading[key] ??= _load(key).then((b) {
      if (b != null) _keep(key, b);
      return b;
    }).whenComplete(() => _loading.remove(key));
  }

  /// The file on this device, downloading it first if needed ('' when it can't be had).
  static Future<String> file(String key) async {
    if (await bytes(key) == null) return '';
    final d = await _folder();
    return d == null ? '' : _path(d, key);
  }

  static String _path(Directory d, String key) => '${d.path}${Platform.pathSeparator}${key.replaceAll('/', '_')}';

  /// A kept picture that doesn't decode (a broken or wrong file): thrown away and fetched again.
  static Future<Uint8List?> refetch(String key, Object error, Uint8List bad) async {
    final head = String.fromCharCodes(bad.take(24).map((c) => c >= 32 && c < 127 ? c : 46));
    _note('$key — kept copy doesn\'t decode (${bad.length} bytes, starts "$head"): $error');
    final d = await _folder();
    if (d != null) {
      try {
        await File(_path(d, key)).delete();
      } catch (_) {}
    }
    return _load(key, network: true);
  }

  static Future<Uint8List?> _load(String key, {bool network = false}) async {
    final d = await _folder();
    final f = d == null ? null : File(_path(d, key));
    try {
      if (!network && f != null && await f.exists() && await f.length() > 0) {
        final b = await f.readAsBytes();
        cached++;
        status.value++;
        return b;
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

/// An ImageProvider for a TMDB picture through [TmdbImages].
@immutable
class TmdbImage extends ImageProvider<TmdbImage> {
  const TmdbImage(this.key);
  final String key;

  @override
  Future<TmdbImage> obtainKey(ImageConfiguration configuration) => SynchronousFuture<TmdbImage>(this);

  @override
  ImageStreamCompleter loadImage(TmdbImage key, ImageDecoderCallback decode) =>
      MultiFrameImageStreamCompleter(codec: _codec(decode), scale: 1.0, debugLabel: 'tmdb:${this.key}');

  Future<ui.Codec> _codec(ImageDecoderCallback decode) async {
    final b = await TmdbImages.bytes(key);
    if (b == null) {
      // not here and no way to get it now: let the next look try again
      scheduleMicrotask(() => PaintingBinding.instance.imageCache.evict(this));
      throw StateError('picture not available: $key');
    }
    try {
      return await decode(await ui.ImmutableBuffer.fromUint8List(b));
    } catch (e) {
      // a kept copy that isn't a picture (a broken download, an error page): fetch it again
      final again = await TmdbImages.refetch(key, e, b);
      if (again == null) {
        scheduleMicrotask(() => PaintingBinding.instance.imageCache.evict(this));
        rethrow;
      }
      try {
        return await decode(await ui.ImmutableBuffer.fromUint8List(again));
      } catch (e2) {
        TmdbImages._note('$key — the fetched picture doesn\'t decode either (${again.length} bytes): $e2');
        rethrow;
      }
    }
  }

  @override
  bool operator ==(Object other) => other is TmdbImage && other.key == key;
  @override
  int get hashCode => key.hashCode;
}

/// The picture for a URL: a TMDB one from this device / the server's copy, any other from the network.
ImageProvider netImageProvider(String url, {Map<String, String>? headers}) {
  final k = TmdbImages.keyOf(url);
  return k != null ? TmdbImage(k) : NetworkImage(url, headers: headers);
}
