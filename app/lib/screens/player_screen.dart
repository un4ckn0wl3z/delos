import 'dart:async';
import 'dart:io';
import 'dart:math' as math;

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:media_kit/media_kit.dart';
import 'package:media_kit_video/media_kit_video.dart';

import '../api.dart';
import '../ass_view.dart';
import '../boost.dart';
import '../enhance.dart';
import '../fullscreen.dart';
import '../social.dart';
import '../models.dart';
import '../offline/save_button.dart';
import '../party.dart';
import '../pgs_view.dart';
import '../player_stats.dart';
import '../offline/store.dart';
import '../text_subs.dart';
import '../tray.dart';
import '../util.dart';
import '../volume.dart';
import '../widgets.dart';
import 'party_screen.dart';

/// Two playback modes:
///  * direct    — mpv plays the original MKV over HTTP Range. All codecs, all embedded
///                audio/subtitle tracks (ASS, PGS…), native seeking. Needs bandwidth.
///  * transcode — server sends H.264/AAC fMP4 starting at [_offset]. Seeking re-opens the
///                stream; text subs are fetched as WebVTT, image subs are burned in.
class PlayerScreen extends StatefulWidget {
  const PlayerScreen(
      {super.key,
      required this.api,
      required this.file,
      this.nextLabel,
      this.onPlayNext,
      this.introStart = 0,
      this.introEnd = 0,
      this.creditsStart = 0,
      this.onProgress,
      this.startOver = false,
      this.saveInfo,
      this.party,
      this.startAt,
      this.startPaused = false,
      this.partyUi});
  /// Watch party: follows / drives this player (see party.dart).
  final PartyController? party;
  /// Start here instead of the saved position (a party says where).
  final double? startAt;
  final bool startPaused;
  /// The party panel to show beside the video (built by the caller, which has the app context).
  final Widget Function(BuildContext context)? partyUi;
  /// Title / poster… for saving this video to the device (null: the user can't save).
  final Map<String, dynamic>? saveInfo;
  /// Ignore the saved position and play from the beginning.
  final bool startOver;
  final Api api;
  final MediaFile file;
  /// Next episode (TV): offered when this one ends.
  final String? nextLabel;
  final VoidCallback? onPlayNext;
  /// ⏭ skip intro: the intro and where the end credits start (0 = none; found by an admin)
  final double introStart, introEnd, creditsStart;
  /// Called with the saved position so lists can update without reloading.
  final void Function(double pos)? onProgress;

  @override
  State<PlayerScreen> createState() => _PlayerScreenState();
}

class _PlayerScreenState extends State<PlayerScreen> implements PartyVideo {
  final _scaffold = GlobalKey<ScaffoldState>();

  // ---- PartyVideo
  @override
  String get name => widget.file.name;
  @override
  bool get playing => _player.state.playing;
  @override
  double get position => _position;
  @override
  bool get ready => _info != null && _pendingSeek == null;
  @override
  Future<void> partySeek(double t) async => _seekRaw(t);
  @override
  Future<void> partyPlay(bool play) => play ? _player.play() : _player.pause();
  @override
  void close() {
    if (mounted) Navigator.of(context).pop();
  }
  @override
  double get duration => _duration;
  @override
  double get volume => _player.state.volume;
  @override
  void setVolume(double v) => _player.setVolume(v.clamp(0, 100).toDouble());
  @override
  Map<String, dynamic> remoteInfo() {
    final info = _info;
    return {
      'audios': info == null ? <String>[] : [for (final a in info.audio) a.label],
      'audioSel': _audio,
      'subs': info == null ? <String>[] : [for (final s in info.subs) s.label],
      'subSel': _sub ?? -1,
      'subDelay': double.parse(_subDelay.toStringAsFixed(1)),
      'next': widget.onPlayNext != null ? widget.nextLabel : null,
      'fs': _fullscreen,
    };
  }

  @override
  Future<void> remoteDo(String cmd, Map args) async {
    if (!mounted) return;
    final info = _info;
    switch (cmd) {
      case 'audio':
        final i = (args['index'] as num?)?.toInt() ?? -1;
        if (info != null && i >= 0 && i < info.audio.length) {
          await _setAudio(i);
          _toast('Audio: ${info.audio[i].label}');
        }
      case 'subs':
        final i = (args['index'] as num?)?.toInt() ?? -1;
        if (info == null) return;
        if (i < 0) {
          await _setSub(null);
          _toast('Subtitles off');
        } else if (i < info.subs.length) {
          await _setSub(i);
          _toast('Subtitles: ${info.subs[i].label}');
        }
      case 'subDelay':
        final by = (args['by'] as num?)?.toDouble();
        await _setSubDelay(by == null ? 0 : _subDelay + by);
        _toast('Subtitle delay ${_subDelay.toStringAsFixed(1)}s');
      case 'nextEp':
        final go = widget.onPlayNext;
        if (go == null) return;
        Navigator.of(context).pop();
        go();
      case 'fullscreen':
        await _toggleFullscreen();
    }
    if (mounted) setState(() {});
  }

  late final Player _player = Player(
    configuration: PlayerConfiguration(title: widget.file.name, bufferSize: 64 * 1024 * 1024),
  );
  late final VideoController _video = VideoController(_player);
  late final Enhancer _enhance = Enhancer(_player, widget.api.settings);
  late final PlayerStats _stats = PlayerStats(_player);

  /// Stats on / off (i, Quality → Stats); remembered.
  void _setStats(bool on) {
    api.settings.playerStats = on;
    on ? _stats.start() : _stats.stop();
    if (mounted) setState(() {});
  }

