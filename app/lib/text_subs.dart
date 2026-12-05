import 'package:flutter/material.dart';
import 'package:media_kit/media_kit.dart';

/// Text subtitles (SRT and other text mpv shows as plain lines), drawn by us instead of
/// media_kit's SubtitleView: that one takes its padding once, when it is first built, so moving
/// the subtitles up (or turning the phone) only showed on the next film — and from the height
/// the player had then. [bottom] here is used on every frame.
class TextSubs extends StatelessWidget {
  const TextSubs({super.key, required this.player, required this.style, required this.bottom});
  final Player player;
  final TextStyle style;
  final double bottom; // px from the bottom of the player

  @override
  Widget build(BuildContext context) => IgnorePointer(
        child: StreamBuilder<List<String>>(
          stream: player.stream.subtitle,
          initialData: player.state.subtitle,
          builder: (context, snap) {
            final text = [
              for (final line in snap.data ?? const <String>[])
                if (line.trim().isNotEmpty) line.trim(),
            ].join('\n');
            if (text.isEmpty) return const SizedBox.shrink();
            return Padding(
              padding: EdgeInsets.fromLTRB(24, 0, 24, bottom),
              child: Align(
                alignment: Alignment.bottomCenter,
                child: Text(text, style: style, textAlign: TextAlign.center, textScaler: const TextScaler.linear(1)),
              ),
            );
          },
        ),
      );
}
