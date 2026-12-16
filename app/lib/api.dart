import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:typed_data';

import 'package:http/http.dart' as http;

import 'img_cache.dart';
import 'library.dart';
import 'models.dart';
import 'settings.dart';
import 'too_old.dart';

/// Sent with every request so admins see which app version / platform people use.
const _appVersion = String.fromEnvironment('APP_VERSION', defaultValue: 'dev');
final _clientHeader = 'app/$_appVersion/${Platform.operatingSystem}';

class ApiException implements Exception {
  ApiException(this.status, this.message);
  final int status;
  final String message;
  bool get unauthorized => status == 401;
  @override
  String toString() => message;
}

/// Client for the Delos server API.
class Api {
  Api(this.settings) {
    // TMDB pictures come from the server's copy (img_cache.dart). The home screen sets the one
    // in use; this only fills in when there's none yet (Apis made to check other servers, or
    // for the offline player, must not take it over).
    TmdbImages.api ??= this;
  }
  final Settings settings;
  final _client = http.Client();

  /// Library lists by path: the server's ETag and the reply it belongs to. Asking again
  /// with If-None-Match, an unchanged library comes back as "304 Not Modified", no body.
  final _tagged = <String, (String, String)>{};

  Uri _u(String path, [Map<String, String>? q]) {
    final u = Uri.parse(settings.server).resolve('api/$path');
    return q == null ? u : u.replace(queryParameters: q);
  }

  Future<dynamic> _req(String method, String path,
      {Map<String, String>? q, Object? body, bool retried = false, Duration timeout = const Duration(seconds: 45)}) async {
    final uri = _u(path, q);
    final token = settings.token;
    final headers = <String, String>{
      'Content-Type': 'application/json',
      if (token != null) 'Authorization': 'Bearer $token',
      'X-Delos-Client': _clientHeader,
      if (method == 'GET' && _tagged[uri.toString()] != null) 'If-None-Match': _tagged[uri.toString()]!.$1,
    };
    http.Response r;
    try {
      final f = switch (method) {
        'GET' => _client.get(uri, headers: headers),
        'DELETE' => _client.delete(uri, headers: headers),
        'PUT' => _client.put(uri, headers: headers, body: jsonEncode(body)),
        _ => _client.post(uri, headers: headers, body: jsonEncode(body)),
      };
      r = await f.timeout(timeout);
    } on TimeoutException {
      throw ApiException(0, 'Server did not respond (timeout)');
    } on SocketException catch (e) {
      throw ApiException(0, 'Network error: ${e.message}');
    } on http.ClientException catch (e) {
      throw ApiException(0, 'Network error: ${e.message}');
    }
    if (r.statusCode == 401 && !retried && path != 'login') {
      await login();
      return _req(method, path, q: q, body: body, retried: true);
    }
    if (r.statusCode == 304 && _tagged[uri.toString()] != null) {
      return jsonDecode(_tagged[uri.toString()]!.$2);
    }
    final text = utf8.decode(r.bodyBytes);
    final etag = r.headers['etag'];
    if (method == 'GET' && r.statusCode == 200 && etag != null) _tagged[uri.toString()] = (etag, text);
    if (r.statusCode >= 400) {
      String msg = 'HTTP ${r.statusCode}';
      try {
        msg = (jsonDecode(text) as Map)['error']?.toString() ?? msg;
      } catch (_) {}
      if (r.statusCode == 426) TooOld.report(msg); // older than this server allows (minclient.go)
      throw ApiException(r.statusCode, msg);
    }
    if (text.isEmpty) return null;
    return path == 'subtitle' || path == 'ass' ? text : jsonDecode(text);
  }

  Future<void> login() async {
    if (settings.username.isEmpty) throw ApiException(401, 'Not signed in');
    final res = await _req('POST', 'login',
        body: {'username': settings.username, 'password': settings.password}, retried: true);
    settings.token = (res as Map)['token'] as String;
  }

  /// When the token was last confirmed good, and which token that was.
  DateTime _sessionOk = DateTime.fromMillisecondsSinceEpoch(0);
  String? _sessionToken;

