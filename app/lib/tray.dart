// ignore_for_file: deprecated_member_use
import 'dart:async';
import 'dart:io';

import 'package:flutter/foundation.dart';
import 'package:tray_manager/tray_manager.dart' as tray;
import 'package:window_manager/legacy.dart';

import 'settings.dart';

/// Desktop tray mode: closing the window hides Delos to the system tray (music plays on,
/// Discord keeps showing it). The tray icon: click = show the window; right-click = menu
/// (show · play / pause · next · quit).
class AppTray with WindowListener {
  AppTray._();
  static final instance = AppTray._();

  static bool get supported => !kIsWeb && (Platform.isWindows || Platform.isLinux || Platform.isMacOS);

  /// True while the window is hidden in the tray (players pause films then).
  final hidden = ValueNotifier<bool>(false);

  /// Music controls for the menu (set by the home screen).
  void Function()? onPlayPause, onNext;

  Settings? _s;
  bool _ready = false;
  tray.TrayIcon? _icon;
  tray.Menu? _menu; // kept so the native menu stays alive
  final _items = <tray.MenuItem>[];

  bool get on => _s?.closeToTray ?? false;

  Future<void> init(Settings s) async {
    if (!supported) return;
    _s = s;
    try {
      await windowManager.ensureInitialized();
      windowManager.addListener(this);
      _ready = true;
      await apply();
    } catch (e) {
      debugPrint('tray: $e');
    }
  }

  /// After the setting changed: show / remove the icon, catch / release the close button.
  Future<void> apply() async {
    if (!_ready) return;
    try {
      final want = on && _createIcon();
      if (!want) _removeIcon();
      await windowManager.setPreventClose(want);
    } catch (e) {
      debugPrint('tray: $e');
    }
  }

  Future<void> setOn(bool v) async {
    _s?.closeToTray = v;
    await apply();
  }

  bool _createIcon() {
    if (_icon != null) return true;
    final icon = tray.TrayIcon.create();
    if (icon == null) return false; // this desktop has no tray: closing closes
    final img = tray.ImageAsset.fromAsset('assets/tray.png');
    if (img != null) icon.icon = img;
    icon.setTooltip('Delos');
    final menu = tray.Menu.create();
    if (menu != null) {
      void item(String label, void Function() fn) {
        final it = tray.MenuItem.createWithLabelAndType(label, tray.MenuItemType.normal);
        if (it == null) return;
        it.addListener((e) {
          if (e is tray.MenuItemClickedEvent) fn();
        });
        menu.addItem(it);
        _items.add(it);
      }

      item('Show Delos', show);
      menu.addSeparator();
      item('Play / Pause music', () => onPlayPause?.call());
      item('Next song', () => onNext?.call());
      menu.addSeparator();
      item('Quit Delos', quit);
      icon.setContextMenu(menu);
      icon.setContextMenuTrigger(tray.ContextMenuTrigger.rightClicked);
      _menu = menu;
    }
    icon.addListener((e) {
      if (e is tray.TrayIconClickedEvent || e is tray.TrayIconDoubleClickedEvent) show();
    });
    icon.setVisible(true);
    _icon = icon;
    return true;
  }

  void _removeIcon() {
    final icon = _icon;
    if (icon == null) return;
    try {
      icon.setVisible(false);
      icon.dispose();
    } catch (_) {}
    _icon = null;
    _menu = null;
    _items.clear();
  }

  Future<void> show() async {
    try {
      if (await windowManager.isMinimized()) await windowManager.restore();
      await windowManager.show();
      await windowManager.focus();
    } catch (e) {
      debugPrint('tray: $e');
    }
    hidden.value = false;
  }

  Future<void> quit() async {
    _removeIcon();
    try {
      await windowManager.setPreventClose(false);
      await windowManager.destroy();
    } catch (_) {}
    exit(0);
  }

  // The window's close button: to the tray while tray mode is on.
  @override
  void onWindowClose() {
    if (on && _icon != null) {
      hidden.value = true;
      windowManager.hide();
    }
  }

  @override
  void onWindowFocus() => hidden.value = false;
}