  String get _statsMode {
    if (!_transcode) return 'direct · the original file, decoded on this device';
    final why = _otherImage(_sub) ? 'burning in the picture subtitles' : 'chosen in Quality';
    return 'transcode ≤${_maxh}p · the server re-encodes to H.264 / AAC — $why';
  }

  String get _statsSource {
    final v = _info?.video;
    if (v == null) return '';
    final d = _info!.duration, size = widget.file.size;
    return '${v.width}×${v.height} ${v.codec}${v.profile.isNotEmpty ? ' ${v.profile}' : ''}${v.pixFmt.isNotEmpty ? ' ${v.pixFmt}' : ''}'
        '${size > 0 && d > 0 ? ' · ${(size * 8 / d / 1e6).toStringAsFixed(1)} Mbps average' : ''}';
  }
  final _subs = <StreamSubscription>[];

  Api get api => widget.api;
  @override
  String get path => widget.file.path;

  ProbeInfo? _info;
  String? _error;

  bool _transcode = false;
  int _maxh = 720;
  double _offset = 0; // transcode: movie time at stream t=0
  int _audio = 0;
  int? _sub;
  double _subDelay = 0;
  double _gain = 1; // volume boost for this film (boost.dart)
  bool _tracksApplied = false;
  final _vttCache = <int, String>{};

  bool _controls = true;
  Timer? _hideTimer, _saveTimer, _seekTimer, _flashTimer, _lockTimer;
  /// Touch lock: ignores every tap/gesture/back until unlocked.
  bool _locked = false, _lockHint = false;
  double? _drag; // slider value while dragging
  double? _hover; // desktop: time under the mouse on the seek bar
  Map? _tp; // seek-bar previews (sprite sheets), when the server has them
  double? _tpPending; // 0..1 while the server is still making them
  Timer? _tpTimer;
  double? _pendingSeek; // transcode: target while waiting to re-open
  String? _flash; // "−10s" / "+10s" indicator
  bool _flashLeft = false;
  double _tapX = 0;
  BoxFit _fit = BoxFit.contain;
  final bool _desktop = Platform.isWindows || Platform.isLinux || Platform.isMacOS;
  bool get _fullscreen => AppFullscreen.instance.value;
  final bool _wasFullscreen = AppFullscreen.instance.value; // leave it as it was on close
  void _fsChanged() {
    if (mounted) setState(() {});
  }

  final _focus = FocusNode();

  double get _duration {
    final d = _info?.duration ?? 0;
    return d > 0 ? d : _player.state.duration.inMilliseconds / 1000;
  }

  double get _position => _pendingSeek ?? (_offset + _player.state.position.inMilliseconds / 1000);

  /// PGS and VobSub picture subtitles are drawn by the app (pgs_view.dart), in Direct and Transcode alike.
  PgsTrack? _pgs;

  String? _picKind(int? i) => i != null && _info != null ? picKind(_info!.subs[i]) : null;

  /// Other picture subtitles (DVB…): drawn by mpv in Direct, burned in when transcoding.
  bool _otherImage(int? i) => i != null && _info != null && !_info!.subs[i].text && _picKind(i) == null;

  /// ASS/SSA, drawn with their styles by AssOverlay (ass_view.dart).
  AssTrack? _ass;

  bool _isAss(int? i) => i != null && _info != null && isAss(_info!.subs[i]);

  /// Subtitles the app draws itself (mpv gets no subtitle track for them).
  bool _selfDrawn(int? i) => _picKind(i) != null || _isAss(i);

  void _syncPgs() {
    final kind = _picKind(_sub);
    final want = kind == null ? null : _sub;
    if (_pgs?.sub != want) {
      _pgs?.dispose();
      _pgs = want == null ? null : PgsTrack.server(api, path, want, kind!);
    }
    final ass = _isAss(_sub) ? _sub : null;
    if (_ass?.sub != ass) {
      _ass?.dispose();
      _ass = ass == null ? null : AssTrack.server(api, path, ass);
    }
  }

  // ------------------------------------------------------------------ lifecycle

