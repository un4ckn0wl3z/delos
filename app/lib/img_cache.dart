import 'dart:io';
import 'dart:typed_data';

import 'package:flutter/foundation.dart';
import 'package:flutter/painting.dart';
import 'package:http/http.dart' as http;
import 'package:path_provider/path_provider.dart';

import 'api.dart';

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

/// The picture for a URL. A TMDB one comes from the server's copy (/api/img, like the web app),
/// so it shows when TMDB is down; any other from the network as it is. Flutter keeps the
/// pictures in memory while the app runs; the server keeps them for good.
ImageProvider netImageProvider(String url, {Map<String, String>? headers}) {
  final k = TmdbImages.keyOf(url);
  final a = TmdbImages.api;
  if (k != null && a != null && a.settings.server.isNotEmpty) {
    return NetworkImage(Uri.parse(a.settings.server).resolve('api/img/$k').toString(), headers: a.authHeaders);
  }
  if (k != null && k.startsWith('ext/')) return NetworkImage(url, headers: headers); // relative: nothing better
  return NetworkImage(k != null ? '${TmdbImages.tmdb}$k' : url, headers: headers);
}
