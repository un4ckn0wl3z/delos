import 'dart:convert';
import 'dart:io';
import 'dart:math';

import 'package:shared_preferences/shared_preferences.dart';

/// Persistent app settings (SharedPreferences).
class ServerEntry {
  ServerEntry(this.id, this.nick);
  final String id;
  String nick;
  Map<String, dynamic> toJson() => {'id': id, 'nick': nick};
}

/// The app's settings. Most are the app's own (subtitle size, tray, DLNA…); a few belong to
/// one server — account and token, playback quality, preferred languages and what the server
/// says about this user ([_perServer]). A Settings made with [forServer] reads and writes those
/// for that server; the others are shared.
class Settings {
  Settings._(this._p, [this.serverId]);
  final SharedPreferences _p;

  /// The server this object's per-server settings belong to (null: the active one).
  final String? serverId;

  static const _perServer = {
    'server', 'username', 'password', 'token', 'quality', 'maxh', 'audioLang', 'subLang', //
    'discordAppId', 'discordButtons', 'discordUrl', 'discordGetUrl', 'discordInvite', 'playSaveAllowed',
  };

  String _k(String key) {
    final id = serverId ?? activeServerId;
    return id.isEmpty || !_perServer.contains(key) ? key : 'srv.$id.$key';
  }

  static Future<Settings> load() async {
    final s = Settings._(await SharedPreferences.getInstance());
    await s._migrate();
    return s;
  }

  /// This app's settings, with [id]'s per-server ones.
  Settings forServer(String id) => Settings._(_p, id);

  // ---------------------------------------------------------------- servers
  List<ServerEntry> get servers {
    try {
      final l = jsonDecode(_p.getString('servers') ?? '[]') as List;
      return [for (final m in l) ServerEntry('${(m as Map)['id']}', '${m['nick'] ?? ''}')];
    } catch (_) {
      return [];
    }
  }

  Future<void> _saveServers(List<ServerEntry> l) => _p.setString('servers', jsonEncode([for (final e in l) e.toJson()]));

  String get activeServerId => _p.getString('activeServer') ?? '';
  set activeServerId(String v) => _p.setString('activeServer', v);

  /// What this server is called here (its nickname, else its host).
  String get serverNick {
    final id = serverId ?? activeServerId;
    final e = servers.where((x) => x.id == id).firstOrNull;
    if (e != null && e.nick.isNotEmpty) return e.nick;
    return Uri.tryParse(server)?.host ?? server;
  }

  /// A new id for a server being added (its settings can be written before it is saved).
  String newServerId() {
    final r = Random.secure();
    final have = {for (final e in servers) e.id};
    while (true) {
      final id = List.generate(6, (_) => r.nextInt(36).toRadixString(36)).join();
      if (!have.contains(id)) return id;
    }
  }

  Future<void> addServer(String id, String nick) async {
    final l = servers..removeWhere((e) => e.id == id);
    l.add(ServerEntry(id, nick.trim()));
    await _saveServers(l);
  }

  Future<void> renameServer(String id, String nick) async {
    final l = servers;
    for (final e in l) {
      if (e.id == id) e.nick = nick.trim();
    }
    await _saveServers(l);
  }

  /// Forgets a server: its login and its settings.
  Future<void> removeServer(String id) async {
    await _saveServers(servers..removeWhere((e) => e.id == id));
    for (final k in _p.getKeys().where((k) => k.startsWith('srv.$id.')).toList()) {
      await _p.remove(k);
    }
    if (activeServerId == id) activeServerId = servers.firstOrNull?.id ?? '';
  }

  /// The saved server at this address, if any (offline files remember where they came from).
  Settings? serverAt(String url) {
    final u = normalizeServer(url);
    for (final e in servers) {
      final s = forServer(e.id);
      if (s.server == u) return s;
    }
    return null;
  }

  /// Before several servers: the one server's settings become server #1.
  Future<void> _migrate() async {
    if (_p.containsKey('servers')) return;
    final legacy = _p.getString('server') ?? '';
    if (legacy.isEmpty) {
      await _saveServers([]);
      return;
    }
    final id = newServerId();
    for (final k in _perServer) {
      final v = _p.get(k);
      if (v == null) continue;
      final nk = 'srv.$id.$k';
      if (v is String) await _p.setString(nk, v);
      if (v is int) await _p.setInt(nk, v);
      if (v is bool) await _p.setBool(nk, v);
      if (v is double) await _p.setDouble(nk, v);
      if (v is List) await _p.setStringList(nk, v.cast<String>());
      await _p.remove(k);
    }
    await _saveServers([ServerEntry(id, '')]);
    activeServerId = id;
  }

  String get server => _p.getString(_k('server')) ?? '';
  set server(String v) => _p.setString(_k('server'), normalizeServer(v));

