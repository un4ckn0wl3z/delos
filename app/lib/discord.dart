import 'dart:async';
import 'dart:convert';
import 'dart:ffi';
import 'dart:io';
import 'dart:math';
import 'dart:typed_data';

import 'package:ffi/ffi.dart';
import 'package:flutter/foundation.dart';

import 'settings.dart';

/// Discord Rich Presence for the desktop app: "Watching Dune: Part Two" / "Listening to …"
/// on the user's Discord profile, through the Discord client running on the same computer.
///
/// It talks to the client over its local IPC socket (a named pipe on Windows, a Unix socket
/// on macOS / Linux): frames of {opcode u32 LE, length u32 LE, JSON}. No login is needed —
/// the presence goes to whoever is signed in to Discord on this computer.
class DiscordPresence extends ChangeNotifier {
  DiscordPresence._();
  static final instance = DiscordPresence._();

  /// The "Delos" application in the Discord Developer Portal (its name and icon show on the profile).
  /// A server admin can set another one (or "off") in the dashboard; it arrives with /api/me.
  static const defaultAppId = '1576887610863919255';

  static const _logo = 'https://raw.githubusercontent.com/un4ckn0wl3z/delos/main/app/assets/icon.png';
  static const _repo = 'https://github.com/un4ckn0wl3z/delos';

  /// Desktop only: phones have no Discord IPC.
  static bool get platformOk => !kIsWeb && (Platform.isWindows || Platform.isMacOS || Platform.isLinux);

  Settings? _settings;

  /// From the server: '' = Delos, an Application ID, or 'off'.
  String get serverAppId => _settings?.discordAppId ?? '';
  String get appId => serverAppId.isEmpty ? defaultAppId : serverAppId;
  bool get offByAdmin => serverAppId == 'off';
  bool get supported => platformOk && !offByAdmin;
  bool get enabled => supported && (_settings?.discord ?? false);

  /// off · connecting · connected · notRunning
  String status = 'off';

  /// The Discord account the presence shows on (from the READY event).
  String user = '';

  _Ipc? _ipc;
  Timer? _retry, _send;
  Map<String, dynamic>? _want; // the activity we want shown (null = nothing)
  String _sentKey = '';
  int _sentStart = 0; // ms, the start we told Discord (to notice seeks)
  DateTime _lastSend = DateTime.fromMillisecondsSinceEpoch(0);
  bool _ready = false;
  int _compat = 0; // after each error, leave out one more of the newer fields (see _payload)
  final _pending = <String, bool>{}; // nonce → it was SET_ACTIVITY

  void init(Settings s) {
    _settings = s;
    if (supported && enabled) _connect();
  }

  /// The server's settings, from /api/me: application, buttons and their links.
  void setServerConfig(Map me) {
    final s = _settings;
    if (s == null) return;
    final d = me['discord'];
    if (d is Map) {
      final buttons = [for (final b in (d['buttons'] as List? ?? const [])) '$b'];
      final url = '${d['url'] ?? ''}', getUrl = '${d['getUrl'] ?? ''}', invite = '${d['invite'] ?? ''}';
      if (buttons.join() != s.discordButtons.join() || url != s.discordUrl || getUrl != s.discordGetUrl || invite != s.discordInvite) {
        s.discordButtons = buttons;
        s.discordUrl = url;
        s.discordGetUrl = getUrl;
        s.discordInvite = invite;
        _sentKey = ''; // send again with the new buttons
        _schedule();
      }
    }
    _setAppId('${(d is Map ? d['appId'] : null) ?? me['discordAppId'] ?? ''}');
  }

  /// A different application means a reconnect with it.
  void _setAppId(String v) {
    final s = _settings;
    if (s == null || v == s.discordAppId) return;
    final wasOn = enabled;
    if (_ipc != null) _clearAndClose(); // take the presence off the old application
    _compat = 0;
    s.discordAppId = v;
    if (enabled) {
      _connect();
    } else if (wasOn) {
      status = 'off';
    }
    notifyListeners();
  }

  Future<void> setEnabled(bool v) async {
    final s = _settings;
    if (s == null) return;
    s.discord = v;
    if (v) {
      _connect();
    } else {
      _clearAndClose();
    }
    _followElsewhere();
    notifyListeners();
  }

  /// Called with what this app is playing (the same activity the server gets), or null.
  void update(Map<String, dynamic>? activity) {
    _local = activity == null ? null : Map<String, dynamic>.from(activity);
    _followElsewhere();
    _apply();
  }

