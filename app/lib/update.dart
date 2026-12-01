import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:flutter/material.dart';
import 'package:http/http.dart' as http;
import 'package:url_launcher/url_launcher.dart';

import 'apply_update.dart';
import 'settings.dart';
import 'single_instance.dart';
import 'tray.dart';

/// Set by CI: flutter build apk --dart-define=APP_VERSION=1.2.0
const appVersion = String.fromEnvironment('APP_VERSION', defaultValue: 'dev');
const _repo = 'un4ckn0wl3z/delos';

class AppRelease {
  AppRelease(this.version, this.notes, this.pageUrl, this.apkUrl);
  final String version, notes, pageUrl;
  final String? apkUrl;
}

bool newerThan(String a, String b) {
  List<int> parts(String v) => v
      .replaceFirst(RegExp('^v'), '')
      .split('.')
      .map((p) => int.tryParse(p.split('-').first) ?? 0)
      .toList();
  final x = parts(a), y = parts(b);
  for (var i = 0; i < 3; i++) {
    final p = i < x.length ? x[i] : 0, q = i < y.length ? y[i] : 0;
    if (p != q) return p > q;
  }
  return false;
}

/// Release asset for this device: the IPA on iOS, or the APK for the CPU on Android
/// (Dart's Platform.version ends with `on "android_arm64"`).
String _assetName() {
  if (Platform.isIOS) return 'streammkv-ios.ipa';
  if (Platform.isWindows) return 'streammkv-windows-x64.zip';
  if (Platform.isLinux) return 'streammkv-linux-x64.tar.gz';
  if (Platform.isMacOS) return 'streammkv-macos.zip';
  final v = Platform.version;
  final abi = v.contains('android_arm64')
      ? 'arm64-v8a'
      : v.contains('android_x64')
          ? 'x86_64'
          : v.contains('android_arm')
              ? 'armeabi-v7a'
              : 'arm64-v8a';
  return 'streammkv-android-$abi.apk';
}

Future<AppRelease?> fetchLatestRelease() async {
  try {
    final r = await http.get(Uri.parse('https://api.github.com/repos/$_repo/releases/latest'),
        headers: {'Accept': 'application/vnd.github+json'}).timeout(const Duration(seconds: 15));
    if (r.statusCode != 200) return null;
    final j = jsonDecode(r.body) as Map;
    final name = _assetName();
    String? apk;
    for (final a in (j['assets'] as List? ?? const [])) {
      if ((a as Map)['name'] == name) apk = a['browser_download_url'] as String?;
    }
    return AppRelease(
      (j['tag_name'] as String? ?? '').replaceFirst(RegExp('^v'), ''),
      j['body'] as String? ?? '',
      j['html_url'] as String? ?? 'https://github.com/$_repo/releases/latest',
      apk,
    );
  } catch (_) {
    return null;
  }
}

/// Shows an update dialog if a newer release exists. [manual] also reports "up to date".
Future<void> checkForUpdate(BuildContext context, Settings settings, {bool manual = false}) async {
  final rel = await fetchLatestRelease();
  if (!context.mounted) return;
  if (rel == null) {
    if (manual) _snack(context, 'Could not reach GitHub');
    return;
  }
  final available = appVersion != 'dev' && newerThan(rel.version, appVersion);
  if (!available) {
    if (manual) _snack(context, appVersion == 'dev' ? 'Development build' : 'You have the latest version ($appVersion)');
    return;
  }
  if (!manual && settings.skipVersion == rel.version) return;
  final notes = rel.notes.length > 600 ? '${rel.notes.substring(0, 600)}…' : rel.notes;
  await showDialog<void>(
    context: context,
    builder: (ctx) => AlertDialog(
      title: Text('Delos ${rel.version}'),
      content: SingleChildScrollView(
        child: Column(crossAxisAlignment: CrossAxisAlignment.start, mainAxisSize: MainAxisSize.min, children: [
          Text('You have $appVersion.'),
          if (notes.trim().isNotEmpty) ...[
            const SizedBox(height: 12),
            Text(notes, style: const TextStyle(fontSize: 13, color: Color(0xFF9AA3B2))),
          ],
          const SizedBox(height: 12),
          Text(
              Platform.isIOS
                  ? 'Update it in SideStore / AltStore (My Apps → refresh sources), or download the IPA and open it with SideStore.'
                  : Platform.isMacOS
                  ? 'Download the new build, quit Delos and replace Delos.app (or the old StreamMKV.app) in Applications.'
                  : selfUpdates
                  ? 'Delos downloads it, closes, puts the new version in place of this one and opens again.'
                  : 'The APK downloads in your browser — open it to install. If Android says "App not installed", uninstall the old version first (your progress is kept on the server).',
              style: const TextStyle(fontSize: 12, color: Color(0xFF7D8696))),
        ]),
      ),
      actions: [
        TextButton(
          onPressed: () {
            settings.skipVersion = rel.version;
            Navigator.pop(ctx);
          },
          child: const Text('Skip'),
        ),
        TextButton(onPressed: () => Navigator.pop(ctx), child: const Text('Later')),
        FilledButton(
          onPressed: () {
            Navigator.pop(ctx);
            if (selfUpdates && rel.apkUrl != null) {
              installUpdate(context, rel);
            } else {
              launchUrl(Uri.parse(rel.apkUrl ?? rel.pageUrl), mode: LaunchMode.externalApplication);
            }
          },
          child: Text(selfUpdates && rel.apkUrl != null ? 'Update and restart' : 'Download'),
        ),
      ],
    ),
  );
}