  String get username => _p.getString(_k('username')) ?? '';
  set username(String v) => _p.setString(_k('username'), v);

  String get password => _p.getString(_k('password')) ?? '';
  set password(String v) => _p.setString(_k('password'), v);

  String? get token => _p.getString(_k('token'));
  set token(String? v) => v == null ? _p.remove(_k('token')) : _p.setString(_k('token'), v);

  /// 'direct' = original file played by mpv, 'transcode' = server-side H.264.
  String get quality => _p.getString(_k('quality')) ?? 'direct';
  set quality(String v) => _p.setString(_k('quality'), v);

  /// Mix 5.1/7.1 audio down to stereo in the player. Phones and tablets have
  /// stereo speakers anyway, and multichannel output makes some Android
  /// devices stutter. Off by default on desktops (receivers / surround).
  bool get stereoDownmix => _p.getBool('stereoDownmix') ?? (Platform.isAndroid || Platform.isIOS);
  set stereoDownmix(bool v) => _p.setBool('stereoDownmix', v);

  /// Read-ahead buffer for streaming: auto (≈ 2 minutes of the file) or a size in MB.
  String get bufferMode => _p.getString('bufferMode') ?? 'auto';
  set bufferMode(String v) => _p.setString('bufferMode', v);

  // ---------------------------------------------------------------- picture
  /// Picture enhancement while playing (every server): off · light · balanced · quality
  /// (Anime4K shaders) · vsr (NVIDIA RTX Video Super Resolution, Windows). See enhance.dart.
  String get enhance => _p.getString('enhance') ?? 'off';
  set enhance(String v) => _p.setString('enhance', v);
  /// Blend frames to the screen's refresh rate (mpv interpolation) — smoother pans, no new frames.
  bool get smoothMotion => _p.getBool('smoothMotion') ?? false;
  set smoothMotion(bool v) => _p.setBool('smoothMotion', v);
  /// Picture look: standard · vivid · cinema · custom (see picPresets in enhance.dart).
  String get picture => _p.getString('picture') ?? 'standard';
  set picture(String v) => _p.setString('picture', v);
  /// The Custom look: {b, c, s, sh, t}.
  Map<String, int> get pictureCustom {
    try {
      final m = jsonDecode(_p.getString('pictureCustom') ?? '{}') as Map;
      return {for (final e in m.entries) '${e.key}': (e.value as num).round()};
    } catch (_) {
      return {};
    }
  }

  set pictureCustom(Map<String, int> v) => _p.setString('pictureCustom', jsonEncode(v));

  // ---------------------------------------------------------------- offline
  /// Use the app without a server (offline library only).
  bool get offlineMode => _p.getBool('offlineMode') ?? false;
  set offlineMode(bool v) => _p.setBool('offlineMode', v);

  /// Own TMDB key for scraping local folders when not signed in to a server.
  String get tmdbKey => _p.getString('tmdbKey') ?? '';
  set tmdbKey(String v) => _p.setString('tmdbKey', v.trim());
  String get tmdbLang => _p.getString('tmdbLang') ?? 'en-US';
  set tmdbLang(String v) => _p.setString('tmdbLang', v.trim());

  /// Where downloads to this device go: '' = inside the app (private), or an absolute folder.
  String get offlineDir => _p.getString('offlineDir') ?? '';
  set offlineDir(String v) => _p.setString('offlineDir', v);