  void _apply() {
    _want = _local ?? _remote;
    if (!supported || !enabled) return;
    if (!_ready) {
      _connect();
      return;
    }
    _schedule();
  }

  // ---------------------------------------------------------------- the user's other devices

  /// What the user plays on their other devices (social.dart sets it: GET /api/presence/mine,
  /// leaving out this app and this computer).
  Future<Map?> Function()? elsewhere;

  /// The server this app is signed in to ("https://host:port"), for asking Delos Bridge.
  String Function()? serverOrigin;

  Map<String, dynamic>? _local, _remote;
  Timer? _follow;
  DateTime _bridgeAsked = DateTime.fromMillisecondsSinceEpoch(0);
  bool _bridgeFollows = false;

  bool get _followOn => supported && enabled && (_settings?.discordOthers ?? true) && elsewhere != null;

  /// Asks the server every 15 s, while Discord is on here and the setting is.
  void _followElsewhere() {
    if (!_followOn) {
      _follow?.cancel();
      _follow = null;
      _remote = null;
      return;
    }
    if (_follow == null) {
      _follow = Timer.periodic(const Duration(seconds: 15), (_) => _readElsewhere());
      _readElsewhere();
    }
  }

  /// The setting changed (Settings → Discord).
  void othersChanged() {
    _follow?.cancel();
    _follow = null;
    _followElsewhere();
    _apply();
  }

  Future<void> _readElsewhere() async {
    final f = elsewhere;
    if (!_followOn || f == null) return;
    Map<String, dynamic>? next;
    // Delos Bridge on this computer already shows it (for this server): leave it to the bridge
    if (!await _bridgeShowsIt()) {
      try {
        final a = (await f())?['activity'];
        if (a is Map) {
          next = Map<String, dynamic>.from(a);
          next['_at'] = ((a['at'] as num?) ?? 0).toInt() * 1000; // its position was at that time
        }
      } catch (_) {
        return; // offline for a moment: keep what shows
      }
    }
    if (_key(next) == _key(_remote) && (_start(next) - _start(_remote)).abs() < 10000) return;
    _remote = next;
    _apply();
  }

  Future<bool> _bridgeShowsIt() async {
    if (DateTime.now().difference(_bridgeAsked).inSeconds < 60) return _bridgeFollows;
    _bridgeAsked = DateTime.now();
    final origin = serverOrigin?.call() ?? '';
    var follows = false;
    final c = HttpClient()..connectionTimeout = const Duration(seconds: 2);
    try {
      final rq = await c.getUrl(Uri.parse('http://127.0.0.1:26481/v1/status'));
      if (origin.isNotEmpty) rq.headers.set('Origin', origin);
      final rs = await rq.close().timeout(const Duration(seconds: 3));
      final j = jsonDecode(await rs.transform(utf8.decoder).join());
      follows = j is Map && j['app'] == 'delos-bridge' && j['following'] == true;
    } catch (_) {
      // no bridge here
    } finally {
      c.close(force: true);
    }
    return _bridgeFollows = follows;
  }

  // ---------------------------------------------------------------- connection

  Future<void> _connect() async {
    if (_ipc != null || !supported || !enabled) return;
    _retry?.cancel();
    if (status != 'connected') {
      status = 'connecting';
      notifyListeners();
    }
    final ipc = await _Ipc.open();
    if (!enabled) {
      ipc?.close();
      return;
    }
    if (ipc == null) {
      _down('notRunning');
      return;
    }
    _ipc = ipc;
    ipc.onFrame = _onFrame;
    ipc.onClosed = () {
      if (identical(_ipc, ipc)) _down('notRunning');
    };
    ipc.send(0, {'v': 1, 'client_id': appId}); // handshake → READY
  }

  /// Lost (or never had) Discord: try again in a while, but only while it's turned on.
  void _down(String why) {
    _ipc?.close();
    _ipc = null;
    _ready = false;
    _sentKey = '';
    _send?.cancel();
    status = enabled ? why : 'off';
    notifyListeners();
    _retry?.cancel();
    if (enabled) _retry = Timer(const Duration(seconds: 20), _connect);
  }

  void _clearAndClose() {
    _retry?.cancel();
    _send?.cancel();
    final ipc = _ipc;
    if (ipc != null && _ready) {
      ipc.send(1, {'cmd': 'SET_ACTIVITY', 'args': {'pid': pid}, 'nonce': _nonce()}); // clear
      Timer(const Duration(milliseconds: 300), ipc.close);
    } else {
      ipc?.close();
    }
    _ipc = null;
    _ready = false;
    _sentKey = '';
    status = 'off';
    user = '';
  }