  @override
  void initState() {
    super.initState();
    AppFullscreen.instance.addListener(_fsChanged);
    if (api.settings.playerStats) _stats.start();
    if (!_desktop) {
      FocusManager.instance.primaryFocus?.unfocus();
      SystemChannels.textInput.invokeMethod('TextInput.hide');
      SystemChrome.setEnabledSystemUIMode(SystemUiMode.immersiveSticky);
      SystemChrome.setPreferredOrientations([DeviceOrientation.landscapeLeft, DeviceOrientation.landscapeRight]);
    }
    AppTray.instance.hidden.addListener(_trayHidden);
    _subs.addAll([
      rememberVolume(_player, widget.api.settings, music: false),
      _player.stream.position.listen((_) {
        if (!mounted || _drag != null) return;
        _skipTick();
        setState(() {});
      }),
      _player.stream.playing.listen((playing) {
        if (!mounted) return;
        if (widget.party?.isHost ?? false) widget.party!.hostChanged();
        if (NowWatching.activity?['path'] == path) {
          NowWatching.activity!['playing'] = playing;
          NowWatching.activity!['pos'] = _position.round();
          NowWatching.onChange?.call();
        }
        setState(() {});
        if (playing) {
          _scheduleHide();
        } else {
          _showControls(autoHide: false);
          _saveProgress();
        }
      }),
      _player.stream.buffering.listen((_) {
        if (mounted) setState(() {});
      }),
      _player.stream.tracks.listen(_onTracks),
      _player.stream.completed.listen((done) {
        if (!done || _info == null) return;
        if (_position > _duration - 120) {
          api.saveProgress(path, done: true);
          widget.onProgress?.call(0);
        }
        final follower = widget.party?.party != null && !(widget.party?.isHost ?? false);
        if (widget.nextLabel != null && widget.onPlayNext != null && mounted && !follower) {
          ScaffoldMessenger.of(context).showSnackBar(SnackBar(
            duration: const Duration(seconds: 20),
            content: Text('Up next: ${widget.nextLabel}'),
            action: SnackBarAction(label: 'Play next', onPressed: () {
              final go = widget.onPlayNext!;
              Navigator.of(context).pop();
              go();
            }),
          ));
        }
      }),
      _player.stream.error.listen((e) async {
        if (!mounted || e.isEmpty || isBoostProbeError(e)) return; // boost.dart says itself when it can't
        // a stream limit (busy server / too many videos at once)? show the server's reason
        var msg = 'Playback error: $e';
        try {
          await api.streamCheck(path, _transcode ? 'transcode' : 'direct');
        } on ApiException catch (x) {
          if (x.status == 429 || x.status == 503) msg = x.message;
        } catch (_) {}
        if (!mounted) return;
        ScaffoldMessenger.of(context).showSnackBar(SnackBar(duration: const Duration(seconds: 8), content: Text(msg)));
      }),
    ]);
    widget.party?.video = this;
    _init();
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
    if (widget.party?.video == this) widget.party!.video = null;
    _saveProgress();
    if (NowWatching.activity?['path'] == path) NowWatching.set(null);
    for (final s in _subs) {
      s.cancel();
    }
    _hideTimer?.cancel();
    _tpTimer?.cancel();
    _saveTimer?.cancel();
    _lockTimer?.cancel();
    _seekTimer?.cancel();
    _flashTimer?.cancel();
    _enhance.dispose();
    _stats.dispose();
    _player.dispose();
    _focus.dispose();
    if (_desktop) {
      if (_fullscreen && !_wasFullscreen) AppFullscreen.instance.set(false);
    } else {
      SystemChrome.setEnabledSystemUIMode(SystemUiMode.edgeToEdge);
      SystemChrome.setPreferredOrientations([]);
    }
    super.dispose();
  }

  Future<void> _loadTrickplay([int n = 0]) async {
    try {
      final d = await api.trickplay(path);
      if (!mounted) return;
      if (d['ready'] == true) {
        setState(() {
          _tp = d;
          _tpPending = null;
        });
      } else if (d['pending'] == true && n < 400) {
        setState(() => _tpPending = (d['progress'] as num?)?.toDouble() ?? 0);
        _tpTimer = Timer(const Duration(seconds: 3), () => _loadTrickplay(n + 1));
      }
    } catch (_) {
      // no previews (audio only, turned off, older server)
    }
  }

  /// The preview frame for [t] seconds, [scale] × the sheet's frame size.
  Widget _tpFrame(double t, double scale) {
    final i = _tp!;
    final w = (i['w'] as num).toDouble() * scale, h = (i['h'] as num).toDouble() * scale;
    final cols = (i['cols'] as num).toInt(), rows = (i['rows'] as num).toInt(), per = cols * rows;
    final count = math.max(1, (i['count'] as num).toInt());
    final k = (t / (i['interval'] as num).toDouble()).round().clamp(0, count - 1);
    final c = k % per;
    return Container(
      width: w + 4,
      height: h + 4,
      decoration: BoxDecoration(
        color: Colors.black,
        border: Border.all(color: Colors.white70, width: 2),
        borderRadius: BorderRadius.circular(6),
        boxShadow: const [BoxShadow(color: Colors.black54, blurRadius: 18)],
      ),
      child: ClipRRect(
        borderRadius: BorderRadius.circular(4),
        child: OverflowBox(
          alignment: Alignment.topLeft,
          minWidth: 0,
          minHeight: 0,
          maxWidth: double.infinity,
          maxHeight: double.infinity,
          child: Transform.translate(
            offset: Offset(-(c % cols) * w, -(c ~/ cols) * h),
            child: Image.network(api.trickSheetUrl(path, k ~/ per),
                headers: api.authHeaders,
                width: cols * w,
                height: rows * h,
                fit: BoxFit.fill,
                gaplessPlayback: true,
                errorBuilder: (_, __, ___) => const SizedBox.shrink()),
          ),
        ),
      ),
    );
  }