  /// Makes sure the token is valid (re-logs in if needed). Call before handing URLs to the player.
  /// A check that passed in the last few minutes counts: every song change used to ask /me,
  /// and one slow answer held the next song back for 45 s. Tokens live for 30 days.
  Future<void> ensureSession() async {
    final token = settings.token;
    if (token != null && token == _sessionToken && DateTime.now().difference(_sessionOk) < const Duration(minutes: 5)) return;
    await _req('GET', 'me', timeout: const Duration(seconds: 12));
    _sessionOk = DateTime.now();
    _sessionToken = settings.token; // login() may have swapped it
  }

  /// For the emulator test (autotest.dart): the next [ensureSession] really asks the server.
  void resetSessionCheck() => _sessionToken = null;

  /// {"user","admin","version"} — version is missing on servers older than 1.2.
  Future<Map<String, dynamic>> me() async => Map<String, dynamic>.from(await _req('GET', 'me') as Map);

  /// The music player's last state on any device (see musicstate.go); null = none.
  Future<Map?> musicState() async => (await _req('GET', 'music/state') as Map)['state'] as Map?;
  Future<void> saveMusicState(Map<String, dynamic> st) async => _req('POST', 'music/state', body: st);

  Future<List<LibraryInfo>> libraries() async {
    final res = await _req('GET', 'libraries') as Map;
    return (res['libraries'] as List).map((e) => LibraryInfo.fromJson(e as Map)).toList();
  }

  Future<Map> lib(String id) async => await _req('GET', 'lib/${Uri.encodeComponent(id)}') as Map;

  // ---------------------------------------------------------------- watch parties

  /// {parties: [...], asks: [...], now}
  Future<Map> parties() async => await _req('GET', 'parties') as Map;
  /// A party: the full view for members (has "msgs"), a summary for others.
  Future<Map> party(String id) async => await _req('GET', 'parties/${Uri.encodeComponent(id)}') as Map;
  Future<Map> partyCreate(Map<String, dynamic> body) async => await _req('POST', 'parties', body: body) as Map;
  /// join · leave · request · answer · invite · kick · state · settings · msg · react · start
  Future<dynamic> partyAction(String id, String action, Map<String, dynamic> body) =>
      _req('POST', 'parties/${Uri.encodeComponent(id)}/$action', body: body);
  // remote control
  Future<void> remoteHello(Map<String, dynamic> body) => _req('POST', 'remote/hello', body: body);
  Future<void> remoteBye(String id) => _req('POST', 'remote/bye', body: {'id': id});
  Future<List<Map>> remoteDevices(String self) async =>
      List<Map>.from(((await _req('GET', 'remote/devices?self=${Uri.encodeQueryComponent(self)}')) as Map)['devices'] as List? ?? const []);
  Future<void> remoteCmd(String device, Map<String, dynamic> body) => _req('POST', 'remote/devices/${Uri.encodeComponent(device)}/cmd', body: body);
  Future<void> partyEnd(String id) => _req('DELETE', 'parties/${Uri.encodeComponent(id)}');
  /// "Can I watch with you?" to a friend who's playing something.
  Future<Map> partyAsk(String user) async => await _req('POST', 'parties/ask', body: {'user': user}) as Map;
  Future<dynamic> partyAskAnswer(String user, bool accept, double pos, bool playing) =>
      _req('POST', 'parties/ask/answer', body: {'user': user, 'accept': accept, 'pos': pos, 'playing': playing});

  /// Who watched / listened the most: period = week | month | year | all.
  /// Trailers on YouTube (via TMDB) for a film (movie id or path) or a series (key).
  Future<List<Map>> trailers(String lib, {String? movie, String? show}) async =>
      List<Map>.from((await _req('GET', 'trailers', q: {'lib': lib, if (movie != null) 'movie': movie, if (show != null) 'show': show}) as Map)['online'] as List? ?? const []);

