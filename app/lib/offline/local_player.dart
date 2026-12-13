import 'dart:async';
import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:media_kit/media_kit.dart';
import 'package:media_kit_video/media_kit_video.dart';

import '../api.dart';
import '../ass_view.dart';
import '../boost.dart';
import '../enhance.dart';
import '../fullscreen.dart';
import '../mkv.dart';
import '../pgs_view.dart';
import '../player_stats.dart';
import '../settings.dart';
import '../social.dart';
import '../text_subs.dart';
import '../tray.dart';
import '../util.dart';
import '../volume.dart';
import '../widgets.dart';
import 'store.dart';

bool _isImageSub(SubtitleTrack t) {
  final c = (t.codec ?? '').toLowerCase();
  return c.contains('pgs') || c.contains('dvd') || c.contains('dvb') || c.contains('vobsub') || c.contains('xsub');
}

/// Plays a file on this device (downloaded from a server, or from the user's own folder),
/// with the same controls as the streaming player. Shows a LOCAL badge; saves the position
/// locally and — for server downloads — to the server too when it's reachable.
class LocalPlayerScreen extends StatefulWidget {
  const LocalPlayerScreen({super.key, required this.item, this.startOver = false, this.api, this.settings});
  final OfflineItem item;
  final bool startOver;
  final Api? api;
  final Settings? settings;
  @override
  State<LocalPlayerScreen> createState() => _LocalPlayerScreenState();
}

class _LocalPlayerScreenState extends State<LocalPlayerScreen> {
  late final Player _player = Player(configuration: PlayerConfiguration(title: widget.item.label));
  late final VideoController _video = VideoController(_player);
  late final Enhancer _enhance = Enhancer(_player, widget.settings);
  late final PlayerStats _stats = PlayerStats(_player);
  final _subs = <StreamSubscription>[];

  /// Stats on / off (i, ⚙ → Stats); remembered, as in the streaming player.
  void _setStats(bool on) {
    widget.settings?.playerStats = on;
    on ? _stats.start() : _stats.stop();
    if (mounted) setState(() {});
  }

  // ---- ⏭ skip intro / next episode (the series' next episode saved on this device)
  late final OfflineItem? _next = OfflineStore.instance.nextEpisode(it);
  String get _nextLabel {
    final n = _next;
    return n == null ? '' : 'S${n.season}E${n.episode}${n.episodeTitle.isNotEmpty ? ' · ${n.episodeTitle}' : ''}';
  }
  String _skip = ''; // '' | 'intro' | 'next'
  bool _autoSkipped = false;
  bool _upNextShown = false;

  void _skipTick() {
    final t = _position;
    var what = '';
    if (!_locked && _duration > 0) {
      if (it.introEnd > it.introStart && t >= it.introStart && t < it.introEnd - 2) {
        what = 'intro';
      } else if (_next != null && it.creditsStart > 0 && t >= it.creditsStart && t < _duration - 1) {
        what = 'next';
      }
    }
    if (what == 'intro' && !_autoSkipped && (widget.settings?.autoSkipIntro ?? false)) {
      _autoSkipped = true;
      final back = t;
      _seekTo(it.introEnd);
      ScaffoldMessenger.of(context).showSnackBar(SnackBar(
        duration: const Duration(seconds: 6),
        content: const Text('⏭ Skipped the intro'),
        action: SnackBarAction(label: 'Watch it', onPressed: () => _seekTo(back)),
      ));
      what = '';
    }
    _skip = what;
  }

  void _playNext() {
    final n = _next;
    if (n == null || !mounted) return;
    // as the streaming player does: close this one, open the next
    final nav = Navigator.of(context);
    nav.pop();
    nav.push(MaterialPageRoute(builder: (_) => LocalPlayerScreen(item: n, api: widget.api, settings: widget.settings)));
  }

  void _skipPressed() {
    if (_skip == 'intro') {
      _seekTo(it.introEnd);
    } else if (_skip == 'next') {
      _playNext();
    }
  }
  OfflineItem get it => widget.item;

  final bool _desktop = Platform.isWindows || Platform.isLinux || Platform.isMacOS;
  bool _controls = true;
  Timer? _hideTimer, _saveTimer, _flashTimer, _lockTimer;
  bool _locked = false, _lockHint = false;
  double? _drag; // slider value while dragging
  String? _flash; // "−10s" / "+10s"
  bool _flashLeft = false;
  double _tapX = 0;
  BoxFit _fit = BoxFit.contain;
  bool get _fullscreen => AppFullscreen.instance.value;
  final bool _wasFullscreen = AppFullscreen.instance.value; // leave it as it was on close
  void _fsChanged() {
    if (mounted) setState(() {});
  }

  double _subDelay = 0;
  late double _gain = boostOf(widget.settings?.boostFor(_boostKey)); // volume boost (boost.dart)
  String get _boostKey => it.isServer ? it.serverPath : it.file;
  final _focus = FocusNode();