  /// The seek bar, with a preview above it while dragging (or hovering on desktop).
  Widget _seekBar(double pos, double dur) => LayoutBuilder(builder: (context, box) {
        final max = dur > 0 ? dur : 1.0;
        final at = _drag ?? _hover;
        final scale = box.maxWidth < 500 ? .6 : (box.maxWidth < 900 ? .8 : 1.0);
        final pw = _tp == null ? (_tpPending != null ? 230.0 : 60.0) : (_tp!['w'] as num).toDouble() * scale + 4;
        final x = at == null ? 0.0 : 24 + (at / max).clamp(0.0, 1.0) * (box.maxWidth - 48);
        return Stack(clipBehavior: Clip.none, children: [
          MouseRegion(
            onHover: (e) => setState(() => _hover = ((e.localPosition.dx - 24) / (box.maxWidth - 48)).clamp(0.0, 1.0) * max),
            onExit: (_) => setState(() => _hover = null),
            child: Slider(
              value: pos,
              max: max,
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
          if (at != null)
            Positioned(
              bottom: 38,
              left: (x - pw / 2).clamp(0.0, math.max(0.0, box.maxWidth - pw)),
              child: IgnorePointer(
                child: Column(mainAxisSize: MainAxisSize.min, children: [
                  if (_tp != null) _tpFrame(at, scale),
                  Container(
                    margin: const EdgeInsets.only(top: 4),
                    padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 3),
                    decoration: BoxDecoration(color: Colors.black87, borderRadius: BorderRadius.circular(5)),
                    child: Text(fmtTime(at) + (_tp == null && _tpPending != null ? ' · preparing previews ${(_tpPending! * 100).round()}%' : ''),
                        style: const TextStyle(color: Colors.white, fontSize: 12, fontFeatures: [FontFeature.tabularFigures()])),
                  ),
                ]),
              ),
            ),
        ]);
      });


  Future<void> _init() async {
    try {
      final s = api.settings;
      final results = await Future.wait([api.probe(path), api.progress(path)]);
      final info = results[0] as ProbeInfo;
      final prog = results[1] as Map<String, dynamic>;
      _loadTrickplay();
      final pick = pickTracks(info, prog, s.audioLang, s.subLang);
      _info = info;
      _audio = pick.audio;
      _sub = pick.sub;
      _gain = boostOf(prog['gain']);
      _transcode = s.quality == 'transcode';
      _maxh = s.maxh;
      var start = (prog['pos'] as num?)?.toDouble() ?? 0;
      _savedPos = start; // what "continue watching" says now: Start over must clear it
      if (widget.startOver || start < 30 || start > info.duration - 120) start = 0;
      final partyStart = widget.startAt != null;
      if (partyStart) start = widget.startAt!.clamp(0.0, math.max(0.0, info.duration - 1)).toDouble();

      await api.ensureSession(); // media URLs carry the token
      if (!mounted) return;
      setState(() {});
      await _tuneAudio();
      await _enhance.attach();
      await _open(start, play: !widget.startPaused);
      if (widget.party?.isHost ?? false) widget.party!.hostChanged();
      final f = widget.file;
      NowWatching.set({
        'kind': 'video',
        'path': path,
        'title': f.title.isNotEmpty ? f.title : f.name,
        if (f.sub.isNotEmpty) 'sub': f.sub,
        if (f.poster.isNotEmpty) 'image': f.poster,
        'pos': start.round(),
        'dur': _duration.round(),
        'playing': !widget.startPaused,
      });
      _saveTimer = Timer.periodic(const Duration(seconds: 10), (_) => _saveProgress());
      if (start > 0 && mounted && !partyStart) {
        final bar = _resumeBar = ScaffoldMessenger.of(context).showSnackBar(SnackBar(
          content: Text('Resumed at ${fmtTime(start)}'),
          action: SnackBarAction(label: 'Start over', onPressed: () {
            _seekTo(0);
            _saveProgress(at: 0); // forget the old spot now, not 10 s later
          }),
          duration: const Duration(seconds: 6),
        ));
        bar.closed.then((_) {
          if (identical(_resumeBar, bar)) _resumeBar = null;
        });
      } else if (widget.startOver) {
        _saveProgress(at: 0);
      }
    } catch (e) {
      if (mounted) setState(() => _error = e.toString());
    }
  }

  // ------------------------------------------------------------------ mpv helpers

  /// Set an mpv property (typed call — a dynamic call can silently fail in release builds).
  Future<void> _mpv(String prop, String value) async {
    final p = _player.platform;
    if (p is! NativePlayer) return;
    try {
      await p.setProperty(prop, value);
    } catch (e) {
      debugPrint('mpv $prop=$value failed: $e');
    }
  }

  /// Audio output tuning, applied before the first file is opened.
  Future<void> _tuneAudio() async {
    if (Platform.isAndroid) {
      // AudioTrack is smoother than OpenSL ES on most devices (mpv-android's choice too),
      // and a bigger buffer rides out decoder / scheduler hiccups.
      await _mpv('ao', 'audiotrack,opensles');
      await _mpv('audio-buffer', '0.5');
    }
    if (api.settings.stereoDownmix) await _mpv('audio-channels', 'stereo');
    // read further ahead so a slow seedbox connection doesn't starve playback (in RAM)
    final mb = bufferMB(api.settings.bufferMode, widget.file.size, _info?.duration ?? widget.file.duration);
    await _mpv('demuxer-max-bytes', '${mb}MiB');
    await _mpv('demuxer-max-back-bytes', '${math.max(32, mb ~/ 4)}MiB'); // rewinding a bit needs no reload
    await _mpv('demuxer-readahead-secs', mb > 64 ? '120' : '30');
    await _mpv('cache-secs', mb > 64 ? '600' : '60');
  }

  /// Buffer size in MB: a fixed size, or "auto" ≈ 2 minutes of this file's bitrate
  /// (64 MB is ~1 min of 1080p but only ~8 s of a 4K remux), capped by the device.
  static int bufferMB(String mode, int size, double duration) {
    final fixed = int.tryParse(mode);
    if (fixed != null) return fixed;
    final mobile = Platform.isAndroid || Platform.isIOS;
    if (size <= 0 || duration <= 0) return 128;
    final perSec = size / duration; // bytes per second
    final mb = (perSec * 120 / (1 << 20)).ceil();
    return mb.clamp(64, mobile ? 256 : 768);
  }

  Future<void> _open(double start, {bool? play}) async {
    final autoplay = play ?? true;
    _seekTimer?.cancel();
    _tracksApplied = false;
    final info = _info!;
    await clearBoost(_player);
    if (!_transcode) {
      _offset = 0;
      _pendingSeek = null;
      await _player.open(
        Media(api.rawUrl(path), start: Duration(milliseconds: (start * 1000).round())),
        play: autoplay,
      );
    } else {
      final burn = _otherImage(_sub) ? _sub : null;
      _offset = start;
      _pendingSeek = null;
      await _player.open(
        Media(api.streamUrl(path, audio: _audio, start: start, maxh: _maxh, burn: burn)),
        play: autoplay,
      );
    }
    if (mounted) setState(() {});
    unawaited(_applyBoost());
  }

  Future<void> _applyBoost() async {
    final g = _gain;
    final ok = await applyBoost(_player, g);
    if (!ok && g > 1 && g == _gain && mounted) _toast("Volume boost isn't available on this device");
  }

  void _setBoost(double g) {
    if (g == _gain) return;
    _gain = g;
    api.saveProgress(path, gain: g);
    unawaited(_applyBoost());
    if (mounted) setState(() {});
  }

  /// Called whenever mpv reports tracks; apply our selection once per opened file.
  void _onTracks(Tracks t) {
    if (_tracksApplied || _info == null) return;
    if (t.video.where((v) => v.id != 'auto' && v.id != 'no').isEmpty) return; // not loaded yet
    _tracksApplied = true;
    _transcode ? _applyTranscodeSubs() : _applyDirectTracks();
  }

  Future<void> _applyDirectTracks() async {
    final t = _player.state.tracks;
    final a = t.audio.where((x) => x.id == '${_audio + 1}');
    if (a.isNotEmpty) await _player.setAudioTrack(a.first);
    await _applyDirectSub();
  }

  /// A track from outside the file (a .srt beside it, a translation): mpv doesn't have it, so it
  /// comes from the server as WebVTT, like text subtitles while transcoding.
  bool _isExtra(int? i) => i != null && _info != null && i < _info!.subs.length && _info!.subs[i].extra.isNotEmpty;

  Future<String?> _vttOf(int idx) async {
    var vtt = _vttCache[idx];
    if (vtt != null) return vtt;
    _toast('Loading subtitles…');
    try {
      vtt = await api.subtitle(path, idx);
      _vttCache[idx] = vtt;
      return vtt;
    } catch (e) {
      _toast('Subtitle error: $e');
      return null;
    }
  }

  Future<void> _applyDirectSub() async {
    _syncPgs();
    if (_isExtra(_sub)) {
      final idx = _sub!;
      final vtt = await _vttOf(idx);
      if (vtt == null || !mounted || _sub != idx || _transcode) return;
      final s = _info!.subs[idx];
      await _player.setSubtitleTrack(SubtitleTrack.data(vtt, title: s.label, language: s.language));
      await _mpv('sub-visibility', 'no'); // drawn by TextSubs
      await _mpv('sub-delay', _subDelay.toStringAsFixed(3));
      return;
    }
    if (_sub == null || _selfDrawn(_sub)) {
      await _player.setSubtitleTrack(SubtitleTrack.no());
    } else {
      final s = _player.state.tracks.subtitle.where((x) => x.id == '${_sub! + 1}');
      if (s.isNotEmpty) await _player.setSubtitleTrack(s.first);
    }
    // Text subs are drawn by Flutter (any font incl. Thai), PGS/VobSub by PgsOverlay, other picture subs by mpv.
    final image = _otherImage(_sub);
    if (image && _sub != null) await _mpv('sid', '${_sub! + 1}'); // make sure mpv has it selected
    await _mpv('sub-visibility', image ? 'yes' : 'no');
    await _mpv('sub-delay', _subDelay.toStringAsFixed(3));
  }

  Future<void> _applyTranscodeSubs() async {
    final info = _info!;
    _syncPgs();
    await _mpv('sub-visibility', 'no');
    if (_sub == null || !info.subs[_sub!].text || _isAss(_sub)) {
      await _player.setSubtitleTrack(SubtitleTrack.no());
      return;
    }
    final idx = _sub!;
    final vtt = await _vttOf(idx);
    if (vtt == null || !mounted || _sub != idx || !_transcode) return;
    final s = info.subs[idx];
    await _player.setSubtitleTrack(SubtitleTrack.data(vtt, title: s.label, language: s.language));
    // stream t=0 is movie time _offset, cues are in movie time
    await _mpv('sub-delay', (_subDelay - _offset).toStringAsFixed(3));
  }

  // ------------------------------------------------------------------ actions

  void _togglePlay() {
    if (widget.party?.locked('video', path) ?? false) return;
    _player.playOrPause();
    _showControls();
  }

  void _seekTo(double t) {
    if (widget.party?.locked('video', path) ?? false) return;
    _seekRaw(t);
    if (widget.party?.isHost ?? false) Future.delayed(const Duration(milliseconds: 600), () => widget.party?.hostChanged());
  }

  void _seekRaw(double t) {
    final d = _duration;
    t = t.clamp(0.0, math.max(0.0, d - 1)).toDouble();
    if (!_transcode) {
      _player.seek(Duration(milliseconds: (t * 1000).round()));
      return;
    }
    setState(() => _pendingSeek = t);
    _seekTimer?.cancel();
    _seekTimer = Timer(const Duration(milliseconds: 450), () => _open(t));
  }

  void _seekBy(double d) => _seekTo(_position + d);

  // ---- ⏭ skip intro / next episode
  String _skip = ''; // what the button offers: '' | 'intro' | 'next'
  bool _autoSkipped = false; // once per file
  bool get _follower => widget.party?.party != null && !(widget.party?.isHost ?? false);
  void _skipTick() {
    final t = _position;
    var what = '';
    if (_info != null && _pendingSeek == null && !_locked && !_follower) {
      if (widget.introEnd > widget.introStart && t >= widget.introStart && t < widget.introEnd - 2) {
        what = 'intro';
      } else if (widget.creditsStart > 0 && t >= widget.creditsStart && (_duration <= 0 || t < _duration - 1) && widget.onPlayNext != null) {
        what = 'next';
      }
    }
    if (what == 'intro' && !_autoSkipped && api.settings.autoSkipIntro) {
      _autoSkipped = true;
      final back = t;
      _seekTo(widget.introEnd);
      ScaffoldMessenger.of(context).showSnackBar(SnackBar(
        duration: const Duration(seconds: 6),
        content: const Text('⏭ Skipped the intro'),
        action: SnackBarAction(label: 'Watch it', onPressed: () => _seekTo(back)),
      ));
      what = '';
    }
    _skip = what;
  }

  void _skipPressed() {
    if (_skip == 'intro') {
      _seekTo(widget.introEnd);
    } else if (_skip == 'next' && widget.onPlayNext != null) {
      final go = widget.onPlayNext!;
      Navigator.of(context).pop();
      go();
    }
  }

  Future<void> _toggleFullscreen() async {
    if (!_desktop) return;
    await AppFullscreen.instance.toggle();
  }

  void _cycleAudio() {
    final n = _info?.audio.length ?? 0;
    if (n < 2) return;
    _setAudio((_audio + 1) % n);
    _toast('Audio: ${_info!.audio[(_audio) % n].label}');
  }

  void _cycleSub() {
    final n = _info?.subs.length ?? 0;
    if (n == 0) return;
    final next = _sub == null ? 0 : (_sub! + 1 < n ? _sub! + 1 : null);
    _setSub(next);
    _toast(next == null ? 'Subtitles off' : 'Subtitles: ${_info!.subs[next].label}');
  }

  KeyEventResult _onKey(FocusNode _, KeyEvent e) {
    if (e is! KeyDownEvent && e is! KeyRepeatEvent) return KeyEventResult.ignored;
    final k = e.logicalKey;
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
      LogicalKeyboardKey.keyA: _cycleAudio,
      LogicalKeyboardKey.keyC: _cycleSub,
      LogicalKeyboardKey.keyI: () => _setStats(!_stats.on),
      LogicalKeyboardKey.keyZ: () => _setSubDelay(_subDelay - .1).then((_) => _toast('Subtitle delay ${_subDelay.toStringAsFixed(1)}s')),
      LogicalKeyboardKey.keyX: () => _setSubDelay(_subDelay + .1).then((_) => _toast('Subtitle delay ${_subDelay.toStringAsFixed(1)}s')),
      LogicalKeyboardKey.escape: () => _fullscreen ? _toggleFullscreen() : Navigator.maybePop(context),
    };
    final h = handlers[k];
    if (h == null) return KeyEventResult.ignored;
    h();
    _showControls();
    return KeyEventResult.handled;
  }

