import 'dart:async';
import 'dart:io';

import 'package:audio_service/audio_service.dart';
import 'package:flutter/foundation.dart';

import 'audio.dart';

/// Bridges [AudioController] to the OS media session: Android's media
/// notification + foreground service (keeps music playing in the background),
/// lock-screen / Bluetooth / headset buttons, iOS Now Playing.
class MusicSession extends BaseAudioHandler with QueueHandler, SeekHandler {
  MusicSession._();
  static MusicSession? _instance;
  static bool _starting = false;
  AudioController? _c;
  String? _lastPath;
  bool? _lastPlaying;
  int _lastIndex = -2;
  DateTime _lastPush = DateTime.fromMillisecondsSinceEpoch(0);
  Timer? _pauseTimer;
  String? _durFor;
  DateTime? _pauseSince;

  /// Why the media session couldn't start (shown in Settings → About).
  static String? error;

  static bool get supported => Platform.isAndroid || Platform.isIOS || Platform.isMacOS;

  /// Starts the service once per app run and points it at [c].
  static Future<void> attach(AudioController c) async {
    if (!supported) return;
    if (_instance == null && !_starting) {
      _starting = true;
      debugPrint('media session: starting');
      try {
        _instance = await AudioService.init(
          builder: MusicSession._,
          config: const AudioServiceConfig(
            androidNotificationChannelId: 'dev.un4ckn0wl3z.streammkv.music',
            androidNotificationChannelName: 'Music playback',
            androidNotificationOngoing: true,
            androidStopForegroundOnPause: true,
          ),
        );
        debugPrint('media session: ready');
      } catch (e) {
        // no media session on this device — music still plays in the foreground
        error = '$e';
        debugPrint('media session: $e');
      } finally {
        _starting = false;
      }
    }
    final s = _instance;
    debugPrint('media session: attach (${s == null ? 'no session' : 'ok'})');
    if (s == null || identical(s._c, c)) return;
    s._c?.removeListener(s._sync);
    s._c = c;
    c.addListener(s._sync);
    s._sync();
  }

  void _sync() {
    final c = _c;
    if (c == null) return;
    // between two songs the player is stopped for a moment: still "playing" to the OS, so the
    // service stays in the foreground (and keeps its network) while the next song opens
    final playing = c.playing || c.loading;
    final t = c.current;
    if (t == null) {
      if (_lastPath != null) {
        _lastPath = null;
        playbackState.add(PlaybackState(processingState: AudioProcessingState.idle, playing: false));
      }
      return;
    }
    if (t.path != _lastPath) {
      _lastPath = t.path;
      mediaItem.add(MediaItem(
        id: t.path,
        title: t.title.isNotEmpty ? t.title : t.name,
        artist: t.artist.isNotEmpty ? t.artist : null,
        album: t.album.isNotEmpty ? t.album : null,
        duration: t.duration > 0 ? Duration(milliseconds: (t.duration * 1000).round()) : null,
        artUri: t.cover.isEmpty
            ? null
            : (c.api.coverUrl(t.cover).startsWith('http') ? Uri.parse(c.api.coverUrl(t.cover)) : Uri.file(c.api.coverUrl(t.cover))),
        artHeaders: c.api.authHeaders,
      ));
      queue.add([
        for (final q in c.queue) MediaItem(id: q.path, title: q.title.isNotEmpty ? q.title : q.name, artist: q.artist, album: q.album),
      ]);
    }
    // the real length, once per song (each media item update rebuilds the notification)
    if (c.duration > Duration.zero && _durFor != t.path && mediaItem.value?.id == t.path &&
        (mediaItem.value?.duration == null || (mediaItem.value!.duration! - c.duration).abs() > const Duration(seconds: 2))) {
      _durFor = t.path;
      mediaItem.add(mediaItem.value!.copyWith(duration: c.duration));
    }
    // Loading the next song stops the player for a moment. Telling the OS "paused" then
    // "playing" within milliseconds can make Android drop the media notification (and with
    // it the lock-screen controls), so a pause is only reported once it has lasted a bit.
    if (!playing && _lastPlaying == true) {
      if (_pauseTimer == null) {
        _pauseTimer = Timer(const Duration(milliseconds: 900), () {
          _pauseTimer = null;
          _sync();
        });
        if (_pauseSince == null) {
          _pauseSince = DateTime.now();
          return;
        }
      }
      if (DateTime.now().difference(_pauseSince!).inMilliseconds < 800) return;
    } else {
      _pauseSince = null;
    }
    // state changes right away; position only every few seconds (the OS interpolates)
    final now = DateTime.now();
    if (playing == _lastPlaying && c.index == _lastIndex && now.difference(_lastPush).inSeconds < 5) return;
    if (_lastPlaying != playing) debugPrint('media session: playing=$playing');
    _lastPlaying = playing;
    _lastIndex = c.index;
    _lastPush = now;
    playbackState.add(PlaybackState(
      controls: [
        MediaControl.skipToPrevious,
        playing ? MediaControl.pause : MediaControl.play,
        MediaControl.skipToNext,
        MediaControl.stop,
      ],
      systemActions: const {MediaAction.seek, MediaAction.skipToQueueItem},
      androidCompactActionIndices: const [0, 1, 2],
      processingState: AudioProcessingState.ready,
      playing: playing,
      updatePosition: c.position,
      speed: 1.0,
      queueIndex: c.index,
    ));
  }

  @override
  Future<void> play() async => _c?.player.play();
  @override
  Future<void> pause() async => _c?.pause();
  @override
  Future<void> stop() async {
    await _c?.stop();
    await super.stop();
  }

  @override
  Future<void> seek(Duration position) async => _c?.seek(position);
  @override
  Future<void> skipToNext() async => _c?.next();
  @override
  Future<void> skipToPrevious() async => _c?.previous();
  @override
  Future<void> skipToQueueItem(int index) async => _c?.jump(index);
}
