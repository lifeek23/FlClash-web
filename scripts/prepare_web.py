#!/usr/bin/env python3
"""
prepare_web.py - Non-destructive build-time patcher for compiling FlClash to native Flutter Web (FlClash-web).

Usage:
  python3 scripts/prepare_web.py --apply   # Apply Web shims & import rewrites before `flutter build web`
  python3 scripts/prepare_web.py --revert  # Restore all upstream tracked files to their exact original state
"""

import argparse
import base64
import json
import os
import re
import shutil
import stat
import sys
from pathlib import Path

ROOT_DIR = Path(__file__).resolve().parent.parent
FLCLASH_DIR = ROOT_DIR / "FlClash"
OVERLAY_DIR = ROOT_DIR / "overlay"
BACKUP_MANIFEST = FLCLASH_DIR / ".web_patch_backup.json"

WEB_SYSTEM_FONTS_DART = """import 'package:flutter/foundation.dart' show visibleForTesting;

@visibleForTesting
Future<List<String>> Function() systemFontFamiliesReader = () async =>
    sortFontFamilies(const [
      'Roboto',
      'Noto Sans SC',
      'Noto Sans TC',
      'Noto Sans JP',
      'Inter',
      'JetBrains Mono',
      'DejaVu Sans',
      'Arial',
      'Helvetica',
      'monospace',
      'sans-serif',
    ]);

Future<List<String>> loadSystemFontFamilies() async {
  try {
    return await systemFontFamiliesReader();
  } catch (_) {
    return const [];
  }
}

@visibleForTesting
List<String> sortFontFamilies(Iterable<String> families) {
  final unique = <String, String>{};
  for (final family in families) {
    final name = family.trim();
    if (name.isEmpty || name.startsWith('.')) {
      continue;
    }
    unique.putIfAbsent(name.toLowerCase(), () => name);
  }
  return unique.values.toList()
    ..sort((a, b) => a.toLowerCase().compareTo(b.toLowerCase()));
}

@visibleForTesting
List<String> androidFontFamilies(String fontsXml) => [
  for (final match in RegExp(
    r'<family\\b[^>]*\\bname="([^"]+)"',
  ).allMatches(fontsXml))
    match.group(1)!,
];
"""

NOOP_HOOK_DART = """import 'package:hooks/hooks.dart';

void main(List<String> args) async {
  await build(args, (input, output) async {});
}
"""

def make_native_pubspec_web(pkg_name: str) -> str:
    return f"""name: {pkg_name}
description: "Flutter Rust Bridge FFI package (Web shim mode)."
version: 0.0.1
publish_to: none

environment:
  sdk: '>=3.9.2 <4.0.0'
  flutter: '>=3.3.0'

dependencies:
  archive: any
  code_assets: ^1.2.1
  crypto: any
  flutter:
    sdk: flutter
  flutter_rust_bridge: 2.13.0
  flutter_rust_bridge_hooks: 2.13.0
  path: any

dev_dependencies:
  flutter_test:
    sdk: flutter
  flutter_lints: ^6.0.0
"""

LIB_IMPORT_REWRITES = [
    (
        re.compile(r"""^(import|export)\s+['"]dart:io['"](.*)$""", re.MULTILINE),
        r"\1 'package:fl_clash/web_shim/dart_io.dart'\2",
    ),
    (
        re.compile(r"""^(import|export)\s+['"]dart:ffi['"](.*)$""", re.MULTILINE),
        r"\1 'package:fl_clash/web_shim/dart_ffi.dart'\2",
    ),
    (
        re.compile(r"""^(import|export)\s+['"]dart:isolate['"](.*)$""", re.MULTILINE),
        r"\1 'package:fl_clash/web_shim/dart_io.dart'\2",
    ),
    (
        re.compile(r"""^(import|export)\s+['"]package:ffi/ffi\.dart['"](.*)$""", re.MULTILINE),
        r"\1 'package:fl_clash/web_shim/dart_ffi.dart'\2",
    ),
    (
        re.compile(r"""^(import|export)\s+['"]package:win32/win32\.dart['"](.*)$""", re.MULTILINE),
        r"\1 'package:fl_clash/web_shim/dart_ffi.dart'\2",
    ),
    (
        re.compile(r"""^(import|export)\s+['"]package:win32_registry/win32_registry\.dart['"](.*)$""", re.MULTILINE),
        r"\1 'package:fl_clash/web_shim/dart_ffi.dart'\2",
    ),
    (
        re.compile(r"""^(import|export)\s+['"]package:archive/archive_io\.dart['"](.*)$""", re.MULTILINE),
        r"\1 'package:fl_clash/web_shim/archive_io.dart'\2",
    ),
    (
        re.compile(r"""^(import|export)\s+['"]package:dio/dio\.dart['"](.*)$""", re.MULTILINE),
        r"\1 'package:fl_clash/web_shim/dio.dart'\2",
    ),
    (
        re.compile(r"""^(import|export)\s+['"]package:dio/io\.dart['"](.*)$""", re.MULTILINE),
        r"\1 'package:fl_clash/web_shim/dio_io.dart'\2",
    ),
    (
        re.compile(r"""^(import|export)\s+['"]package:drift/native\.dart['"](.*)$""", re.MULTILINE),
        r"\1 'package:fl_clash/web_shim/drift_native.dart'\2",
    ),
    (
        re.compile(r"""^(import|export)\s+['"]package:drift_flutter/drift_flutter\.dart['"](.*)$""", re.MULTILINE),
        r"\1 'package:fl_clash/web_shim/drift_native.dart'\2",
    ),
    (
        re.compile(r"""^(import|export)\s+['"]package:path_provider/path_provider\.dart['"](.*)$""", re.MULTILINE),
        r"\1 'package:fl_clash/web_shim/plugins_shim.dart'\2",
    ),
    (
        re.compile(r"""^(import|export)\s+['"]package:file_picker/file_picker\.dart['"](.*)$""", re.MULTILINE),
        r"\1 'package:fl_clash/web_shim/plugins_shim.dart'\2",
    ),
    (
        re.compile(r"""^(import|export)\s+['"]package:window/window\.dart['"](.*)$""", re.MULTILINE),
        r"\1 'package:fl_clash/web_shim/plugins_shim.dart'\2",
    ),
    (
        re.compile(r"""^(import|export)\s+['"]package:launch_at_startup/launch_at_startup\.dart['"](.*)$""", re.MULTILINE),
        r"\1 'package:fl_clash/web_shim/plugins_shim.dart'\2",
    ),
    (
        re.compile(r"""^(import|export)\s+['"]package:app_links/app_links\.dart['"](.*)$""", re.MULTILINE),
        r"\1 'package:fl_clash/web_shim/plugins_shim.dart'\2",
    ),
    (
        re.compile(r"""^(import|export)\s+['"]package:tray/tray\.dart['"](.*)$""", re.MULTILINE),
        r"\1 'package:fl_clash/web_shim/plugins_shim.dart'\2",
    ),
    (
        re.compile(r"""^(import|export)\s+['"]package:proxy/proxy\.dart['"](.*)$""", re.MULTILINE),
        r"\1 'package:fl_clash/web_shim/plugins_shim.dart'\2",
    ),
    (
        re.compile(r"""^(import|export)\s+['"]package:connectivity_plus/connectivity_plus\.dart['"](.*)$""", re.MULTILINE),
        r"\1 'package:fl_clash/web_shim/plugins_shim.dart'\2",
    ),
]

def make_code_forge_import_rewrites(native_pkg: str):
    return [
        (
            re.compile(r"""^(import|export)\s+['"]dart:io['"](.*)$""", re.MULTILINE),
            rf"\1 'package:{native_pkg}/dart_io.dart'\2",
        ),
        (
            re.compile(r"""^(import|export)\s+['"]dart:isolate['"](.*)$""", re.MULTILINE),
            rf"\1 'package:{native_pkg}/dart_io.dart'\2",
        ),
    ]


def dedupe_imports(text: str) -> str:
    seen = set()
    out_lines = []
    for line in text.splitlines(keepends=True):
        stripped = line.strip()
        if (
            stripped.startswith("import 'package:fl_clash/web_shim/")
            or stripped.startswith("import 'package:rust_api/")
            or stripped.startswith("import 'package:native/")
        ):
            if stripped in seen:
                continue
            seen.add(stripped)
        out_lines.append(line)
    return "".join(out_lines)


