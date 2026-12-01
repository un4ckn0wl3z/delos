import 'dart:async';
import 'dart:io';
import 'dart:math' as math;
import 'dart:ui' show FontFeature;

import 'package:flutter/material.dart';
import 'package:media_kit/media_kit.dart';

import 'api.dart';
import 'library.dart';
import 'lyrics.dart';
import 'offline/save_button.dart';
import 'offline/store.dart';
import 'tray.dart';
import 'volume.dart';
import 'widgets.dart';

enum RepeatMode { off, all, one }

/// Music playback: a queue played by its own mpv instance (plays every format,
/// including wma/ape/alac, straight from /api/raw).
class AudioController extends ChangeNotifier {
  AudioController(this.api) {
    if (Platform.isAndroid) {
      final p = player.platform;
      if (p is NativePlayer) {
        p.setProperty('ao', 'audiotrack,opensles').catchError((_) {});
        p.setProperty('audio-buffer', '0.5').catchError((_) {});
      }
    }
    // the tray menu's music controls
    AppTray.instance.onPlayPause = toggle;
    AppTray.instance.onNext = next;
    _subs.addAll([
      rememberVolume(player, api.settings, music: true),
      player.stream.completed.listen((done) {
        if (done) _onCompleted();
      }),
      player.stream.playing.listen((_) => notifyListeners()),
      player.stream.position.listen((p) {
        position = p;
        _tick();
      }),
      player.stream.duration.listen((d) {
        duration = d;
        notifyListeners();
      }),
    ]);
  }

  final Api api;
  /// The user may save songs to this device ("offline" permission).
  bool canSave = false;
  /// May save songs while they play (offline permission + "save while playing" allowed).
  bool canPlaySave = false;
  /// This queue was started with "Play and save": every song in it is saved as it plays.
  bool saveQueue = false;
  /// Songs to save when they play ("Play and save" on one song).
  final _saveOnly = <String>{};
  /// The server has lyrics turned on.
  bool lyrics = true;
  final player = Player(configuration: const PlayerConfiguration(title: 'Delos music'));
  final _subs = <StreamSubscription>[];
  List<Item> queue = [];
  int index = -1;
  /// Watch party: true = a viewer may not control the music (the host does). See party.dart.
  bool Function()? guard;
  /// Watch party viewer: don't move on by yourself when a song ends (the host says what's next).
  bool Function()? hold;
  bool get _blocked => guard?.call() ?? false;

  /// The party plays [t] from [pos] (no guard: this is the party itself).
  Future<void> partyOpen(Item t, double pos, bool play) async {
    queue = [t];
    index = 0;
    final local = localFile(t);
    if (local == null) await api.ensureSession();
    await player.open(Media(local ?? api.rawUrl(t.path), start: Duration(milliseconds: (pos * 1000).round())), play: play);
    notifyListeners();
  }
  RepeatMode repeat = RepeatMode.off;
  Duration position = Duration.zero, duration = Duration.zero;
  DateTime _lastTick = DateTime.fromMillisecondsSinceEpoch(0);

  /// The copy of [t] on this device, if there is one.
  String? localFile(Item t) {
    if (t.path.startsWith('file:')) return t.path.substring(5);
    try {
      return OfflineStore.instance.downloaded(api.settings.server, t.path)?.file;
    } catch (_) {
      return null;
    }
  }

  Item? get current => index >= 0 && index < queue.length ? queue[index] : null;
  bool get playing => player.state.playing;
  bool get active => current != null;

  void _tick() {
    final now = DateTime.now();
    if (now.difference(_lastTick).inMilliseconds > 400) {
      _lastTick = now;
      notifyListeners();
    }
  }

  /// [save]: "Play and save" — save each song to this device as it plays.
  /// [saveFirst]: save only the song it starts with (the rest of the list plays as usual).
  Future<void> playQueue(List<Item> items, int start, {bool shuffled = false, bool save = false, bool saveFirst = false}) async {
    saveQueue = save;
    queue = List.of(items);
    if (shuffled) queue.shuffle(math.Random());
    index = shuffled ? 0 : start;
    if (saveFirst && current != null) _saveOnly.add(current!.path);
    await _load();
  }