void _snack(BuildContext context, String msg) =>
    ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(msg)));

// ---------------------------------------------------------------- desktop self-update

/// Windows and Linux update themselves: download, quit, swap the files, start again.
bool get selfUpdates => Platform.isWindows || Platform.isLinux;

/// Download [rel], then hand over to a small script that waits for Delos to quit, puts the
/// new files over the folder Delos runs from (wherever that is; on Windows it asks for admin
/// rights when the folder needs them), keeps a backup to go back to if anything fails, and
/// starts Delos again. Log: delos-update.log in the temp folder.
Future<void> installUpdate(BuildContext context, AppRelease rel) async {
  final url = rel.apkUrl!;
  final exe = Platform.resolvedExecutable;
  final dest = File(exe).parent.path;
  if (Platform.isLinux && !await _writable(dest)) {
    if (context.mounted) _snack(context, "Delos can't write to $dest — download the new version and replace the folder yourself");
    launchUrl(Uri.parse(url), mode: LaunchMode.externalApplication);
    return;
  }
  final progress = ValueNotifier<double?>(null);
  final status = ValueNotifier<String>('Downloading Delos ${rel.version}…');
  final client = http.Client();
  var cancelled = false;
  if (!context.mounted) return;
  unawaited(showDialog<void>(
    context: context,
    barrierDismissible: false,
    builder: (ctx) => PopScope(
      canPop: false,
      child: AlertDialog(
        title: const Text('Updating Delos'),
        content: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.start, children: [
          ValueListenableBuilder(valueListenable: status, builder: (_, v, __) => Text(v)),
          const SizedBox(height: 12),
          ValueListenableBuilder(valueListenable: progress, builder: (_, v, __) => LinearProgressIndicator(value: v)),
        ]),
        actions: [
          TextButton(
            onPressed: () {
              cancelled = true;
              client.close();
              Navigator.pop(ctx);
            },
            child: const Text('Cancel'),
          ),
        ],
      ),
    ),
  ));
  final work = Directory('${Directory.systemTemp.path}${Platform.pathSeparator}delos-update');
  final file = File('${work.path}${Platform.pathSeparator}${Uri.parse(url).pathSegments.last}');
  try {
    await work.create(recursive: true);
    final res = await client.send(http.Request('GET', Uri.parse(url)));
    if (res.statusCode != 200) throw 'download failed (${res.statusCode})';
    final total = res.contentLength ?? 0;
    final sink = file.openWrite();
    var got = 0;
    await for (final chunk in res.stream) {
      sink.add(chunk);
      got += chunk.length;
      if (total > 0) progress.value = got / total;
      status.value = 'Downloading Delos ${rel.version}… ${(got / 1048576).toStringAsFixed(0)}${total > 0 ? ' / ${(total / 1048576).toStringAsFixed(0)}' : ''} MB';
    }
    await sink.close();
    if (got < 1 << 20 || (total > 0 && got != total)) throw 'the download is incomplete';
    if (cancelled) return;
    // unpack while Delos still runs, so it is closed only for the copy
    status.value = 'Unpacking…';
    progress.value = null;
    final files = Directory('${work.path}${Platform.pathSeparator}files');
    if (await files.exists()) await files.delete(recursive: true);
    await files.create();
    final r = Platform.isWindows
        ? await Process.run('powershell.exe', [
            '-NoProfile', '-ExecutionPolicy', 'Bypass', '-Command',
            "Expand-Archive -LiteralPath '${file.path.replaceAll("'", "''")}' -DestinationPath '${files.path.replaceAll("'", "''")}' -Force",
          ])
        : await Process.run('tar', ['xzf', file.path, '-C', files.path]);
    final src = '${files.path}${Platform.pathSeparator}Delos';
    final entry = File('$src${Platform.pathSeparator}${Platform.isWindows ? 'Delos.exe' : 'streammkv'}');
    if (r.exitCode != 0 || !await entry.exists()) throw "couldn't unpack it ${'${r.stderr}'.trim()}";
    await file.delete().catchError((Object _) => file);
    if (cancelled) return;
    status.value = 'Restarting…';
    final script = await _writeScript(work.path);
    // The updater writes this file as its first act; Delos quits only once it's there, so
    // an updater that never gets going (blocked by antivirus, say) can't leave you with
    // Delos closed and nothing coming back.
    final ready = File('${work.path}${Platform.pathSeparator}ready');
    if (await ready.exists()) await ready.delete();
    updateLog('Delos $pid: starting the updater for ${rel.version} (into $dest)');
    try {
      if (Platform.isWindows && await _writable(dest)) {
        // the new Delos.exe installs itself (apply_update.dart)
        await Process.start(entry.path, [applyUpdateFlag, '--pid', '$pid', '--dest', dest, '--ready', ready.path],
            workingDirectory: src, mode: ProcessStartMode.detached);
      } else if (Platform.isWindows) {
        // the install needs admin rights (e.g. Program Files): the script asks for them
        await Process.start('powershell.exe', [
          '-NoProfile', '-ExecutionPolicy', 'Bypass', '-WindowStyle', 'Hidden', '-File', script,
          '-ProcId', '$pid', '-Src', src, '-Dest', dest, '-Exe', exe, '-Ready', ready.path,
        ], mode: ProcessStartMode.detached);
      } else {
        await Process.start('/bin/sh', [script, '$pid', src, dest, exe, ready.path], mode: ProcessStartMode.detached);
      }
    } catch (e) {
      updateLog('could not start the updater: $e');
      throw "couldn't start the updater ($e)";
    }
    var started = false;
    for (var i = 0; i < 60 && !started; i++) {
      await Future<void>.delayed(const Duration(milliseconds: 250));
      started = await ready.exists();
    }
    if (!started) {
      updateLog('the updater did not start within 15 s — Delos keeps running');
      throw "the updater didn't start (an antivirus may have blocked it). The new version is unpacked in $src — "
          'close Delos and copy its files over $dest. Log: $updateLogPath';
    }
    updateLog('updater running: Delos $pid quits');
    await SingleInstance.release();
    await AppTray.instance.quit(); // exits
    exit(0);
  } catch (e) {
    client.close();
    if (cancelled) return;
    if (context.mounted) {
      Navigator.of(context, rootNavigator: true).pop();
      _snack(context, 'Update failed: $e');
    }
  }
}