  Future<void> _setAudio(int i) async {
    _audio = i;
    _saveTracks();
    if (_transcode) {
      await _open(_position, play: _player.state.playing);
    } else {
      final a = _player.state.tracks.audio.where((x) => x.id == '${i + 1}');
      if (a.isNotEmpty) await _player.setAudioTrack(a.first);
    }
    setState(() {});
  }

  Future<void> _setSub(int? i) async {
    final wasImage = _otherImage(_sub);
    _sub = i;
    _saveTracks();
    _syncPgs();
    if (_transcode) {
      final isImage = _otherImage(i);
      if (wasImage || isImage) {
        await _open(_position, play: _player.state.playing); // burn-in changes the video
      } else {
        await _applyTranscodeSubs();
      }
    } else {
      await _applyDirectSub();
      if (_otherImage(i) && mounted) {
        // DVB subtitles are left to mpv, which doesn't always draw them: offer the server-side burn-in
        ScaffoldMessenger.of(context).showSnackBar(SnackBar(
          duration: const Duration(seconds: 8),
          content: const Text("Picture subtitles. Not showing? Burn them in on the server."),
          action: SnackBarAction(label: 'Burn in', onPressed: () => _setQuality(true, _maxh)),
        ));
      }
    }
    setState(() {});
  }

