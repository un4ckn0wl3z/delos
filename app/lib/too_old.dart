import 'package:flutter/material.dart';

import 'settings.dart';
import 'update.dart';

/// A server that turns this app away for being older than its admin allows (HTTP 426, see
/// minclient.go): a screen over the app saying so, with Update (the usual update check).
class TooOld {
  /// The server's message, while it shows.
  static final message = ValueNotifier<String?>(null);
  static DateTime? _snoozed;

  /// Called by Api for a 426 answer.
  static void report(String msg) {
    final s = _snoozed;
    if (s != null && DateTime.now().difference(s) < const Duration(minutes: 10)) return;
    message.value = msg;
  }

  static void _later() {
    _snoozed = DateTime.now();
    message.value = null;
  }
}

/// The app's navigator, for the update dialog from above it.
final appNavigator = GlobalKey<NavigatorState>();

class TooOldGate extends StatelessWidget {
  const TooOldGate({super.key, required this.settings, required this.child});
  final Settings settings;
  final Widget child;

  @override
  Widget build(BuildContext context) => ValueListenableBuilder<String?>(
        valueListenable: TooOld.message,
        builder: (context, msg, _) => msg == null
            ? child
            : Stack(children: [
                child,
                Positioned.fill(
                  child: Material(
                    color: Colors.black.withValues(alpha: 0.85),
                    child: Center(
                      child: ConstrainedBox(
                        constraints: const BoxConstraints(maxWidth: 420),
                        child: Card(
                          margin: const EdgeInsets.all(24),
                          child: Padding(
                            padding: const EdgeInsets.all(20),
                            child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.start, children: [
                              const Row(children: [
                                Icon(Icons.system_update, size: 28),
                                SizedBox(width: 12),
                                Text('Update Delos', style: TextStyle(fontSize: 20, fontWeight: FontWeight.w600)),
                              ]),
                              const SizedBox(height: 12),
                              Text(msg),
                              const SizedBox(height: 6),
                              Text('This app: $appVersion', style: const TextStyle(fontSize: 12, color: Color(0xFF7D8696))),
                              const SizedBox(height: 16),
                              Row(mainAxisAlignment: MainAxisAlignment.end, children: [
                                TextButton(onPressed: TooOld._later, child: const Text('Not now')),
                                const SizedBox(width: 8),
                                FilledButton.icon(
                                  icon: const Icon(Icons.download),
                                  label: const Text('Update'),
                                  onPressed: () {
                                    final c = appNavigator.currentContext;
                                    TooOld._later();
                                    if (c != null) checkForUpdate(c, settings, manual: true);
                                  },
                                ),
                              ]),
                            ]),
                          ),
                        ),
                      ),
                    ),
                  ),
                ),
              ]),
      );
}
