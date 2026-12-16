import 'dart:async';
import 'dart:io';
import 'dart:math' as math;

import 'package:flutter/foundation.dart';

import '../api.dart';
import '../library.dart';
import '../models.dart';
import '../settings.dart';
import '../social.dart';
import 'dlna_cast.dart';
import 'dlna_server.dart' show DlnaServer, mimeOf;
import 'tv_queue.dart';
import 'video_conv.dart';

/// Play on… a TV straight from this phone, with no PC at home.
///
/// The phone is the UPnP control point: it finds the TVs on its Wi-Fi (SSDP; the answers come
/// back to it directly, so no multicast lock is needed) and tells one to play a URL on the Delos
/// server with a TV token (tvcast.go: one file, a few hours, read-only). The TV fetches the file
/// itself — nothing passes through the phone. Sound the TV can't play goes out as the server's
/// light AC3 stream (picture copied); video the TV can't play can't be sent this way (only a PC
/// can convert it), so those files say so.
///
/// Each TV is said hello to as a device of the account ("TV · straight from the server, via
/// <this phone>"), so the Remote screen and Play on… work exactly as for TVs a PC drives, and the
/// commands come back here through the server. Whoever started a cast owns it; when the app is
/// opened again and finds a TV still playing a Delos TV-token URL, it takes it back (remote and
/// watch progress go on).
class DirectCast extends ChangeNotifier {
  DirectCast._();
  static final instance = DirectCast._();

  /// Phones (Android). Desktops drive TVs through their DLNA server (cast_bridge.dart).
  static bool get supported => !kIsWeb && Platform.isAndroid;

  final ctl = DlnaCast(log: debugPrint);
  Api? _api;
  Settings? _settings;
  LibraryRepo? _repo;
  String _self = '', _selfName = '';
  final _now = <String, _DCast>{}; // device id → what we told that TV to play
  final _sent = <String, (String, DateTime, double)>{};
  final _adopting = <String>{};
  Timer? _search, _poll;
  int _tick = 0;
  String? error;

  /// Why a command failed ("The TV can't play this file's picture…"), for the app to show.
  final messages = StreamController<String>.broadcast();

  bool get running => _poll != null;
  Settings? get settings => _settings;
  bool get on => _settings?.directCast ?? true;

  /// "tvd-…": one per (this phone, TV); the TV's own UDN goes in the state so lists can put the
  /// routes to one TV together (a PC that sees it too says hello with its own id).
  String deviceId(DlnaRenderer r) => 'tvd-${DlnaServer.idOf('$_self|${r.id}')}';
  DlnaRenderer? _byDevice(String id) => ctl.list.where((r) => deviceId(r) == id).firstOrNull;

  List<DlnaRenderer> get tvs => ctl.list;

  /// A remote command for one of the TVs this phone drives.
  bool owns(String device) => running && _byDevice(device) != null;

  /// Called by the remote controller once it knows this device's id and name.
  void start(Api api, String self, String selfName) {
    if (!supported) return;
    _api = api;
    _settings = api.settings;
    _repo ??= LibraryRepo(api);
    _self = self;
    _selfName = selfName;
    if (!on || !api.settings.loggedIn) return;
    _search?.cancel();
    _poll?.cancel();
    // light on the battery: look a few seconds after starting (a TV still playing what we sent
    // is taken back), then every 5 minutes, and whenever Play on… opens ([searchSoon])
    _search = Timer.periodic(const Duration(minutes: 5), (_) => search());
    _poll = Timer.periodic(const Duration(seconds: 2), (_) => _pollAll());
    Timer(const Duration(seconds: 5), search);
  }

  DateTime _lastSearch = DateTime.fromMillisecondsSinceEpoch(0);

  /// Before showing the devices (Play on…): look again unless it was just done.
  Future<void> searchSoon() async {
    if (!running || DateTime.now().difference(_lastSearch).inSeconds < 20) return;
    await search();
  }

  void rename(String selfName) {
    _selfName = selfName;
    _sent.clear();
  }