  void _onFrame(int op, Map msg) {
    switch (op) {
      case 1: // FRAME
        final evt = msg['evt'], cmd = msg['cmd'];
        if (cmd == 'DISPATCH' && evt == 'READY') {
          final u = (msg['data'] as Map?)?['user'] as Map?;
          user = '${u?['global_name'] ?? u?['username'] ?? ''}';
          _ready = true;
          status = 'connected';
          notifyListeners();
          _schedule(now: true);
        } else if (evt == 'ERROR') {
          final wasSet = _pending.remove('${msg['nonce']}') ?? false;
          debugPrint('discord: ${(msg['data'] as Map?)?['message']}');
          if (wasSet && _compat < 4) {
            _compat++; // retry with fewer fields (an older Discord)
            _sentKey = '';
            _schedule(now: true);
          }
        } else {
          _pending.remove('${msg['nonce']}');
        }
      case 2: // CLOSE (e.g. a wrong client id)
        debugPrint('discord: closed — ${msg['message'] ?? msg}');
        _down('notRunning');
      case 3: // PING
        _ipc?.send(4, msg);
    }
  }

  // ---------------------------------------------------------------- activity

  /// Discord allows about 5 updates per 20 s: send the latest, at most every 4 s.
  void _schedule({bool now = false}) {
    if (!_ready) return;
    final a = _want;
    final key = _key(a);
    final start = _start(a);
    final seeked = a != null && start != 0 && (start - _sentStart).abs() > 10000;
    if (key == _sentKey && !seeked) return;
    _send?.cancel();
    final wait = const Duration(seconds: 4) - DateTime.now().difference(_lastSend);
    _send = Timer(now || wait.isNegative ? Duration.zero : wait, _flush);
  }

  void _flush() {
    final ipc = _ipc;
    if (ipc == null || !_ready) return;
    final a = _want;
    final n = _nonce();
    _pending[n] = true;
    ipc.send(1, {
      'cmd': 'SET_ACTIVITY',
      'args': {'pid': pid, if (a != null) 'activity': _payload(a)},
      'nonce': n,
    });
    _sentKey = _key(a);
    _sentStart = _start(a);
    _lastSend = DateTime.now();
  }

  static String _key(Map? a) => a == null ? '' : '${a['kind']}|${a['path']}|${a['title']}|${a['sub']}|${a['playing']}';

  /// When playback "started" (now − position), in ms; 0 when paused or unknown.
  /// ('_at': the time the position was taken, for another device's activity.)
  static int _start(Map? a) {
    if (a == null || a['playing'] == false) return 0;
    final pos = (a['pos'] as num?)?.toDouble() ?? 0;
    final at = (a['_at'] as num?)?.toInt() ?? 0;
    return (at > 0 ? at : DateTime.now().millisecondsSinceEpoch) - (pos * 1000).round();
  }

  Map<String, dynamic> _payload(Map a) {
    final music = a['kind'] == 'music';
    final playing = a['playing'] != false;
    final title = _text('${a['title'] ?? ''}', music ? 'Music' : 'A film');
    final sub = '${a['sub'] ?? ''}';
    final img = '${a['image'] ?? ''}';
    final poster = img.startsWith('https://') ? img : ''; // "cover:…" and server URLs need a login
    final dur = (a['dur'] as num?)?.toDouble() ?? 0;
    final start = _start(a);
    final state = [if (sub.isNotEmpty) sub, if (!playing) 'Paused'].join(' · ');
    return {
      if (_compat < 4) 'type': music ? 2 : 3, // Listening to / Watching
      if (_compat < 1) 'status_display_type': 2, // member list: "Watching <title>" instead of "Watching Delos"
      'details': title,
      if (state.isNotEmpty) 'state': _text(state, ''),
      if (playing && start > 0)
        'timestamps': {'start': start, if (dur > 0) 'end': start + (dur * 1000).round()},
      if (_compat < 3) // image URLs (poster, logo)
        'assets': {
          'large_image': poster.isNotEmpty ? poster : _logo,
          'large_text': poster.isNotEmpty ? _text(title, 'Delos') : 'Delos',
          if (poster.isNotEmpty) 'small_image': _logo,
          if (poster.isNotEmpty) 'small_text': 'Delos',
        },
      if (_compat < 2 && _buttons(a).isNotEmpty) 'buttons': _buttons(a),
    };
  }