  // Requests: ask for films / series that aren't here yet
  Future<Map> requests() async => await _req('GET', 'requests') as Map;
  Future<List<Map>> requestSearch(String q, String kind) async =>
      List<Map>.from((await _req('GET', 'requests/search', q: {'q': q, 'kind': kind}) as Map)['results'] as List? ?? const []);
  Future<Map> requestCreate(String kind, int tmdbId) async => await _req('POST', 'requests', body: {'kind': kind, 'tmdbId': tmdbId}) as Map;
  Future<Map> requestVote(String id, bool on) async => await _req('POST', 'requests/${Uri.encodeComponent(id)}/vote', body: {'on': on}) as Map;
  Future<void> requestDelete(String id) => _req('DELETE', 'requests/${Uri.encodeComponent(id)}');
  /// {unread: changes to my requests I haven't seen, pending: (admins) requests waiting}
  Future<Map> requestCounts() async => await _req('GET', 'requests/counts') as Map;
  Future<void> requestsSeen() => _req('POST', 'requests/seen', body: const {});
  Future<Map> requestStatus(String id, String status, String note) async =>
      await _req('POST', 'requests/${Uri.encodeComponent(id)}/status', body: {'status': status, 'note': note}) as Map;

  /// Seek-bar previews: the sheet layout, or {pending: true} while the server makes them.
  Future<Map> trickplay(String path) async => await _req('GET', 'trickplay', q: {'path': path}) as Map;
  String trickSheetUrl(String path, int n) => _u('trickplay/sheet', {'path': path, 'n': '$n'}).toString();

  /// Lyrics of a song: {synced, plain, source} (synced is LRC text).
  Future<Map> lyrics(String path, {bool refresh = false}) async =>
      await _req('GET', 'lyrics', q: {'path': path, if (refresh) 'refresh': '1'}) as Map;
  /// Admins / editors: search LRCLIB by hand → [{track, artist, album, duration, instrumental, synced, plain}].
  Future<List<Map>> lyricsSearch(String path, String title, String artist) async =>
      List<Map>.from(((await _req('GET', 'lyrics/search', q: {'path': path, 'title': title, 'artist': artist}, timeout: const Duration(seconds: 30)) as Map)['results'] as List?) ?? const []);
  /// Admins / editors: keep these lyrics for everyone ([pick]: "Artist – Track" from a search); "" goes back
  /// to the automatic lookup.
  Future<void> lyricsEdit(String path, String text, {String pick = ''}) async =>
      await _req('POST', 'lyrics/edit', body: {'path': path, 'text': text, if (pick.isNotEmpty) 'pick': pick});
  Future<Map> ranking(String period) async => await _req('GET', 'ranking', q: {'period': period}) as Map;

  /// Someone's profile: totals, badges, watching / watched / watchlist cards (or {private: true}).
  Future<Map> profile(String name) async => await _req('GET', 'profile/${Uri.encodeComponent(name)}') as Map;

  /// My watchlist: {items: [cards], keys: ["lib/m/<id>", "lib/s/<show>"]}.
  Future<Map> watchlist() async => await _req('GET', 'watchlist') as Map;
  Future<void> watchlistSet(String lib, {int? movie, String? show, required bool on}) =>
      _req('POST', 'watchlist', body: {'lib': lib, if (movie != null) 'movie': movie, if (show != null) 'show': show, 'on': on});

  Map<String, String> get authHeaders => {if (settings.token != null) 'Authorization': 'Bearer ${settings.token}'};

  /// Cover art: a server cover key, or a file already on this device (offline music).
  String coverUrl(String key) => key.isEmpty
      ? ''
      : (key.startsWith('/') || RegExp(r'^[A-Za-z]:[\\/]').hasMatch(key))
          ? key
          : _u('cover/$key').toString();

  Future<List<MediaFile>> list() async {
    final res = await _req('GET', 'list') as Map;
    return (res['files'] as List).map((e) => MediaFile.fromJson(e as Map)).toList();
  }

  Future<ProbeInfo> probe(String path) async =>
      ProbeInfo.fromJson(await _req('GET', 'probe', q: {'path': path}) as Map);

