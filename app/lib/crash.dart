import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'api.dart';
import 'update.dart' show appVersion;

/// Crash reports to the server (crash.go; admins read them under Crash reports).
///
/// - Errors in the app's own (Dart) code: caught as they happen on every platform, kept
///   until the app is signed in, then sent.
/// - A crash that kills the app (libmpv, the engine, Java): nothing can be sent then.
///   Android keeps a record of it (ApplicationExitInfo; the tombstone with the backtrace on
///   Android 12+); the app reads it through `delos/crash` (patch_android.py) the next
///   time it starts and sends it.
///
/// Users can turn it off in Settings (`crashReports`).
class CrashReporter {
  CrashReporter._();
  static final instance = CrashReporter._();

  static const _ch = MethodChannel('delos/crash');
  static const _kPending = 'crash.pending', _kSince = 'crash.since', _kOn = 'crashReports';
  static const _maxPerRun = 8, _maxPending = 10, _maxText = 64 * 1024;

  SharedPreferences? _p;
  Api? _api;
  final _seen = <int>{};
  var _sent = 0;
  bool _flushing = false;
  String _device = '', _os = '';

  bool get enabled => _p?.getBool(_kOn) ?? true;
  set enabled(bool v) {
    _p?.setBool(_kOn, v);
    if (!v) _p?.remove(_kPending);
  }

  /// In main(), first thing after the binding: catch errors from here on.
  Future<void> init() async {
    try {
      _p = await SharedPreferences.getInstance();
    } catch (_) {}
    final prevFlutter = FlutterError.onError;
    FlutterError.onError = (d) {
      prevFlutter?.call(d);
      if (d.silent) return;
      record(d.exceptionAsString(), d.stack, context: d.context?.toDescription());
    };
    final prevPlatform = PlatformDispatcher.instance.onError;
    PlatformDispatcher.instance.onError = (e, st) {
      record(e.toString(), st);
      return prevPlatform?.call(e, st) ?? false;
    };
    _os = '${Platform.operatingSystem} ${Platform.operatingSystemVersion}';
    _device = Platform.operatingSystem;
    if (Platform.isAndroid) {
      try {
        final d = await _ch.invokeMapMethod<String, dynamic>('device');
        if (d != null) {
          _device = '${d['maker'] ?? ''} ${d['model'] ?? ''}'.trim();
          _os = 'Android ${d['release'] ?? '?'} (API ${d['sdk'] ?? '?'})';
        }
      } catch (_) {}
    }
  }

  /// A Dart error: kept (once per kind per run) and sent when signed in.
  void record(String error, StackTrace? stack, {String? context}) {
    if (!enabled || _p == null) return;
    final st = (stack ?? StackTrace.empty).toString();
    final first = error.split('\n').first.trim();
    // the same error from the same place: once per run (an error in build() repeats every frame)
    final key = Object.hash(first.replaceAll(RegExp(r'\d+'), '#'), st.split('\n').take(4).join('\n'));
    if (!_seen.add(key) || _seen.length > 64) return;
    var text = '$error${context != null ? '\n(while $context)' : ''}\n$st';
    if (text.length > _maxText) text = '${text.substring(0, _maxText)}\n… (cut)';
    final r = {
      'kind': 'dart',
      'time': DateTime.now().millisecondsSinceEpoch,
      'title': first.length > 200 ? '${first.substring(0, 200)}…' : first,
      'text': text,
    };
    final l = _p!.getStringList(_kPending) ?? [];
    l.add(jsonEncode(r));
    _p!.setStringList(_kPending, l.length > _maxPending ? l.sublist(l.length - _maxPending) : l);
    if (_api != null) unawaited(flush());
  }

  /// Signed in to [api]: send what's waiting, and what Android kept of earlier crashes.
  void attach(Api api) {
    _api = api;
    unawaited(flush());
  }

  Future<void> flush() async {
    final api = _api, p = _p;
    if (api == null || p == null || _flushing || !enabled) return;
    _flushing = true;
    try {
      if (Platform.isAndroid) await _androidExits(api, p);
      final l = p.getStringList(_kPending) ?? [];
      while (l.isNotEmpty && _sent < _maxPerRun) {
        if (!await _send(api, jsonDecode(l.first) as Map<String, dynamic>)) break;
        l.removeAt(0);
        await p.setStringList(_kPending, l);
      }
    } catch (e) {
      debugPrint('crash reports: $e');
    } finally {
      _flushing = false;
    }
  }

  // ApplicationExitInfo since the last one sent (the first run only notes where to start)
  Future<void> _androidExits(Api api, SharedPreferences p) async {
    final since = p.getInt(_kSince);
    final List<dynamic>? exits;
    try {
      exits = await _ch.invokeListMethod<dynamic>('exits', {'since': since ?? 0});
    } on MissingPluginException {
      return;
    }
    if (exits == null || exits.isEmpty) {
      if (since == null) await p.setInt(_kSince, DateTime.now().millisecondsSinceEpoch);
      return;
    }
    final list = [for (final e in exits) Map<String, dynamic>.from(e as Map)]
      ..sort((a, b) => (a['time'] as num).compareTo(b['time'] as num));
    if (since == null) {
      // first run with crash reports: the last week's latest few, not the phone's whole history
      final weekAgo = DateTime.now().subtract(const Duration(days: 7)).millisecondsSinceEpoch;
      list.removeWhere((e) => (e['time'] as num) < weekAgo);
      if (list.length > 3) list.removeRange(0, list.length - 3);
      await p.setInt(_kSince, DateTime.now().millisecondsSinceEpoch - 7 * 86400000);
      if (list.isEmpty) {
        await p.setInt(_kSince, DateTime.now().millisecondsSinceEpoch);
        return;
      }
    }
    for (final e in list) {
      if (_sent >= _maxPerRun) break;
      final trace = e['trace'];
      final r = <String, dynamic>{
        'kind': e['kind'],
        'time': e['time'],
        'text': [e['description'] ?? '', if (e['stack'] != null) '${e['stack']}'].where((s) => '$s'.isNotEmpty).join('\n'),
        'extra': 'Exit: ${e['reasonName']} · status ${e['status']} · ${e['importanceName']} · '
            'memory: PSS ${_mb(e['pss'])}, RSS ${_mb(e['rss'])} · process ${e['process']}',
        if (trace is Uint8List && trace.isNotEmpty) 'traceGz': base64Encode(gzip.encode(trace)),
      };
      if (!await _send(api, r)) return;
      await p.setInt(_kSince, (e['time'] as num).toInt());
    }
  }

  static String _mb(Object? kb) => kb is num && kb > 0 ? '${(kb / 1024).round()} MB' : '?';

  Future<bool> _send(Api api, Map<String, dynamic> r) async {
    try {
      await api.sendCrash({
        ...r,
        'version': appVersion,
        'platform': Platform.operatingSystem,
        'device': _device,
        'os': _os,
      });
      _sent++;
      return true;
    } on ApiException catch (e) {
      // the server won't ever take this one (an older server, a bad or too big report): drop it;
      // anything else (offline, signed out, too many this hour): try again later
      return e.status == 400 || e.status == 404 || e.status == 405 || e.status == 413;
    } catch (_) {
      return false;
    }
  }
}