  /// The admin's buttons (at most two, http(s) links only). Only other people see them.
  List<Map<String, String>> _buttons(Map a) {
    final s = _settings;
    if (s == null) return const [];
    var web = s.discordUrl.isNotEmpty ? s.discordUrl : s.server;
    if (web.isNotEmpty && !web.endsWith('/')) web = '$web/';
    final path = '${a['path'] ?? ''}';
    final out = <Map<String, String>>[];
    void add(String label, String url) {
      if (out.length < 2 && url.length <= 512 && url.startsWith(RegExp('https?://')) && !out.any((b) => b['url'] == url)) {
        out.add({'label': label, 'url': url});
      }
    }
    for (final b in s.discordButtons) {
      switch (b) {
        case 'open':
          if (path.isNotEmpty) {
            add(a['kind'] == 'music' ? 'Listen on Delos' : 'Watch on Delos', '$web#/open/${Uri.encodeComponent(path)}');
          } else {
            add('Visit Delos', web);
          }
        case 'web':
          add('Visit Delos', web);
        case 'get':
          add('Get Delos', s.discordGetUrl.isNotEmpty ? s.discordGetUrl : _repo);
        case 'join':
          if (s.discordInvite.isNotEmpty) add('Join our Discord', s.discordInvite);
      }
    }
    return out;
  }

  /// Discord wants 2–128 characters.
  static String _text(String s, String fallback) {
    s = s.trim();
    if (s.length < 2) s = fallback.length >= 2 ? fallback : '$s  ';
    return s.length > 128 ? '${s.substring(0, 127)}…' : s;
  }

  static final _rnd = Random();
  static String _nonce() => List.generate(16, (_) => _rnd.nextInt(256).toRadixString(16).padLeft(2, '0')).join();
}

// ---------------------------------------------------------------- transport

abstract class _Ipc {
  void Function(int op, Map msg)? onFrame;
  void Function()? onClosed;
  final _buf = BytesBuilder();
  bool _closed = false, _released = false;

  void write(Uint8List bytes);
  void release(); // close the socket / handle (once)

  void close() {
    _closed = true;
    if (_released) return;
    _released = true;
    release();
  }

  void send(int op, Object payload) {
    if (_closed) return;
    final body = utf8.encode(jsonEncode(payload));
    final head = ByteData(8)
      ..setUint32(0, op, Endian.little)
      ..setUint32(4, body.length, Endian.little);
    write(Uint8List.fromList([...head.buffer.asUint8List(), ...body]));
  }

  void received(List<int> data) {
    _buf.add(data);
    while (true) {
      final all = _buf.toBytes();
      if (all.length < 8) return;
      final bd = ByteData.sublistView(all);
      final op = bd.getUint32(0, Endian.little), len = bd.getUint32(4, Endian.little);
      if (len > 1 << 20) {
        closed();
        return;
      }
      if (all.length < 8 + len) return;
      _buf.clear();
      _buf.add(all.sublist(8 + len));
      try {
        final msg = jsonDecode(utf8.decode(all.sublist(8, 8 + len)));
        if (msg is Map) onFrame?.call(op, msg);
      } catch (e) {
        debugPrint('discord: bad frame $e');
      }
    }
  }

  void closed() {
    if (_closed) return;
    _closed = true;
    close();
    onClosed?.call();
  }

  /// discord-ipc-0 … 9: the first one that answers (Discord, PTB, Canary, Vesktop…).
  static Future<_Ipc?> open() async {
    for (var i = 0; i < 10; i++) {
      try {
        final c = Platform.isWindows ? _PipeIpc.open(r'\\.\pipe\discord-ipc-' '$i') : await _UnixIpc.open('discord-ipc-$i');
        if (c != null) return c;
      } catch (e) {
        debugPrint('discord: ipc $i: $e');
      }
    }
    return null;
  }
}

/// macOS / Linux: a Unix socket in the runtime / temp folder (also Flatpak and Snap Discord).
class _UnixIpc extends _Ipc {
  _UnixIpc(this._s) {
    _s.listen(received, onDone: closed, onError: (_) => closed(), cancelOnError: true);
  }
  final Socket _s;

