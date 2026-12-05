import 'dart:convert';
import 'dart:io';

import 'package:flutter/foundation.dart';
import 'package:path_provider/path_provider.dart';

import 'api.dart';
import 'audio.dart';
import 'library.dart';
import 'settings.dart';

/// CI hook for the emulator test: when the harness pushes `autotest.json` into this app's
/// external files folder (only adb or the app itself can write there), sign in to the given
/// server and start music, so the media notification / lock-screen controls can be checked.
/// The file is deleted as soon as it's read.
class AutoTest {
  static Map? config;

  static Future<void> load(Settings s) async {
    if (!Platform.isAndroid) return;
    try {
      final dir = await getExternalStorageDirectory();
      if (dir == null) return;
      final f = File('${dir.path}/autotest.json');
      if (!await f.exists()) return;
      final c = jsonDecode(await f.readAsString()) as Map;
      await f.delete();
      s.server = '${c['server']}';
      s.username = '${c['user']}';
      s.password = '${c['pass']}';
      s.token = 'autotest'; // the first request gets 401 and signs in with the password
      config = c;
      debugPrint('AUTOTEST: config loaded for ${c['server']}');
    } catch (e) {
      debugPrint('AUTOTEST: $e');
    }
  }

  /// `"play":"queue"` (tools/android-queue-test.sh): let a queue run on by itself while the
  /// server answers /api/me slowly (tools/ci-slow-proxy), and log whether the next song
  /// starts. Two song changes:
  ///   A — the session was checked moments ago (the usual case while a queue plays);
  ///   B — the session has to be checked again, and /api/me answers after 60 s (as in the
  ///       crash report: "Server did not respond (timeout)" from AudioController._load).
  static Future<void> queue(AudioController audio, Api api, LibraryRepo repo) async {
    Future<void> slow(int seconds) async {
      final c = HttpClient();
      try {
        final r = await (await c.getUrl(Uri.parse('${api.settings.server}__slow?me=$seconds'))).close();
        await r.drain<void>();
      } finally {
        c.close();
      }
    }

    // song [want] of the queue is playing (and has really started)
    Future<bool> playingSong(int want, int seconds) async {
      for (var i = 0; i < seconds * 2; i++) {
        if (audio.index == want && audio.playing && audio.position > const Duration(seconds: 1)) return true;
        await Future.delayed(const Duration(milliseconds: 500));
      }
      return false;
    }

    // play song [from] to its end and see whether song from+1 starts by itself
    Future<void> songChange(String name, int from) async {
      for (var i = 0; i < 60 && audio.duration <= Duration.zero; i++) {
        await Future.delayed(const Duration(milliseconds: 500));
      }
      debugPrint('AUTOTEST: queue $name transition');
      audio.seek(audio.duration - const Duration(seconds: 3));
      final ok = await playingSong(from + 1, 90);
      debugPrint(ok
          ? 'AUTOTEST: queue $name ok index=${audio.index}'
          : 'AUTOTEST: queue $name stuck index=${audio.index} playing=${audio.playing}');
    }

    try {
      final d = await repo.lib(LibraryRepo.allMusic);
      if (d.items.length < 3) throw 'need 3 songs, the library has ${d.items.length}';
      await audio.playQueue(d.items, 0);
      if (!await playingSong(0, 30)) throw 'the first song did not start';
      debugPrint('AUTOTEST: queue started');
      await Future.delayed(const Duration(seconds: 6)); // the harness turns the screen off
      await slow(60);
      await songChange('A', 0);
      api.resetSessionCheck();
      await songChange('B', 1);
    } catch (e) {
      debugPrint('AUTOTEST: queue failed: $e');
    } finally {
      await slow(0).catchError((Object _) {});
      debugPrint('AUTOTEST: queue done');
    }
  }
}