  Future<void> _setSubDelay(double d) async {
    _subDelay = double.parse(d.toStringAsFixed(1));
    await _mpv('sub-delay', (_subDelay - (_transcode ? _offset : 0)).toStringAsFixed(3));
    setState(() {});
  }

  Future<void> _setQuality(bool transcode, int maxh) async {
    if (transcode == _transcode && (!transcode || maxh == _maxh)) return;
    final pos = _position;
    _transcode = transcode;
    _maxh = maxh;
    await _open(pos, play: true);
  }

  void _saveTracks() => api.saveProgress(path, audio: _audio, sub: _sub ?? -1);

  /// The position "continue watching" has for this file (the server's, then what we saved).
  double _savedPos = 0;
  ScaffoldFeatureController<SnackBar, SnackBarClosedReason>? _resumeBar;

  void _saveProgress({double? at}) {
    if (_info == null) return;
    final p = at ?? _position;
    if (p < 30) {
      // Start over ([at] 0): the old spot must go, or the next open resumes there again. Only
      // then — right after opening, the position can read 0 before the resume seek lands.
      if (at != null && _savedPos >= 30) {
        _savedPos = 0;
        api.saveProgress(path, pos: 0, duration: _duration, audio: _audio, sub: _sub ?? -1);
        widget.onProgress?.call(0);
      }
      return;
    }
    _savedPos = p;
    api.saveProgress(path, pos: p, duration: _duration, audio: _audio, sub: _sub ?? -1);
    widget.onProgress?.call(p > _duration - 120 ? 0 : p);
    NowWatching.activity?['pos'] = p.round();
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

  /// While locked, a tap only reveals the unlock button for a few seconds.
  void _pokeLock() {
    _lockTimer?.cancel();
    setState(() => _lockHint = true);
    _lockTimer = Timer(const Duration(seconds: 3), () {
      if (mounted) setState(() => _lockHint = false);
    });
  }

  void _toast(String msg) {
    if (!mounted) return;
    final m = ScaffoldMessenger.of(context);
    // the "Resumed at… · Start over" bar stays until it times out: a toast mustn't sweep it away
    if (_resumeBar == null) m.hideCurrentSnackBar();
    m.showSnackBar(SnackBar(content: Text(msg), duration: const Duration(seconds: 2)));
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

  void _audioSheet() {
    final info = _info!;
    _sheet((_) => ListView(shrinkWrap: true, children: [
          const _SheetTitle('Audio'),
          if (info.audio.isEmpty) const ListTile(title: Text('No audio tracks')),
          for (final a in info.audio)
            ListTile(
              leading: Icon(a.index == _audio ? Icons.radio_button_checked : Icons.radio_button_off),
              title: Text('${a.index + 1}. ${a.label}${a.isDefault ? '  ★' : ''}'),
              subtitle: Text(a.detail),
              onTap: () {
                Navigator.pop(context);
                _setAudio(a.index);
              },
            ),
        ]));
  }

  void _subSheet() {
    final info = _info!;
    _sheet((_) => ListView(shrinkWrap: true, children: [
          const _SheetTitle('Subtitles'),
          ListTile(
            leading: Icon(_sub == null ? Icons.radio_button_checked : Icons.radio_button_off),
            title: const Text('Off'),
            onTap: () {
              Navigator.pop(context);
              _setSub(null);
            },
          ),
          for (final s in info.subs)
            ListTile(
              leading: Icon(s.index == _sub ? Icons.radio_button_checked : Icons.radio_button_off),
              title: Text('${s.index + 1}. ${s.label}${s.isDefault ? '  ★' : ''}'),
              subtitle: Text(s.detail + (_otherImage(s.index) && _transcode ? ' (burned in on server)' : '')),
              onTap: () {
                Navigator.pop(context);
                _setSub(s.index);
              },
            ),
        ]));
  }

  void _tuneSheet() {
    _sheet((setSheet) => ListView(shrinkWrap: true, padding: const EdgeInsets.only(bottom: 12), children: [
          const _SheetTitle('Quality'),
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 16),
            child: Wrap(spacing: 8, runSpacing: 8, children: [
              ChoiceChip(
                label: const Text('Direct (original)'),
                selected: !_transcode,
                onSelected: (_) {
                  Navigator.pop(context);
                  _setQuality(false, _maxh);
                },
              ),
              for (final h in const [1080, 720, 480])
                ChoiceChip(
                  label: Text('Transcode ${h}p'),
                  selected: _transcode && _maxh == h,
                  onSelected: (_) {
                    Navigator.pop(context);
                    _setQuality(true, h);
                  },
                ),
            ]),
          ),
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
              child: Text('${_subDelay > 0 ? '+' : ''}${_subDelay.toStringAsFixed(1)}s',
                  textAlign: TextAlign.center, style: const TextStyle(fontSize: 18)),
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
          const _SheetTitle('Subtitle size'),
          Slider(
            value: api.settings.subScale,
            min: .6,
            max: 2,
            divisions: 14,
            label: '${(api.settings.subScale * 100).round()}%',
            onChanged: (v) {
              api.settings.subScale = v;
              setSheet(() {});
              setState(() {});
            },
          ),
          const _SheetTitle('Subtitle position'),
          Slider(
            value: api.settings.subRaise.clamp(-10, 60).toDouble(),
            min: -10,
            max: 60,
            divisions: 35,
            label: '${api.settings.subRaise > 0 ? '+' : ''}${api.settings.subRaise.round()}%',
            onChanged: (v) {
              api.settings.subRaise = v;
              setSheet(() {});
              setState(() {});
            },
          ),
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
          const _SheetTitle('Enhance (experimental)'),
          ...enhanceTiles(context, _enhance, setSheet),
          SwitchListTile(
            secondary: const Icon(Icons.query_stats),
            title: const Text('Stats'),
            subtitle: const Text('How it plays: direct or transcoded, the picture, dropped frames, what is loaded ahead, the speed (i). Off: nothing is measured.'),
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
      key: _scaffold,
      backgroundColor: Colors.black,
      resizeToAvoidBottomInset: false,
      endDrawer: widget.partyUi == null ? null : Drawer(width: 360, child: SafeArea(child: widget.partyUi!(context))),
      body: _error != null
          ? _ErrorView(message: _error!, onBack: () => Navigator.pop(context))
          : _info == null
              ? const Center(child: CircularProgressIndicator())
              : Focus(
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
    final scale = api.settings.subScale;
    final dur = _duration;
    final double pos = (_drag ?? _position).clamp(0.0, dur > 0 ? dur : 0.0).toDouble();
    final playing = _player.state.playing;
    final buffering = _player.state.buffering || _pendingSeek != null;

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
          bottom: 28 + api.settings.subRaise / 100 * box.maxHeight,
          style: TextStyle(
            fontSize: 22 * scale,
            height: 1.3,
            color: Colors.white,
            fontWeight: FontWeight.w500,
            backgroundColor: const Color(0x66000000),
            shadows: const [Shadow(blurRadius: 3, color: Colors.black), Shadow(blurRadius: 6, color: Colors.black)],
          ),
        ),
      ),
      if (_ass != null)
        Positioned.fill(
          child: AssOverlay(
            track: _ass!,
            seconds: _position - _subDelay,
            videoSize: _player.state.width != null && _player.state.height != null
                ? Size(_player.state.width!.toDouble(), _player.state.height!.toDouble())
                : null,
            fit: _fit,
            scale: scale,
            raise: api.settings.subRaise,
          ),
        ),
      if (_pgs != null)
        Positioned.fill(
          child: PgsOverlay(
            track: _pgs!,
            seconds: _position - _subDelay,
            videoSize: _player.state.width != null && _player.state.height != null
                ? Size(_player.state.width!.toDouble(), _player.state.height!.toDouble())
                : null,
            fit: _fit,
            scale: scale,
            raise: api.settings.subRaise,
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
              child: PlayerStatsBox(stats: _stats, mode: _statsMode, source: _statsSource, onClose: () => _setStats(false)),
            ),
          ),
        ),
      if (widget.party != null) Positioned.fill(child: _PartyLayer(party: widget.party!)),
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
                  gradient: LinearGradient(
                      begin: Alignment.topCenter,
                      end: Alignment.bottomCenter,
                      colors: [Colors.black87, Colors.transparent]),
                ),
                padding: const EdgeInsets.fromLTRB(8, 8, 8, 24),
                child: SafeArea(
                  bottom: false,
                  child: Row(children: [
                    IconButton(
                        icon: const Icon(Icons.arrow_back, color: Colors.white),
                        onPressed: () => Navigator.pop(context)),
                    Expanded(
                      child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.start, children: [
                        Text(widget.file.name,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: const TextStyle(color: Colors.white, fontSize: 15)),
                        const SizedBox(height: 3),
                        SourceBadge(local: false, text: _transcode ? 'STREAM · Transcode ≤${_maxh}p' : 'STREAM · Direct'),
                      ]),
                    ),
                    if (widget.partyUi != null)
                      IconButton(
                          tooltip: 'Watch together (party)',
                          icon: const Icon(Icons.celebration_outlined, color: Colors.white),
                          onPressed: () => _scaffold.currentState?.openEndDrawer()),
                    if (!_desktop)
                      IconButton(
                          tooltip: 'Lock screen',
                          icon: const Icon(Icons.lock_open, color: Colors.white),
                          onPressed: _lock),
                    if (widget.saveInfo != null)
                      SaveButton(
                        api: widget.api,
                        path: widget.file.path,
                        color: Colors.white,
                        onSave: () => OfflineStore.instance.download(widget.api, widget.file.path, widget.saveInfo!),
                      ),
                    IconButton(
                        tooltip: 'Audio',
                        icon: const Icon(Icons.audiotrack, color: Colors.white),
                        onPressed: _audioSheet),
                    IconButton(
                        tooltip: 'Subtitles',
                        icon: Icon(_sub == null ? Icons.closed_caption_disabled_outlined : Icons.closed_caption,
                            color: Colors.white),
                        onPressed: _subSheet),
                    IconButton(
                        tooltip: 'Settings',
                        icon: const Icon(Icons.tune, color: Colors.white),
                        onPressed: _tuneSheet),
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
              ]),
            ),
            ),
            // bottom bar
            Container(
                decoration: const BoxDecoration(
                  gradient: LinearGradient(
                      begin: Alignment.bottomCenter,
                      end: Alignment.topCenter,
                      colors: [Colors.black87, Colors.transparent]),
                ),
                padding: const EdgeInsets.fromLTRB(16, 24, 16, 8),
                child: SafeArea(
                  top: false,
                  child: Row(children: [
                    Text(fmtTime(pos), style: const TextStyle(color: Colors.white, fontFeatures: [FontFeature.tabularFigures()])),
                    Expanded(child: _seekBar(pos, dur)),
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
              label: Text(_skip == 'intro' ? 'Skip intro' : 'Next: ${(widget.nextLabel ?? '').split(' · ').first}'),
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

/// Floating emoji + the latest party message over the video (only while in a party).
class _PartyLayer extends StatelessWidget {
  const _PartyLayer({required this.party});
  final PartyController party;
  @override
  Widget build(BuildContext context) => ListenableBuilder(
        listenable: party,
        builder: (context, _) => party.party == null ? const SizedBox.shrink() : PartyFloats(party: party, showMessages: true),
      );
}

class _SheetTitle extends StatelessWidget {
  const _SheetTitle(this.text);
  final String text;
  @override
  Widget build(BuildContext context) => Padding(
        padding: const EdgeInsets.fromLTRB(16, 4, 16, 8),
        child: Text(text, style: Theme.of(context).textTheme.titleMedium),
      );
}

class _ErrorView extends StatelessWidget {
  const _ErrorView({required this.message, required this.onBack});
  final String message;
  final VoidCallback onBack;
  @override
  Widget build(BuildContext context) => Center(
        child: Padding(
          padding: const EdgeInsets.all(24),
          child: Column(mainAxisSize: MainAxisSize.min, children: [
            const Icon(Icons.error_outline, color: Colors.white54, size: 48),
            const SizedBox(height: 12),
            Text(message, textAlign: TextAlign.center, style: const TextStyle(color: Colors.white)),
            const SizedBox(height: 16),
            FilledButton(onPressed: onBack, child: const Text('Back')),
          ]),
        ),
      );
}
