import 'dart:async';
import 'dart:convert';
import 'dart:ffi';
import 'dart:io';

import 'package:ffi/ffi.dart';
import 'package:flutter/foundation.dart';
import 'package:path_provider/path_provider.dart';

/// Desktop: only one Delos at a time. Opening it again brings the running one to the front
/// (also out of the tray) and the new one quits before it shows a window.
///
/// Windows: a named mutex. macOS / Linux: an exclusive lock on a file. The running instance
/// listens on a loopback port (written next to the lock) for "show".
class SingleInstance {
  SingleInstance._();

  static RandomAccessFile? _lock; // kept open (and locked) for the life of the process
  static ServerSocket? _server;

  static bool get _desktop => !kIsWeb && (Platform.isWindows || Platform.isLinux || Platform.isMacOS);

  /// False when another instance is running (it was asked to show itself): quit then.
  static Future<bool> claim({required void Function() onShow}) async {
    if (!_desktop) return true;
    String dir;
    try {
      dir = (await getApplicationSupportDirectory()).path;
      await Directory(dir).create(recursive: true);
    } catch (e) {
      debugPrint('single instance: $e');
      return true; // never stop the app from starting over this
    }
    final portFile = File('$dir${Platform.pathSeparator}instance.port');
    final first = Platform.isWindows ? _windowsMutex() : _fileLock('$dir${Platform.pathSeparator}instance.lock');
    if (!first) {
      await _signal(portFile);
      return false;
    }
    try {
      final srv = await ServerSocket.bind(InternetAddress.loopbackIPv4, 0);
      _server = srv;
      await portFile.writeAsString('${srv.port}');
      srv.listen((s) {
        utf8.decoder.bind(s).join().timeout(const Duration(seconds: 3)).then((msg) {
          if (msg.trim() == 'show') onShow();
        }).catchError((Object _) {}).whenComplete(s.destroy);
      });
    } catch (e) {
      debugPrint('single instance: $e');
    }
    return true;
  }

  /// Ask the running instance to come to the front.
  static Future<void> _signal(File portFile) async {
    try {
      final port = int.parse((await portFile.readAsString()).trim());
      final s = await Socket.connect(InternetAddress.loopbackIPv4, port, timeout: const Duration(seconds: 2));
      s.write('show\n');
      await s.flush();
      await s.close();
    } catch (e) {
      debugPrint('single instance: signal: $e');
    }
  }

  static bool _fileLock(String path) {
    try {
      final f = File(path).openSync(mode: FileMode.append);
      try {
        f.lockSync(FileLock.exclusive); // non-blocking: throws when another process holds it
      } on FileSystemException {
        f.closeSync();
        return false;
      }
      _lock = f;
    } catch (e) {
      debugPrint('single instance: lock: $e');
    }
    return true;
  }

  static int _mutex = 0;

  static bool _windowsMutex() {
    try {
      final k32 = DynamicLibrary.open('kernel32.dll');
      final openMutex = k32.lookupFunction<IntPtr Function(Uint32, Int32, Pointer<Utf16>), int Function(int, int, Pointer<Utf16>)>('OpenMutexW');
      final createMutex = k32.lookupFunction<IntPtr Function(Pointer<Void>, Int32, Pointer<Utf16>), int Function(Pointer<Void>, int, Pointer<Utf16>)>('CreateMutexW');
      final closeHandle = k32.lookupFunction<Int32 Function(IntPtr), int Function(int)>('CloseHandle');
      // per signed-in user ("Local\"): two people on one PC each get their own Delos
      final name = r'Local\Delos.SingleInstance'.toNativeUtf16();
      try {
        const synchronize = 0x00100000;
        final h = openMutex(synchronize, 0, name);
        if (h != 0) {
          closeHandle(h);
          return false; // it exists: another Delos is running
        }
        _mutex = createMutex(nullptr, 0, name); // held until the process ends
      } finally {
        calloc.free(name);
      }
    } catch (e) {
      debugPrint('single instance: mutex: $e');
    }
    return true;
  }

  /// Before an update restarts the app: let the new process start cleanly.
  static Future<void> release() async {
    await _server?.close();
    _server = null;
    try {
      _lock?.unlockSync();
      _lock?.closeSync();
    } catch (_) {}
    _lock = null;
    if (_mutex != 0 && Platform.isWindows) {
      try {
        DynamicLibrary.open('kernel32.dll').lookupFunction<Int32 Function(IntPtr), int Function(int)>('CloseHandle')(_mutex);
      } catch (_) {}
      _mutex = 0;
    }
  }
}