  /// DLNA server for TVs on the home network (Windows).
  bool get dlnaOn => _p.getBool('dlnaOn') ?? false;
  set dlnaOn(bool v) => _p.setBool('dlnaOn', v);
  String get dlnaName => _p.getString('dlnaName') ?? '';
  set dlnaName(String v) => _p.setString('dlnaName', v.trim());
  /// Convert audio the TV can't play (codecs in [dlnaBadAudio]) to AC3.
  bool get dlnaFixAudio => _p.getBool('dlnaFixAudio') ?? true;
  set dlnaFixAudio(bool v) => _p.setBool('dlnaFixAudio', v);
  List<String> get dlnaBadAudio => _p.getStringList('dlnaBadAudio') ?? const ['dts', 'truehd'];
  set dlnaBadAudio(List<String> v) => _p.setStringList('dlnaBadAudio', v);
  /// Also share the server's libraries (passthrough via this PC).
  bool get dlnaOnline => _p.getBool('dlnaOnline') ?? false;
  set dlnaOnline(bool v) => _p.setBool('dlnaOnline', v);
  /// Keep the computer awake while a TV plays from it (DLNA).
  bool get dlnaKeepAwake => _p.getBool('dlnaKeepAwake') ?? true;
  set dlnaKeepAwake(bool v) => _p.setBool('dlnaKeepAwake', v);
  /// Make TV copies (convert ahead) of new files on this PC automatically.
  bool get dlnaAutoCopy => _p.getBool('dlnaAutoCopy') ?? false;
  set dlnaAutoCopy(bool v) => _p.setBool('dlnaAutoCopy', v);
  /// Where online files are converted: pc | server. (Audio only: video is always converted on this PC.)
  String get dlnaConvertAt => _p.getString('dlnaConvertAt') ?? 'pc';
  set dlnaConvertAt(String v) => _p.setString('dlnaConvertAt', v);
  /// Encode video the TV can't play (kinds in [dlnaBadVideo], see VideoConv.kinds) again, on this PC.
  bool get dlnaFixVideo => _p.getBool('dlnaFixVideo') ?? true;
  set dlnaFixVideo(bool v) => _p.setBool('dlnaFixVideo', v);
  List<String> get dlnaBadVideo => _p.getStringList('dlnaBadVideo') ?? const ['h264_10bit', 'mpeg4', 'wmv', 'old'];
  set dlnaBadVideo(List<String> v) => _p.setStringList('dlnaBadVideo', v);
  /// Draw the forced / default picture subtitle (PGS, VobSub) into the picture, for TVs that don't show them.
  bool get dlnaBurnSubs => _p.getBool('dlnaBurnSubs') ?? false;
  set dlnaBurnSubs(bool v) => _p.setBool('dlnaBurnSubs', v);
  /// Video encoder: auto | nvenc | qsv | amf | videotoolbox | cpu.
  String get dlnaEncoder => _p.getString('dlnaEncoder') ?? 'auto';
  set dlnaEncoder(String v) => _p.setString('dlnaEncoder', v);
  /// Converted video as: hevc (keeps 10-bit / HDR) | h264 (every TV).
  String get dlnaVideoCodec => _p.getString('dlnaVideoCodec') ?? 'hevc';
  set dlnaVideoCodec(String v) => _p.setString('dlnaVideoCodec', v);
  /// high | balanced | fast.
  String get dlnaVideoQuality => _p.getString('dlnaVideoQuality') ?? 'balanced';
  set dlnaVideoQuality(String v) => _p.setString('dlnaVideoQuality', v);
  /// YouTube into a music library: "m4a" (as YouTube has it) or "mp3".
  String get ytAudio => _p.getString('ytAudio') ?? 'm4a';
  set ytAudio(String v) => _p.setString('ytAudio', v);

  /// Play on… a TV straight from this phone (no PC): the TVs on its Wi-Fi show up as devices.
  bool get directCast => _p.getBool('directCast') ?? true;
  set directCast(bool v) => _p.setBool('directCast', v);

  /// Play on…: the TVs on this computer's network show up on the phone's device list.
  bool get dlnaCast => _p.getBool('dlnaCast') ?? true;
  set dlnaCast(bool v) => _p.setBool('dlnaCast', v);
  String get dlnaUuid => _p.getString('dlnaUuid') ?? '';
  set dlnaUuid(String v) => _p.setString('dlnaUuid', v);

  /// Pictures kept on this device (img_cache.dart), per server: at most this many…
  int get picMax => _p.getInt('picMax') ?? 6000;
  set picMax(int v) => _p.setInt('picMax', v);

  /// …and one not shown for this many days is dropped.
  int get picDays => _p.getInt('picDays') ?? 365;
  set picDays(int v) => _p.setInt('picDays', v);

  /// Download to this device only on Wi-Fi.
  bool get wifiOnly => _p.getBool('wifiOnly') ?? true;
  set wifiOnly(bool v) => _p.setBool('wifiOnly', v);

  int get maxh => _p.getInt(_k('maxh')) ?? 720;
  set maxh(int v) => _p.setInt(_k('maxh'), v);

  String get audioLang => _p.getString(_k('audioLang')) ?? '';
  set audioLang(String v) => _p.setString(_k('audioLang'), v);

  String get subLang => _p.getString(_k('subLang')) ?? '';
  set subLang(String v) => _p.setString(_k('subLang'), v);

  double get subScale => _p.getDouble('subScale') ?? 1.0;
  set subScale(double v) => _p.setDouble('subScale', v);

  /// Subtitles raised by this % of the picture height (negative: lower).
  /// Volume boost of a film played from this device (offline player; boost.dart).
  double boostFor(String key) => _p.getDouble('boost:$key') ?? 1;
  void setBoost(String key, double g) => g > 1 ? _p.setDouble('boost:$key', g) : _p.remove('boost:$key');

  double get subRaise => _p.getDouble('subRaise') ?? 0;
  set subRaise(double v) => _p.setDouble('subRaise', v);

  /// Show what's playing on the Discord profile (desktop, Discord running on this computer).
  bool get discord => _p.getBool('discord') ?? false;
  set discord(bool v) => _p.setBool('discord', v);

