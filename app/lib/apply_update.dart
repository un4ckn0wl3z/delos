// Windows self-update, done by the new Delos itself: the old Delos unpacks the download and
// starts the new Delos.exe from there with --delos-apply-update. That process never opens a
// window: it waits for the old Delos to quit, copies the new files over the install (keeping
// a backup, retrying files that are still in use), starts the updated Delos and exits.
// No PowerShell, so nothing extra for an antivirus or a policy to block.
import 'dart:ffi';
import 'dart:io';

const applyUpdateFlag = '--delos-apply-update';

String get updateLogPath => '${Directory.systemTemp.path}${Platform.pathSeparator}delos-update.log';

void updateLog(String m) {
  try {
    File(updateLogPath).writeAsStringSync('${DateTime.now().toIso8601String().substring(0, 19)} $m\n', mode: FileMode.append);
  } catch (_) {}
}

/// Runs the update when Delos was started with [applyUpdateFlag]; never returns.
Future<Never> applyUpdate(List<String> args) async {
  String? arg(String name) {
    final i = args.indexOf(name);
    return i >= 0 && i + 1 < args.length ? args[i + 1] : null;
  }

  final pid = int.tryParse(arg('--pid') ?? '') ?? 0;
  final dest = arg('--dest') ?? '';
  final ready = arg('--ready');
  final restart = !args.contains('--no-restart'); // tests
  final src = File(Platform.resolvedExecutable).parent.path;
  final sep = Platform.pathSeparator;
  updateLog('updater started: new Delos $pid → $dest (from $src)');
  if (ready != null) {
    try {
      File(ready).writeAsStringSync('ok');
    } catch (e) {
      updateLog("can't write $ready: $e");
    }
  }
  if (dest.isEmpty || !Directory(dest).existsSync()) {
    updateLog('no install folder: $dest');
    exit(1);
  }
  final oldExe = '$dest${sep}Delos.exe';

  // wait for the old Delos to quit (stop it after a minute)
  if (pid > 0 && !_waitExit(pid, const Duration(seconds: 60))) {
    updateLog('process $pid is still running after 60 s: stopping it');
    Process.killPid(pid);
    _waitExit(pid, const Duration(seconds: 10));
  }
  sleep(const Duration(milliseconds: 500));

  final backup = Directory('${Directory.systemTemp.path}${sep}delos-update-backup');
  var ok = false;
  try {
    if (backup.existsSync()) backup.deleteSync(recursive: true);
    _retry('backup', () => _copyTree(dest, backup.path));
    _retry('copy', () => _copyTree(src, dest));
    ok = true;
    updateLog('updated');
  } catch (e) {
    updateLog('failed: $e - putting the old version back');
    try {
      if (backup.existsSync()) _copyTree(backup.path, dest);
    } catch (e) {
      updateLog('restoring failed too: $e');
    }
  }
  try {
    if (backup.existsSync()) backup.deleteSync(recursive: true);
  } catch (_) {}
  if (restart) {
    try {
      await Process.start(oldExe, const [], workingDirectory: dest, mode: ProcessStartMode.detached);
    } catch (e) {
      updateLog("couldn't start $oldExe: $e");
    }
  }
  exit(ok ? 0 : 1);
}

/// Files can stay in use for a moment after Delos quits (antivirus, indexer): try again.
void _retry(String what, void Function() f) {
  Object? last;
  for (var i = 0; i < 30; i++) {
    try {
      f();
      return;
    } catch (e) {
      last = e;
      if (i % 5 == 0) updateLog('$what: $e (trying again)');
      sleep(const Duration(milliseconds: 700));
    }
  }
  throw last ?? '$what failed';
}

void _copyTree(String from, String to) {
  final sep = Platform.pathSeparator;
  Directory(to).createSync(recursive: true);
  for (final e in Directory(from).listSync(recursive: true, followLinks: false)) {
    final rel = e.path.substring(from.length + 1);
    final target = '$to$sep$rel';
    if (e is Directory) {
      Directory(target).createSync(recursive: true);
    } else if (e is File) {
      Directory(File(target).parent.path).createSync(recursive: true);
      e.copySync(target);
    }
  }
}

/// Waits for process [pid] to end; true if it has.
bool _waitExit(int pid, Duration timeout) {
  if (!Platform.isWindows) {
    final end = DateTime.now().add(timeout);
    while (DateTime.now().isBefore(end)) {
      if (Process.runSync('kill', ['-0', '$pid']).exitCode != 0) return true;
      sleep(const Duration(milliseconds: 300));
    }
    return false;
  }
  final k32 = DynamicLibrary.open('kernel32.dll');
  final openProcess = k32.lookupFunction<IntPtr Function(Uint32, Int32, Uint32), int Function(int, int, int)>('OpenProcess');
  final wait = k32.lookupFunction<Uint32 Function(IntPtr, Uint32), int Function(int, int)>('WaitForSingleObject');
  final close = k32.lookupFunction<Int32 Function(IntPtr), int Function(int)>('CloseHandle');
  const synchronize = 0x00100000;
  final h = openProcess(synchronize, 0, pid);
  if (h == 0) return true; // already gone
  try {
    return wait(h, timeout.inMilliseconds) == 0; // WAIT_OBJECT_0
  } finally {
    close(h);
  }
}
