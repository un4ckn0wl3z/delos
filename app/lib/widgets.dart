import 'dart:io';

import 'package:cached_network_image/cached_network_image.dart';
import 'package:flutter/material.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'fast_scroll.dart';
import 'img_cache.dart';

/// "📄 File names": the original file name under every title, to check what TMDB / the tags matched.
class RawNames {
  static final on = ValueNotifier<bool>(false);
  static Future<void> init() async {
    try {
      on.value = (await SharedPreferences.getInstance()).getBool('rawNames') ?? false;
    } catch (_) {}
  }

  static Future<void> toggle() async {
    on.value = !on.value;
    try {
      await (await SharedPreferences.getInstance()).setBool('rawNames', on.value);
    } catch (_) {}
  }

  static String tmdb(int id) => id > 0 ? 'TMDB #$id' : 'not matched on TMDB';
}

class RawNamesButton extends StatelessWidget {
  const RawNamesButton({super.key});
  @override
  Widget build(BuildContext context) => ValueListenableBuilder<bool>(
        valueListenable: RawNames.on,
        builder: (context, on, _) => IconButton(
          tooltip: on ? 'Hide file names' : 'Show the original file names (and the TMDB match)',
          isSelected: on,
          icon: const Icon(Icons.description_outlined),
          selectedIcon: Icon(Icons.description, color: Theme.of(context).colorScheme.primary),
          onPressed: RawNames.toggle,
        ),
      );
}

/// Small monospace file name(s), only while "File names" is on.
class RawText extends StatelessWidget {
  const RawText(this.text, {super.key, this.maxLines = 3});
  final String text;
  final int maxLines;
  @override
  Widget build(BuildContext context) => ValueListenableBuilder<bool>(
        valueListenable: RawNames.on,
        builder: (context, on, _) => on && text.isNotEmpty
            ? Text(text, maxLines: maxLines, overflow: TextOverflow.ellipsis, style: const TextStyle(fontSize: 10.5, fontFamily: 'monospace', color: Color(0xFF7D8696), height: 1.3))
            : const SizedBox.shrink(),
      );
}

/// "first.name.mkv +2 more"
String rawOf(Iterable<String> names, [String extra = '']) {
  final l = names.toSet().toList();
  final s = l.isEmpty ? '' : '${l.first}${l.length > 1 ? ' +${l.length - 1} more' : ''}';
  return extra.isEmpty ? s : '$s\n$extra';
}

/// Network image with optional auth headers and a text placeholder.
class NetImage extends StatelessWidget {
  const NetImage(this.url, {super.key, this.headers, this.placeholder = '', this.fit = BoxFit.cover});
  final String url;
  final Map<String, String>? headers;
  final String placeholder;
  final BoxFit fit;

  @override
  Widget build(BuildContext context) {
    final ph = Container(
      color: const Color(0xFF1A2029),
      alignment: Alignment.center,
      padding: const EdgeInsets.all(8),
      child: Text(placeholder,
          textAlign: TextAlign.center, maxLines: 4, overflow: TextOverflow.ellipsis,
          style: const TextStyle(color: Color(0xFF8B95A5), fontSize: 12)),
    );
    final src = PicCache.of(url, headers: headers);
    if (src == null) {
      if (url.isEmpty) return ph;
      // artwork on this device (offline library)
      return Image.file(File(url), fit: fit, errorBuilder: (_, __, ___) => ph);
    }
    // kept on this device per server (img_cache.dart): shown from the disk after the first time
    return CachedNetworkImage(
      imageUrl: src.url,
      cacheKey: src.key,
      httpHeaders: src.headers,
      cacheManager: src.cache,
      fit: fit,
      fadeInDuration: const Duration(milliseconds: 120),
      fadeOutDuration: Duration.zero,
      placeholder: (_, __) => ph,
      errorWidget: (_, __, ___) => ph,
    );
  }
}

/// Where a video plays from: green LOCAL (this device) or blue STREAM (server).
class SourceBadge extends StatelessWidget {
  const SourceBadge({super.key, required this.local, required this.text});
  final bool local;
  final String text;
  @override
  Widget build(BuildContext context) => Container(
        padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
        decoration: BoxDecoration(
          color: (local ? const Color(0xFF1F9D63) : const Color(0xFF2B6FD6)).withValues(alpha: .9),
          borderRadius: BorderRadius.circular(10),
        ),
        child: Row(mainAxisSize: MainAxisSize.min, children: [
          Icon(local ? Icons.offline_pin : Icons.cloud_outlined, size: 13, color: Colors.white),
          const SizedBox(width: 4),
          Text(text, style: const TextStyle(color: Colors.white, fontSize: 11, fontWeight: FontWeight.w600, letterSpacing: .3)),
        ]),
      );
}

class ProgressStrip extends StatelessWidget {
  const ProgressStrip(this.value, {super.key});
  final double value;
  @override
  Widget build(BuildContext context) => value <= 0
      ? const SizedBox.shrink()
      : Align(
          alignment: Alignment.bottomCenter,
          child: LinearProgressIndicator(value: value, minHeight: 4, backgroundColor: Colors.black45),
        );
}