  Future<Map<String, dynamic>> progress(String path) async {
    try {
      return Map<String, dynamic>.from(await _req('GET', 'progress', q: {'path': path}) as Map);
    } catch (_) {
      return {};
    }
  }

  /// A crash report (crash.dart → crash.go).
  Future<void> sendCrash(Map<String, dynamic> r) => _req('POST', 'crash', body: r);

  /// ✓ watched marks: put on or take off for files (POST /api/watched).
  Future<void> setWatched(List<String> paths, bool on) => _req('POST', 'watched', body: {'paths': paths, 'on': on});

  /// Takes every ✓ off; how many were cleared.
  Future<int> clearWatched() async {
    final r = await _req('POST', 'watched/clear', body: {}) as Map;
    return (r['cleared'] as num?)?.toInt() ?? 0;
  }

  Future<void> saveProgress(String path,
      {double? pos, double? duration, int? audio, int? sub, double? gain, bool done = false}) async {
    try {
      await _req('POST', 'progress', body: {
        'path': path,
        if (pos != null) 'pos': pos,
        if (duration != null) 'duration': duration,
        if (audio != null) 'audio': audio,
        if (sub != null) 'sub': sub,
        if (gain != null) 'gain': gain,
        if (done) 'done': true,
      });
    } catch (_) {/* best effort */}
  }

  // ---------------------------------------------------------------- downloads (downloader role)

  /// {"jobs": [...], "torrent": {"ok", "version"|"error"}, "libraries": [{id,name,type}]}
  Future<Map> downloads() async => await _req('GET', 'downloads') as Map;

  Future<List<String>> downloadDirs(String lib) async {
    final r = await _req('GET', 'downloads/dirs', q: {'lib': lib}) as Map;
    return List<String>.from(r['dirs'] as List? ?? const []);
  }

  /// 409 = looks like a duplicate (retry with force), 422 = can't (already in rtorrent).
  /// [audio]: YouTube into a music library, "mp3" or "m4a".
  Future<void> addDownload(String source, String lib, String subdir, {bool force = false, bool playlist = false, String audio = ''}) =>
      _req('POST', 'downloads', body: {'source': source, 'lib': lib, 'subdir': subdir, 'force': force, 'playlist': playlist, if (audio.isNotEmpty) 'audio': audio});

  /// Upload a .torrent file (rtorrent downloads it into the library).
  Future<void> addTorrentFile(String fileName, List<int> bytes, String lib, String subdir, {bool force = false}) async {
    await ensureSession();
    final req = http.MultipartRequest('POST', _u('downloads/torrent'))
      ..headers.addAll(authHeaders)
      ..fields['lib'] = lib
      ..fields['subdir'] = subdir
      ..fields['force'] = force ? '1' : '0'
      ..files.add(http.MultipartFile.fromBytes('file', bytes, filename: fileName));
    final res = await http.Response.fromStream(await _client.send(req));
    if (res.statusCode != 200) {
      String msg = res.reasonPhrase ?? 'upload failed';
      try {
        msg = (jsonDecode(res.body) as Map)['error'] as String? ?? msg;
      } catch (_) {}
      throw ApiException(res.statusCode, msg);
    }
  }

  Future<void> retryDownload(String id) => _req('POST', 'downloads/${Uri.encodeComponent(id)}/retry', body: const {});

  // ---------------------------------------------------------------- profile picture
  String avatarUrl(String user, int version) => _u('avatar/${Uri.encodeComponent(user)}', {'v': '$version'}).toString();

  /// Upload a picture (JPG / PNG / GIF; the server crops and scales it). Returns the new version.
  Future<int> uploadAvatar(List<int> bytes, String filename) async {
    await ensureSession();
    final req = http.MultipartRequest('POST', _u('me/avatar'))
      ..headers.addAll(authHeaders)
      ..files.add(http.MultipartFile.fromBytes('file', bytes, filename: filename));
    final res = await http.Response.fromStream(await _client.send(req).timeout(const Duration(seconds: 60)));
    Map body = const {};
    try {
      body = jsonDecode(res.body) as Map;
    } catch (_) {}
    if (res.statusCode != 200) throw ApiException(res.statusCode, '${body['error'] ?? 'HTTP ${res.statusCode}'}');
    return (body['avatar'] as num? ?? 0).toInt();
  }