  Future<void> stop() async {
    _search?.cancel();
    _poll?.cancel();
    _search = _poll = null;
    final api = _api;
    if (api != null) {
      for (final r in ctl.list) {
        api.remoteBye(deviceId(r)).catchError((_) {});
      }
    }
    for (final id in _now.keys) {
      NowOnTv.clear(id);
    }
    _now.clear();
    _sent.clear();
    notifyListeners();
  }

  Future<void> setOn(bool v) async {
    _settings?.directCast = v;
    final api = _api;
    if (v && api != null) {
      start(api, _self, _selfName);
    } else {
      await stop();
    }
    notifyListeners();
  }

  Future<void> search() async {
    if (!running) return;
    _lastSearch = DateTime.now();
    try {
      await ctl.search();
      error = null;
    } catch (e) {
      error = '$e';
    }
    for (final r in ctl.list) {
      _sent.remove(deviceId(r)); // say hello again
    }
    // every TV says hello now (Play on… waits for this before listing the devices)
    await Future.wait([for (final r in ctl.list) _report(r)]).timeout(const Duration(seconds: 4), onTimeout: () => const []);
    notifyListeners();
  }

  // ------------------------------------------------------------------ state for the remotes

  Future<void> _pollAll({bool all = false}) async {
    if (!running) return;
    _tick++;
    for (final r in ctl.list) {
      final id = deviceId(r);
      if (all || _now.containsKey(id) || _tick % 15 == 0) unawaited(_report(r));
    }
  }

  Map<String, dynamic> get _route => {'via': _selfName, 'route': 'direct'};

  Future<void> _report(DlnaRenderer r, {bool force = false}) async {
    final api = _api;
    if (api == null) return;
    final id = deviceId(r);
    TvState st;
    try {
      st = await ctl.state(r);
    } catch (_) {
      return; // switched off or gone: no hello (the lists drop it after a minute)
    }
    var c = _now[id];
    if (c == null && (st.state == 'PLAYING' || st.state == 'PAUSED_PLAYBACK')) {
      // opened again while the TV still plays what we sent it: take it back
      _adopt(r, st);
      c = _now[id];
    }
    Map<String, dynamic> s;
    if (c != null &&
        (st.uri.isEmpty || st.uri == c.uri || st.state == 'TRANSITIONING') &&
        st.state != 'NO_MEDIA_PRESENT' &&
        !(st.state == 'STOPPED' && !c.starting)) {
      final dur = st.duration > 1 ? st.duration : c.duration;
      final pos = c.offset + st.pos; // a live (converted) stream starts its clock at 0
      s = {
        'kind': c.kind == 'music' ? 'music' : 'video',
        'path': c.path,
        'title': c.title,
        'sub': c.sub,
        'pos': pos.round(),
        'dur': (c.duration > 0 ? c.duration : dur).round(),
        'playing': st.playing,
        'volume': st.volume < 0 ? 100 : st.volume,
        ..._route,
        'udn': r.id,
        if (c.audios.length > 1) 'audios': c.audios,
        if (c.audios.length > 1) 'audioSel': c.audio,
        if (c.next != null) 'next': c.next!.$2,
        if (c.q?.prevPath != null) 'prev': true,
      };
      if (st.playing) c.starting = false;
      if (st.pos > 0) c.lastPos = pos;
      NowOnTv.set(tvActivity(id, r.name, c.kind, c.path, c.title, c.sub, c.image, pos, c.duration > 0 ? c.duration : dur, st.playing));
      if (c.kind != 'music' && st.pos > 0 && DateTime.now().difference(c.saved).inSeconds >= 30) {
        c.saved = DateTime.now();
        api.saveProgress(c.path, pos: pos, duration: c.duration > 0 ? c.duration : (dur > 0 ? dur : null)).catchError((_) {});
      }
    } else {
      if (c != null && !c.starting && (st.state == 'STOPPED' || st.state == 'NO_MEDIA_PRESENT')) {
        _finished(c);
        _now.remove(id);
        // a song that ended by itself: the next one on its list
        final q = c.q, n = c.q?.nextPath;
        if (q != null && n != null && TvQueue.ended(c.lastPos, c.duration)) {
          unawaited(_open(r, n, 0, q: q.at(n)).then((_) => _report(r, force: true)).catchError((e) {
            debugPrint('cast: next song on ${r.name}: $e');
          }));
          return;
        }
      }
      NowOnTv.clear(id);
      s = {'idle': true, ..._route, 'udn': r.id, if (st.volume >= 0) 'volume': st.volume};
    }
    final key = '${s['path']}|${s['playing']}|${s['volume']}|${s['idle']}|${s['audioSel']}|$_selfName';
    final pos = ((s['pos'] as num?) ?? 0).toDouble();
    final last = _sent[id];
    final expect = last == null ? 0 : last.$3 + (s['playing'] == true ? DateTime.now().difference(last.$2).inMilliseconds / 1000 : 0);
    if (!force && last != null && last.$1 == key && (pos - expect).abs() <= 4 && DateTime.now().difference(last.$2).inSeconds < 25) return;
    _sent[id] = (key, DateTime.now(), pos);
    api.remoteHello({'id': id, 'name': r.name, 'platform': 'tv', 'kind': 'dlna', 'state': s}).catchError((_) {});
  }