def save_original(backups: dict, file_path: Path):
    rel = str(file_path.relative_to(FLCLASH_DIR))
    if rel not in backups and file_path.exists():
        backups[rel] = {
            "base64": base64.b64encode(file_path.read_bytes()).decode("ascii"),
            "mode": stat.S_IMODE(file_path.stat().st_mode),
        }


def remember_target(backups, created_files, path):
    if path.exists():
        save_original(backups, path)
    else:
        created_files.append(str(path.relative_to(FLCLASH_DIR)))


ASYNC_FILE_PATCHES = {
    'lib/common/task.dart': [
        (
            "Future<String?> readTextFileTask(String path) {\n"
            "  return compute(_readTextFile, path);\n"
            "}\n\n"
            "String? _readTextFile(String path) {\n"
            "  final file = File(path);\n"
            "  if (!file.existsSync()) {\n"
            "    return null;\n"
            "  }\n"
            "  return utf8.decode(file.readAsBytesSync());\n"
            "}",
            "Future<String?> readTextFileTask(String path) async {\n"
            "  final file = File(path);\n"
            "  if (!await file.exists()) {\n"
            "    return null;\n"
            "  }\n"
            "  return file.readAsString();\n"
            "}",
        ),
    ],
    'lib/views/profiles/profiles.dart': [
        ('        mFile.readAsBytesSync(),', '        await mFile.readAsBytes(),'),
    ],
    'lib/views/proxies/providers.dart': [
        (
            '  void initState() {\n'
            '    super.initState();\n'
            '    unawaited(_probeFile());\n'
            '  }',
            '  void initState() {\n'
            '    super.initState();\n'
            '    WidgetsBinding.instance.addPostFrameCallback((_) {\n'
            '      if (mounted) {\n'
            '        unawaited(_probeFile());\n'
            '      }\n'
            '    });\n'
            '  }',
        ),
        (
            '  Future<void> _probeFile() async {\n'
            '    final clashProvidersAction',
            '  Future<void> _probeFile() async {\n'
            '    final probedProvider = provider;\n'
            '    final clashProvidersAction',
        ),
        ('_probeProviderFile(provider.path)', '_probeProviderFile(probedProvider.path)'),
        ('clashProvidersAction.remoteProviderOf(provider)', 'clashProvidersAction.remoteProviderOf(probedProvider)'),
        (
            'if (!mounted || (file == _file && isAppRuleSet == _isAppRuleSet)) {',
            'if (!mounted ||\n'
            '        provider.path != probedProvider.path ||\n'
            '        provider.updateAt != probedProvider.updateAt ||\n'
            '        (file == _file && isAppRuleSet == _isAppRuleSet)) {',
        ),
    ],
}


def patch_async_file_consumers(backups):
    for relative, replacements in ASYNC_FILE_PATCHES.items():
        path = FLCLASH_DIR / relative
        content = path.read_text(encoding='utf-8')
        modified = content
        for old, new in replacements:
            if old in modified:
                modified = modified.replace(old, new)
            elif new not in modified:
                raise RuntimeError(f'Async file patch no longer matches upstream: {relative}')
        if modified != content:
            save_original(backups, path)
            path.write_text(modified, encoding='utf-8')


def patch_web_focus(backups):
    # 4k. Never lock out Flutter focus on Web via HiddenWindowFocusGuard / hidden desktop window state
    # (Fixes issue #3: silentLaunch=true or window.hide() leaves Window._shown == false permanently on Web)
    window_path = FLCLASH_DIR / "lib" / "common" / "window.dart"
    if window_path.exists():
        content = window_path.read_text(encoding="utf-8")
        modified = content
        modified = modified.replace(
            "  final _shown = ValueNotifier(false);",
            "  final _shown = ValueNotifier(true);",
            1,
        )
        modified = modified.replace(
            "  Future<void> _hideWindow() => _turn(false, desktopWindow.hide);",
            "  Future<void> _hideWindow() async {}",
            1,
        )
        if modified != content:
            save_original(backups, window_path)
            window_path.write_text(modified, encoding="utf-8")

    application_path = FLCLASH_DIR / "lib" / "application.dart"
    if application_path.exists():
        content = application_path.read_text(encoding="utf-8")
        target_guard = (
            "        final desktopWindow = window;\n"
            "        return desktopWindow == null\n"
            "            ? prismApp\n"
            "            : HiddenWindowFocusGuard(\n"
            "                shown: desktopWindow.shown,\n"
            "                child: prismApp,\n"
            "              );"
        )
        if target_guard in content:
            save_original(backups, application_path)
            application_path.write_text(
                content.replace(target_guard, "        return prismApp;", 1),
                encoding="utf-8",
            )

    bootstrap_path = FLCLASH_DIR / "lib" / "bootstrap.dart"
    if bootstrap_path.exists():
        content = bootstrap_path.read_text(encoding="utf-8")
        target_silent = (
            "    if (!_container.read(appSettingProvider).silentLaunch) {\n"
            "      unawaited(window?.show());\n"
            "    } else {\n"
            "      unawaited(window?.hide());\n"
            "    }"
        )
        if target_silent in content:
            save_original(backups, bootstrap_path)
            bootstrap_path.write_text(
                content.replace(target_silent, "    unawaited(window?.show());", 1),
                encoding="utf-8",
            )

def patch_shared_engine_rollback(source):
    """A failed tab initialization must not shut down the NAS-wide engine."""
    target = "        await globalState.safeRun(() => setRunning(false));"
    if source.count(target) != 1:
        raise RuntimeError("Expected one startup rollback in setup.dart")
    return source.replace(target, """        // Keep explicit Stop working. A disconnect during startup only
        // rolls back this browser's UI, never the server's shared listeners.
        final fs = WebFileSystem.instance;
        final refreshed = await fs.refreshCoreStateAsync();
        if (_runs.isCurrent(run)) {
          if (refreshed) {
            _confirmedStart = fs.isCoreListening && fs.coreStartTimeMs > 0
                ? DateTime.fromMillisecondsSinceEpoch(fs.coreStartTimeMs)
                : null;
          }
          _rollbackRunning(run);
        }""", 1)


def apply_patches():
    if BACKUP_MANIFEST.exists():
        print("[prepare_web] Existing backup manifest found; reverting first to ensure clean state...")
        revert_patches()

    backups = {}
    created_files = []
    try:
        _apply_patches(backups, created_files)
    except Exception:
        write_manifest(backups, created_files)
        revert_patches()
        raise
    write_manifest(backups, created_files)
    print(f"[prepare_web] Successfully patched {len(backups)} files for Flutter Web build.")


