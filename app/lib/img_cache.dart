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

  /// The app's connection to the server (set when it's made).
  static Api? api;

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

  static Future<Directory>? _dir;
  static Future<Directory> _folder() => _dir ??= () async {
        final d = Directory('${(await getApplicationCacheDirectory()).path}${Platform.pathSeparator}tmdb-images');
        await d.create(recursive: true);
        return d;
      }();

  static final _loading = <String, Future<Uint8List?>>{};

  /// The picture's bytes: from this device, else downloaded (and kept). Null when it can't be had.
  static Future<Uint8List?> bytes(String key) =>
      _loading[key] ??= _load(key).whenComplete(() => _loading.remove(key));

  /// The file on this device, downloading it first if needed ('' when it can't be had).
  static Future<String> file(String key) async {
    if (await bytes(key) == null) return '';
    return _path(await _folder(), key);
  }

  static String _path(Directory d, String key) => '${d.path}${Platform.pathSeparator}${key.replaceAll('/', '_')}';

  static Future<Uint8List?> _load(String key) async {
    final d = await _folder();
    final f = File(_path(d, key));
    try {
      if (await f.exists() && await f.length() > 0) return await f.readAsBytes();
    } catch (_) {}
    final a = api;
    final tries = <(Uri, Map<String, String>?)>[
      if (a != null && a.settings.server.isNotEmpty) (Uri.parse(a.settings.server).resolve('api/img/$key'), a.authHeaders),
      if (!key.startsWith('ext/')) (Uri.parse('$tmdb$key'), null), // TMDB itself, for an older server
    ];
    for (final (u, h) in tries) {
      try {
        final r = await http.get(u, headers: h).timeout(const Duration(seconds: 20));
        final ct = r.headers['content-type'] ?? 'image/';
        if (r.statusCode != 200 || r.bodyBytes.isEmpty || !ct.startsWith('image/')) continue;
        try {
          final tmp = File('${f.path}.part');
          await tmp.writeAsBytes(r.bodyBytes, flush: true);
          await tmp.rename(f.path);
        } catch (_) {} // can't keep it: still show it
        return r.bodyBytes;
      } catch (_) {}
    }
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
    return decode(await ui.ImmutableBuffer.fromUint8List(b));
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
