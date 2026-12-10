import 'package:flutter/material.dart';

/// Long lists in the app (songs, artists, films, series): a scroll bar to drag, and where the
/// list is in alphabetical order an A–Z rail down the right side — touch or slide along it to
/// jump to a letter (a bubble shows which). Lists build only what shows, so they stay smooth
/// however long; this is for getting around them.
class FastScroll extends StatefulWidget {
  const FastScroll({super.key, required this.controller, required this.count, required this.child, this.labels});
  final ScrollController controller;
  final int count;

  /// The letter of each item, in list order (indexLetter); '' = none (series on top of films).
  /// Null: no rail, only the scroll bar.
  final List<String>? labels;
  final Widget child;

  @override
  State<FastScroll> createState() => _FastScrollState();
}

/// The letter a title files under: A–Z, a Thai consonant (past a leading vowel), else '#'.
String indexLetter(String s) {
  final runes = s.trim().runes.toList();
  if (runes.isEmpty) return '#';
  var r = runes.first;
  if (r >= 0x0E40 && r <= 0x0E44 && runes.length > 1) r = runes[1]; // เ แ โ ใ ไ come before the consonant
  if (r >= 0x0E01 && r <= 0x0E2E) return String.fromCharCode(r);
  final c = String.fromCharCode(r).toUpperCase();
  return RegExp('^[A-Z]\$').hasMatch(c) ? c : '#';
}

class _FastScrollState extends State<FastScroll> {
  List<(String, int)> _letters = const []; // letter, its first item
  List<String>? _for;
  String? _bubble;

  void _index() {
    final l = widget.labels;
    if (identical(l, _for)) return;
    _for = l;
    final out = <(String, int)>[];
    final seen = <String>{};
    for (var i = 0; l != null && i < l.length; i++) {
      if (l[i].isNotEmpty && seen.add(l[i])) out.add((l[i], i));
    }
    _letters = out;
  }

  void _jumpTo(int i) {
    final c = widget.controller;
    if (!c.hasClients || widget.count == 0) return;
    final p = c.position;
    // the items are about the same height: their share of the whole length
    final at = (p.maxScrollExtent + p.viewportDimension) * i / widget.count;
    c.jumpTo(at.clamp(0.0, p.maxScrollExtent));
  }

  void _at(double y, double h) {
    if (_letters.isEmpty) return;
    final k = (y / h * _letters.length).floor().clamp(0, _letters.length - 1);
    final (letter, i) = _letters[k];
    if (letter != _bubble) {
      setState(() => _bubble = letter);
      _jumpTo(i);
    }
  }

  void _done() {
    if (_bubble != null) setState(() => _bubble = null);
  }

  @override
  Widget build(BuildContext context) {
    _index();
    final rail = widget.labels != null && widget.count >= 40 && _letters.length >= 3;
    if (!rail) {
      return Scrollbar(
        controller: widget.controller,
        interactive: true, // drag the thumb to get around fast
        thickness: widget.count >= 40 ? 8 : null,
        radius: const Radius.circular(4),
        child: widget.child,
      );
    }
    final dim = Theme.of(context).colorScheme.primary;
    return Stack(children: [
      Padding(padding: const EdgeInsets.only(right: 14), child: widget.child),
      Positioned(
        right: 0,
        top: 6,
        bottom: 6,
        width: 24,
        child: LayoutBuilder(builder: (context, box) {
          final h = box.maxHeight;
          // as many letters as fit; the rest are passed over in between (sliding still reaches them)
          final fit = (h / 15).floor().clamp(1, _letters.length);
          final step = _letters.length / fit;
          final shown = [for (var k = 0; k < fit; k++) _letters[(k * step).floor()].$1];
          return GestureDetector(
            behavior: HitTestBehavior.opaque,
            onTapDown: (d) => _at(d.localPosition.dy, h),
            onTapUp: (_) => _done(),
            onVerticalDragStart: (d) => _at(d.localPosition.dy, h),
            onVerticalDragUpdate: (d) => _at(d.localPosition.dy, h),
            onVerticalDragEnd: (_) => _done(),
            onVerticalDragCancel: _done,
            child: Column(mainAxisAlignment: MainAxisAlignment.spaceEvenly, children: [
              for (final l in shown)
                Text(l, style: TextStyle(fontSize: 10.5, fontWeight: FontWeight.w600, color: l == _bubble ? dim : const Color(0xFF8A93A3))),
            ]),
          );
        }),
      ),
      if (_bubble != null)
        Center(
          child: IgnorePointer(
            child: Container(
              width: 76,
              height: 76,
              alignment: Alignment.center,
              decoration: BoxDecoration(color: Colors.black.withValues(alpha: 0.75), borderRadius: BorderRadius.circular(16)),
              child: Text(_bubble!, style: const TextStyle(fontSize: 36, fontWeight: FontWeight.w600, color: Colors.white)),
            ),
          ),
        ),
    ]);
  }
}