  /// Discord (desktop): when nothing plays here, also what plays on my other devices
  /// (the phone, a TV it drives, another computer).
  bool get discordOthers => _p.getBool('discordOthers') ?? true;
  set discordOthers(bool v) => _p.setBool('discordOthers', v);
  /// The Discord application the server asks for ('' = Delos, 'off' = turned off by the admin).
  String get discordAppId => _p.getString(_k('discordAppId')) ?? '';
  set discordAppId(String v) => _p.setString(_k('discordAppId'), v);
  /// Presence buttons the server asks for ("open", "web", "get"), and where they link.
  List<String> get discordButtons => _p.getStringList(_k('discordButtons')) ?? const ['open', 'get'];
  set discordButtons(List<String> v) => _p.setStringList(_k('discordButtons'), v);
  String get discordUrl => _p.getString(_k('discordUrl')) ?? '';
  set discordUrl(String v) => _p.setString(_k('discordUrl'), v);
  String get discordGetUrl => _p.getString(_k('discordGetUrl')) ?? '';
  set discordGetUrl(String v) => _p.setString(_k('discordGetUrl'), v);
  String get discordInvite => _p.getString(_k('discordInvite')) ?? '';
  set discordInvite(String v) => _p.setString(_k('discordInvite'), v);

  /// A random id for this install (which device played music last, see AudioController).
  String get deviceId {
    var v = _p.getString('deviceId') ?? '';
    if (v.isEmpty) {
      final r = Random.secure();
      v = List.generate(12, (_) => r.nextInt(36).toRadixString(36)).join();
      _p.setString('deviceId', v);
    }
    return v;
  }

  /// Save what you play from the server to this device while it plays (off by default).
  /// Jump over intros an admin found, instead of showing the ⏭ Skip intro button.
  bool get autoSkipIntro => _p.getBool('autoSkipIntro') ?? false;

  /// Music → Songs in order of: artist (then album, track) · albumArtist · title · added.
  String get songSort => _p.getString('songSort') ?? 'artist';
  set songSort(String v) => _p.setString('songSort', v);

  /// The player's Stats box (player_stats.dart), off by default.
  bool get playerStats => _p.getBool('playerStats') ?? false;
  set playerStats(bool v) => _p.setBool('playerStats', v);

  /// The server's seasonal decorations (decor.dart): this device can say no.
  bool get decorOff => _p.getBool('decorOff') ?? false;
  set decorOff(bool v) => _p.setBool('decorOff', v);

  /// The server's splash screen when the app opens (screens/splash.dart): this device can say no.
  bool get splashOff => _p.getBool('splashOff') ?? false;
  set splashOff(bool v) => _p.setBool('splashOff', v);
  /// The day it last showed ("once a day").
  String get splashDay => _p.getString('splashDay') ?? '';
  set splashDay(String v) => _p.setString('splashDay', v);
  set autoSkipIntro(bool v) => _p.setBool('autoSkipIntro', v);
  bool get playSaveAll => _p.getBool('playSaveAll') ?? false;
  set playSaveAll(bool v) => _p.setBool('playSaveAll', v);
  /// The server lets this user save while playing (offline permission + not turned off).
  bool get playSaveAllowed => _p.getBool(_k('playSaveAllowed')) ?? false;
  set playSaveAllowed(bool v) => _p.setBool(_k('playSaveAllowed'), v);

  /// Desktop: the app's own volume (0–100), for films and for music.
  double get videoVolume => _p.getDouble('videoVolume') ?? 100;
  set videoVolume(double v) => _p.setDouble('videoVolume', v);
  double get musicVolume => _p.getDouble('musicVolume') ?? 100;
  set musicVolume(double v) => _p.setDouble('musicVolume', v);

  /// Desktop: closing the window keeps Delos running in the tray (music plays on).
  /// On by default on Windows; elsewhere a desktop may not show tray icons.
  bool get closeToTray => _p.getBool('closeToTray') ?? Platform.isWindows;
  set closeToTray(bool v) => _p.setBool('closeToTray', v);

  /// Release the user chose to skip in the update dialog.
  String get skipVersion => _p.getString('skipVersion') ?? '';
  set skipVersion(String v) => _p.setString('skipVersion', v);

  bool get loggedIn => server.isNotEmpty && token != null;

  Future<void> logout() async {
    await _p.remove(_k('token'));
    await _p.remove(_k('password'));
  }

  static String normalizeServer(String v) {
    v = v.trim();
    if (v.isEmpty) return v;
    if (!v.contains('://')) v = 'http://$v';
    final u = Uri.parse(v);
    var path = u.path;
    if (!path.endsWith('/')) path = '$path/';
    return Uri(scheme: u.scheme, host: u.host, port: u.hasPort ? u.port : null, path: path).toString();
  }
}
