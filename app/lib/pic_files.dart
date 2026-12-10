import 'dart:io' as io;

import 'package:file/file.dart' as fs;
import 'package:file/local.dart';
import 'package:flutter_cache_manager/flutter_cache_manager.dart';
import 'package:path_provider/path_provider.dart';

/// Where kept pictures go (img_cache.dart): the app's own cache folder — ~/.cache/… on Linux,
/// AppData\Local\… on Windows, Library/Caches on macOS / iOS, the app's cache on Android —
/// not the system's temp folder, which Linux empties at each restart and Windows' Storage
/// Sense cleans out. Pictures kept in the temp folder by 2.9.5 and before are moved over.
class KeptPicFiles implements FileSystem {
  KeptPicFiles(String key) : _dir = _open(key);
  final Future<fs.Directory> _dir;
  static const _local = LocalFileSystem();

  /// The folder every server's pictures go in (one subfolder each).
  static Future<io.Directory> base() async {
    try {
      return await getApplicationCacheDirectory();
    } catch (_) {
      return getTemporaryDirectory(); // a platform without a cache folder
    }
  }

  static Future<fs.Directory> _open(String key) async {
    final b = await base();
    final d = _local.directory('${b.path}${io.Platform.pathSeparator}$key');
    if (!await d.exists()) {
      try {
        await io.Directory(b.path).create(recursive: true);
        final old = io.Directory('${(await getTemporaryDirectory()).path}${io.Platform.pathSeparator}$key');
        if (old.path != d.path && await old.exists()) await old.rename(d.path);
      } catch (_) {
        // on another disk (Linux's /tmp in memory): fetched again as they show
      }
      if (!await d.exists()) await d.create(recursive: true);
    }
    return d;
  }

  @override
  Future<fs.File> createFile(String name) async {
    final d = await _dir;
    if (!await d.exists()) await d.create(recursive: true);
    return d.childFile(name);
  }
}