  // Subtitles read straight out of the file and drawn here, as VLC does: PGS and VobSub
  // pictures (PgsOverlay) and styled ASS/SSA (AssOverlay). Plain text stays with mpv.
  List<MkvTrack>? _mkvSubs; // the file's subtitle tracks, in mpv's order
  PgsTrack? _pgs;
  AssTrack? _ass;
  String? _drawnId; // the mpv subtitle track id we draw ourselves

  // subtitles kept beside the file (OfflineItem.extraSubs: a .srt from the server, a translation),
  // loaded into mpv as data when picked; their title starts with this mark so they stay apart
  static const _xMark = '\u200b';
  bool _fileTrack(SubtitleTrack y) => y.id != 'auto' && y.id != 'no' && !(y.title ?? '').startsWith(_xMark);
  int? _extraOn; // the kept subtitle shown now

  Future<void> _selectExtra(int i) async {
    final x = it.extraSubs[i];
    String vtt;
    try {
      vtt = await File(x['file'] ?? '').readAsString();
    } catch (e) {
      _toast("Couldn't read those subtitles: $e");
      return;
    }
    await _selectSub(null);
    _drawnId = null;
    _extraOn = i;
    await _player.setSubtitleTrack(SubtitleTrack.data(vtt, title: '$_xMark${x['title'] ?? ''}', language: x['lang']));
    await _mpv('sub-visibility', 'no'); // drawn by TextSubs
    if (mounted) setState(() {});
  }

  MkvTrack? _mkvFor(SubtitleTrack x) {
    final subs = _mkvSubs;
    if (subs == null) return null;
    final list = _player.state.tracks.subtitle.where(_fileTrack).toList();
    final i = list.indexWhere((y) => y.id == x.id);
    return i >= 0 && list.length == subs.length ? subs[i] : null;
  }

  static bool _picCodec(String c) => c == 'S_HDMV/PGS' || c == 'S_VOBSUB';
  static bool _assCodec(String c) => c == 'S_TEXT/ASS' || c == 'S_TEXT/SSA' || c == 'S_ASS' || c == 'S_SSA';

  /// mpv picked a subtitle track (the file's default, say) that we draw ourselves: take it over.
  void _adoptMpvSub() {
    final cur = _player.state.track.subtitle;
    if (cur.id == 'no' || cur.id == 'auto' || _drawnId != null || !_fileTrack(cur)) return;
    final t = _mkvFor(cur);
    if (t != null && (_picCodec(t.codec) || _assCodec(t.codec))) _selectSub(cur);
  }

  Future<void> _selectSub(SubtitleTrack? x) async {
    _extraOn = null;
    _pgs?.dispose();
    _ass?.dispose();
    _pgs = null;
    _ass = null;
    _drawnId = null;
    final t = x == null ? null : _mkvFor(x);
    if (t != null && _picCodec(t.codec)) _pgs = PgsTrack.file(it.file, t);
    if (t != null && _assCodec(t.codec)) _ass = AssTrack.file(it.file, t);
    if (x == null || _pgs != null || _ass != null) {
      _drawnId = x == null ? null : x.id;
      await _player.setSubtitleTrack(SubtitleTrack.no());
      await _mpv('sub-visibility', 'no');
    } else {
      await _player.setSubtitleTrack(x);
      // plain text: Flutter draws it (any font, Thai included); other picture formats: mpv
      await _mpv('sub-visibility', _isImageSub(x) ? 'yes' : 'no');
    }
    if (mounted) setState(() {});
  }

  double get _duration => _player.state.duration.inMilliseconds / 1000;
  double get _position => _player.state.position.inMilliseconds / 1000;
  double get _subScale => widget.settings?.subScale ?? 1.0;
  Size? get _videoSize => _player.state.width != null && _player.state.height != null
      ? Size(_player.state.width!.toDouble(), _player.state.height!.toDouble())
      : null;

  // ------------------------------------------------------------------ lifecycle

