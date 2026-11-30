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

RUST_API_PUBSPEC_WEB = """name: rust_api
description: "Flutter Rust Bridge FFI package (Web shim mode)."
version: 0.0.1
publish_to: none

environment:
  sdk: '>=3.9.2 <4.0.0'
  flutter: '>=3.3.0'

dependencies:
  archive: any
  code_assets: ^1.2.1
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

CODE_FORGE_IMPORT_REWRITES = [
    (
        re.compile(r"""^(import|export)\s+['"]dart:io['"](.*)$""", re.MULTILINE),
        r"\1 'package:rust_api/dart_io.dart'\2",
    ),
    (
        re.compile(r"""^(import|export)\s+['"]dart:isolate['"](.*)$""", re.MULTILINE),
        r"\1 'package:rust_api/dart_io.dart'\2",
    ),
]


def dedupe_imports(text: str) -> str:
    seen = set()
    out_lines = []
    for line in text.splitlines(keepends=True):
        stripped = line.strip()
        if stripped.startswith("import 'package:fl_clash/web_shim/") or stripped.startswith(
            "import 'package:rust_api/"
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
    'lib/core/spill.dart': [
        (
            'Map<String, Object?> _readSpilledResponse((String, CoreResultModel?) request) {',
            'Future<Map<String, Object?>> _readSpilledResponse(\n'
            '  (String, CoreResultModel?) request,\n'
            ') async {',
        ),
        ('.convert(file.readAsBytesSync());', '.convert(await file.readAsBytes());'),
        (
            'String _readSpilledText(String path) {',
            'Future<String> _readSpilledText(String path) async {',
        ),
        ('return file.readAsStringSync();', 'return await file.readAsString();'),
        ('file.deleteSync();', 'await file.delete();'),
    ],
    'lib/views/profiles/profiles.dart': [
        ('        mFile.readAsBytesSync(),', '        await mFile.readAsBytes(),'),
    ],
    'lib/views/dashboard/widgets/profile_detail.dart': [
        (
            'ConfigCounts? _countConfigFile(String path) {',
            'Future<ConfigCounts?> _countConfigFile(String path) async {',
        ),
        ('file.lengthSync() > _maxCountedConfigBytes', 'await file.length() > _maxCountedConfigBytes'),
        ('loadYaml(file.readAsStringSync())', 'loadYaml(await file.readAsString())'),
        ('/// Parsed in an isolate: a large profile takes far longer than a frame.\n', ''),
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

    dashboard_card = FLCLASH_DIR / "lib/views/dashboard/widgets/current_outbound.dart"
    if dashboard_card.exists():
        content = dashboard_card.read_text(encoding="utf-8")
        import_anchor = "import 'package:fl_clash/views/dashboard/style.dart';\n"
        header_anchor = (
            "                      DashboardCardHeader(\n"
            "                        glyph: AppGlyphs.status,\n"
            "                        title: appLocalizations.status,\n"
            "                        leading: [\n"
            "                          DashboardChip(\n"
            "                            label: chipLabel,\n"
            "                            tone: chipTone,\n"
            "                            dot: isStart,\n"
            "                          ),\n"
            "                        ],\n"
            "                      ),\n"
        )
        if content.count(import_anchor) != 1 or content.count(header_anchor) != 1:
            raise RuntimeError("Could not locate the current outbound status chip")
        save_original(backups, dashboard_card)
        dashboard_card.write_text(
            content.replace(
                import_anchor,
                import_anchor + "import 'package:fl_clash/web_shim/dashboard_listener_warning.dart';\n",
                1,
            ).replace(
                header_anchor,
                "                      DashboardListenerStatusHeader(\n"
                "                        title: appLocalizations.status,\n"
                "                        statusLabel: chipLabel,\n"
                "                        statusTone: chipTone,\n"
                "                        running: isStart,\n"
                "                      ),\n",
                1,
            ),
            encoding="utf-8",
        )
        dashboard_chips = dashboard_card.with_name("card.dart")
        content = dashboard_chips.read_text(encoding="utf-8")
        chip_options = (
            "    this.dot = false,\n"
            "    this.large = false,\n"
            "  });\n\n"
            "  final String label;\n"
            "  final DashboardChipTone tone;\n"
            "  final bool dot;\n"
            "  final bool large;\n"
        )
        chip_padding = "      padding: EdgeInsets.symmetric(horizontal: large ? 12 : 10),"
        if content.count(chip_options) != 1 or content.count(chip_padding) != 1:
            raise RuntimeError("Could not locate the dashboard chip padding")
        save_original(backups, dashboard_chips)
        dashboard_chips.write_text(
            content.replace(
                chip_options,
                chip_options.replace(
                    "    this.large = false,\n",
                    "    this.large = false,\n    this.horizontalPadding,\n",
                ) + "  final double? horizontalPadding;\n",
                1,
            ).replace(
                chip_padding,
                "      padding: EdgeInsets.symmetric(\n"
                "        horizontal: horizontalPadding ?? (large ? 12 : 10),\n"
                "      ),",
                1,
            ),
            encoding="utf-8",
        )

    web_shim_dir = FLCLASH_DIR / "lib" / "web_shim"
    rust_api_lib = FLCLASH_DIR / "plugins" / "rust_api" / "lib"

    # 1. Copy canonical core shims into plugins/rust_api/lib so both code_forge and fl_clash share identical types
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
        dst = rust_api_lib / fname
        remember_target(backups, created_files, dst)
        shutil.copyfile(src, dst)

        # Replace web_shim/<fname> with a re-export of package:rust_api/<fname>
        save_original(backups, src)
        src.write_text(f"export 'package:rust_api/{fname}';\n", encoding="utf-8")

    # Copy rust_api.dart into plugins/rust_api/lib/rust_api.dart
    rust_api_main_src = web_shim_dir / "rust_api.dart"
    rust_api_main_dst = rust_api_lib / "rust_api.dart"
    remember_target(backups, created_files, rust_api_main_dst)
    shutil.copyfile(rust_api_main_src, rust_api_main_dst)

    save_original(backups, rust_api_main_src)
    rust_api_main_src.write_text("export 'package:rust_api/rust_api.dart';\n", encoding="utf-8")

    # Update plugins/rust_api/lib/editor.dart
    rust_api_editor_entry = rust_api_lib / "editor.dart"
    remember_target(backups, created_files, rust_api_editor_entry)
    rust_api_editor_entry.write_text("export 'rust_api_editor.dart';\n", encoding="utf-8")

    # Update plugins/rust_api/lib/window.dart
    rust_api_window_entry = rust_api_lib / "window.dart"
    if rust_api_window_entry.exists():
        save_original(backups, rust_api_window_entry)
        rust_api_window_entry.write_text("export 'rust_api_window.dart';\n", encoding="utf-8")

    # Update plugins/rust_api/lib/tray.dart
    rust_api_tray_entry = rust_api_lib / "tray.dart"
    if rust_api_tray_entry.exists():
        save_original(backups, rust_api_tray_entry)
        rust_api_tray_entry.write_text("export 'rust_api_tray.dart';\n", encoding="utf-8")

    # Update plugins/rust_api/lib/link.dart
    rust_api_link_entry = rust_api_lib / "link.dart"
    if rust_api_link_entry.exists():
        save_original(backups, rust_api_link_entry)
        rust_api_link_entry.write_text("export 'rust_api_link.dart';\n", encoding="utf-8")

    # Update plugins/rust_api/pubspec.yaml
    rust_api_pubspec = FLCLASH_DIR / "plugins" / "rust_api" / "pubspec.yaml"
    save_original(backups, rust_api_pubspec)
    rust_api_pubspec.write_text(RUST_API_PUBSPEC_WEB, encoding="utf-8")

    # 2. Neutralize native build hooks in plugins/setup and plugins/rust_api
    for hook_path in [
        FLCLASH_DIR / "plugins" / "setup" / "hook" / "build.dart",
        FLCLASH_DIR / "plugins" / "rust_api" / "hook" / "build.dart",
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

    # 4. Patch serviceStartTime() in lib/providers/actions/setup.dart so reconnecting browsers resume server state
    setup_action_path = FLCLASH_DIR / "lib" / "providers" / "actions" / "setup.dart"
    if setup_action_path.exists():
        content = setup_action_path.read_text(encoding="utf-8")
        target = "Future<DateTime?> serviceStartTime() async => service?.getRunTime();"
        replacement = (
            "Future<DateTime?> serviceStartTime() async {\n"
            "    if (WebFileSystem.instance.isCoreListening && WebFileSystem.instance.coreStartTimeMs > 0) {\n"
            "      return DateTime.fromMillisecondsSinceEpoch(WebFileSystem.instance.coreStartTimeMs);\n"
            "    }\n"
            "    return service?.getRunTime();\n"
            "  }"
        )
        if target in content:
            save_original(backups, setup_action_path)
            setup_action_path.write_text(content.replace(target, replacement, 1), encoding="utf-8")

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
    rust_dart_io = rust_api_lib / "dart_io.dart"
    rust_dart_io_text = rust_dart_io.read_text(encoding="utf-8")
    if "export 'vfs.dart';" not in rust_dart_io_text:
        rust_dart_io.write_text("export 'vfs.dart';\n" + rust_dart_io_text, encoding="utf-8")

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
        target_str = "builder.pushClipRSuperellipse(corners.toRSuperellipse(rect));"
        if target_str in content:
            save_original(backups, prism_liquid_glass)
            content = content.replace(
                target_str,
                "builder.pushClipRSuperellipse(corners.toRSuperellipse(rect), clipBehavior: ui.Clip.antiAlias);",
            )
            prism_liquid_glass.write_text(content, encoding="utf-8")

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
            "  final ids = Int64List(length);\n  final details = Int64List(length);\n  final samples = Int64List(length * _stride);",
            "  final ids = List<int>.filled(length, 0);\n  final details = List<int>.filled(length, 0);\n  final samples = List<int>.filled(length * _stride, 0);",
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
            "Int64List grown(Int64List from) => Int64List(capacity)..setAll(0, from);",
            "List<int> grown(List<int> from) => List<int>.filled(capacity, 0)..setAll(0, from);",
            1,
        )
        if modified != content:
            save_original(backups, conn_log_path)
            conn_log_path.write_text(modified, encoding="utf-8")

    patch_async_file_consumers(backups)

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
    code_forge_lib = FLCLASH_DIR / "plugins" / "code_forge" / "lib"
    for dart_file in code_forge_lib.rglob("*.dart"):
        original = dart_file.read_text(encoding="utf-8")
        modified = original
        for pattern, repl in CODE_FORGE_IMPORT_REWRITES:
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