def _apply_patches(backups, created_files):

    # Pub resolves the Web plugin dependencies into the upstream lockfile.
    remember_target(backups, created_files, FLCLASH_DIR / "pubspec.lock")
    # Flutter can regenerate the localization delegates when SDK versions differ.
    remember_target(backups, created_files, FLCLASH_DIR / "lib/l10n/l10n.dart")

    # 0. Copy overlay files into FlClash directory if overlay exists
    if OVERLAY_DIR.exists():
        for root, dirs, files in os.walk(OVERLAY_DIR):
            for file in files:
                src_path = Path(root) / file
                rel_path = src_path.relative_to(OVERLAY_DIR)
                dst_path = FLCLASH_DIR / rel_path
                dst_path.parent.mkdir(parents=True, exist_ok=True)
                remember_target(backups, created_files, dst_path)
                shutil.copy2(src_path, dst_path)

    web_shim_dir = FLCLASH_DIR / "lib" / "web_shim"
    native_pkg = "native" if (FLCLASH_DIR / "plugins" / "native").exists() else "rust_api"
    native_plugin_dir = FLCLASH_DIR / "plugins" / native_pkg
    native_plugin_lib = native_plugin_dir / "lib"
    native_plugin_lib.mkdir(parents=True, exist_ok=True)
    print(f"[prepare_web] Detected upstream native plugin package: plugins/{native_pkg}")

    # 1. Copy canonical core shims into plugins/<native_pkg>/lib so both code_forge and fl_clash share identical types
    shared_shim_files = [
        "js_bridge.dart",
        "vfs.dart",
        "web_core_bridge.dart",
        "dart_io.dart",
        "rust_api_editor.dart",
        "rust_api_window.dart",
        "rust_api_tray.dart",
        "rust_api_link.dart",
    ]
    for fname in shared_shim_files:
        src = web_shim_dir / fname
        dst = native_plugin_lib / fname
        remember_target(backups, created_files, dst)
        shutil.copyfile(src, dst)

        # Replace web_shim/<fname> with a re-export of package:<native_pkg>/<fname>
        save_original(backups, src)
        src.write_text(f"export 'package:{native_pkg}/{fname}';\n", encoding="utf-8")

    # Copy rust_api.dart into plugins/<native_pkg>/lib/<native_pkg>.dart
    native_main_src = web_shim_dir / "rust_api.dart"
    native_main_dst = native_plugin_lib / f"{native_pkg}.dart"
    remember_target(backups, created_files, native_main_dst)
    shutil.copyfile(native_main_src, native_main_dst)

    save_original(backups, native_main_src)
    native_main_src.write_text(f"export 'package:{native_pkg}/{native_pkg}.dart';\n", encoding="utf-8")

    # Update plugins/<native_pkg>/lib/editor.dart
    native_editor_entry = native_plugin_lib / "editor.dart"
    remember_target(backups, created_files, native_editor_entry)
    native_editor_entry.write_text("export 'rust_api_editor.dart';\n", encoding="utf-8")

    # Update plugins/<native_pkg>/lib/window.dart
    native_window_entry = native_plugin_lib / "window.dart"
    if native_window_entry.exists():
        save_original(backups, native_window_entry)
        native_window_entry.write_text("export 'rust_api_window.dart';\n", encoding="utf-8")

    # Update plugins/<native_pkg>/lib/tray.dart
    native_tray_entry = native_plugin_lib / "tray.dart"
    if native_tray_entry.exists():
        save_original(backups, native_tray_entry)
        native_tray_entry.write_text("export 'rust_api_tray.dart';\n", encoding="utf-8")

    # Update plugins/<native_pkg>/lib/link.dart
    native_link_entry = native_plugin_lib / "link.dart"
    if native_link_entry.exists():
        save_original(backups, native_link_entry)
        native_link_entry.write_text("export 'rust_api_link.dart';\n", encoding="utf-8")

    # Update plugins/<native_pkg>/pubspec.yaml
    native_pubspec = native_plugin_dir / "pubspec.yaml"
    save_original(backups, native_pubspec)
    native_pubspec.write_text(make_native_pubspec_web(native_pkg), encoding="utf-8")

    # 2. Neutralize native build hooks in plugins/setup and plugins/<native_pkg>
    for hook_path in [
        FLCLASH_DIR / "plugins" / "setup" / "hook" / "build.dart",
        native_plugin_dir / "hook" / "build.dart",
    ]:
        if hook_path.exists():
            save_original(backups, hook_path)
            hook_path.write_text(NOOP_HOOK_DART, encoding="utf-8")

    # 3. Replace lib/common/system_fonts.dart with web-compatible font list
    sys_fonts_path = FLCLASH_DIR / "lib" / "common" / "system_fonts.dart"
    if sys_fonts_path.exists():
        save_original(backups, sys_fonts_path)
        sys_fonts_path.write_text(WEB_SYSTEM_FONTS_DART, encoding="utf-8")

    # The web shims cannot take a native file lock or install certificate roots.
    startup_path = FLCLASH_DIR / "lib" / "bootstrap.dart"
    if startup_path.exists():
        content = startup_path.read_text(encoding="utf-8")
        target = "if (!system.isDesktop || await singleInstanceLock.acquire()) {"
        if target in content:
            save_original(backups, startup_path)
            content = "import 'package:flutter/foundation.dart' show kIsWeb;\n\n" + content
            startup_path.write_text(
                content.replace(target, "if (kIsWeb || !system.isDesktop || await singleInstanceLock.acquire()) {", 1),
                encoding="utf-8",
            )

    main_path = FLCLASH_DIR / "lib" / "main.dart"
    if main_path.exists():
        content = main_path.read_text(encoding="utf-8")
        target = "        await FlClashHttpOverrides.trustCoreRoots();\n"
        if target in content:
            save_original(backups, main_path)
            main_path.write_text(content.replace(target, "", 1), encoding="utf-8")

    # 4. Patch restoreService() / serviceStartTime() / _confirm() in lib/providers/actions/setup.dart so reconnecting browsers resume server state & run clock
    setup_action_path = FLCLASH_DIR / "lib" / "providers" / "actions" / "setup.dart"
    if setup_action_path.exists():
        content = setup_action_path.read_text(encoding="utf-8")
        modified = content
        target_v096 = "Future<int?> restoreService(bool autoRun) => Future.value(autoRun ? 0 : null);"
        replacement_v096 = (
            "Future<int?> restoreService(bool autoRun) async {\n"
            "    if (WebFileSystem.instance.isCoreListening && WebFileSystem.instance.coreStartTimeMs > 0) {\n"
            "      return WebFileSystem.instance.coreStartTimeMs;\n"
            "    }\n"
            "    return autoRun ? 0 : null;\n"
            "  }"
        )
        target_v095 = "Future<DateTime?> serviceStartTime() async => service?.getRunTime();"
        replacement_v095 = (
            "Future<DateTime?> serviceStartTime() async {\n"
            "    if (WebFileSystem.instance.isCoreListening && WebFileSystem.instance.coreStartTimeMs > 0) {\n"
            "      return DateTime.fromMillisecondsSinceEpoch(WebFileSystem.instance.coreStartTimeMs);\n"
            "    }\n"
            "    return service?.getRunTime();\n"
            "  }"
        )
        if target_v096 in modified:
            modified = modified.replace(target_v096, replacement_v096, 1)
            modified = patch_shared_engine_rollback(modified)
            print("[prepare_web] Patched restoreService() in setup.dart")
        elif target_v095 in modified:
            modified = modified.replace(target_v095, replacement_v095, 1)
            print("[prepare_web] Patched serviceStartTime() in setup.dart")

        target_confirm = "      _confirm(listen ? clock.now() : null, show: wanted());"
        replacement_confirm = (
            "      final start = listen\n"
            "          ? (preload &&\n"
            "                    WebFileSystem.instance.isCoreListening &&\n"
            "                    WebFileSystem.instance.coreStartTimeMs > 0\n"
            "                ? DateTime.fromMillisecondsSinceEpoch(\n"
            "                    WebFileSystem.instance.coreStartTimeMs,\n"
            "                  )\n"
            "                : (_confirmedStart ?? clock.now()))\n"
            "          : null;\n"
            "      if (!listen) {\n"
            "        WebFileSystem.instance.isCoreListening = false;\n"
            "        WebFileSystem.instance.coreStartTimeMs = 0;\n"
            "      } else if (start != null) {\n"
            "        WebFileSystem.instance.isCoreListening = true;\n"
            "        WebFileSystem.instance.coreStartTimeMs = start.millisecondsSinceEpoch;\n"
            "      }\n"
            "      _confirm(start, show: wanted());"
        )
        if target_confirm in modified:
            modified = modified.replace(target_confirm, replacement_confirm, 1)
            print("[prepare_web] Patched _listen() run clock preservation in setup.dart")

        if modified != content:
            save_original(backups, setup_action_path)
            setup_action_path.write_text(modified, encoding="utf-8")

    # 4b. Patch FileImage(File(path)) in lib/plugins/app.dart & app_icon.dart and pushClipRSuperellipse in lib/ui/liquid_glass.dart
    for plugin_rel in ("app.dart", "app_icon.dart"):
        app_plugin_path = FLCLASH_DIR / "lib" / "plugins" / plugin_rel
        if app_plugin_path.exists():
            content = app_plugin_path.read_text(encoding="utf-8")
            if "return FileImage(File(path));" in content:
                save_original(backups, app_plugin_path)
                app_plugin_path.write_text(
                    content.replace(
                        "return FileImage(File(path));",
                        "return MemoryImage(File(path).readAsBytesSync());",
                    ),
                    encoding="utf-8",
                )

    liquid_glass_path = FLCLASH_DIR / "lib" / "ui" / "liquid_glass.dart"
    if liquid_glass_path.exists():
        content = liquid_glass_path.read_text(encoding="utf-8")
        target_clip = "builder.pushClipRSuperellipse(corners.toRSuperellipse(rect));"
        if target_clip in content:
            save_original(backups, liquid_glass_path)
            liquid_glass_path.write_text(
                content.replace(
                    target_clip,
                    "builder.pushClipRSuperellipse(corners.toRSuperellipse(rect), clipBehavior: Clip.antiAlias);",
                ),
                encoding="utf-8",
            )

    # 4c. Expand DnsOverrideKey.normalProfileKeys in lib/enum/enum.dart and ensure fake-ip range & allow-lan DNS listen in lib/common/task.dart
    enum_path = FLCLASH_DIR / "lib" / "enum" / "enum.dart"
    if enum_path.exists():
        content = enum_path.read_text(encoding="utf-8")
        target_enum_v093 = (
            "  static const normalProfileKeys = {\n"
            "    listen,\n"
            "    ipv6,\n"
            "    enhancedMode,\n"
            "    fakeIpFilter,\n"
            "    fakeIpFilterMode,\n"
            "    defaultNameserver,\n"
            "    nameserver,\n"
            "    fallback,\n"
            "    proxyServerNameserver,\n"
            "    directNameserver,\n"
            "  };"
        )
        target_enum_v094 = (
            "  static const normalProfileKeys = {\n"
            "    listen,\n"
            "    useHosts,\n"
            "    useSystemHosts,\n"
            "    ipv6,\n"
            "    respectRules,\n"
            "    preferH3,\n"
            "    cacheAlgorithm,\n"
            "    enhancedMode,\n"
            "    fakeIpFilter,\n"
            "    fakeIpFilterMode,\n"
            "    defaultNameserver,\n"
            "    nameserver,\n"
            "    fallback,\n"
            "    proxyServerNameserver,\n"
            "    directNameserver,\n"
            "  };"
        )
        replacement_enum = (
            "  static const normalProfileKeys = {\n"
            "    enable,\n"
            "    listen,\n"
            "    useHosts,\n"
            "    useSystemHosts,\n"
            "    ipv6,\n"
            "    respectRules,\n"
            "    preferH3,\n"
            "    cacheAlgorithm,\n"
            "    enhancedMode,\n"
            "    fakeIpRange,\n"
            "    fakeIpRange6,\n"
            "    fakeIpFilter,\n"
            "    fakeIpFilterMode,\n"
            "    fakeIpTtl,\n"
            "    defaultNameserver,\n"
            "    nameserver,\n"
            "    fallback,\n"
            "    proxyServerNameserver,\n"
            "    directNameserver,\n"
            "  };"
        )
        if target_enum_v094 in content:
            save_original(backups, enum_path)
            enum_path.write_text(content.replace(target_enum_v094, replacement_enum, 1), encoding="utf-8")
        elif target_enum_v093 in content:
            save_original(backups, enum_path)
            enum_path.write_text(content.replace(target_enum_v093, replacement_enum, 1), encoding="utf-8")

    task_path = FLCLASH_DIR / "lib" / "common" / "task.dart"
    if task_path.exists():
        content = task_path.read_text(encoding="utf-8")
        target_task_v093 = (
            "  rawDns = mergeDnsOverride(\n"
            "    rawDns,\n"
            "    overrides.dns.overrideJson(\n"
            "      overrides.dnsOverrideKeys,\n"
            "      keepEmpty: data.keepEmptyDnsOverrides,\n"
            "    ),\n"
            "  );\n"
            "  rawConfig['dns'] = rawDns;"
        )
        target_task_v094 = (
            "  rawDns = mergeDnsOverride(\n"
            "    rawDns,\n"
            "    overrides.dns.overrideJson(overrides.dnsOverrideKeys),\n"
            "  );\n"
            "  mitm.network.applyToDns(rawDns);\n"
            "  rawConfig['dns'] = rawDns;"
        )
        replacement_task_v093 = (
            "  rawDns = mergeDnsOverride(\n"
            "    rawDns,\n"
            "    overrides.dns.overrideJson(\n"
            "      overrides.dnsOverrideKeys,\n"
            "      keepEmpty: data.keepEmptyDnsOverrides,\n"
            "    ),\n"
            "  );\n"
            "  if (overrides.dnsOverrideKeys.contains(DnsOverrideKey.enhancedMode) &&\n"
            "      overrides.dns.enhancedMode == DnsMode.fakeIp) {\n"
            "    rawDns['enable'] = true;\n"
            "    final existingFakeIpRange =\n"
            "        (rawDns['fake-ip-range']?.toString() ?? '').trim();\n"
            "    final existingFakeIpRange6 =\n"
            "        (rawDns['fake-ip-range6']?.toString() ?? '').trim();\n"
            "    if (!overrides.dnsOverrideKeys.contains(DnsOverrideKey.fakeIpRange) &&\n"
            "        existingFakeIpRange.isEmpty &&\n"
            "        existingFakeIpRange6.isEmpty &&\n"
            "        overrides.dns.fakeIpRange.isNotEmpty) {\n"
            "      rawDns['fake-ip-range'] = overrides.dns.fakeIpRange;\n"
            "    }\n"
            "  }\n"
            "  if (realPatchConfig.allowLan &&\n"
            "      !overrides.dnsOverrideKeys.contains(DnsOverrideKey.listen) &&\n"
            "      rawDns['listen'] is String &&\n"
            "      (rawDns['listen'] as String).startsWith('127.0.0.1:')) {\n"
            "    rawDns['listen'] = (rawDns['listen'] as String).replaceFirst('127.0.0.1:', '0.0.0.0:');\n"
            "  }\n"
            "  rawConfig['dns'] = rawDns;"
        )
        replacement_task_v094 = (
            "  rawDns = mergeDnsOverride(\n"
            "    rawDns,\n"
            "    overrides.dns.overrideJson(overrides.dnsOverrideKeys),\n"
            "  );\n"
            "  mitm.network.applyToDns(rawDns);\n"
            "  if (overrides.dnsOverrideKeys.contains(DnsOverrideKey.enhancedMode) &&\n"
            "      overrides.dns.enhancedMode == DnsMode.fakeIp) {\n"
            "    rawDns['enable'] = true;\n"
            "    final existingFakeIpRange =\n"
            "        (rawDns['fake-ip-range']?.toString() ?? '').trim();\n"
            "    final existingFakeIpRange6 =\n"
            "        (rawDns['fake-ip-range6']?.toString() ?? '').trim();\n"
            "    if (!overrides.dnsOverrideKeys.contains(DnsOverrideKey.fakeIpRange) &&\n"
            "        existingFakeIpRange.isEmpty &&\n"
            "        existingFakeIpRange6.isEmpty &&\n"
            "        overrides.dns.fakeIpRange.isNotEmpty) {\n"
            "      rawDns['fake-ip-range'] = overrides.dns.fakeIpRange;\n"
            "    }\n"
            "  }\n"
            "  if (realPatchConfig.allowLan &&\n"
            "      !overrides.dnsOverrideKeys.contains(DnsOverrideKey.listen) &&\n"
            "      rawDns['listen'] is String &&\n"
            "      (rawDns['listen'] as String).startsWith('127.0.0.1:')) {\n"
            "    rawDns['listen'] = (rawDns['listen'] as String).replaceFirst('127.0.0.1:', '0.0.0.0:');\n"
            "  }\n"
            "  rawConfig['dns'] = rawDns;"
        )
        if target_task_v094 in content:
            save_original(backups, task_path)
            task_path.write_text(content.replace(target_task_v094, replacement_task_v094, 1), encoding="utf-8")
        elif target_task_v093 in content:
            save_original(backups, task_path)
            task_path.write_text(content.replace(target_task_v093, replacement_task_v093, 1), encoding="utf-8")

    network_path = FLCLASH_DIR / "lib" / "common" / "network.dart"
    if network_path.exists():
        content = network_path.read_text(encoding="utf-8")
        target_ext = (
            "extension NetworkInterfaceExt on NetworkInterface {\n"
            "  bool get isWifi {"
        )
        replacement_ext = (
            "extension NetworkInterfaceExt on NetworkInterface {\n"
            "  bool get isTun {\n"
            "    final nameLowCase = name.toLowerCase();\n"
            "    return nameLowCase.contains('flclash') ||\n"
            "        nameLowCase.contains('meta') ||\n"
            "        nameLowCase.contains('mihomo') ||\n"
            "        nameLowCase.contains('utun');\n"
            "  }\n\n"
            "  bool get isWifi {"
        )
        target_sort = (
            "        ..sort((a, b) {\n"
            "          if (a.isWifi && !b.isWifi) return -1;\n"
            "          if (!a.isWifi && b.isWifi) return 1;"
        )
        replacement_sort = (
            "        ..sort((a, b) {\n"
            "          if (a.isTun && !b.isTun) return -1;\n"
            "          if (!a.isTun && b.isTun) return 1;\n"
            "          if (a.isWifi && !b.isWifi) return -1;\n"
            "          if (!a.isWifi && b.isWifi) return 1;"
        )
        if target_ext in content and target_sort in content:
            save_original(backups, network_path)
            content = content.replace(target_ext, replacement_ext, 1)
            content = content.replace(target_sort, replacement_sort, 1)
            network_path.write_text(content, encoding="utf-8")

    # 4e. Hide window header caption (minimize/maximize/close) on Web in lib/common/layout.dart
    layout_path = FLCLASH_DIR / "lib" / "common" / "layout.dart"
    if layout_path.exists():
        content = layout_path.read_text(encoding="utf-8")
        target_shows = (
            "bool showsWindowHeader({\n"
            "  required bool isDesktop,\n"
            "  required bool isMacOS,\n"
            "  required int version,\n"
            "  required bool isMobileView,\n"
            "}) {\n"
            "  if (!isDesktop) return false;\n"
            "  return !(isMacOS && (version <= 10 || !isMobileView));\n"
            "}"
        )
        replacement_shows = (
            "bool showsWindowHeader({\n"
            "  required bool isDesktop,\n"
            "  required bool isMacOS,\n"
            "  required int version,\n"
            "  required bool isMobileView,\n"
            "}) {\n"
            "  return false;\n"
            "}"
        )
        target_height = (
            "double getWindowHeaderHeight({required bool isDesktop, required bool isMacOS}) {\n"
            "  if (!isDesktop) return 0;\n"
            "  return isMacOS ? 28 : 32;\n"
            "}"
        )
        replacement_height = (
            "double getWindowHeaderHeight({required bool isDesktop, required bool isMacOS}) {\n"
            "  return 0;\n"
            "}"
        )
        if target_shows in content and target_height in content:
            save_original(backups, layout_path)
            content = content.replace(target_shows, replacement_shows, 1)
            content = content.replace(target_height, replacement_height, 1)
            layout_path.write_text(content, encoding="utf-8")

    # Also export vfs.dart from dart_io.dart so WebFileSystem is in scope in action.dart
    native_dart_io = native_plugin_lib / "dart_io.dart"
    native_dart_io_text = native_dart_io.read_text(encoding="utf-8")
    if "export 'vfs.dart';" not in native_dart_io_text:
        native_dart_io.write_text("export 'vfs.dart';\n" + native_dart_io_text, encoding="utf-8")

    # 4f. Update external-controller default bind address to 0.0.0.0:9090 for Docker/remote access
    enum_path = FLCLASH_DIR / "lib" / "enum" / "enum.dart"
    if enum_path.exists():
        content = enum_path.read_text(encoding="utf-8")
        if "'127.0.0.1:9090'" in content:
            save_original(backups, enum_path)
            content = content.replace("'127.0.0.1:9090'", "'0.0.0.0:9090'")
            enum_path.write_text(content, encoding="utf-8")

    models_gen_dir = FLCLASH_DIR / "lib" / "models" / "generated"
    if models_gen_dir.exists():
        for gen_file in models_gen_dir.glob("*.g.dart"):
            content = gen_file.read_text(encoding="utf-8")
            if "'127.0.0.1:9090'" in content:
                save_original(backups, gen_file)
                content = content.replace("'127.0.0.1:9090'", "'0.0.0.0:9090'")
                gen_file.write_text(content, encoding="utf-8")

    # 4g. Patch plugins/prism_ui/lib/keyboard.dart for Web compatibility (remove dart:io)
    prism_keyboard = FLCLASH_DIR / "plugins" / "prism_ui" / "lib" / "keyboard.dart"
    if prism_keyboard.exists():
        content = prism_keyboard.read_text(encoding="utf-8")
        if "import 'dart:io';" in content:
            save_original(backups, prism_keyboard)
            content = content.replace("import 'dart:io';", "import 'package:flutter/foundation.dart';")
            content = content.replace("Platform.isMacOS", "defaultTargetPlatform == TargetPlatform.macOS")
            prism_keyboard.write_text(content, encoding="utf-8")

    # 4h. Patch plugins/prism_ui/lib/liquid_glass.dart for Web compatibility (pushClipRSuperellipse clipBehavior)
    prism_liquid_glass = FLCLASH_DIR / "plugins" / "prism_ui" / "lib" / "liquid_glass.dart"
    if prism_liquid_glass.exists():
        content = prism_liquid_glass.read_text(encoding="utf-8")
        modified = re.sub(
            r"builder\.pushClipRSuperellipse\(([^,)]+)\);",
            r"builder.pushClipRSuperellipse(\1, clipBehavior: ui.Clip.antiAlias);",
            content,
        )
        if modified != content:
            save_original(backups, prism_liquid_glass)
            prism_liquid_glass.write_text(modified, encoding="utf-8")

    # 4i. On Web, Database.readApart should reuse the open WASM connection instead of spawning a second NativeDatabase handle
    database_path = FLCLASH_DIR / "lib" / "database" / "database.dart"
    if database_path.exists():
        content = database_path.read_text(encoding="utf-8")
        target_read_apart = (
            "  Future<T> readApart<T>(Future<T> Function(Database db) read) async {\n"
            "    final filePath = _filePath;\n"
            "    if (filePath == null) {\n"
            "      return read(this);\n"
            "    }\n"
            "    final path = await (_resolvedPath ??= _resolvePath(filePath));\n"
            "    if (path == null) {\n"
            "      return read(this);\n"
            "    }\n"
            "    return Isolate.run(() => _readFile(path, read));\n"
            "  }"
        )
        replacement_read_apart = (
            "  Future<T> readApart<T>(Future<T> Function(Database db) read) async {\n"
            "    if (identical(0, 0.0)) {\n"
            "      return read(this);\n"
            "    }\n"
            "    final filePath = _filePath;\n"
            "    if (filePath == null) {\n"
            "      return read(this);\n"
            "    }\n"
            "    final path = await (_resolvedPath ??= _resolvePath(filePath));\n"
            "    if (path == null) {\n"
            "      return read(this);\n"
            "    }\n"
            "    return Isolate.run(() => _readFile(path, read));\n"
            "  }"
        )
        if target_read_apart in content:
            save_original(backups, database_path)
            database_path.write_text(
                content.replace(target_read_apart, replacement_read_apart, 1),
                encoding="utf-8",
            )

    # 4j. Replace 64-bit integer literals (unsupported by dart2js) and Int64List (throws UnsupportedError on Web)
    rule_table_path = FLCLASH_DIR / "lib" / "models" / "rule_table.dart"
    if rule_table_path.exists():
        content = rule_table_path.read_text(encoding="utf-8")
        modified = content
        modified = modified.replace("import 'dart:typed_data';\n\n", "", 1)
        modified = modified.replace("final Int64List _hashes;", "final List<int> _hashes;", 1)
        modified = modified.replace(
            "final hashes = Int64List(rules.length);",
            "final hashes = List<int>.filled(rules.length, 0);",
            1,
        )
        modified = modified.replace("Int64List.fromList([", "[", 1)
        modified = modified.replace("]),", "],", 1)
        target_rule_hash = (
            "  static int _hashOf(String type, String payload) {\n"
            "    var hash = _fnvOffset;\n"
            "    for (final unit in type.codeUnits) {\n"
            "      hash = (hash ^ unit) * _fnvPrime;\n"
            "    }\n"
            "    hash *= _fnvPrime;\n"
            "    for (final unit in payload.codeUnits) {\n"
            "      hash = (hash ^ unit) * _fnvPrime;\n"
            "    }\n"
            "    return hash;\n"
            "  }\n"
            "}\n\n"
            "const _fnvOffset = 0xcbf29ce484222325;\n"
            "const _fnvPrime = 0x100000001b3;"
        )
        replacement_rule_hash = (
            "  static int _hashOf(String type, String payload) {\n"
            "    var h1 = 0x811c9dc5;\n"
            "    var h2 = 0x9e377;\n"
            "    for (final unit in type.codeUnits) {\n"
            "      h1 = ((h1 * 33) ^ unit) & 0xffffffff;\n"
            "      h2 = ((h2 * 131) + unit + 1) & 0x1fffff;\n"
            "    }\n"
            "    h1 = ((h1 * 33) ^ 0xff) & 0xffffffff;\n"
            "    h2 = ((h2 * 131) + 0x100) & 0x1fffff;\n"
            "    for (final unit in payload.codeUnits) {\n"
            "      h1 = ((h1 * 33) ^ unit) & 0xffffffff;\n"
            "      h2 = ((h2 * 131) + unit + 1) & 0x1fffff;\n"
            "    }\n"
            "    return h1 * 0x200000 + h2;\n"
            "  }\n"
            "}"
        )
        if target_rule_hash in modified:
            modified = modified.replace(target_rule_hash, replacement_rule_hash, 1)
        if modified != content:
            save_original(backups, rule_table_path)
            rule_table_path.write_text(modified, encoding="utf-8")

    sampler_path = FLCLASH_DIR / "lib" / "models" / "tracker_speed_sampler.dart"
    if sampler_path.exists():
        content = sampler_path.read_text(encoding="utf-8")
        modified = content
        modified = modified.replace(
            "  final Int64List ids;\n  final Int64List details;\n  final Int64List samples;",
            "  final List<int> ids;\n  final List<int> details;\n  final List<int> samples;",
            1,
        )
        modified = modified.replace(
            "    Int64List(0),\n    Int64List(0),\n    Int64List(0),",
            "    const [],\n    const [],\n    const [],",
            1,
        )
        modified = modified.replace(
            "  required Int64List details,",
            "  required List<int> details,",
            1,
        )
        modified = modified.replace(
            "  final ids = Int64List(length);\n  final details = Int64List(length);\n  final samples = Int64List(length * _stride);",
            "  final ids = List<int>.filled(length, 0);\n  final details = List<int>.filled(length, 0);\n  final samples = List<int>.filled(length * _stride, 0);",
            1,
        )
        modified = modified.replace(
            "  final ids = Int64List(length);\n  final detailHashes = Int64List(length);\n  final samples = Int64List(length * _stride);",
            "  final ids = List<int>.filled(length, 0);\n  final detailHashes = List<int>.filled(length, 0);\n  final samples = List<int>.filled(length * _stride, 0);",
            1,
        )
        modified = modified.replace("  Int64List samples,", "  List<int> samples,", 1)
        target_id_hash = (
            "int _idHashOf(String id) {\n"
            "  var hash = 0xcbf29ce484222325;\n"
            "  for (final unit in id.codeUnits) {\n"
            "    hash = (hash ^ unit) * 0x100000001b3;\n"
            "  }\n"
            "  return hash;\n"
            "}"
        )
        replacement_id_hash = (
            "int _idHashOf(String id) {\n"
            "  var h1 = 0x811c9dc5;\n"
            "  var h2 = 0x9e377;\n"
            "  for (final unit in id.codeUnits) {\n"
            "    h1 = ((h1 * 33) ^ unit) & 0xffffffff;\n"
            "    h2 = ((h2 * 131) + unit + 1) & 0x1fffff;\n"
            "  }\n"
            "  return h1 * 0x200000 + h2;\n"
            "}"
        )
        if target_id_hash in modified:
            modified = modified.replace(target_id_hash, replacement_id_hash, 1)
        if modified != content:
            save_original(backups, sampler_path)
            sampler_path.write_text(modified, encoding="utf-8")

    conn_log_path = FLCLASH_DIR / "lib" / "models" / "connection_log.dart"
    if conn_log_path.exists():
        content = conn_log_path.read_text(encoding="utf-8")
        modified = content
        modified = modified.replace(
            "  var upload = Int64List(0);\n"
            "  var download = Int64List(0);\n"
            "  var uploadSpeed = Int64List(0);\n"
            "  var downloadSpeed = Int64List(0);",
            "  var upload = <int>[];\n"
            "  var download = <int>[];\n"
            "  var uploadSpeed = <int>[];\n"
            "  var downloadSpeed = <int>[];",
            1,
        )
        modified = modified.replace(
            "    Int64List details,",
            "    List<int> details,",
            1,
        )
        modified = modified.replace(
            "Int64List grown(Int64List from) => Int64List(capacity)..setAll(0, from);",
            "List<int> grown(List<int> from) => List<int>.filled(capacity, 0)..setAll(0, from);",
            1,
        )
        if modified != content:
            save_original(backups, conn_log_path)
            conn_log_path.write_text(modified, encoding="utf-8")

    patch_async_file_consumers(backups)

    app_provider_path = FLCLASH_DIR / "lib" / "providers" / "app.dart"
    if app_provider_path.exists():
        content = app_provider_path.read_text(encoding="utf-8")
        modified = content.replace(
            "  void poll(List<TrackerInfo> open, Int64List details, DateTime readAt) =>",
            "  void poll(List<TrackerInfo> open, List<int> details, DateTime readAt) =>",
            1,
        )
        if modified != content:
            save_original(backups, app_provider_path)
            app_provider_path.write_text(modified, encoding="utf-8")

    conn_poller_path = FLCLASH_DIR / "lib" / "views" / "connection" / "connection_poller.dart"
    if conn_poller_path.exists():
        content = conn_poller_path.read_text(encoding="utf-8")
        modified = content.replace(
            "      : (trackers: const <TrackerInfo>[], details: Int64List(0));",
            "      : (trackers: const <TrackerInfo>[], details: const <int>[]);",
            1,
        )
        if modified != content:
            save_original(backups, conn_poller_path)
            conn_poller_path.write_text(modified, encoding="utf-8")

    conn_book_path = FLCLASH_DIR / "lib" / "core" / "api" / "connection_book.dart"
    if conn_book_path.exists():
        content = conn_book_path.read_text(encoding="utf-8")
        modified = content.replace(
            "  ({List<TrackerInfo> trackers, Int64List details}) read() {\n"
            "    final opens = _open.values.toList(growable: false);\n"
            "    final details = Int64List(opens.length);",
            "  ({List<TrackerInfo> trackers, List<int> details}) read() {\n"
            "    final opens = _open.values.toList(growable: false);\n"
            "    final details = List<int>.filled(opens.length, 0);",
            1,
        )
        if modified != content:
            save_original(backups, conn_book_path)
            conn_book_path.write_text(modified, encoding="utf-8")

    proxy_index_path = FLCLASH_DIR / "lib" / "common" / "proxy_index.dart"
    if proxy_index_path.exists():
        content = proxy_index_path.read_text(encoding="utf-8")
        target_proxy_index = (
            "  final clamped = delay.clamp(-0x80000000, 0x7fffffff);\n"
            "  return (priority << 33) | ((clamped + 0x80000000) << 1) | (isGroup ? 0 : 1);\n"
            "}"
        )
        replacement_proxy_index = (
            "  final clamped = delay.clamp(-0x80000000, 0x7fffffff);\n"
            "  return priority * 0x200000000 + (clamped + 0x80000000) * 2 + (isGroup ? 0 : 1);\n"
            "}"
        )
        target_fast_sort = (
            "  final keys = Int64List(n);\n"
            "  var sorted = true;\n"
            "  var prevRank = 0;\n"
            "  for (var i = 0; i < n; i++) {\n"
            "    final name = proxies[i].name;\n"
            "    // Mirrors getRealSelectedProxyState: non-empty leaf names set group=true.\n"
            "    final rank =\n"
            "        groupRanks[name] ??\n"
            "        _delaySortRank(currentDelayMap?[name] ?? 0, isGroup: name.isNotEmpty);\n"
            "    keys[i] = (rank << _indexBits) | i;\n"
            "    if (i > 0 && rank < prevRank) {\n"
            "      sorted = false;\n"
            "    }\n"
            "    prevRank = rank;\n"
            "  }\n"
            "  if (sorted) {\n"
            "    return proxies;\n"
            "  }\n"
            "  keys.sort();\n"
            "  return EqualUnmodifiableListView<Proxy>(\n"
            "    List<Proxy>.generate(\n"
            "      n,\n"
            "      (i) => proxies[keys[i] & _indexMask],\n"
            "      growable: false,\n"
            "    ),\n"
            "  );"
        )
        replacement_fast_sort = (
            "  final ranks = List<int>.filled(n, 0);\n"
            "  var sorted = true;\n"
            "  var prevRank = 0;\n"
            "  for (var i = 0; i < n; i++) {\n"
            "    final name = proxies[i].name;\n"
            "    // Mirrors getRealSelectedProxyState: non-empty leaf names set group=true.\n"
            "    final rank =\n"
            "        groupRanks[name] ??\n"
            "        _delaySortRank(currentDelayMap?[name] ?? 0, isGroup: name.isNotEmpty);\n"
            "    ranks[i] = rank;\n"
            "    if (i > 0 && rank < prevRank) {\n"
            "      sorted = false;\n"
            "    }\n"
            "    prevRank = rank;\n"
            "  }\n"
            "  if (sorted) {\n"
            "    return proxies;\n"
            "  }\n"
            "  final indices = List<int>.generate(n, (i) => i, growable: false);\n"
            "  indices.sort((a, b) {\n"
            "    final cmp = ranks[a].compareTo(ranks[b]);\n"
            "    return cmp != 0 ? cmp : a.compareTo(b);\n"
            "  });\n"
            "  return EqualUnmodifiableListView<Proxy>(\n"
            "    List<Proxy>.generate(\n"
            "      n,\n"
            "      (i) => proxies[indices[i]],\n"
            "      growable: false,\n"
            "    ),\n"
            "  );"
        )
        modified = content
        if target_proxy_index in modified:
            modified = modified.replace(target_proxy_index, replacement_proxy_index, 1)
        if target_fast_sort in modified:
            modified = modified.replace(target_fast_sort, replacement_fast_sort, 1)
        if modified != content:
            save_original(backups, proxy_index_path)
            proxy_index_path.write_text(modified, encoding="utf-8")

    # 4l. Strip Windows-only FFI Struct `external` fields in lib/core/desktop/privilege.dart (disallowed by dart2js)
    privilege_path = FLCLASH_DIR / "lib" / "core" / "desktop" / "privilege.dart"
    if privilege_path.exists():
        content = privilege_path.read_text(encoding="utf-8")
        pattern_win_struct = re.compile(
            r"final class _ShellExecuteInfoW extends Struct \{.*?^class Windows \{.*?^  /// The installer may be another administrator",
            re.MULTILINE | re.DOTALL,
        )
        replacement_win_struct = (
            "class Windows {\n"
            "  static Windows? _instance;\n"
            "  static const _stillActive = 259;\n\n"
            "  Windows._internal();\n\n"
            "  factory Windows() {\n"
            "    _instance ??= Windows._internal();\n"
            "    return _instance!;\n"
            "  }\n\n"
            "  Future<int?> runas(\n"
            "    String command,\n"
            "    String arguments, {\n"
            "    bool showWindow = true,\n"
            "    Duration? waitExit,\n"
            "  }) async => null;\n\n"
            "  /// The installer may be another administrator"
        )
        modified, count = pattern_win_struct.subn(replacement_win_struct, content, count=1)
        if count > 0 and modified != content:
            save_original(backups, privilege_path)
            privilege_path.write_text(modified, encoding="utf-8")

    patch_web_focus(backups)

    # 4m. Wire focus/visibility auto-reconnect hook in lib/manager/core_manager.dart
    core_manager_path = FLCLASH_DIR / "lib" / "manager" / "core_manager.dart"
    if core_manager_path.exists():
        content = core_manager_path.read_text(encoding="utf-8")
        modified = content
        if "import 'package:prism_ui/banner.dart';" in modified and "web_core_bridge.dart" not in modified:
            modified = modified.replace(
                "import 'package:prism_ui/banner.dart';",
                "import 'package:prism_ui/banner.dart';\nimport 'package:fl_clash/web_shim/web_core_bridge.dart';",
                1,
            )
        target_crash_listen = "    _crashes = _core.crashes.listen(_onCrash);"
        replacement_crash_listen = (
            "    _crashes = _core.crashes.listen(_onCrash);\n"
            "    WebCoreBridge.instance.setReconnectHandler(\n"
            "      isDisconnected: () => ref.read(coreStatusProvider) == CoreStatus.disconnected,\n"
            "      reconnect: () => ref.read(coreActionProvider.notifier).restartCore(),\n"
            "    );"
        )
        if target_crash_listen in modified:
            modified = modified.replace(target_crash_listen, replacement_crash_listen, 1)

        target_visible = (
            "    ref.listenManual(appVisibleProvider, (_, visible) {\n"
            "      _setAway(!visible);\n"
            "      if (visible && _usageOn) {\n"
            "        _collectUsage();\n"
            "      }\n"
            "      _syncUsage();\n"
            "    }, fireImmediately: true);"
        )
        replacement_visible = (
            "    ref.listenManual(appVisibleProvider, (_, visible) {\n"
            "      _setAway(!visible);\n"
            "      if (visible) {\n"
            "        unawaited(WebCoreBridge.instance.triggerReconnect(fromUserFocus: true));\n"
            "      }\n"
            "      if (visible && _usageOn) {\n"
            "        _collectUsage();\n"
            "      }\n"
            "      _syncUsage();\n"
            "    }, fireImmediately: true);"
        )
        if target_visible in modified:
            modified = modified.replace(target_visible, replacement_visible, 1)

        target_connected = (
            "      if (next == CoreStatus.connected && prev != CoreStatus.connected) {\n"
            "        _openFeeds();"
        )
        replacement_connected = (
            "      if (next == CoreStatus.connected && prev != CoreStatus.connected) {\n"
            "        WebCoreBridge.instance.onCoreConnected();\n"
            "        _openFeeds();"
        )
        if target_connected in modified:
            modified = modified.replace(target_connected, replacement_connected, 1)

        target_dispose = "    unawaited(_crashes?.cancel());"
        replacement_dispose = (
            "    WebCoreBridge.instance.clearReconnectHandler();\n"
            "    unawaited(_crashes?.cancel());"
        )
        if target_dispose in modified:
            modified = modified.replace(target_dispose, replacement_dispose, 1)

        target_on_crash = (
            "    ref.read(setupActionProvider.notifier).onCoreLost();\n"
            "    if (WidgetsBinding.instance.lifecycleState == AppLifecycleState.resumed) {"
        )
        replacement_on_crash = (
            "    ref.read(setupActionProvider.notifier).onCoreLost();\n"
            "    WebCoreBridge.instance.onCoreDisconnected(\n"
            "      isVisible: ref.read(appVisibleProvider),\n"
            "    );\n"
            "    if (WidgetsBinding.instance.lifecycleState == AppLifecycleState.resumed) {"
        )
        if target_on_crash in modified:
            modified = modified.replace(target_on_crash, replacement_on_crash, 1)

        if modified != content:
            save_original(backups, core_manager_path)
            core_manager_path.write_text(modified, encoding="utf-8")
            print("[prepare_web] Patched focus/visibility auto-reconnect hooks in core_manager.dart")

    # 4n. Point Web update checks to libzonda/FlClash-web via redirect-first lookup (avoid GitHub API 403 & SHA256SUMS error on Pre channel)
    web_update_repo = "libzonda/FlClash-web"
    request_path = FLCLASH_DIR / "lib" / "common" / "request.dart"
    if request_path.exists():
        content = request_path.read_text(encoding="utf-8")
        modified = content
        target_check = (
            "  /// Null when this build is current; throws when GitHub cannot be asked.\n"
            "  Future<Map<String, dynamic>?> checkForUpdate(\n"
            "    UpdateChannel channel, {\n"
            "    required String installedVersion,\n"
            "  }) async {\n"
            "    final release = await newestRelease(channel);\n"
            "    final remote = ReleaseVersion.tryParse(release['tag_name'] as String);\n"
            "    final installed = installedReleaseVersion(installedVersion);\n"
            "    return remote != null && remote > installed ? release : null;\n"
            "  }"
        )
        replacement_check = (
            "  /// Null when this build is current; throws when GitHub cannot be asked.\n"
            "  Future<Map<String, dynamic>?> checkForUpdate(\n"
            "    UpdateChannel channel, {\n"
            "    required String installedVersion,\n"
            "  }) async {\n"
            "    final release = await newestRelease(channel);\n"
            "    final tag = release['tag_name'] as String?;\n"
            "    if (tag == null || tag.isEmpty) return null;\n"
            "    final remote = ReleaseVersion.tryParse(tag);\n"
            "    final installed = installedReleaseVersion(installedVersion);\n"
            "    if (remote == null || !(remote > installed)) return null;\n"
            "    if (release['body'] == null) {\n"
            "      try {\n"
            "        final detail = await dio.get<Map<String, dynamic>>(\n"
            f"          'https://api.github.com/repos/{web_update_repo}/releases/tags/$tag',\n"
            "          options: Options(responseType: ResponseType.json),\n"
            "        );\n"
            "        if (detail.data != null) return detail.data;\n"
            "      } catch (_) {}\n"
            "    }\n"
            "    return release;\n"
            "  }"
        )
        target_newest = (
            "  Future<Map<String, dynamic>> newestRelease(UpdateChannel channel) {\n"
            "    return switch (channel) {\n"
            "      UpdateChannel.stable => latestRelease(),\n"
            "      UpdateChannel.pre => newestOfAllReleases(),\n"
            "    };\n"
            "  }"
        )
        replacement_newest = (
            "  Future<Map<String, dynamic>> newestRelease(UpdateChannel channel) {\n"
            "    return latestRelease();\n"
            "  }"
        )
        target_latest = (
            "  /// The release page redirect still answers once the hourly API quota is spent.\n"
            "  Future<Map<String, dynamic>> latestRelease() async {\n"
            "    try {\n"
            "      final response = await dio.get<Map<String, dynamic>>(\n"
            "        'https://api.github.com/repos/$repository/releases/latest',\n"
            "        options: Options(responseType: ResponseType.json),\n"
            "      );\n"
            "      return response.data!;\n"
            "    } on DioException catch (error) {\n"
            "      commonPrint.log(\n"
            "        'latest release API failed: ${compactError(error)}',\n"
            "        logLevel: LogLevel.warning,\n"
            "      );\n"
            "    }\n"
            "    final response = await dio.get<void>(\n"
            "      'https://github.com/$repository/releases/latest',\n"
            "      options: Options(\n"
            "        followRedirects: false,\n"
            "        validateStatus: (status) => status != null && status < 400,\n"
            "      ),\n"
            "    );\n"
            "    final location = response.headers.firstValue(HttpHeaders.locationHeader);\n"
            "    final segments = Uri.tryParse(location ?? '')?.pathSegments ?? const [];\n"
            "    final tagIndex = segments.indexOf('tag') + 1;\n"
            "    if (tagIndex == 0 || tagIndex >= segments.length) {\n"
            "      throw FormatException('No release tag in the redirect', location);\n"
            "    }\n"
            "    return {'tag_name': segments[tagIndex]};\n"
            "  }"
        )
        replacement_latest = (
            "  /// Prefer the release page redirect to avoid GitHub API hourly rate limits (HTTP 403).\n"
            "  Future<Map<String, dynamic>> latestRelease() async {\n"
            "    try {\n"
            "      final response = await dio.get<void>(\n"
            f"        'https://github.com/{web_update_repo}/releases/latest',\n"
            "        options: Options(\n"
            "          followRedirects: false,\n"
            "          validateStatus: (status) => status != null && status < 400,\n"
            "        ),\n"
            "      );\n"
            "      final location = response.headers.firstValue(HttpHeaders.locationHeader);\n"
            "      final segments = Uri.tryParse(location ?? '')?.pathSegments ?? const [];\n"
            "      final tagIndex = segments.indexOf('tag') + 1;\n"
            "      if (tagIndex > 0 && tagIndex < segments.length) {\n"
            "        return {'tag_name': segments[tagIndex]};\n"
            "      }\n"
            "    } on DioException catch (_) {}\n"
            "    final response = await dio.get<Map<String, dynamic>>(\n"
            f"      'https://api.github.com/repos/{web_update_repo}/releases/latest',\n"
            "      options: Options(responseType: ResponseType.json),\n"
            "    );\n"
            "    return response.data!;\n"
            "  }"
        )
        if target_check in modified and target_newest in modified and target_latest in modified:
            modified = modified.replace(target_check, replacement_check, 1)
            modified = modified.replace(target_newest, replacement_newest, 1)
            modified = modified.replace(target_latest, replacement_latest, 1)
            save_original(backups, request_path)
            request_path.write_text(modified, encoding="utf-8")
            print("[prepare_web] Patched update check in request.dart -> libzonda/FlClash-web")
        else:
            print("[prepare_web] WARNING: update check patch target not matched in request.dart")

    app_update_path = FLCLASH_DIR / "lib" / "common" / "app_update.dart"
    if app_update_path.exists():
        content = app_update_path.read_text(encoding="utf-8")
        target_open = "Uri.https('github.com', '/$repository/releases/tag/$tag'),"
        replacement_open = f"Uri.https('github.com', '/{web_update_repo}/releases/tag/$tag'),"
        if target_open in content:
            save_original(backups, app_update_path)
            app_update_path.write_text(content.replace(target_open, replacement_open, 1), encoding="utf-8")
            print("[prepare_web] Patched openReleasePage() in app_update.dart -> libzonda/FlClash-web")

    # 5. Rewrite imports in FlClash/lib/**/*.dart (excluding lib/web_shim/**)
    patched_count = 0
    for dart_file in (FLCLASH_DIR / "lib").rglob("*.dart"):
        if web_shim_dir in dart_file.parents:
            continue
        original = dart_file.read_text(encoding="utf-8")
        modified = original
        for pattern, repl in LIB_IMPORT_REWRITES:
            modified = pattern.sub(repl, modified)
        modified = dedupe_imports(modified)
        if modified != original:
            save_original(backups, dart_file)
            dart_file.write_text(modified, encoding="utf-8")
            patched_count += 1

    # 6. Rewrite imports in FlClash/plugins/code_forge/lib/**/*.dart
    code_forge_rewrites = make_code_forge_import_rewrites(native_pkg)
    code_forge_lib = FLCLASH_DIR / "plugins" / "code_forge" / "lib"
    for dart_file in code_forge_lib.rglob("*.dart"):
        original = dart_file.read_text(encoding="utf-8")
        modified = original
        for pattern, repl in code_forge_rewrites:
            modified = pattern.sub(repl, modified)
        modified = dedupe_imports(modified)
        if modified != original:
            save_original(backups, dart_file)
            dart_file.write_text(modified, encoding="utf-8")
            patched_count += 1


