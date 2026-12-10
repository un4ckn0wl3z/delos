import 'dart:async';

import 'package:flutter/material.dart';
import 'package:media_kit/media_kit.dart';

/// The player's Stats (i, or Quality → Stats): how a video plays — direct or transcoded and
/// why, the picture and its decoder, frames shown and dropped, what is loaded ahead, the
/// download speed and bitrate. The player (mpv) keeps these numbers anyway; they are only read,
/// once a second, while the box shows — nothing at all while it doesn't.
class PlayerStats {
  PlayerStats(this.player);
  final Player player;
  final values = ValueNotifier<Map<String, String>>(const {});
  Timer? _timer;

  static const _props = [
    'video-codec', 'hwdec-current', 'estimated-vf-fps', 'container-fps', 'frame-drop-count', 'decoder-frame-drop-count',
    'demuxer-cache-duration', 'cache-speed', 'video-bitrate', 'audio-bitrate', 'audio-codec-name', 'audio-params/channel-count',
    'width', 'height', 'video-params/pixelformat',
  ];

  bool get on => _timer != null;

  void start() {
    stop();
    _read();
    _timer = Timer.periodic(const Duration(seconds: 1), (_) => _read());
  }

  void stop() {
    _timer?.cancel();
    _timer = null;
  }

  void dispose() {
    stop();
    values.dispose();
  }

  Future<void> _read() async {
    final p = player.platform;
    if (p is! NativePlayer) return;
    final got = await Future.wait([
      for (final k in _props) p.getProperty(k).catchError((_) => ''),
    ]);
    if (_timer == null) return;
    values.value = {for (var i = 0; i < _props.length; i++) _props[i]: got[i]};
  }
}

String _mbps(double bits) => bits >= 1e6 ? '${(bits / 1e6).toStringAsFixed(1)} Mbps' : '${(bits / 1e3).round()} kbps';

/// The box itself, top left. [mode] / [source]: what the player screen knows (the server's
/// probe, the way it chose to play).
class PlayerStatsBox extends StatelessWidget {
  const PlayerStatsBox({super.key, required this.stats, required this.mode, required this.source, required this.onClose});
  final PlayerStats stats;
  final String mode, source;
  final VoidCallback onClose;

  @override
  Widget build(BuildContext context) => ValueListenableBuilder<Map<String, String>>(
        valueListenable: stats.values,
        builder: (context, v, _) {
          double n(String k) => double.tryParse(v[k] ?? '') ?? 0;
          final rows = <(String, String)>[('Mode', mode), if (source.isNotEmpty) ('Source', source)];
          if (v.isNotEmpty) {
            final hw = v['hwdec-current'] ?? '';
            rows.add(('Picture',
                '${v['width']}×${v['height']} ${v['video-codec'] ?? ''} ${v['video-params/pixelformat'] ?? ''} · ${hw.isEmpty || hw == 'no' ? 'CPU decode' : 'GPU decode ($hw)'}'));
            final ch = v['audio-params/channel-count'] ?? '';
            rows.add(('Audio', '${v['audio-codec-name'] ?? ''}${ch.isNotEmpty ? ' ${ch}ch' : ''}${n('audio-bitrate') > 0 ? ' · ${_mbps(n('audio-bitrate'))}' : ''}'));
            final drops = n('frame-drop-count') + n('decoder-frame-drop-count');
            rows.add(('Frames',
                '${n('estimated-vf-fps') > 0 ? n('estimated-vf-fps').toStringAsFixed(1) : '—'} fps${n('container-fps') > 0 ? ' (file ${n('container-fps').toStringAsFixed(3)})' : ''} · dropped ${drops.round()}'));
            rows.add(('Ahead', '${n('demuxer-cache-duration').toStringAsFixed(1)} s loaded'));
            rows.add(('Download', '${_mbps(n('cache-speed') * 8)}${n('video-bitrate') > 0 ? ' · video ${_mbps(n('video-bitrate'))}' : ''}'));
          }
          return Container(
            constraints: const BoxConstraints(maxWidth: 520),
            padding: const EdgeInsets.fromLTRB(10, 8, 6, 8),
            decoration: BoxDecoration(color: const Color(0xB80A0C10), borderRadius: BorderRadius.circular(8), border: Border.all(color: const Color(0x1FFFFFFF))),
            child: Row(crossAxisAlignment: CrossAxisAlignment.start, mainAxisSize: MainAxisSize.min, children: [
              Flexible(
                child: DefaultTextStyle(
                  style: const TextStyle(fontSize: 11.5, height: 1.45, color: Color(0xFFE6E9EF), fontFamily: 'monospace'),
                  child: Table(
                    defaultColumnWidth: const IntrinsicColumnWidth(),
                    columnWidths: const {1: FlexColumnWidth()},
                    children: [
                      for (final (k, val) in rows)
                        TableRow(children: [
                          Padding(padding: const EdgeInsets.only(right: 10), child: Text(k, style: const TextStyle(color: Color(0xFF8A93A3)))),
                          Text(val),
                        ]),
                    ],
                  ),
                ),
              ),
              InkWell(onTap: onClose, child: const Padding(padding: EdgeInsets.all(2), child: Icon(Icons.close, size: 15, color: Color(0xFFAAB2BF)))),
            ]),
          );
        },
      );
}