  static Future<_UnixIpc?> open(String name) async {
    final env = Platform.environment;
    final bases = <String>{
      for (final k in ['XDG_RUNTIME_DIR', 'TMPDIR', 'TMP', 'TEMP'])
        if ((env[k] ?? '').isNotEmpty) env[k]!.replaceAll(RegExp(r'/+$'), ''),
      '/tmp',
    };
    for (final b in bases) {
      for (final sub in ['', '/app/com.discordapp.Discord', '/app/dev.vencord.Vesktop', '/snap.discord', '/.flatpak/dev.vencord.Vesktop/xdg-run']) {
        final path = '$b$sub/$name';
        if (FileSystemEntity.typeSync(path) == FileSystemEntityType.notFound) continue;
        try {
          final s = await Socket.connect(InternetAddress(path, type: InternetAddressType.unix), 0, timeout: const Duration(seconds: 2));
          return _UnixIpc(s);
        } catch (_) {}
      }
    }
    return null;
  }

  @override
  void write(Uint8List bytes) {
    try {
      _s.add(bytes);
    } catch (_) {
      closed();
    }
  }

  @override
  void release() => _s.destroy();
}

/// Windows: the named pipe, through kernel32. Reads are polled with PeekNamedPipe so the UI
/// thread never blocks in ReadFile.
class _PipeIpc extends _Ipc {
  _PipeIpc(this._h) {
    _poll = Timer.periodic(const Duration(milliseconds: 250), (_) => _read());
  }
  final int _h;
  late final Timer _poll;

  static final _k32 = DynamicLibrary.open('kernel32.dll');
  static final _createFile = _k32.lookupFunction<
      IntPtr Function(Pointer<Utf16>, Uint32, Uint32, Pointer<Void>, Uint32, Uint32, IntPtr),
      int Function(Pointer<Utf16>, int, int, Pointer<Void>, int, int, int)>('CreateFileW');
  static final _writeFile = _k32.lookupFunction<
      Int32 Function(IntPtr, Pointer<Uint8>, Uint32, Pointer<Uint32>, Pointer<Void>),
      int Function(int, Pointer<Uint8>, int, Pointer<Uint32>, Pointer<Void>)>('WriteFile');
  static final _readFile = _k32.lookupFunction<
      Int32 Function(IntPtr, Pointer<Uint8>, Uint32, Pointer<Uint32>, Pointer<Void>),
      int Function(int, Pointer<Uint8>, int, Pointer<Uint32>, Pointer<Void>)>('ReadFile');
  static final _peek = _k32.lookupFunction<
      Int32 Function(IntPtr, Pointer<Void>, Uint32, Pointer<Uint32>, Pointer<Uint32>, Pointer<Uint32>),
      int Function(int, Pointer<Void>, int, Pointer<Uint32>, Pointer<Uint32>, Pointer<Uint32>)>('PeekNamedPipe');
  static final _closeHandle = _k32.lookupFunction<Int32 Function(IntPtr), int Function(int)>('CloseHandle');

  static const _genericRead = 0x80000000, _genericWrite = 0x40000000, _openExisting = 3;

  static _PipeIpc? open(String path) {
    final name = path.toNativeUtf16();
    try {
      final h = _createFile(name, _genericRead | _genericWrite, 0, nullptr, _openExisting, 0, 0);
      if (h == -1 || h == 0) return null;
      return _PipeIpc(h);
    } finally {
      calloc.free(name);
    }
  }

  @override
  void write(Uint8List bytes) {
    final p = calloc<Uint8>(bytes.length);
    final n = calloc<Uint32>();
    try {
      p.asTypedList(bytes.length).setAll(0, bytes);
      if (_writeFile(_h, p, bytes.length, n, nullptr) == 0) closed();
    } finally {
      calloc.free(p);
      calloc.free(n);
    }
  }

  void _read() {
    if (_closed) return;
    final avail = calloc<Uint32>();
    try {
      if (_peek(_h, nullptr, 0, nullptr, avail, nullptr) == 0) {
        closed(); // Discord quit
        return;
      }
      final count = avail.value;
      if (count == 0) return;
      final p = calloc<Uint8>(count);
      final got = calloc<Uint32>();
      try {
        if (_readFile(_h, p, count, got, nullptr) == 0) {
          closed();
          return;
        }
        received(Uint8List.fromList(p.asTypedList(got.value)));
      } finally {
        calloc.free(p);
        calloc.free(got);
      }
    } finally {
      calloc.free(avail);
    }
  }

  @override
  void release() {
    _poll.cancel();
    _closeHandle(_h);
  }
}