  @override
  void initState() {
    super.initState();
    AppFullscreen.instance.addListener(_fsChanged);
    if (!_desktop) {
      FocusManager.instance.primaryFocus?.unfocus();
      SystemChannels.textInput.invokeMethod('TextInput.hide');
      SystemChrome.setEnabledSystemUIMode(SystemUiMode.immersiveSticky);
      SystemChrome.setPreferredOrientations([DeviceOrientation.landscapeLeft, DeviceOrientation.landscapeRight]);
    }
    AppTray.instance.hidden.addListener(_trayHidden);
    _subs.addAll([
      rememberVolume(_player, widget.settings, music: false),
      _player.stream.position.listen((_) {
        if (!mounted) return;
        _skipTick();
        if (_drag == null) setState(() {});
      }),
      _player.stream.completed.listen((done) {
        if (!done || !mounted || _next == null || _upNextShown) return;
        _upNextShown = true;
        ScaffoldMessenger.of(context).showSnackBar(SnackBar(
          duration: const Duration(seconds: 20),
          content: Text('Up next: $_nextLabel'),
          action: SnackBarAction(label: 'Play next', onPressed: _playNext),
        ));
      }),
      _player.stream.duration.listen((_) {
        if (mounted) setState(() {});
      }),
      _player.stream.playing.listen((playing) {
        if (!mounted) return;
        if (NowWatching.activity != null) {
          NowWatching.activity!['playing'] = playing;
          NowWatching.activity!['pos'] = _position.round();
          NowWatching.onChange?.call();
        }
        setState(() {});
        if (playing) {
          _scheduleHide();
        } else {
          _showControls(autoHide: false);
          _savePos();
        }
      }),
      _player.stream.buffering.listen((_) {
        if (mounted) setState(() {});
      }),
      _player.stream.error.listen((e) {
        if (mounted && e.isNotEmpty && !isBoostProbeError(e)) _toast('Playback error: $e');
      }),
      _player.stream.track.listen((_) => _adoptMpvSub()),
      _player.stream.tracks.listen((_) => _adoptMpvSub()),
    ]);
    mkvTracks(it.file).then((t) {
      _mkvSubs = t.where((x) => x.isSubtitle).toList();
      _adoptMpvSub();
    }).catchError((Object e) {
      debugPrint('not read as Matroska (${it.file}): $e'); // MP4 and others: mpv does it all
    });
    _start();
    // subtitles made since it was saved (a translation): fetched again while the server's there
    final api = OfflineStore.instance.api;
    if (it.isServer && !it.isMusic && api != null && api.settings.server == it.server) {
      OfflineStore.instance.keepSubs(api, it).then((_) {
        if (mounted) setState(() {});
      });
    }
    if (widget.settings?.playerStats ?? false) _stats.start();
    _saveTimer = Timer.periodic(const Duration(seconds: 10), (_) => _savePos());
  }

  Future<void> _mpv(String k, String v) async {
    final p = _player.platform;
    if (p is NativePlayer) {
      try {
        await p.setProperty(k, v);
      } catch (_) {}
    }
  }

  Future<void> _start() async {
    if (!File(it.file).existsSync()) {
      if (mounted) {
        _toast('The file is no longer on this device');
        Navigator.pop(context);
      }
      return;
    }
    if (Platform.isAndroid) {
      await _mpv('ao', 'audiotrack,opensles');
      await _mpv('audio-buffer', '0.5');
    }
    if (widget.settings?.stereoDownmix ?? true) await _mpv('audio-channels', 'stereo');
    await _enhance.attach();
    _savedPos = it.pos;
    final start = widget.startOver ? 0.0 : it.pos;
    await clearBoost(_player);
    await _player.open(Media(it.file, start: start > 5 ? Duration(milliseconds: (start * 1000).round()) : null));
    unawaited(_applyBoost());
    if (start > 5 && mounted) {
      ScaffoldMessenger.of(context).showSnackBar(SnackBar(
        content: Text('Resumed at ${fmtTime(start)}'),
        action: SnackBarAction(label: 'Start over', onPressed: () async {
          await _player.seek(Duration.zero);
          _savePos(at: 0);
        }),
      ));
    } else if (widget.startOver) {
      _savePos(at: 0);
    }
    NowWatching.set({
      'kind': 'video',
      if (it.isServer) 'path': it.serverPath,
      'title': it.kind == 'episode' ? it.show : (it.title.isNotEmpty ? it.title : it.name),
      'sub': [if (it.kind == 'episode') 'S${it.season}E${it.episode}', 'offline'].join(' · '),
      'playing': true,
    });
  }

  /// The position saved for this file: Start over must clear it.
  double _savedPos = 0;

  void _savePos({double? at}) {
    final pos = at ?? _position, dur = _duration;
    if (pos < 10) {
      // Start over ([at] 0): forget the old spot (here and on the server), or it resumes there again
      if (at == null || _savedPos < 10) return;
      _savedPos = 0;
      OfflineStore.instance.setPos(it, 0, dur);
      final from = it.isServer ? (widget.settings ?? widget.api?.settings)?.serverAt(it.server) : null;
      if (from != null && from.loggedIn) {
        final api = widget.api != null && widget.api!.settings.server == from.server ? widget.api! : Api(from);
        api.saveProgress(it.serverPath, pos: 0, duration: dur).catchError((_) {});
      }
      return;
    }
    if (dur <= 0) return;
    _savedPos = pos;
    OfflineStore.instance.setPos(it, pos, dur);
    // keep the server's "continue watching" in step for downloaded files
    // (the server it came from, whichever one is showing now)
    final from = it.isServer ? (widget.settings ?? widget.api?.settings)?.serverAt(it.server) : null;
    final api = from == null || !from.loggedIn
        ? null
        : (widget.api != null && widget.api!.settings.server == from.server ? widget.api! : Api(from));
    if (api != null) {
      api.saveProgress(it.serverPath, pos: pos > dur - 120 ? 0 : pos, duration: dur, done: pos > dur - 120).catchError((_) {});
    }
  }