/// Poster (2:3), square (album) or wide (16:9) card with title and subtitle.
class PosterCard extends StatelessWidget {
  const PosterCard({
    super.key,
    required this.title,
    this.subtitle = '',
    this.image = '',
    this.headers,
    this.aspect = 2 / 3,
    this.progress = 0,
    this.badge = '',
    this.round = false,
    this.raw = '',
    this.done = false,
    required this.onTap,
    this.onLongPress,
  });
  final String title, subtitle, image, badge;
  /// ✓ in the corner: watched
  final bool done;
  /// original file name(s), shown while "File names" is on
  final String raw;
  final Map<String, String>? headers;
  final double aspect, progress;
  final bool round;
  final VoidCallback onTap;
  final VoidCallback? onLongPress;

  @override
  Widget build(BuildContext context) {
    return InkWell(
      onTap: onTap,
      onLongPress: onLongPress,
      onSecondaryTap: onLongPress, // right-click on desktop
      borderRadius: BorderRadius.circular(8),
      child: Column(crossAxisAlignment: CrossAxisAlignment.start, mainAxisSize: MainAxisSize.min, children: [
        AspectRatio(
          aspectRatio: aspect,
          child: ClipRRect(
            borderRadius: BorderRadius.circular(round ? 999 : 8),
            child: Stack(fit: StackFit.expand, children: [
              NetImage(image, headers: headers, placeholder: title),
              ProgressStrip(progress),
              if (done) const Positioned(top: 6, left: 6, child: DoneDot()),
              if (badge.isNotEmpty)
                Positioned(
                  top: 6,
                  right: 6,
                  child: Container(
                    padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 1),
                    decoration: BoxDecoration(color: Colors.black87, borderRadius: BorderRadius.circular(6)),
                    child: Text(badge, style: const TextStyle(fontSize: 11, color: Colors.white)),
                  ),
                ),
            ]),
          ),
        ),
        const SizedBox(height: 6),
        Text(title, maxLines: 2, overflow: TextOverflow.ellipsis, style: const TextStyle(fontSize: 13.5, height: 1.25)),
        if (subtitle.isNotEmpty)
          Text(subtitle, maxLines: 1, overflow: TextOverflow.ellipsis, style: const TextStyle(fontSize: 12, color: Color(0xFF7D8696))),
        if (raw.isNotEmpty) RawText(raw, maxLines: 2),
      ]),
    );
  }
}

/// Responsive grid of cards.
class CardGrid extends StatefulWidget {
  const CardGrid({super.key, required this.children, this.minWidth = 140, this.aspect = 2 / 3, this.shrink = false, this.labels});
  final List<Widget> children;
  final double minWidth, aspect;
  /// Inside another scroll view (sized to its content, not scrollable itself).
  final bool shrink;

  /// Each card's letter when the grid is in alphabetical order: an A–Z rail (fast_scroll.dart).
  final List<String>? labels;

  @override
  State<CardGrid> createState() => _CardGridState();
}

class _CardGridState extends State<CardGrid> {
  final _scroll = ScrollController();

  @override
  void dispose() {
    _scroll.dispose();
    super.dispose();
  }

  List<Widget> get children => widget.children;
  double get minWidth => widget.minWidth;
  double get aspect => widget.aspect;
  bool get shrink => widget.shrink;

  @override
  Widget build(BuildContext context) => ValueListenableBuilder<bool>(
      valueListenable: RawNames.on,
      builder: (context, raw, _) => LayoutBuilder(builder: (context, box) {
        final cols = (box.maxWidth / (minWidth + 14)).floor().clamp(2, 10);
        final w = (box.maxWidth - 32 - (cols - 1) * 14) / cols;
        final grid = GridView.builder(
          controller: shrink ? null : _scroll,
          shrinkWrap: shrink,
          physics: shrink ? const NeverScrollableScrollPhysics() : null,
          padding: EdgeInsets.fromLTRB(16, 12, 16, shrink ? 16 : 96),
          gridDelegate: SliverGridDelegateWithFixedCrossAxisCount(
            crossAxisCount: cols,
            crossAxisSpacing: 14,
            mainAxisSpacing: 16,
            mainAxisExtent: w / aspect + 54 + (raw ? 28 : 0), // room for two lines of file name
          ),
          itemCount: children.length,
          itemBuilder: (_, i) => children[i],
        );
        return shrink ? grid : FastScroll(controller: _scroll, count: children.length, labels: widget.labels, child: grid);
      }));
}

/// 1234 → "1,234".
String fmtCount(int n) => n.toString().replaceAllMapped(RegExp(r'\B(?=(\d{3})+(?!\d))'), (_) => ',');

/// "130 films" — "12 of 130 films" while searching or filtering (· [extra]).
String countText(int shown, int total, String one, String many, [String extra = '']) =>
    '${shown != total ? '${fmtCount(shown)} of ' : ''}${fmtCount(total)} ${total == 1 ? one : many}${extra.isNotEmpty ? ' · $extra' : ''}';