  /// A TV playing a TV-token URL of our server (sent by this phone before the app was closed):
  /// becomes ours again, so the remote and watch progress carry on.
  void _adopt(DlnaRenderer r, TvState st) {
    final api = _api;
    if (api == null || st.uri.isEmpty) return;
    final u = Uri.tryParse(st.uri);
    final base = Uri.tryParse(api.settings.server);
    if (u == null || base == null || u.host != base.host || !u.queryParameters.containsKey('tvt')) return;
    final path = u.queryParameters['path'] ?? '';
    if (path.isEmpty) return;
    final id = deviceId(r);
    final live = u.path.endsWith('/stream');
    final start = double.tryParse(u.queryParameters['start'] ?? '') ?? 0;
    final audio = int.tryParse(u.queryParameters['audio'] ?? '') ?? 0;
    _now[id] = _DCast(st.uri, path, path.split('/').last, '', 'video', st.duration, const [], audio, null, live: live, offset: live ? start : 0)
      ..starting = false;
    if (!_adopting.add(id)) return;
    debugPrint('cast: took back ${r.name} ($path)');
    () async {
      try {
        final found = await _find(path);
        final c = _now[id];
        if (found != null && c != null && c.path == path) {
          final (lib, it, d) = found;
          final kind = _kind(lib, it);
          final q = kind == 'music' ? TvQueue.of(d.items, it, null) : null; // a song: on through its album
          _now[id] = _DCast(c.uri, path, _label(lib, it, d), _subOf(lib, it), kind, it.duration > 0 ? it.duration : c.duration, c.audios,
              c.audio, kind == 'music' ? q?.next : await _nextEpisode(lib, it),
              live: c.live, offset: c.offset, q: q)
            ..starting = false
            ..lastPos = c.lastPos;
          _sent.remove(id);
        }
      } catch (_) {}
      _adopting.remove(id);
    }();
  }

  void _finished(_DCast c) {
    final api = _api;
    if (api == null || c.kind == 'music') return;
    if (c.duration > 0 && c.lastPos > c.duration - 90) api.saveProgress(c.path, pos: c.duration, duration: c.duration, done: true).catchError((_) {});
  }

  // ------------------------------------------------------------------ commands