  /// Queue songs: [next] plays them right after the current one, otherwise at the end.
  Future<void> enqueue(List<Item> items, {bool next = false}) async {
    if (items.isEmpty) return;
    if (current == null) return playQueue(items, 0);
    if (next) {
      queue.insertAll(index + 1, items);
    } else {
      queue.addAll(items);
    }
    notifyListeners();
  }

  /// Take a song out of the queue (not the one playing).
  void removeAt(int i) {
    if (i < 0 || i >= queue.length || i == index) return;
    queue.removeAt(i);
    if (i < index) index--;
    notifyListeners();
  }

  Future<void> _load() async {
    final t = current;
    if (t == null) return;
    final local = localFile(t);
    if (local != null) {
      await player.open(Media(local), play: true); // saved on this device: no server needed
    } else {
      await api.ensureSession();
      await player.open(Media(api.rawUrl(t.path)), play: true);
      // save while playing: the song is on its way here for next time
      if (canPlaySave && (saveQueue || _saveOnly.remove(t.path) || api.settings.playSaveAll)) {
        unawaited(OfflineStore.instance.downloadMusic(api, [t]).catchError((Object e) => 0));
      }
    }
    notifyListeners();
  }

  void _onCompleted() {
    if (hold?.call() ?? false) return;
    if (repeat == RepeatMode.one) {
      _load();
    } else if (index + 1 < queue.length) {
      index++;
      _load();
    } else if (repeat == RepeatMode.all && queue.isNotEmpty) {
      index = 0;
      _load();
    }
  }

  void next() {
    if (_blocked) return;
    if (index + 1 < queue.length) {
      index++;
      _load();
    } else if (repeat == RepeatMode.all && queue.isNotEmpty) {
      index = 0;
      _load();
    }
  }

  void previous() {
    if (_blocked) return;
    if (position.inSeconds > 4 || index == 0) {
      player.seek(Duration.zero);
    } else {
      index--;
      _load();
    }
  }

  void jump(int i) {
    if (_blocked) return;
    index = i;
    _load();
  }

  void toggle() {
    if (!_blocked) player.playOrPause();
  }

  void pause() => player.pause();
  void seek(Duration d) {
    if (!_blocked) player.seek(d);
  }

  void cycleRepeat() {
    repeat = RepeatMode.values[(repeat.index + 1) % RepeatMode.values.length];
    notifyListeners();
  }

  Future<void> stop() async {
    await player.stop();
    queue = [];
    index = -1;
    notifyListeners();
  }

  @override
  void dispose() {
    for (final s in _subs) {
      s.cancel();
    }
    if (AppTray.instance.onNext == next) {
      AppTray.instance.onPlayPause = AppTray.instance.onNext = null;
    }
    player.dispose();
    super.dispose();
  }
}

/// Bottom bar shown while music is loaded.
class MiniPlayer extends StatelessWidget {
  const MiniPlayer({super.key, required this.audio});
  final AudioController audio;