/// How many there are, above a list.
class CountLine extends StatelessWidget {
  const CountLine(this.shown, this.total, this.one, this.many, {super.key, this.extra = ''});
  final int shown, total;
  final String one, many, extra;
  @override
  Widget build(BuildContext context) => Padding(
        padding: const EdgeInsets.fromLTRB(16, 2, 16, 2),
        child: Align(
          alignment: Alignment.centerLeft,
          child: Text(countText(shown, total, one, many, extra), style: const TextStyle(fontSize: 12, color: Color(0xFF7D8696))),
        ),
      );
}

class SectionTitle extends StatelessWidget {
  const SectionTitle(this.text, {super.key, this.onMore});
  final String text;
  final VoidCallback? onMore;
  @override
  Widget build(BuildContext context) => Padding(
        padding: const EdgeInsets.fromLTRB(16, 20, 8, 8),
        child: Row(children: [
          Expanded(child: Text(text, style: const TextStyle(fontSize: 17, fontWeight: FontWeight.w600))),
          if (onMore != null) TextButton(onPressed: onMore, child: const Text('See all')),
        ]),
      );
}

class HRow extends StatelessWidget {
  const HRow({super.key, required this.children, this.itemWidth = 130, this.aspect = 2 / 3});
  final List<Widget> children;
  final double itemWidth, aspect;
  @override
  Widget build(BuildContext context) => SizedBox(
        height: itemWidth / aspect + 56,
        child: ListView.separated(
          scrollDirection: Axis.horizontal,
          padding: const EdgeInsets.symmetric(horizontal: 16),
          itemCount: children.length,
          separatorBuilder: (_, __) => const SizedBox(width: 12),
          itemBuilder: (_, i) => SizedBox(width: itemWidth, child: children[i]),
        ),
      );
}

class Chips extends StatelessWidget {
  const Chips(this.labels, {super.key, this.onTap});
  final List<String> labels;
  final void Function(String)? onTap;
  @override
  Widget build(BuildContext context) => Wrap(spacing: 6, runSpacing: 6, children: [
        for (final g in labels)
          ActionChip(
            label: Text(g, style: const TextStyle(fontSize: 12)),
            visualDensity: VisualDensity.compact,
            onPressed: onTap == null ? null : () => onTap!(g),
          ),
      ]);
}

String fmtDur(double secs) {
  final t = secs.isNaN || secs < 0 ? 0 : secs.floor();
  final h = t ~/ 3600, m = (t % 3600) ~/ 60, s = t % 60;
  final ss = s.toString().padLeft(2, '0');
  return h > 0 ? '$h:${m.toString().padLeft(2, '0')}:$ss' : '$m:$ss';
}


enum RolePillKind { role, guest, admin }

/// "🏷 Family" / "Guest" / "Admin": the user's role (it decides which libraries they see).
class RolePill extends StatelessWidget {
  const RolePill(this.name, {super.key, this.kind = RolePillKind.role, this.small = false});
  final String name;
  final RolePillKind kind;
  final bool small;
  @override
  Widget build(BuildContext context) {
    final (bg, fg) = switch (kind) {
      RolePillKind.admin => (const Color(0xFF4A3A1C), const Color(0xFFFFCF7A)),
      RolePillKind.guest => (const Color(0x17FFFFFF), const Color(0xFFAAB3C0)),
      RolePillKind.role => (const Color(0x2EA078FF), const Color(0xFFCDB6FF)),
    };
    return Container(
      padding: EdgeInsets.symmetric(horizontal: small ? 6 : 8, vertical: small ? 1 : 2),
      decoration: BoxDecoration(color: bg, borderRadius: BorderRadius.circular(99)),
      child: Text(kind == RolePillKind.role ? '🏷 $name' : name,
          style: TextStyle(fontSize: small ? 9.5 : 11, fontWeight: FontWeight.w600, color: fg), maxLines: 1, overflow: TextOverflow.ellipsis),
    );
  }
}

/// The body of a menu sheet: inside the system bars, and scrollable when the list is taller
/// than the screen (a long-press menu on a short phone), so the last items stay reachable.
/// Use with `isScrollControlled: true, useSafeArea: true` so the sheet may grow past the
/// default 9/16 of the screen.
class SheetBody extends StatelessWidget {
  const SheetBody({super.key, required this.child});
  final Widget child;
  @override
  Widget build(BuildContext context) => SafeArea(top: false, child: SingleChildScrollView(child: child));
}

/// The green ✓ of something watched.
class DoneDot extends StatelessWidget {
  const DoneDot({super.key, this.size = 22});
  final double size;
  @override
  Widget build(BuildContext context) => Container(
        width: size,
        height: size,
        decoration: const BoxDecoration(color: Color(0xFF2F9E5B), shape: BoxShape.circle, boxShadow: [BoxShadow(color: Colors.black54, blurRadius: 6)]),
        child: Icon(Icons.check, size: size * .68, color: Colors.white),
      );
}