  /// Closed to the tray: a film doesn't play on where nobody sees it.
  void _trayHidden() {
    if (AppTray.instance.hidden.value) _player.pause();
  }

  @override
  void dispose() {
    _pgs?.dispose();
    _ass?.dispose();
    AppTray.instance.hidden.removeListener(_trayHidden);
    AppFullscreen.instance.removeListener(_fsChanged);
    _hideTimer?.cancel();
    _saveTimer?.cancel();
    _flashTimer?.cancel();
    _lockTimer?.cancel();
    _savePos();
    for (final s in _subs) {
      s.cancel();
    }
    if (NowWatching.activity?['title'] != null) NowWatching.set(null);
    _enhance.dispose();
    _stats.dispose();
    _player.dispose();
    _focus.dispose();
    if (_fullscreen && !_wasFullscreen) AppFullscreen.instance.set(false);
    if (!_desktop) {
      SystemChrome.setEnabledSystemUIMode(SystemUiMode.edgeToEdge);
      SystemChrome.setPreferredOrientations([]);
    }
    super.dispose();
  }

  // ------------------------------------------------------------------ playback

  void _togglePlay() {
    _player.playOrPause();
    _showControls();
  }

  void _seekTo(double t) {
    final d = _duration;
    final v = t.clamp(0.0, d > 0 ? d : t).toDouble();
    _player.seek(Duration(milliseconds: (v * 1000).round()));
  }

  void _seekBy(double d) => _seekTo(_position + d);

  Future<void> _toggleFullscreen() async {
    if (!_desktop) return;
    await AppFullscreen.instance.toggle();
  }

  Future<void> _applyBoost() async {
    final g = _gain;
    final ok = await applyBoost(_player, g);
    if (!ok && g > 1 && g == _gain && mounted) _toast("Volume boost isn't available on this device");
  }

  void _setBoost(double g) {
    if (g == _gain) return;
    _gain = g;
    widget.settings?.setBoost(_boostKey, g);
    unawaited(_applyBoost());
    if (mounted) setState(() {});
  }

  Future<void> _setSubDelay(double d) async {
    _subDelay = double.parse(d.toStringAsFixed(1));
    await _mpv('sub-delay', _subDelay.toString());
    if (mounted) setState(() {});
  }

  KeyEventResult _onKey(FocusNode _, KeyEvent e) {
    if (e is! KeyDownEvent && e is! KeyRepeatEvent) return KeyEventResult.ignored;
    void vol(double d) {
      final v = (_player.state.volume + d).clamp(0.0, 100.0).toDouble();
      _player.setVolume(v);
      _toast('Volume ${v.round()}%');
    }

    final handlers = <LogicalKeyboardKey, VoidCallback>{
      LogicalKeyboardKey.space: _togglePlay,
      LogicalKeyboardKey.keyK: _togglePlay,
      LogicalKeyboardKey.mediaPlayPause: _togglePlay,
      LogicalKeyboardKey.arrowLeft: () => _seekBy(-10),
      LogicalKeyboardKey.arrowRight: () => _seekBy(10),
      LogicalKeyboardKey.keyJ: () => _seekBy(-30),
      LogicalKeyboardKey.keyL: () => _seekBy(30),
      LogicalKeyboardKey.arrowUp: () => vol(5),
      LogicalKeyboardKey.arrowDown: () => vol(-5),
      LogicalKeyboardKey.keyM: () => vol(_player.state.volume > 0 ? -100 : 100),
      LogicalKeyboardKey.keyB: () {
        _setBoost(boostNext(_gain));
        _toast(_gain > 1 ? 'Volume boost ${boostLabel(_gain)}' : 'Volume boost off');
      },
      LogicalKeyboardKey.keyF: _toggleFullscreen,
      LogicalKeyboardKey.keyI: () => _setStats(!_stats.on),
      LogicalKeyboardKey.keyN: _playNext,
      LogicalKeyboardKey.keyZ: () => _setSubDelay(_subDelay - .1).then((_) => _toast('Subtitle delay ${_subDelay.toStringAsFixed(1)}s')),
      LogicalKeyboardKey.keyX: () => _setSubDelay(_subDelay + .1).then((_) => _toast('Subtitle delay ${_subDelay.toStringAsFixed(1)}s')),
      LogicalKeyboardKey.escape: () => _fullscreen ? _toggleFullscreen() : Navigator.maybePop(context),
    };
    final h = handlers[e.logicalKey];
    if (h == null) return KeyEventResult.ignored;
    h();
    _showControls();
    return KeyEventResult.handled;
  }

