import 'dart:async';
import 'dart:io';

import 'package:flutter/foundation.dart';
import 'package:flutter/gestures.dart';
import 'package:flutter/material.dart';
import 'package:media_kit/media_kit.dart';

import 'settings.dart';

/// Desktops get the app's own volume (phones use their volume buttons).
bool get desktopVolume => !kIsWeb && (Platform.isWindows || Platform.isLinux || Platform.isMacOS);

/// Starts [p] at the remembered volume and remembers changes (slider, keys, remote).
/// Films and music keep their own level.
StreamSubscription<double> rememberVolume(Player p, Settings? s, {required bool music}) {
  if (desktopVolume && s != null) p.setVolume(music ? s.musicVolume : s.videoVolume);
  return p.stream.volume.listen((v) {
    if (!desktopVolume || s == null) return;
    if (music) {
      s.musicVolume = v;
    } else {
      s.videoVolume = v;
    }
  });
}

/// Mute button + slider. The mouse wheel over it turns the volume up / down.
class VolumeControl extends StatefulWidget {
  const VolumeControl({super.key, required this.player, this.color, this.width = 96});
  final Player player;
  final Color? color;
  final double width;

  @override
  State<VolumeControl> createState() => _VolumeControlState();
}

class _VolumeControlState extends State<VolumeControl> {
  double _beforeMute = 100;

  void _set(double v) => widget.player.setVolume(v.clamp(0, 100).toDouble());

  void _toggleMute(double v) {
    if (v > 0) {
      _beforeMute = v;
      _set(0);
    } else {
      _set(_beforeMute > 0 ? _beforeMute : 100);
    }
  }

  @override
  Widget build(BuildContext context) => StreamBuilder<double>(
        stream: widget.player.stream.volume,
        initialData: widget.player.state.volume,
        builder: (context, snap) {
          final v = (snap.data ?? 100).clamp(0, 100).toDouble();
          final c = widget.color ?? IconTheme.of(context).color;
          // no keyboard focus: the player's own keys (space, arrows, M) keep working
          return ExcludeFocus(
            child: Listener(
            onPointerSignal: (e) {
              if (e is PointerScrollEvent) _set(v + (e.scrollDelta.dy < 0 ? 5 : -5));
            },
            child: Row(mainAxisSize: MainAxisSize.min, children: [
              IconButton(
                tooltip: v == 0 ? 'Unmute' : 'Mute (${v.round()}%)',
                icon: Icon(v == 0 ? Icons.volume_off : (v < 50 ? Icons.volume_down : Icons.volume_up), color: c),
                onPressed: () => _toggleMute(v),
              ),
              SizedBox(
                width: widget.width,
                child: SliderTheme(
                  data: SliderTheme.of(context).copyWith(
                    trackHeight: 3,
                    thumbShape: const RoundSliderThumbShape(enabledThumbRadius: 6),
                    overlayShape: const RoundSliderOverlayShape(overlayRadius: 12),
                    activeTrackColor: c,
                    thumbColor: c,
                    inactiveTrackColor: (c ?? Colors.white).withValues(alpha: .25),
                  ),
                  child: Slider(value: v, max: 100, onChanged: _set),
                ),
              ),
            ]),
          ),
          );
        },
      );
}
