import 'package:flutter/material.dart';

import '../util.dart';
import 'store.dart';

/// Picking several offline things at once: Select, tap what to remove (or Select all), Remove.
class OfflineSelection extends ChangeNotifier {
  final ids = <String>{};
  bool on = false;

  void start() {
    on = true;
    notifyListeners();
  }

  void stop() {
    on = false;
    ids.clear();
    notifyListeners();
  }

  bool has(Iterable<OfflineItem> its) => its.isNotEmpty && its.every((i) => ids.contains(i.id));

  /// A card or row stands for one or more items (a series' episodes, an album's songs).
  void toggle(Iterable<OfflineItem> its) {
    if (has(its)) {
      ids.removeAll(its.map((i) => i.id));
    } else {
      ids.addAll(its.map((i) => i.id));
    }
    notifyListeners();
  }

  void all(Iterable<OfflineItem> its, bool select) {
    select ? ids.addAll(its.map((i) => i.id)) : ids.clear();
    notifyListeners();
  }

  List<OfflineItem> picked(Iterable<OfflineItem> from) => from.where((i) => ids.contains(i.id)).toList();
}

/// A card / row with its tick while selecting.
Widget selectable({required bool selecting, required bool selected, required Widget child, double radius = 8}) {
  if (!selecting) return child;
  return Stack(children: [
    child,
    if (selected)
      Positioned.fill(
        child: IgnorePointer(
          child: DecoratedBox(
            decoration: BoxDecoration(
              color: const Color(0x334A9EFF),
              border: Border.all(color: const Color(0xFF4A9EFF), width: 2),
              borderRadius: BorderRadius.circular(radius),
            ),
          ),
        ),
      ),
    Positioned(
      top: 6,
      left: 6,
      child: IgnorePointer(
        child: Container(
          decoration: const BoxDecoration(color: Colors.black54, shape: BoxShape.circle),
          child: Icon(selected ? Icons.check_circle : Icons.radio_button_unchecked, color: selected ? const Color(0xFF4A9EFF) : Colors.white70, size: 24),
        ),
      ),
    ),
  ]);
}

/// The bar while selecting: how many, Select all / none, Remove.
class SelectBar extends StatelessWidget {
  const SelectBar({super.key, required this.sel, required this.items, required this.files});
  final OfflineSelection sel;
  /// everything that can be picked here
  final List<OfflineItem> items;
  /// the user's own files (deleted from the device) rather than downloads (they stay on the server)
  final bool files;

  @override
  Widget build(BuildContext context) {
    final picked = sel.picked(items);
    final size = picked.fold<int>(0, (s, i) => s + i.size);
    final allOn = picked.length == items.length && items.isNotEmpty;
    return Material(
      color: const Color(0xFF1A2230),
      child: Padding(
        padding: const EdgeInsets.fromLTRB(4, 4, 8, 4),
        child: Row(children: [
          IconButton(tooltip: 'Done', icon: const Icon(Icons.close), onPressed: sel.stop),
          Expanded(
            child: Text(picked.isEmpty ? 'Tap to select' : '${picked.length} selected · ${fmtSize(size)}',
                maxLines: 1, overflow: TextOverflow.ellipsis, style: const TextStyle(fontWeight: FontWeight.w600)),
          ),
          TextButton(onPressed: items.isEmpty ? null : () => sel.all(items, !allOn), child: Text(allOn ? 'Select none' : 'Select all')),
          const SizedBox(width: 4),
          FilledButton.icon(
            style: FilledButton.styleFrom(backgroundColor: Colors.redAccent),
            onPressed: picked.isEmpty ? null : () => removePicked(context, sel, picked, files: files),
            icon: const Icon(Icons.delete_outline),
            label: Text(files ? 'Delete' : 'Remove'),
          ),
        ]),
      ),
    );
  }
}

Future<void> removePicked(BuildContext context, OfflineSelection sel, List<OfflineItem> picked, {required bool files}) async {
  final size = fmtSize(picked.fold<int>(0, (s, i) => s + i.size));
  final ok = await showDialog<bool>(
    context: context,
    builder: (ctx) => AlertDialog(
      title: Text(files ? 'Delete ${picked.length} file${picked.length > 1 ? 's' : ''}?' : 'Remove ${picked.length} from this device?'),
      content: Text(files
          ? 'They will be deleted from your folders on this device ($size). This cannot be undone.'
          : 'Frees $size — they stay on the server, and can be saved again.'),
      actions: [
        TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Cancel')),
        FilledButton(
            style: FilledButton.styleFrom(backgroundColor: Colors.redAccent),
            onPressed: () => Navigator.pop(ctx, true),
            child: Text(files ? 'Delete' : 'Remove')),
      ],
    ),
  );
  if (ok != true) return;
  final store = OfflineStore.instance;
  for (final it in picked) {
    await store.remove(it);
  }
  sel.stop();
  if (context.mounted) {
    ScaffoldMessenger.maybeOf(context)?.showSnackBar(SnackBar(content: Text('${files ? 'Deleted' : 'Removed'} ${picked.length} · $size freed')));
  }
}