  Future<void> deleteAvatar() => _req('DELETE', 'me/avatar');

  /// Torrent control: start | stop | pause | resume | recheck → the updated job.
  Future<Map> torrentAction(String id, String action) async =>
      await _req('POST', 'downloads/${Uri.encodeComponent(id)}/torrent', body: {'action': action}) as Map;

  /// Seeding limit for one torrent: 0 = server default, -1 = no limit.
  Future<Map> torrentSeedLimit(String id, double ratio, double hours) async =>
      await _req('POST', 'downloads/${Uri.encodeComponent(id)}/seed', body: {'ratio': ratio, 'hours': hours}) as Map;

  /// Trackers and files of a torrent.
  Future<Map> torrentDetail(String id) async => await _req('GET', 'downloads/${Uri.encodeComponent(id)}/detail') as Map;

  Future<void> deleteDownload(String id, {bool files = false}) =>
      _req('DELETE', 'downloads/${Uri.encodeComponent(id)}', q: files ? {'files': '1'} : null);

  // ---------------------------------------------------------------- people & chat

  /// Live events (text/event-stream). Caller listens and cancels.
  Future<http.StreamedResponse> events() async {
    await ensureSession();
    final req = http.Request('GET', _u('events'))..headers.addAll({...authHeaders, 'Accept': 'text/event-stream'});
    final res = await http.Client().send(req);
    if (res.statusCode != 200) throw ApiException(res.statusCode, 'events: ${res.statusCode}');
    return res;
  }

  /// What this device plays (null = nothing). host: this computer's name (desktop), so Delos
  /// Bridge here doesn't show it a second time on Discord.
  Future<void> presence(Map? activity) => _req('POST', 'presence', body: {
        'activity': activity,
        if (settings.deviceId.isNotEmpty) 'device': settings.deviceId,
        if (_desktop) 'host': Platform.localHostname,
      });

  static bool get _desktop => (Platform.isWindows || Platform.isMacOS || Platform.isLinux);

  /// What I play on my other devices (not this app, not this computer): {activity, client}.
  Future<Map> presenceMine() async => await _req('GET', 'presence/mine', q: {
        if (settings.deviceId.isNotEmpty) 'device': settings.deviceId,
        if (_desktop) 'host': Platform.localHostname,
      }) as Map;
  Future<Map> people() async => await _req('GET', 'people') as Map;
  Future<void> setHideActivity(bool hide) => _req('POST', 'me/privacy', body: {'hideActivity': hide});
  Future<List<Map>> chats() async => List<Map>.from((await _req('GET', 'chat') as Map)['conversations'] as List? ?? const []);
  // ---------------------------------------------------------------- announcements
  /// Active announcements for me: unread + pinned (all: also the read ones).
  Future<Map> announcements({bool all = false}) async => await _req('GET', 'announcements', q: all ? {'all': '1'} : null) as Map;
  Future<void> announcementRead(String id) => _req('POST', 'announcements/${Uri.encodeComponent(id)}/read', body: {});
  Future<void> announcementsReadAll() => _req('POST', 'announcements/read-all', body: {});

  Future<Map> chatDM(String user) async => await _req('POST', 'chat/dm', body: {'user': user}) as Map;
  Future<Map> chatGroup(String name, List<String> members) async => await _req('POST', 'chat/groups', body: {'name': name, 'members': members}) as Map;
  Future<Map> chatUpdate(String id, {String? name, List<String> add = const [], List<String> remove = const []}) async =>
      await _req('PUT', 'chat/${Uri.encodeComponent(id)}', body: {if (name != null) 'name': name, 'add': add, 'remove': remove}) as Map;
  Future<void> chatLeave(String id) => _req('POST', 'chat/${Uri.encodeComponent(id)}/leave', body: const {});
  Future<Map> chatMessages(String id, {int before = 0}) async =>
      await _req('GET', 'chat/${Uri.encodeComponent(id)}/messages', q: {if (before > 0) 'before': '$before'}) as Map;
  /// Returns {"message", "warning"?}
  Future<Map> chatSend(String id, String text, {Map? ref}) async =>
      await _req('POST', 'chat/${Uri.encodeComponent(id)}/messages', body: {'text': text, if (ref != null) 'ref': ref}) as Map;
  Future<void> chatRead(String id, int seq) => _req('POST', 'chat/${Uri.encodeComponent(id)}/read', body: {'seq': seq});