  // ------------------------------------------------------------------ controls visibility

  void _showControls({bool autoHide = true}) {
    if (_locked) return;
    if (!_controls) setState(() => _controls = true);
    if (autoHide) {
      _scheduleHide();
    } else {
      _hideTimer?.cancel();
    }
  }

  void _scheduleHide() {
    _hideTimer?.cancel();
    _hideTimer = Timer(const Duration(seconds: 3), () {
      if (mounted && _player.state.playing && _drag == null) setState(() => _controls = false);
    });
  }

  void _lock() {
    _hideTimer?.cancel();
    setState(() {
      _locked = true;
      _controls = false;
    });
    _toast('Screen locked — tap the screen, then 🔒 to unlock');
  }

  void _unlock() {
    _lockTimer?.cancel();
    setState(() {
      _locked = false;
      _lockHint = false;
    });
    _showControls();
  }

  void _pokeLock() {
    _lockTimer?.cancel();
    setState(() => _lockHint = true);
    _lockTimer = Timer(const Duration(seconds: 3), () {
      if (mounted) setState(() => _lockHint = false);
    });
  }

  void _toast(String msg) {
    if (!mounted) return;
    ScaffoldMessenger.of(context)
      ..hideCurrentSnackBar()
      ..showSnackBar(SnackBar(content: Text(msg), duration: const Duration(seconds: 2)));
  }

  void _onDoubleTap(double width) {
    final third = width / 3;
    if (_tapX < third) {
      _seekBy(-10);
      _showFlash('−10s', true);
    } else if (_tapX > width - third) {
      _seekBy(10);
      _showFlash('+10s', false);
    } else if (_desktop) {
      _toggleFullscreen();
    } else {
      _togglePlay();
    }
  }

  void _showFlash(String text, bool left) {
    _flashTimer?.cancel();
    setState(() {
      _flash = text;
      _flashLeft = left;
    });
    _flashTimer = Timer(const Duration(milliseconds: 700), () {
      if (mounted) setState(() => _flash = null);
    });
  }

  // ------------------------------------------------------------------ sheets

  Future<void> _sheet(Widget Function(StateSetter setSheet) builder) => showModalBottomSheet<void>(
        context: context,
        isScrollControlled: true,
        showDragHandle: true,
        constraints: BoxConstraints(maxWidth: 560, maxHeight: MediaQuery.of(context).size.height * .9),
        builder: (_) => StatefulBuilder(builder: (ctx, setSheet) => SafeArea(child: builder(setSheet))),
      ).whenComplete(() => _focus.requestFocus());

  String _trackName(String? title, String? lang, String id) {
    final s = [title ?? '', lang ?? ''].where((e) => e.isNotEmpty).join(' · ');
    return s.isEmpty ? 'Track $id' : s;
  }

  void _audioSheet() {
    final t = _player.state.tracks.audio.where((x) => x.id != 'auto' && x.id != 'no').toList();
    final cur = _player.state.track.audio.id;
    _sheet((_) => ListView(shrinkWrap: true, children: [
          const _SheetTitle('Audio'),
          if (t.isEmpty) const ListTile(title: Text('No audio tracks')),
          for (final x in t)
            ListTile(
              leading: Icon(x.id == cur ? Icons.radio_button_checked : Icons.radio_button_off),
              title: Text(_trackName(x.title, x.language, x.id)),
              subtitle: Text([x.codec ?? '', if ((x.channelscount ?? 0) > 0) '${x.channelscount} ch'].where((e) => e.isNotEmpty).join(' · ')),
              onTap: () {
                Navigator.pop(context);
                _player.setAudioTrack(x);
              },
            ),
        ]));
  }

  void _subSheet() {
    final t = _player.state.tracks.subtitle.where(_fileTrack).toList();
    final cur = _extraOn != null ? '' : _drawnId ?? _player.state.track.subtitle.id;
    _sheet((_) => ListView(shrinkWrap: true, children: [
          const _SheetTitle('Subtitles'),
          ListTile(
            leading: Icon(cur == 'no' ? Icons.radio_button_checked : Icons.radio_button_off),
            title: const Text('Off'),
            onTap: () {
              Navigator.pop(context);
              _selectSub(null);
            },
          ),
          for (final x in t)
            ListTile(
              leading: Icon(x.id == cur ? Icons.radio_button_checked : Icons.radio_button_off),
              title: Text(_trackName(x.title, x.language, x.id)),
              subtitle: (x.codec ?? '').isEmpty ? null : Text(x.codec!),
              onTap: () async {
                Navigator.pop(context);
                await _selectSub(x);
              },
            ),
          for (var i = 0; i < it.extraSubs.length; i++)
            ListTile(
              leading: Icon(_extraOn == i ? Icons.radio_button_checked : Icons.radio_button_off),
              title: Text(_trackName(it.extraSubs[i]['title'], it.extraSubs[i]['lang'], '')),
              subtitle: Text(switch (it.extraSubs[i]['kind']) { 'translated' => 'translated', 'ocr' => 'read from picture subtitles', _ => '.srt file' }),
              onTap: () {
                Navigator.pop(context);
                _selectExtra(i);
              },
            ),
        ]));
  }