  /// Runs a remote command ({cmd, to, path?, pos?, by?, volume?, index?}) on the TV it's for.
  Future<void> handle(Map c) async {
    final id = '${c['to']}';
    final r = _byDevice(id);
    if (r == null) return;
    final cur = _now[id];
    try {
      switch ('${c['cmd']}') {
        case 'open':
          await _open(r, '${c['path'] ?? ''}', (c['pos'] as num?)?.toDouble() ?? -1, sent: c['queue'] as List?);
        case 'toggle':
          if ((await ctl.state(r)).playing) {
            await ctl.pause(r);
          } else {
            await ctl.resume(r);
          }
        case 'play':
          await ctl.resume(r);
        case 'pause':
          await ctl.pause(r);
        case 'stop':
          await ctl.stop(r);
          if (cur != null) {
            final st = await ctl.state(r).catchError((_) => TvState('', 0, 0, '', -1));
            final pos = st.pos > 0 ? cur.offset + st.pos : cur.lastPos;
            _api?.saveProgress(cur.path, pos: pos, duration: cur.duration > 0 ? cur.duration : null).catchError((_) {});
          }
          _now.remove(id);
        case 'seek':
        case 'seekBy':
          final now = cur == null ? (await ctl.state(r)).pos : cur.offset + (await ctl.state(r)).pos;
          var t = c['cmd'] == 'seek' ? ((c['pos'] as num?)?.toDouble() ?? 0) : now + ((c['by'] as num?)?.toDouble() ?? 0);
          if (t < 0) t = 0;
          if (cur != null && cur.live) {
            // the converted stream can't seek: start it again from there
            await _open(r, cur.path, t, audio: cur.audio);
          } else {
            await ctl.seek(r, t);
          }
        case 'volume':
          await ctl.setVolume(r, ((c['volume'] as num?) ?? 50).round());
        case 'audio':
          if (cur != null) {
            final st = await ctl.state(r);
            await _open(r, cur.path, cur.offset + st.pos, audio: ((c['index'] as num?) ?? 0).toInt());
          }
        case 'nextEp':
        case 'next':
          // the next episode, or the next song on the list
          final n = cur?.next;
          if (n != null) await _open(r, n.$1, 0, q: cur?.q?.at(n.$1));
        case 'previous':
          final p = cur?.q?.prevPath;
          if (cur != null && (await ctl.state(r)).pos > 5) {
            await ctl.seek(r, 0); // like a player: the start of this song first
          } else if (cur != null && p != null) {
            await _open(r, p, 0, q: cur.q!.at(p));
          }
      }
    } catch (e) {
      debugPrint('cast ${c['cmd']} on ${r.name}: $e');
      error = '${r.name}: ${'$e'.replaceFirst('Bad state: ', '')}';
      messages.add(error!);
      notifyListeners();
      // the phone that asked sees why (its Remote screen shows the device's state)
      _api?.remoteHello({
        'id': id,
        'name': r.name,
        'platform': 'tv',
        'kind': 'dlna',
        'state': {'idle': true, ..._route, 'udn': r.id, 'error': error},
      }).catchError((_) {});
      return;
    }
    await Future<void>.delayed(const Duration(milliseconds: 400));
    await _report(r, force: true);
  }

  Future<(LibraryInfo, Item, LibData)?> _find(String path) async {
    final repo = _repo;
    if (repo == null) return null;
    final l = (await repo.libraries()).where((x) => x.id == path.split('/').first).firstOrNull;
    if (l == null) return null;
    final d = await repo.lib(l);
    final it = d.items.where((i) => i.path == path).firstOrNull;
    return it == null ? null : (l, it, d);
  }

  static String _kind(LibraryInfo l, Item it) => l.type == 'music' ? 'music' : (it.episode > 0 && it.show.isNotEmpty ? 'episode' : 'movie');

  static String _label(LibraryInfo l, Item it, LibData d) {
    final kind = _kind(l, it);
    if (kind == 'music') return it.title.isNotEmpty ? it.title : it.name;
    if (kind == 'episode') {
      final show = d.shows[it.show]?.title ?? it.show;
      final c = 'S${it.season.toString().padLeft(2, '0')}E${it.episode.toString().padLeft(2, '0')}';
      return '${show.isNotEmpty ? '$show · ' : ''}$c${it.episodeTitle.isNotEmpty ? ' · ${it.episodeTitle}' : ''}';
    }
    final m = d.movies[it.movieId];
    final t = m?.title.isNotEmpty == true ? m!.title : (it.title.isNotEmpty ? it.title : it.name);
    final y = m?.year ?? it.year;
    return y > 0 ? '$t ($y)' : t;
  }

  static String _subOf(LibraryInfo l, Item it) =>
      l.type == 'music' ? [it.albumArtist, it.album].where((x) => x.isNotEmpty).join(' — ') : (it.year > 0 && it.episode == 0 ? '${it.year}' : '');

