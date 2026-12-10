import 'package:flutter/material.dart';
import 'package:package_info_plus/package_info_plus.dart';

const String _kDartDefineVersion = String.fromEnvironment('APP_VERSION');
const String _kDartDefineBuildNumber =
    String.fromEnvironment('APP_BUILD_NUMBER');

/// Data versi dan build aplikasi yang sudah dinormalisasi.
class AppVersionInfo {
  const AppVersionInfo({
    required this.version,
    required this.buildNumber,
  });

  static const AppVersionInfo fallback = AppVersionInfo(
    version: '1.0.0',
    buildNumber: '1',
  );

  final String version;
  final String buildNumber;

  /// Mengembalikan label bersih seperti `v1.0.26 (Build 26)` atau `v1.0.26`.
  String get formatted {
    final rawVersion = version.trim();
    final cleanVersion = rawVersion.replaceFirst(RegExp(r'^[vV]+'), '').trim();
    final effectiveVersion = cleanVersion.isEmpty ? '1.0.0' : cleanVersion;
    final cleanBuild = buildNumber.trim();
    if (cleanBuild.isEmpty) return 'v$effectiveVersion';
    return 'v$effectiveVersion (Build $cleanBuild)';
  }
}

typedef AppVersionLoader = Future<AppVersionInfo> Function();

/// Helper terpusat untuk membaca versi aplikasi secara dinamis dari platform
/// (`package_info_plus`) dengan fallback `--dart-define` dan nilai aman default.
class AppVersion {
  AppVersion._();

  static AppVersionInfo? _cached;
  static Future<AppVersionInfo>? _pending;
  static AppVersionLoader? _customLoader;
  static int _epoch = 0;

  /// Nilai versi yang sudah tersimpan di cache (jika pernah dimuat).
  static AppVersionInfo? get cached => _cached;

  /// Memuat dan meng-cache informasi versi aplikasi tanpa melempar exception.
  static Future<AppVersionInfo> load() {
    if (_cached != null) return Future<AppVersionInfo>.value(_cached!);
    final epoch = _epoch;
    return _pending ??= _resolve().then((info) {
      if (epoch == _epoch) {
        _cached = info;
        _pending = null;
      }
      return info;
    });
  }

  static Future<AppVersionInfo> _resolve({
    String envVersion = _kDartDefineVersion,
    String envBuildNumber = _kDartDefineBuildNumber,
  }) async {
    try {
      final loader = _customLoader;
      final AppVersionInfo raw;
      if (loader != null) {
        raw = await loader();
      } else {
        final info = await PackageInfo.fromPlatform();
        raw = AppVersionInfo(
          version: info.version,
          buildNumber: info.buildNumber,
        );
      }

      final cleanVersion = raw.version.trim();
      if (cleanVersion.isNotEmpty) {
        final cleanBuild = raw.buildNumber.trim().isNotEmpty
            ? raw.buildNumber.trim()
            : envBuildNumber.trim();
        return AppVersionInfo(version: cleanVersion, buildNumber: cleanBuild);
      }
    } catch (_) {
      // Abaikan error platform channel (mis. widget test atau platform unsupported).
    }

    return resolveFallback(
      envVersion: envVersion,
      envBuildNumber: envBuildNumber,
    );
  }

  /// Menghitung nilai fallback dari `--dart-define` atau default aman `1.0.0` / `1`.
  @visibleForTesting
  static AppVersionInfo resolveFallback({
    String envVersion = _kDartDefineVersion,
    String envBuildNumber = _kDartDefineBuildNumber,
  }) {
    final cleanEnvVersion = envVersion.trim();
    final cleanEnvBuild = envBuildNumber.trim();
    if (cleanEnvVersion.isNotEmpty) {
      return AppVersionInfo(
        version: cleanEnvVersion,
        buildNumber: cleanEnvBuild,
      );
    }
    if (cleanEnvBuild.isNotEmpty) {
      return AppVersionInfo(
        version: AppVersionInfo.fallback.version,
        buildNumber: cleanEnvBuild,
      );
    }
    return AppVersionInfo.fallback;
  }

  /// Reset cache dan opsional mengganti loader untuk keperluan unit/widget test.
  @visibleForTesting
  static void resetForTest({AppVersionLoader? loader}) {
    _epoch++;
    _cached = null;
    _pending = null;
    _customLoader = loader;
  }
}

/// Widget teks ringkas yang menampilkan versi aplikasi secara dinamis.
class AppVersionText extends StatefulWidget {
  const AppVersionText({
    super.key,
    this.prefix = '',
    this.style,
    this.textAlign,
  });

  final String prefix;
  final TextStyle? style;
  final TextAlign? textAlign;

  @override
  State<AppVersionText> createState() => _AppVersionTextState();
}

class _AppVersionTextState extends State<AppVersionText> {
  late final Future<AppVersionInfo> _future = AppVersion.load();

  @override
  Widget build(BuildContext context) {
    return FutureBuilder<AppVersionInfo>(
      future: _future,
      initialData: AppVersion.cached,
      builder: (context, snapshot) {
        final info = snapshot.data;
        final label = info == null ? '' : '${widget.prefix}${info.formatted}';
        return Text(
          label,
          textAlign: widget.textAlign,
          style: widget.style,
        );
      },
    );
  }
}