  @override
  Widget build(BuildContext context) => ListenableBuilder(
        listenable: audio,
        builder: (context, _) {
          final t = audio.current;
          if (t == null) return const SizedBox.shrink();
          final dur = audio.duration.inMilliseconds > 0 ? audio.duration : Duration(milliseconds: (t.duration * 1000).round());
          final p = dur.inMilliseconds > 0 ? audio.position.inMilliseconds / dur.inMilliseconds : 0.0;
          return Material(
            color: const Color(0xFF151A22),
            child: InkWell(
              onTap: () => showModalBottomSheet(
                context: context,
                isScrollControlled: true,
                useSafeArea: true,
                builder: (_) => NowPlaying(audio: audio),
              ),
              child: SafeArea(
                top: false,
                child: Column(mainAxisSize: MainAxisSize.min, children: [
                  LinearProgressIndicator(value: p.clamp(0.0, 1.0).toDouble(), minHeight: 2),
                  Padding(
                    padding: const EdgeInsets.fromLTRB(10, 6, 4, 6),
                    child: Row(children: [
                      ClipRRect(
                        borderRadius: BorderRadius.circular(5),
                        child: SizedBox(width: 44, height: 44, child: NetImage(audio.api.coverUrl(t.cover), headers: audio.api.authHeaders, placeholder: '♪')),
                      ),
                      const SizedBox(width: 10),
                      Expanded(
                        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                          Text(t.title.isNotEmpty ? t.title : t.name, maxLines: 1, overflow: TextOverflow.ellipsis),
                          Text([t.artist, t.album].where((e) => e.isNotEmpty).join(' · '),
                              maxLines: 1, overflow: TextOverflow.ellipsis, style: const TextStyle(fontSize: 12, color: Color(0xFF8B95A5))),
                        ]),
                      ),
                      if (desktopVolume) VolumeControl(player: audio.player, width: 80),
                      IconButton(icon: const Icon(Icons.skip_previous), onPressed: audio.previous),
                      IconButton(icon: Icon(audio.playing ? Icons.pause_circle_filled : Icons.play_circle_filled, size: 36), onPressed: audio.toggle),
                      IconButton(icon: const Icon(Icons.skip_next), onPressed: audio.next),
                    ]),
                  ),
                ]),
              ),
            ),
          );
        },
      );
}

/// Full-screen "now playing" sheet with seek bar and queue.
class NowPlaying extends StatelessWidget {
  const NowPlaying({super.key, required this.audio});
  final AudioController audio;
  /// "🎉 Listen together" (set by the home screen).
  static void Function(BuildContext context)? onParty;