  void _tuneSheet() {
    _sheet((setSheet) => ListView(shrinkWrap: true, padding: const EdgeInsets.only(bottom: 12), children: [
          const _SheetTitle('Subtitle delay'),
          Row(mainAxisAlignment: MainAxisAlignment.center, children: [
            IconButton.filledTonal(
                onPressed: () async {
                  await _setSubDelay(_subDelay - .1);
                  setSheet(() {});
                },
                icon: const Icon(Icons.remove)),
            SizedBox(
              width: 90,
              child: Text('${_subDelay > 0 ? '+' : ''}${_subDelay.toStringAsFixed(1)}s', textAlign: TextAlign.center, style: const TextStyle(fontSize: 18)),
            ),
            IconButton.filledTonal(
                onPressed: () async {
                  await _setSubDelay(_subDelay + .1);
                  setSheet(() {});
                },
                icon: const Icon(Icons.add)),
            const SizedBox(width: 8),
            TextButton(
                onPressed: () async {
                  await _setSubDelay(0);
                  setSheet(() {});
                },
                child: const Text('Reset')),
          ]),
          if (widget.settings != null) ...[
            const _SheetTitle('Subtitle size'),
            Slider(
              value: _subScale,
              min: .6,
              max: 2,
              divisions: 14,
              label: '${(_subScale * 100).round()}%',
              onChanged: (v) {
                widget.settings!.subScale = v;
                setSheet(() {});
                setState(() {});
              },
            ),
            const _SheetTitle('Subtitle position'),
            Slider(
              value: widget.settings!.subRaise.clamp(-10, 60).toDouble(),
              min: -10,
              max: 60,
              divisions: 35,
              label: '${widget.settings!.subRaise > 0 ? '+' : ''}${widget.settings!.subRaise.round()}%',
              onChanged: (v) {
                widget.settings!.subRaise = v;
                setSheet(() {});
                setState(() {});
              },
            ),
          ],
          const _SheetTitle('Volume'),
          Slider(
            value: _player.state.volume.clamp(0, 100).toDouble(),
            max: 100,
            divisions: 20,
            label: '${_player.state.volume.round()}%',
            onChanged: (v) {
              _player.setVolume(v);
              setSheet(() {});
            },
          ),
          const _SheetTitle('Volume boost'),
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 16),
            child: Wrap(spacing: 8, runSpacing: 8, children: [
              for (final g in boostSteps)
                ChoiceChip(
                  label: Text(boostLabel(g)),
                  selected: _gain == g,
                  onSelected: (_) {
                    _setBoost(g);
                    setSheet(() {});
                  },
                ),
            ]),
          ),
          const _SheetTitle('Video'),
          SwitchListTile(
            title: const Text('Fill screen (crop)'),
            value: _fit == BoxFit.cover,
            onChanged: (v) {
              setState(() => _fit = v ? BoxFit.cover : BoxFit.contain);
              setSheet(() {});
            },
          ),
          if (widget.settings != null) ...[
            const _SheetTitle('Enhance (experimental)'),
            ...enhanceTiles(context, _enhance, setSheet),
          ],
          SwitchListTile(
            secondary: const Icon(Icons.query_stats),
            title: const Text('Stats'),
            subtitle: const Text('The picture and its decoder, dropped frames, what is loaded ahead (i). Off: nothing is measured.'),
            value: _stats.on,
            onChanged: (v) {
              _setStats(v);
              setSheet(() {});
            },
          ),
        ]));
  }

  // ------------------------------------------------------------------ build

  @override
  Widget build(BuildContext context) {
    return PopScope(
      canPop: !_locked,
      onPopInvokedWithResult: (didPop, _) {
        if (!didPop && _locked) _pokeLock();
      },
      child: Scaffold(
        backgroundColor: Colors.black,
        resizeToAvoidBottomInset: false,
        body: Focus(
          focusNode: _focus,
          autofocus: true,
          onKeyEvent: _onKey,
          child: MouseRegion(
            cursor: _controls || !_player.state.playing ? SystemMouseCursors.basic : SystemMouseCursors.none,
            onHover: (_) => _showControls(),
            child: MediaQuery.removeViewInsets(
              context: context,
              removeBottom: true,
              child: LayoutBuilder(builder: (context, box) => _stack(box)),
            ),
          ),
        ),
      ),
    );
  }

  Widget _stack(BoxConstraints box) {
    final title = it.kind == 'episode' ? it.label : (it.title.isNotEmpty ? it.title : it.name);
    final dur = _duration;
    final double pos = (_drag ?? _position).clamp(0.0, dur > 0 ? dur : 0.0).toDouble();
    final playing = _player.state.playing;
    final buffering = _player.state.buffering;
    final subOff = _drawnId == null && _player.state.track.subtitle.id == 'no';

    return Stack(fit: StackFit.expand, children: [
      Video(
        controller: _video,
        controls: NoVideoControls,
        fit: _fit,
        subtitleViewConfiguration: const SubtitleViewConfiguration(visible: false), // drawn by TextSubs below
      ),
      Positioned.fill(
        child: TextSubs(
          player: _player,
          bottom: 28 + (widget.settings?.subRaise ?? 0) / 100 * box.maxHeight,
          style: TextStyle(
            fontSize: 22 * _subScale,
            height: 1.3,
            color: Colors.white,
            fontWeight: FontWeight.w500,
            backgroundColor: const Color(0x66000000),
            shadows: const [Shadow(blurRadius: 3, color: Colors.black), Shadow(blurRadius: 6, color: Colors.black)],
          ),
        ),
      ),
      if (_pgs != null)
        Positioned.fill(
          child: PgsOverlay(
            track: _pgs!,
            seconds: _position - _subDelay,
            videoSize: _videoSize,
            fit: _fit,
            scale: _subScale,
            raise: widget.settings?.subRaise ?? 0,
          ),
        ),
      if (_ass != null)
        Positioned.fill(
          child: AssOverlay(
            track: _ass!,
            seconds: _position - _subDelay,
            videoSize: _videoSize,
            fit: _fit,
            scale: _subScale,
            raise: widget.settings?.subRaise ?? 0,
          ),
        ),
      GestureDetector(
        behavior: HitTestBehavior.opaque,
        onTap: () => _locked ? _pokeLock() : (_controls ? setState(() => _controls = false) : _showControls()),
        onDoubleTapDown: _locked ? null : (d) => _tapX = d.localPosition.dx,
        onDoubleTap: _locked ? null : () => _onDoubleTap(box.maxWidth),
        onLongPress: _locked ? _pokeLock : null,
      ),
      if (buffering) const Center(child: CircularProgressIndicator(color: Colors.white)),
      if (_stats.on)
        Positioned(
          left: 12,
          top: 64, // under the top bar
          right: 12,
          child: SafeArea(
            bottom: false,
            child: Align(
              alignment: Alignment.topLeft,
              child: PlayerStatsBox(
                stats: _stats,
                mode: 'local · ${it.isServer ? 'downloaded' : 'my folder'}, decoded on this device',
                source: '${(it.size / 1048576).toStringAsFixed(0)} MB${it.size > 0 && _duration > 0 ? ' · ${(it.size * 8 / _duration / 1e6).toStringAsFixed(1)} Mbps average' : ''}',
                onClose: () => _setStats(false),
              ),
            ),
          ),
        ),
      if (_flash != null)
        Align(
          alignment: _flashLeft ? const Alignment(-.6, 0) : const Alignment(.6, 0),
          child: Container(
            padding: const EdgeInsets.symmetric(horizontal: 18, vertical: 10),
            decoration: BoxDecoration(color: Colors.black54, borderRadius: BorderRadius.circular(24)),
            child: Text(_flash!, style: const TextStyle(fontSize: 18, color: Colors.white)),
          ),
        ),
      IgnorePointer(
        ignoring: !_controls || _locked,
        child: AnimatedOpacity(
          opacity: _controls && !_locked ? 1 : 0,
          duration: const Duration(milliseconds: 200),
          child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
            // top bar
            Container(
              decoration: const BoxDecoration(
                gradient: LinearGradient(begin: Alignment.topCenter, end: Alignment.bottomCenter, colors: [Colors.black87, Colors.transparent]),
              ),
              padding: const EdgeInsets.fromLTRB(8, 8, 8, 24),
              child: SafeArea(
                bottom: false,
                child: Row(children: [
                  IconButton(icon: const Icon(Icons.arrow_back, color: Colors.white), onPressed: () => Navigator.pop(context)),
                  Expanded(
                    child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.start, children: [
                      Text(title, maxLines: 1, overflow: TextOverflow.ellipsis, style: const TextStyle(color: Colors.white, fontSize: 15)),
                      const SizedBox(height: 3),
                      SourceBadge(local: true, text: it.isServer ? 'LOCAL · downloaded' : 'LOCAL · my folder'),
                    ]),
                  ),
                  if (!_desktop) IconButton(tooltip: 'Lock screen', icon: const Icon(Icons.lock_open, color: Colors.white), onPressed: _lock),
                  IconButton(tooltip: 'Audio', icon: const Icon(Icons.audiotrack, color: Colors.white), onPressed: _audioSheet),
                  IconButton(
                      tooltip: 'Subtitles',
                      icon: Icon(subOff ? Icons.closed_caption_disabled_outlined : Icons.closed_caption, color: Colors.white),
                      onPressed: _subSheet),
                  IconButton(tooltip: 'Settings', icon: const Icon(Icons.tune, color: Colors.white), onPressed: _tuneSheet),
                  if (_desktop)
                    IconButton(
                        tooltip: 'Fullscreen (F)',
                        icon: Icon(_fullscreen ? Icons.fullscreen_exit : Icons.fullscreen, color: Colors.white),
                        onPressed: _toggleFullscreen),
                ]),
              ),
            ),
            // center buttons
            Expanded(
              child: Center(
                child: Row(mainAxisSize: MainAxisSize.min, children: [
                  IconButton(
                    iconSize: 40,
                    icon: const Icon(Icons.replay_10, color: Colors.white),
                    onPressed: () {
                      _seekBy(-10);
                      _showControls();
                    },
                  ),
                  const SizedBox(width: 28),
                  if (!buffering)
                    IconButton(
                      iconSize: 64,
                      icon: Icon(playing ? Icons.pause_circle_filled : Icons.play_circle_filled, color: Colors.white),
                      onPressed: _togglePlay,
                    )
                  else
                    const SizedBox(width: 80),
                  const SizedBox(width: 28),
                  IconButton(
                    iconSize: 40,
                    icon: const Icon(Icons.forward_10, color: Colors.white),
                    onPressed: () {
                      _seekBy(10);
                      _showControls();
                    },
                  ),
                  if (_next != null) ...[
                    const SizedBox(width: 28),
                    IconButton(iconSize: 40, tooltip: 'Next episode: $_nextLabel (N)', icon: const Icon(Icons.skip_next, color: Colors.white), onPressed: _playNext),
                  ],
                ]),
              ),
            ),
            // bottom bar: time · seek bar · length, side by side (never on top of each other)
            Container(
              decoration: const BoxDecoration(
                gradient: LinearGradient(begin: Alignment.bottomCenter, end: Alignment.topCenter, colors: [Colors.black87, Colors.transparent]),
              ),
              padding: const EdgeInsets.fromLTRB(16, 24, 16, 8),
              child: SafeArea(
                top: false,
                child: Row(children: [
                  Text(fmtTime(pos), style: const TextStyle(color: Colors.white, fontFeatures: [FontFeature.tabularFigures()])),
                  Expanded(
                    child: Slider(
                      value: pos,
                      max: dur > 0 ? dur : 1,
                      onChangeStart: (v) {
                        _hideTimer?.cancel();
                        setState(() => _drag = v);
                      },
                      onChanged: (v) => setState(() => _drag = v),
                      onChangeEnd: (v) {
                        setState(() => _drag = null);
                        _seekTo(v);
                        _scheduleHide();
                      },
                    ),
                  ),
                  Text(fmtTime(dur), style: const TextStyle(color: Colors.white70)),
                  if (_desktop) ...[const SizedBox(width: 8), VolumeControl(player: _player, color: Colors.white)],
                ]),
              ),
            ),
          ]),
        ),
      ),
      if (_skip.isNotEmpty)
        Positioned(
          right: 24,
          bottom: 96,
          child: SafeArea(
            child: OutlinedButton.icon(
              style: OutlinedButton.styleFrom(
                foregroundColor: Colors.white,
                backgroundColor: const Color(0xC8141A22),
                side: const BorderSide(color: Colors.white70),
                padding: const EdgeInsets.symmetric(horizontal: 18, vertical: 14),
                textStyle: const TextStyle(fontSize: 15, fontWeight: FontWeight.w600),
              ),
              icon: const Icon(Icons.skip_next),
              label: Text(_skip == 'intro' ? 'Skip intro' : 'Next: ${_nextLabel.split(' · ').first}'),
              onPressed: _skipPressed,
            ),
          ),
        ),
      if (_locked)
        Align(
          alignment: const Alignment(-.85, 0),
          child: IgnorePointer(
            ignoring: !_lockHint,
            child: AnimatedOpacity(
              opacity: _lockHint ? 1 : 0,
              duration: const Duration(milliseconds: 200),
              child: Material(
                color: Colors.black54,
                shape: const CircleBorder(),
                child: IconButton(
                  iconSize: 36,
                  padding: const EdgeInsets.all(14),
                  tooltip: 'Unlock',
                  icon: const Icon(Icons.lock, color: Colors.white),
                  onPressed: _unlock,
                ),
              ),
            ),
          ),
        ),
    ]);
  }
}

class _SheetTitle extends StatelessWidget {
  const _SheetTitle(this.text);
  final String text;
  @override
  Widget build(BuildContext context) => Padding(
        padding: const EdgeInsets.fromLTRB(20, 4, 20, 8),
        child: Text(text, style: Theme.of(context).textTheme.titleMedium),
      );
}