  // ---------------------------------------------------------------- music playlists
  Future<List<Map>> playlists() async => List<Map>.from((await _req('GET', 'playlists') as Map)['playlists'] as List? ?? const []);
  /// A playlist: mine, or someone's public one ({owner, plays}; [play] counts a play of it).
  Future<Map> playlist(String id, {bool play = false}) async =>
      await _req('GET', 'playlists/${Uri.encodeComponent(id)}', q: {if (play) 'play': '1'}) as Map;
  // ⏭ skip intro, for admins (intro.go): find a series' intros & credits, follow the job, fix by hand
  Future<void> introDetect(String lib, String show, {String? path, bool redoManual = false}) async =>
      await _req('POST', 'admin/intro/detect', body: {'lib': lib, 'show': show, 'redoManual': redoManual, if (path != null) 'path': path});
  Future<Map?> introStatus() async => (await _req('GET', 'admin/intro/status') as Map)['job'] as Map?;
  Future<void> introCancel() async => await _req('POST', 'admin/intro/cancel', body: const {});
  Future<void> introSet(String path, double introStart, double introEnd, double creditsStart) async =>
      await _req('POST', 'admin/intro', body: {'path': path, 'introStart': introStart, 'introEnd': introEnd, 'creditsStart': creditsStart});

  /// Intro / credits times the server knows for these episodes: {path: {introStart, introEnd, creditsStart}}.
  Future<Map> intros(List<String> paths) async => ((await _req('POST', 'intros', body: {'paths': paths}) as Map)['intros'] as Map?) ?? const {};
  /// Other people's public playlists, as I see them (Listen now → Playlists from others).
  Future<List<Map>> publicPlaylists() async => List<Map>.from((await _req('GET', 'playlists-public') as Map)['playlists'] as List? ?? const []);
  Future<Map> createPlaylist(String name, List<String> tracks) async =>
      await _req('POST', 'playlists', body: {'name': name, 'tracks': tracks}) as Map;
  Future<Map> updatePlaylist(String id, {String? name, List<String>? tracks, bool? public}) async => await _req('PUT', 'playlists/${Uri.encodeComponent(id)}',
      body: {if (name != null) 'name': name, if (tracks != null) 'tracks': tracks, if (public != null) 'public': public}) as Map;
  Future<Map> addToPlaylist(String id, List<String> tracks) async =>
      await _req('POST', 'playlists/${Uri.encodeComponent(id)}/add', body: {'tracks': tracks}) as Map;
  Future<void> deletePlaylist(String id) => _req('DELETE', 'playlists/${Uri.encodeComponent(id)}');

  /// Toggle my reaction on a message → {reactions: {emoji: [users]}}.
  Future<Map> chatReact(String id, int seq, String emoji) async =>
      await _req('POST', 'chat/${Uri.encodeComponent(id)}/messages/$seq/react', body: {'emoji': emoji}) as Map;

  /// Send a picture / file (streamed from disk) with an optional caption → {message}.
  Future<Map> chatAttach(String id, String filePath, String filename, {String text = ''}) async {
    await ensureSession();
    final req = http.MultipartRequest('POST', _u('chat/${Uri.encodeComponent(id)}/attachments'))
      ..headers.addAll(authHeaders);
    if (text.isNotEmpty) req.fields['text'] = text;
    req.files.add(await http.MultipartFile.fromPath('file', filePath, filename: filename));
    final http.Response res;
    try {
      res = await http.Response.fromStream(await _client.send(req).timeout(const Duration(minutes: 30)));
    } on TimeoutException {
      throw ApiException(0, 'Upload timed out');
    } on SocketException catch (e) {
      throw ApiException(0, 'Network error: ${e.message}');
    }
    Map body = const {};
    try {
      body = jsonDecode(utf8.decode(res.bodyBytes)) as Map;
    } catch (_) {}
    if (res.statusCode != 200) throw ApiException(res.statusCode, '${body['error'] ?? 'HTTP ${res.statusCode}'}');
    return body;
  }