Future<bool> _writable(String dir) async {
  try {
    final f = File('$dir${Platform.pathSeparator}.delos-write-test');
    await f.writeAsString('x');
    await f.delete();
    return true;
  } catch (_) {
    return false;
  }
}

Future<String> _writeScript(String dir) async {
  if (Platform.isWindows) {
    final f = File('$dir\\delos-update.ps1');
    await f.writeAsString(_ps1);
    return f.path;
  }
  final f = File('$dir/delos-update.sh');
  await f.writeAsString(_sh);
  return f.path;
}

const _ps1 = r"""
param([int]$ProcId, [string]$Src, [string]$Dest, [string]$Exe, [string]$Ready)
$ErrorActionPreference = 'Stop'
$log = Join-Path $env:TEMP 'delos-update.log'
function Log($m) { try { Add-Content -Path $log -Value ("{0} {1}" -f (Get-Date -Format s), $m) } catch {} }
Log "updater started (process $PID)"
# tell Delos we're running: it waits for this before it quits
if ($Ready) { try { [IO.File]::WriteAllText($Ready, 'ok') } catch { Log "can't write ${Ready}: $_" } }
# no write access there (e.g. Program Files): run this again with admin rights (one UAC prompt)
$probe = Join-Path $Dest ('.delos-write-test-' + [guid]::NewGuid())
try { [IO.File]::WriteAllText($probe, 'x'); Remove-Item $probe -Force }
catch {
  $admin = ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
  if (-not $admin) {
    Log "no write access to ${Dest}: asking for admin rights"
    $a = @('-NoProfile', '-ExecutionPolicy', 'Bypass', '-WindowStyle', 'Hidden', '-File', "`"$PSCommandPath`"",
           '-ProcId', $ProcId, '-Src', "`"$Src`"", '-Dest', "`"$Dest`"", '-Exe', "`"$Exe`"")
    try { Start-Process powershell -Verb RunAs -WindowStyle Hidden -ArgumentList $a }
    catch { Log "admin rights refused: $_"; Start-Process -FilePath $Exe }
    exit
  }
}
Log "updating $Dest from $Src (waiting for process $ProcId)"
try { Wait-Process -Id $ProcId -Timeout 60 -ErrorAction SilentlyContinue } catch {}
if (Get-Process -Id $ProcId -ErrorAction SilentlyContinue) {
  Log "process $ProcId is still running after 60 s: stopping it"
  try { Stop-Process -Id $ProcId -Force -ErrorAction SilentlyContinue; Wait-Process -Id $ProcId -Timeout 10 -ErrorAction SilentlyContinue } catch {}
}
Start-Sleep -Milliseconds 500
$backup = Join-Path $env:TEMP 'delos-update-backup'
try {
  Remove-Item $backup -Recurse -Force -ErrorAction SilentlyContinue
  if (-not (Test-Path (Join-Path $Src 'Delos.exe'))) { throw 'Delos.exe is not in the download' }
  # files can stay in use for a moment after Delos quits (antivirus, indexer): retry
  $saved = $false; $done = $false
  for ($i = 0; $i -lt 30 -and -not $done; $i++) {
    try {
      if (-not $saved) {
        Remove-Item $backup -Recurse -Force -ErrorAction SilentlyContinue
        Copy-Item -Path $Dest -Destination $backup -Recurse -Force
        $saved = $true
      }
      Copy-Item -Path (Join-Path $Src '*') -Destination $Dest -Recurse -Force
      $done = $true
    }
    catch { Log "copy: $_ (trying again)"; Start-Sleep -Milliseconds 700 }
  }
  if (-not $done) { if (-not $saved) { Remove-Item $backup -Recurse -Force -ErrorAction SilentlyContinue }; throw 'the files stayed in use' }
  Log 'updated'
  Start-Process -FilePath (Join-Path $Dest 'Delos.exe') -WorkingDirectory $Dest
} catch {
  Log "failed: $_ - putting the old version back"
  if (Test-Path $backup) { Copy-Item -Path (Join-Path $backup '*') -Destination $Dest -Recurse -Force -ErrorAction SilentlyContinue }
  Start-Process -FilePath $Exe -WorkingDirectory $Dest
}
Remove-Item $backup, (Split-Path $Src) -Recurse -Force -ErrorAction SilentlyContinue
""";

const _sh = r"""#!/bin/sh
PID=$1; SRC=$2; DEST=$3; EXE=$4; READY=$5
exec >>/tmp/delos-update.log 2>&1
[ -n "$READY" ] && echo ok > "$READY"
echo "$(date) updating $DEST from $SRC"
i=0; while kill -0 "$PID" 2>/dev/null && [ $i -lt 120 ]; do sleep 0.5; i=$((i+1)); done
kill -0 "$PID" 2>/dev/null && { echo "process $PID still running: stopping it"; kill -9 "$PID"; sleep 1; }
NEW="$EXE"
if [ -x "$SRC/streammkv" ]; then
  BK=$(mktemp -d); cp -a "$DEST/." "$BK/"
  if cp -a "$SRC/." "$DEST/"; then echo updated; NEW="$DEST/streammkv"; else echo "copy failed: back to the old version"; cp -a "$BK/." "$DEST/"; fi
  rm -rf "$BK"
else
  echo "bad download"
fi
rm -rf "$(dirname "$SRC")"
cd "$DEST" && nohup setsid "$NEW" >/dev/null 2>&1 &
""";