  Future<(String, String)?> _nextEpisode(LibraryInfo l, Item o) async {
    final repo = _repo;
    if (repo == null || o.show.isEmpty || o.episode == 0) return null;
    try {
      final d = await repo.lib(l);
      Item? best;
      for (final it in d.items) {
        if (it.show != o.show) continue;
        final after = it.season > o.season || (it.season == o.season && it.episode > o.episode);
        if (!after) continue;
        if (best == null || it.season < best.season || (it.season == best.season && it.episode < best.episode)) best = it;
      }
      if (best == null) return null;
      final c = 'S${best.season.toString().padLeft(2, '0')}E${best.episode.toString().padLeft(2, '0')}';
      return (best.path, best.episodeTitle.isNotEmpty ? '$c · ${best.episodeTitle}' : c);
    } catch (_) {
      return null;
    }
  }

  /// A codec the TV can't play (the same lists as the PC's DLNA settings).
  bool _badAudio(String c) {
    final s = _settings;
    if (s == null || !s.dlnaFixAudio) return false;
    c = c.toLowerCase();
    return s.dlnaBadAudio.any((b) => c == b || (b == 'truehd' && c == 'mlp') || (b == 'dts' && c == 'dca'));
  }

  /// [q]: the list a song plays on through (when moving along it); [sent]: the list the
  /// command came with (or else the song's album).
  Future<void> _open(DlnaRenderer r, String path, double pos, {int? audio, TvQueue? q, List? sent}) async {
    final api = _api;
    if (api == null) throw StateError('Sign in first');
    final found = await _find(path);
    if (found == null) throw StateError("Can't find that file on the server");
    final (lib, it, d) = found;
    final kind = _kind(lib, it);
    if (kind == 'music') q ??= TvQueue.of(d.items, it, sent);
    final info = kind == 'music' ? null : await api.probe(path).then<ProbeInfo?>((p) => p).catchError((_) => null);
    // the picture: only a PC can convert it
    final v = info?.video;
    final s = _settings;
    if (v != null && s != null && s.dlnaFixVideo && VideoConv.isBad(v.codec, v.profile, v.pixFmt, s.dlnaBadVideo)) {
      final k = VideoConv.kinds.where((x) => x.$1 == VideoConv.kindOf(v.codec, v.profile, v.pixFmt)).firstOrNull?.$2 ?? v.codec;
      throw StateError("The TV can't play this file's picture ($k) — play it through a PC at home (Delos on the PC converts it)");
    }
    // the sound: the TV plays the default track; another one, or one it can't play, goes out converted
    final tracks = info?.audio ?? const <AudioInfo>[];
    var def = tracks.indexWhere((a) => a.isDefault);
    if (def < 0) def = 0;
    final idx = math.max(0, math.min(audio ?? def, tracks.isEmpty ? 0 : tracks.length - 1));
    final conv = kind != 'music' && tracks.isNotEmpty && (idx != def || tracks.any((t) => _badAudio(t.codec)));
    final tok = await api.tvToken(path);
    final tvt = '${tok['token'] ?? ''}';
    if (tvt.isEmpty) throw StateError("The server didn't give a TV token");
    final base = '${tok['base'] ?? ''}'; // plain http for the TV, when the server says so
    if (conv && tok['convert'] == false) {
      throw StateError("This file's sound needs converting for the TV, and the server doesn't do that for TVs — play it through a PC at home");
    }
    final double start = kind == 'music' ? (pos > 0 ? pos : 0.0) : (pos >= 0 ? pos : (((await api.progress(path))['pos'] as num?)?.toDouble() ?? 0.0));
    final String uri, mime;
    if (conv) {
      final bad = s?.dlnaBadAudio ?? const ['dts', 'truehd'];
      uri = api.tvStreamUrl(path, audio: idx, start: start > 5 ? start : 0, bad: bad, tvt: tvt, base: base);
      mime = 'video/x-matroska';
    } else {
      uri = api.tvRawUrl(path, tvt, base: base);
      mime = mimeOf(path);
    }
    final title = _label(lib, it, d);
    final m = d.movies[it.movieId], sh = d.shows[it.show];
    var poster = kind == 'music' ? '' : (kind == 'episode' ? sh?.poster : m?.poster) ?? '';
    if (!poster.startsWith('http') || poster.contains('/api/')) poster = ''; // the TV can't sign in for pictures
    final meta = _didl(title, kind, uri, mime, live: conv, duration: it.duration, poster: poster);
    final id = deviceId(r);
    final c = _DCast(uri, path, title, _subOf(lib, it), kind, it.duration > 0 ? it.duration : (info?.duration ?? 0),
        [for (final t in tracks) t.label], idx, kind == 'music' ? q?.next : await _nextEpisode(lib, it),
        live: conv, offset: conv && start > 5 ? start : 0, image: poster.startsWith('https://') ? poster : '', q: kind == 'music' ? q : null)
      ..lastPos = start;
    _now[id] = c;
    await ctl.play(r, uri, meta);
    debugPrint('cast: "$title" on ${r.name} straight from the server${conv ? ' (AC3)' : ''}');
    if (!conv && start > 5) {
      for (var i = 0; i < 30; i++) {
        await Future<void>.delayed(const Duration(milliseconds: 500));
        try {
          if ((await ctl.state(r)).state == 'PLAYING') {
            await ctl.seek(r, start);
            break;
          }
        } catch (_) {}
      }
    }
  }