  /// URL of a chat attachment (token in the query so images and the browser can open it).
  String chatFileUrl(String conv, String att, {bool thumb = false, bool download = false}) =>
      _u('chat/${Uri.encodeComponent(conv)}/files/$att', {
        if (thumb) 'thumb': '1',
        if (download) 'dl': '1',
        'token': settings.token ?? '',
      }).toString();

  /// The emoji list the server ships (same as the web app's picker).
  Future<Map> emojiData() async {
    final r = await _client.get(Uri.parse(settings.server).resolve('emoji.json')).timeout(const Duration(seconds: 30));
    if (r.statusCode != 200) throw ApiException(r.statusCode, 'emoji list unavailable');
    return jsonDecode(utf8.decode(r.bodyBytes)) as Map;
  }

  // ---------------------------------------------------------------- personal libraries

  /// {"libraries": [...], "usage": {items, bytes}, "maxItems", "maxBytes"}
  Future<Map> myLibraries() async => await _req('GET', 'my/libraries') as Map;

  /// → the new library's id
  Future<String> createMyLibrary(String name, String type, bool shared) async =>
      '${((await _req('POST', 'my/libraries', body: {'name': name, 'type': type, 'shared': shared})) as Map?)?['id'] ?? ''}';

  /// Give a personal library to everyone: mode "own" (a server library) or "into" (moved into [into]).
  Future<void> giveMyLibrary(String id, String mode, {String? into, String? folder}) =>
      _req('POST', 'my/libraries/${Uri.encodeComponent(id)}/give', body: {'mode': mode, if (into != null) 'into': into, if (folder != null) 'folder': folder});

  Future<void> shareMyLibrary(String id, bool shared) => _req('PUT', 'my/libraries/${Uri.encodeComponent(id)}', body: {'shared': shared});

  Future<void> deleteMyLibrary(String id, {bool files = false}) =>
      _req('DELETE', 'my/libraries/${Uri.encodeComponent(id)}', q: files ? {'files': '1'} : null);

  /// Delete media files (own personal libraries; admins anywhere).
  Future<void> deleteFiles(List<String> paths) => _req('POST', 'files/delete', body: {'paths': paths});

  /// pos 0 = drop it from "Continue watching" (track choices are kept).
  Future<void> clearProgress(String path) => _req('POST', 'progress', body: {'path': path, 'pos': 0});

  /// TMDB candidates for a movie/TV library (editor role).
  Future<List<Map>> metaSearch(String lib, String q, int year, {bool tv = false}) async {
    final r = await _req('GET', 'meta/search', q: {'lib': lib, 'q': q, if (year > 0) 'year': '$year', if (tv) 'kind': 'tv'}) as Map;
    return List<Map>.from(r['results'] as List? ?? const []);
  }

  /// Pin a TMDB id (0 = detect automatically again) for a movie file or a show.
  Future<void> metaMatch(String lib, {String? path, String? show, required int tmdbId}) =>
      _req('POST', 'meta/match', body: {'lib': lib, if (path != null) 'path': path, if (show != null) 'show': show, 'tmdbId': tmdbId});

  /// Manual metadata for a file (or "show:<key>"): replaces that key's edits; null = back to automatic.
  Future<void> metaEdit(String lib, String key, Map<String, String>? fields) =>
      _req('POST', 'meta/edit', body: {'lib': lib, 'key': key, 'fields': fields});

  /// URL that saves a file to the device (needs the "offline" permission).
  String downloadUrl(String path) => _u('download', {'path': path}).toString();