def write_manifest(backups, created_files):
    manifest_data = {
        "backups": backups,
        "created_files": created_files,
    }
    BACKUP_MANIFEST.write_text(json.dumps(manifest_data, indent=2), encoding="utf-8")


def revert_patches():
    if not BACKUP_MANIFEST.exists():
        print("[prepare_web] No backup manifest found; nothing to revert.")
        return

    manifest_data = json.loads(BACKUP_MANIFEST.read_text(encoding="utf-8"))
    backups = manifest_data.get("backups", {})
    created_files = manifest_data.get("created_files", [])

    created_set = set(created_files)
    for rel_path in created_files:
        (FLCLASH_DIR / rel_path).unlink(missing_ok=True)

    for rel_path, original_content in backups.items():
        if rel_path in created_set:
            continue
        target = FLCLASH_DIR / rel_path
        target.parent.mkdir(parents=True, exist_ok=True)
        if isinstance(original_content, str):
            target.write_text(original_content, encoding="utf-8")
        else:
            target.write_bytes(base64.b64decode(original_content["base64"], validate=True))
            target.chmod(original_content["mode"])

    BACKUP_MANIFEST.unlink()
    print(f"[prepare_web] Reverted {len(backups)} files to clean upstream state.")


def main():
    parser = argparse.ArgumentParser(description="Prepare FlClash for native Flutter Web compilation.")
    group = parser.add_mutually_exclusive_group(required=True)
    group.add_argument("--apply", action="store_true", help="Apply Flutter Web shims and import rewrites")
    group.add_argument("--revert", action="store_true", help="Revert all patched files to original state")
    args = parser.parse_args()

    if args.apply:
        apply_patches()
    elif args.revert:
        revert_patches()


if __name__ == "__main__":
    main()
