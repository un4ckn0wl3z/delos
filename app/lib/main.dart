import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:media_kit/media_kit.dart';

import 'api.dart';
import 'apply_update.dart';
import 'autotest.dart';
import 'crash.dart';
import 'discord.dart';
import 'dlna/dlna_host.dart';
import 'fullscreen.dart';
import 'offline/offline_home.dart';
import 'offline/store.dart';
import 'screens/home_screen.dart';
import 'screens/login_screen.dart';
import 'settings.dart';
import 'single_instance.dart';
import 'too_old.dart';
import 'tray.dart';
import 'widgets.dart';

Future<void> main(List<String> args) async {
  // Windows self-update: this is the new Delos copying itself over the install (no window)
  if (args.contains(applyUpdateFlag)) await applyUpdate(args);
  WidgetsFlutterBinding.ensureInitialized();
  await CrashReporter.instance.init();
  // desktop: one Delos at a time — a second start brings the running one forward and quits
  if (!await SingleInstance.claim(onShow: () => AppTray.instance.show())) exit(0);
  MediaKit.ensureInitialized();
  final settings = await Settings.load();
  await RawNames.init();
  await AutoTest.load(settings);
  try {
    await OfflineStore.init(settings).timeout(const Duration(seconds: 5));
  } catch (e) {
    debugPrint('offline store: $e');
  }
  DiscordPresence.instance.init(settings);
  // tray mode (desktop): never hold up app start for it
  await AppTray.instance.init(settings).timeout(const Duration(seconds: 3), onTimeout: () {});
  // DLNA server for TVs (Windows); never hold up app start for it
  DlnaHost.instance.init(settings).catchError((Object e) => debugPrint('dlna: $e'));
  runApp(StreamMkvApp(settings: settings));
  // back in full screen if the app was closed that way (after the window is up)
  WidgetsBinding.instance.addPostFrameCallback((_) => AppFullscreen.instance.restore().catchError((Object e) => debugPrint('fullscreen: $e')));
}

class StreamMkvApp extends StatelessWidget {
  const StreamMkvApp({super.key, required this.settings});
  final Settings settings;

  @override
  Widget build(BuildContext context) {
    final scheme = ColorScheme.fromSeed(seedColor: const Color(0xFF4A9EFF), brightness: Brightness.dark);
    return MaterialApp(
      title: 'Delos',
      debugShowCheckedModeBanner: false,
      theme: ThemeData(
        colorScheme: scheme,
        useMaterial3: true,
        scaffoldBackgroundColor: const Color(0xFF0D0F13),
        appBarTheme: const AppBarTheme(backgroundColor: Color(0xFF11141A)),
        // every message bar at the bottom gets an ✕ — no need to swipe it away
        snackBarTheme: const SnackBarThemeData(showCloseIcon: true),
      ),
      // F11: full screen for the whole app (desktop)
      navigatorKey: appNavigator,
      // a server that turns this app away for being too old puts "Update Delos" over everything
      builder: (context, child) => TooOldGate(
        settings: settings,
        child: AppFullscreen.supported
            ? CallbackShortcuts(
                bindings: {const SingleActivator(LogicalKeyboardKey.f11): AppFullscreen.instance.toggle},
                child: child ?? const SizedBox.shrink(),
              )
            : child ?? const SizedBox.shrink(),
      ),
      home: settings.loggedIn
          ? HomeScreen(api: Api(settings.forServer(settings.activeServerId)))
          : settings.offlineMode
              ? OfflineHome(settings: settings)
              : LoginScreen(settings: settings),
    );
  }
}