  /// Metadata for the app's own local folders, using the server's TMDB key.
  Future<Map> metaLookup(Map<String, dynamic> body) async => await _req('POST', 'meta/lookup', body: body) as Map;

  /// Throws ApiException with the server's reason when a stream limit is hit.
  Future<void> streamCheck(String path, String kind) => _req('GET', 'stream/check', q: {'path': path, 'kind': kind});

  /// An ASS/SSA track as written (styles, positions), for ass_view.dart.
  Future<String> ass(String path, int index) async => await _req('GET', 'ass', q: {'path': path, 'sub': '$index'}) as String;

  Future<String> subtitle(String path, int index) async =>
      await _req('GET', 'subtitle', q: {'path': path, 'sub': '$index'}) as String;

  /// Picture subtitles (PGS) of track [sub] from [from] s for [dur] s, as raw .sup data.
  Future<Uint8List> pgs(String path, int sub, double from, double dur) async {
    final r = await _client.get(
      _u('pgs', {'path': path, 'sub': '$sub', 'from': from.toStringAsFixed(1), 'dur': dur.toStringAsFixed(1)}),
      headers: {...authHeaders, 'X-Delos-Client': _clientHeader},
    ).timeout(const Duration(minutes: 3));
    if (r.statusCode != 200) throw ApiException(r.statusCode, utf8.decode(r.bodyBytes, allowMalformed: true));
    return r.bodyBytes;
  }

  /// VobSub packets of track [sub] from [from] s for [dur] s, with the track's palette and size.
  Future<Map<String, dynamic>> vobsub(String path, int sub, double from, double dur) async =>
      (await _req('GET', 'vobsub', q: {'path': path, 'sub': '$sub', 'from': from.toStringAsFixed(1), 'dur': dur.toStringAsFixed(1)}) as Map)
          .cast<String, dynamic>();

  String rawUrl(String path) => _u('raw', {'path': path, 'token': settings.token ?? ''}).toString();

  /// A TV token for playing [path] on a TV straight from this device (tvcast.go): {token, exp, convert,
  /// base}. base: where the TV fetches from when it isn't this app's address (plain http: many TVs
  /// can't open https links), else empty.
  Future<Map> tvToken(String path) async => await _req('POST', 'tvtoken', body: {'path': path}) as Map;

  /// A link for a TV: on [base] (from [tvToken]) when there is one, else on this app's address.
  Uri _tv(String? base, String path, Map<String, String> q) {
    if (base == null || base.isEmpty) return _u(path, q);
    return Uri.parse(base.endsWith('/') ? base : '$base/').resolve('api/$path').replace(queryParameters: q);
  }

  /// The file as it is, for a TV (with a TV token instead of this session).
  String tvRawUrl(String path, String tvt, {String? base}) => _tv(base, 'raw', {'path': path, 'tvt': tvt}).toString();

  /// For TVs (DLNA via this PC): video as it is, audio → AC3, Matroska with the subtitles, from [start].
  /// A TV's stream (DLNA): video copied, every audio track ([audio] first), those in [bad] as AC3.
  /// [tvt]: a TV token (Play on… straight from a phone) instead of this session's.
  String tvStreamUrl(String path, {required int audio, required double start, List<String> bad = const ['dts', 'truehd'], String? tvt, String? base}) => _tv(base, 'stream', {
        'path': path,
        'audio': '$audio',
        'aall': '1',
        'abad': bad.join(','),
        'start': start.toStringAsFixed(3),
        'v': 'copy',
        'fmt': 'mkv',
        'acodec': 'ac3',
        if (tvt != null) 'tvt': tvt else 'token': settings.token ?? '',
      }).toString();

  String streamUrl(String path, {required int audio, required double start, required int maxh, int? burn}) =>
      _u('stream', {
        'path': path,
        'audio': '$audio',
        'start': start.toStringAsFixed(3),
        'v': 'transcode',
        'maxh': '$maxh',
        if (burn != null) 'burn': '$burn',
        'token': settings.token ?? '',
      }).toString();
}