  static String _x(String s) => s.replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;').replaceAll('"', '&quot;');

  static String _dur(double secs) {
    final t = secs.round();
    return '${t ~/ 3600}:${(t ~/ 60 % 60).toString().padLeft(2, '0')}:${(t % 60).toString().padLeft(2, '0')}.000';
  }

  /// The DIDL-Lite a TV gets with the URL: title, kind, poster, and how it can seek.
  static String _didl(String title, String kind, String uri, String mime, {required bool live, double duration = 0, String poster = ''}) {
    final cls = kind == 'music'
        ? 'object.item.audioItem.musicTrack'
        : kind == 'movie'
            ? 'object.item.videoItem.movie'
            : 'object.item.videoItem';
    // a file: seek by bytes; the converted stream: no seeking (the remote restarts it instead)
    final feat = live ? 'DLNA.ORG_OP=00;DLNA.ORG_CI=1;DLNA.ORG_FLAGS=01700000000000000000000000000000' : 'DLNA.ORG_OP=01;DLNA.ORG_CI=0;DLNA.ORG_FLAGS=01700000000000000000000000000000';
    return '<DIDL-Lite xmlns="urn:schemas-upnp-org:metadata-1-0/DIDL-Lite/" xmlns:dc="http://purl.org/dc/elements/1.1/" '
        'xmlns:upnp="urn:schemas-upnp-org:metadata-1-0/upnp/" xmlns:dlna="urn:schemas-dlna-org:metadata-1-0/">'
        '<item id="delos" parentID="0" restricted="1"><dc:title>${_x(title)}</dc:title><upnp:class>$cls</upnp:class>'
        '${poster.isEmpty ? '' : '<upnp:albumArtURI>${_x(poster)}</upnp:albumArtURI>'}'
        '<res protocolInfo="http-get:*:$mime:$feat"${!live && duration > 0 ? ' duration="${_dur(duration)}"' : ''}>${_x(uri)}</res>'
        '</item></DIDL-Lite>';
  }
}

class _DCast {
  _DCast(this.uri, this.path, this.title, this.sub, this.kind, this.duration, this.audios, this.audio, this.next,
      {this.live = false, this.offset = 0, this.image = '', this.q});

  /// Songs: the list it plays on through (tv_queue.dart).
  final TvQueue? q;
  final String uri, path, title, sub, kind;

  /// Poster (https only), for Discord / friends.
  final String image;
  final double duration;
  final List<String> audios;
  final int audio;
  final (String, String)? next;

  /// The server's converted stream (no seeking on the TV: the remote starts it again instead).
  final bool live;

  /// Where that stream started in the film (the TV counts from 0).
  final double offset;
  bool starting = true;
  double lastPos = 0;
  DateTime saved = DateTime.now();
}