  @override
  Widget build(BuildContext context) => ListenableBuilder(
        listenable: audio,
        builder: (context, _) {
          final t = audio.current;
          if (t == null) return const SizedBox(height: 200, child: Center(child: Text('Nothing playing')));
          final dur = audio.duration.inMilliseconds > 0 ? audio.duration : Duration(milliseconds: (t.duration * 1000).round());
          final maxMs = math.max(1, dur.inMilliseconds).toDouble();
          return DraggableScrollableSheet(
            expand: false,
            initialChildSize: .92,
            minChildSize: .5,
            maxChildSize: 1,
            builder: (context, scroll) => ListView(controller: scroll, padding: const EdgeInsets.fromLTRB(24, 8, 24, 24), children: [
              Center(
                child: ConstrainedBox(
                  constraints: const BoxConstraints(maxWidth: 360),
                  child: AspectRatio(
                    aspectRatio: 1,
                    child: ClipRRect(
                      borderRadius: BorderRadius.circular(12),
                      child: NetImage(audio.api.coverUrl(t.cover), headers: audio.api.authHeaders, placeholder: t.album),
                    ),
                  ),
                ),
              ),
              const SizedBox(height: 18),
              Text(t.title.isNotEmpty ? t.title : t.name, textAlign: TextAlign.center, style: const TextStyle(fontSize: 20, fontWeight: FontWeight.w600)),
              Text([t.artist, t.album].where((e) => e.isNotEmpty).join(' · '), textAlign: TextAlign.center, style: const TextStyle(color: Color(0xFF8B95A5))),
              const SizedBox(height: 10),
              // times sit beside the bar, so they line up with the track's ends
              Row(children: [
                SizedBox(
                  width: 48,
                  child: Text(fmtDur(audio.position.inMilliseconds / 1000),
                      maxLines: 1, softWrap: false,
                      style: const TextStyle(fontSize: 12, fontFeatures: [FontFeature.tabularFigures()])),
                ),
                Expanded(
                  child: Slider(
                    value: audio.position.inMilliseconds.clamp(0, maxMs.toInt()).toDouble(),
                    max: maxMs,
                    onChanged: (v) => audio.seek(Duration(milliseconds: v.round())),
                  ),
                ),
                SizedBox(
                  width: 48,
                  child: Text(fmtDur(dur.inMilliseconds / 1000),
                      textAlign: TextAlign.right, maxLines: 1, softWrap: false,
                      style: const TextStyle(fontSize: 12, fontFeatures: [FontFeature.tabularFigures()])),
                ),
              ]),
              // transport: always five buttons, scaled down rather than overflowing on narrow phones
              FittedBox(
                fit: BoxFit.scaleDown,
                child: Row(mainAxisSize: MainAxisSize.min, children: [
                  IconButton(
                    tooltip: switch (audio.repeat) { RepeatMode.off => 'Repeat: off', RepeatMode.all => 'Repeat: all', RepeatMode.one => 'Repeat: one' },
                    icon: Icon(audio.repeat == RepeatMode.one ? Icons.repeat_one : Icons.repeat,
                        color: audio.repeat == RepeatMode.off ? Colors.white38 : Theme.of(context).colorScheme.primary),
                    onPressed: audio.cycleRepeat,
                  ),
                  const SizedBox(width: 6),
                  IconButton(tooltip: 'Previous', iconSize: 40, icon: const Icon(Icons.skip_previous), onPressed: audio.previous),
                  const SizedBox(width: 6),
                  IconButton(iconSize: 64, icon: Icon(audio.playing ? Icons.pause_circle_filled : Icons.play_circle_filled), onPressed: audio.toggle),
                  const SizedBox(width: 6),
                  IconButton(tooltip: 'Next', iconSize: 40, icon: const Icon(Icons.skip_next), onPressed: audio.next),
                  const SizedBox(width: 6),
                  IconButton(
                    tooltip: 'Stop',
                    icon: const Icon(Icons.stop_circle_outlined, color: Colors.white70),
                    onPressed: () {
                      audio.stop();
                      Navigator.pop(context);
                    },
                  ),
                ]),
              ),
              if (desktopVolume) Center(child: VolumeControl(player: audio.player, width: 180)),
              // extras get their own row (lyrics · save · party) so they never push the transport off-screen
              Builder(builder: (context) {
                final online = !t.path.startsWith('file:');
                final extras = <Widget>[
                  if (audio.lyrics)
                    IconButton(
                      tooltip: 'Lyrics',
                      icon: const Icon(Icons.lyrics_outlined),
                      onPressed: () => Navigator.of(context).push(MaterialPageRoute(builder: (_) => LyricsView(audio: audio))),
                    ),
                  if (audio.canSave && online)
                    SaveButton(
                      api: audio.api,
                      path: t.path,
                      onSave: () async => OfflineStore.instance.downloadMusic(audio.api, [t]),
                    ),
                  if (onParty != null && online)
                    IconButton(tooltip: 'Listen together (party)', icon: const Icon(Icons.celebration_outlined), onPressed: () => onParty!(context)),
                ];
                if (extras.isEmpty) return const SizedBox.shrink();
                return Padding(
                  padding: const EdgeInsets.only(top: 2),
                  child: Wrap(alignment: WrapAlignment.center, spacing: 18, children: extras),
                );
              }),
              const Divider(height: 28),
              const Text('Queue', style: TextStyle(fontWeight: FontWeight.w600)),
              for (var i = 0; i < audio.queue.length; i++)
                Dismissible(
                  key: ValueKey('q$i|${audio.queue[i].path}|${audio.queue.length}'),
                  direction: i == audio.index ? DismissDirection.none : DismissDirection.endToStart,
                  background: Container(
                      color: Colors.red.shade900,
                      alignment: Alignment.centerRight,
                      padding: const EdgeInsets.only(right: 16),
                      child: const Icon(Icons.remove_circle_outline)),
                  onDismissed: (_) => audio.removeAt(i),
                  child: ListTile(
                    dense: true,
                    selected: i == audio.index,
                    leading: Text('${i + 1}', style: const TextStyle(color: Color(0xFF7D8696))),
                    title: Text(audio.queue[i].title.isNotEmpty ? audio.queue[i].title : audio.queue[i].name, maxLines: 1, overflow: TextOverflow.ellipsis),
                    subtitle: Text(audio.queue[i].artist, maxLines: 1),
                    trailing: i == audio.index
                        ? null
                        : IconButton(
                            tooltip: 'Remove from the queue',
                            icon: const Icon(Icons.close, size: 18, color: Color(0xFF7D8696)),
                            onPressed: () => audio.removeAt(i)),
                    onTap: () => audio.jump(i),
                  ),
                ),
            ]),
          );
        },
      );
}
