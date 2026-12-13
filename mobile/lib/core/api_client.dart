import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:http/http.dart' as http;
import 'package:shared_preferences/shared_preferences.dart';

import 'json_utils.dart';

/// Konfigurasi default, dapat diganti saat build:
/// `flutter build apk --dart-define=API_BASE_URL=... --dart-define=API_KEY=...`
const String kDefaultBaseUrl = String.fromEnvironment(
  'API_BASE_URL',
  defaultValue: 'https://aksarakelas.my.id/api/v1',
);
const String kDefaultApiKey = String.fromEnvironment(
  'API_KEY',
  defaultValue: '',
);

const String _kPrefBaseUrl = 'eraport_base_url';
const String _kPrefAccess = 'eraport_access_token';
const String _kPrefRefresh = 'eraport_refresh_token';
const String _kPrefImpAccess = 'eraport_impersonator_access_token';
const String _kPrefImpRefresh = 'eraport_impersonator_refresh_token';
const String _kPrefImpName = 'eraport_impersonated_name';
const String _kPrefStudentSession = 'eraport_student_session';

const String kStudentTokenAlphabet = '23456789ABCDEFGHJKLMNPQRSTUVWXYZ';

String normalizeStudentTokenCode(String raw) {
  return raw.toUpperCase().replaceAll(RegExp(r'[^A-Z0-9]'), '');
}

String formatStudentTokenCode(String raw) {
  final cleaned = normalizeStudentTokenCode(raw);
  final capped = cleaned.length > 10 ? cleaned.substring(0, 10) : cleaned;
  if (capped.length <= 5) return capped;
  return '${capped.substring(0, 5)}-${capped.substring(5)}';
}

bool isValidStudentTokenCode(String raw) {
  final canonical = normalizeStudentTokenCode(raw);
  if (canonical.length != 10) return false;
  for (var i = 0; i < canonical.length; i++) {
    if (!kStudentTokenAlphabet.contains(canonical[i])) return false;
  }
  return true;
}

/// Metadata sesi token sementara siswa (tanpa kata sandi/refresh token).
class StudentSessionMeta {
  const StudentSessionMeta({
    required this.studentId,
    required this.studentName,
    required this.classId,
    required this.sessionId,
    required this.sessionTitle,
    required this.sessionType,
    this.targetEntityType = '',
    this.targetEntityId,
    this.tokenScope = '',
    this.nis = '',
    this.nisn = '',
    this.teachingAssignmentId,
    this.expiresAt = '',
  });

  factory StudentSessionMeta.fromJson(JsonMap json) {
    final sessType = jStr(json['session_type'], 'lms_class');
    final rawTargetId = jStr(json['target_entity_id']);
    final rawScope = jStr(json['token_scope']);
    return StudentSessionMeta(
      studentId: jStr(json['student_id']),
      studentName: jStr(json['student_name'], 'Siswa'),
      nis: jStr(json['nis']),
      nisn: jStr(json['nisn']),
      classId: jStr(json['class_id']),
      sessionId: jStr(json['session_id']),
      sessionTitle: jStr(json['session_title'], 'Sesi Belajar'),
      sessionType: sessType,
      targetEntityType: jStr(json['target_entity_type']),
      targetEntityId: rawTargetId.isEmpty ? null : rawTargetId,
      tokenScope: rawScope.isEmpty ? sessType : rawScope,
      teachingAssignmentId: jStr(json['teaching_assignment_id']).isEmpty
          ? null
          : jStr(json['teaching_assignment_id']),
      expiresAt: jStr(json['expires_at']),
    );
  }

  final String studentId;
  final String studentName;
  final String nis;
  final String nisn;
  final String classId;
  final String sessionId;
  final String sessionTitle;
  final String sessionType;
  final String targetEntityType;
  final String? targetEntityId;
  final String tokenScope;
  final String? teachingAssignmentId;
  final String expiresAt;

  bool get isCbtExam =>
      sessionType.trim().toLowerCase() == 'cbt_exam' ||
      tokenScope.trim().toLowerCase() == 'cbt_exam';

  JsonMap toJson() => <String, dynamic>{
        'student_id': studentId,
        'student_name': studentName,
        'nis': nis,
        'nisn': nisn,
        'class_id': classId,
        'session_id': sessionId,
        'session_title': sessionTitle,
        'session_type': sessionType,
        if (targetEntityType.isNotEmpty) 'target_entity_type': targetEntityType,
        if (targetEntityId != null && targetEntityId!.isNotEmpty)
          'target_entity_id': targetEntityId,
        if (tokenScope.isNotEmpty) 'token_scope': tokenScope,
        if (teachingAssignmentId != null && teachingAssignmentId!.isNotEmpty)
          'teaching_assignment_id': teachingAssignmentId,
        'expires_at': expiresAt,
      };
}

/// Respons media terautentikasi dari `GET /media/:id/stream`.
class DownloadedMedia {
  const DownloadedMedia({
    required this.bytes,
    required this.mimeType,
    this.fileName,
  });

  final Uint8List bytes;
  final String mimeType;
  final String? fileName;

  bool get isImage => mimeType.toLowerCase().startsWith('image/');
  bool get isPdf => mimeType.toLowerCase().contains('application/pdf');
}

/// Error API dengan pesan siap tampil untuk guru.
class ApiException implements Exception {
  ApiException(this.statusCode, this.message, {this.errorCode});

  final int statusCode;
  final String message;
  final String? errorCode;

  bool get isLocked => statusCode == 423;
  bool get isUnauthorized => statusCode == 401;
  bool get isSubscriptionExpired => statusCode == 402;
  bool get isAttemptExpired =>
      statusCode == 409 &&
      (errorCode == 'attempt_expired' ||
          errorCode == 'attempt_already_submitted' ||
          message == 'attempt_expired' ||
          message == 'attempt_already_submitted');

  @override
  String toString() => message;
}

/// Pengguna aktif dari `GET /me`.
class AppUser {
  AppUser({
    required this.id,
    required this.username,
    required this.namaLengkap,
    required this.role,
    required this.schoolId,
    this.email = '',
    this.nip = '',
    this.noHp = '',
    this.jenisKelamin = '',
    this.tempatLahir = '',
    this.tanggalLahir = '',
    this.alamat = '',
    this.avatar = '',
  });

  factory AppUser.fromJson(JsonMap json) => AppUser(
        id: jStr(json['id']),
        username: jStr(json['username']),
        namaLengkap: jStr(json['nama_lengkap']),
        role: jStr(json['role']),
        schoolId: jStr(json['school_id']),
        email: jStr(json['email']),
        nip: jStr(json['nip']),
        noHp: jStr(json['no_hp']),
        jenisKelamin: jStr(json['jenis_kelamin']),
        tempatLahir: jStr(json['tempat_lahir']),
        tanggalLahir: jStr(json['tanggal_lahir']),
        alamat: jStr(json['alamat']),
        avatar: jStr(json['avatar']),
      );

  final String id;
  final String username;
  final String namaLengkap;
  final String role;
  final String schoolId;
  final String email;
  final String nip;
  final String noHp;
  final String jenisKelamin;
  final String tempatLahir;
  final String tanggalLahir;
  final String alamat;
  final String avatar;

  String get displayName =>
      namaLengkap.trim().isNotEmpty ? namaLengkap.trim() : username;
}

enum AuthStatus { initializing, loggedOut, loggedIn }

enum _RefreshOutcome { refreshed, unauthorized, transientError }

/// Abstraksi penyimpanan token agar dapat diuji tanpa channel platform.
abstract class TokenStorage {
  Future<String?> read(String key);
  Future<void> write(String key, String value);
  Future<void> delete(String key);
}

class SecureTokenStorage implements TokenStorage {
  SecureTokenStorage([FlutterSecureStorage? storage])
      : _storage = storage ?? const FlutterSecureStorage();

  final FlutterSecureStorage _storage;

  @override
  Future<String?> read(String key) => _storage.read(key: key);

  @override
  Future<void> write(String key, String value) =>
      _storage.write(key: key, value: value);

  @override
  Future<void> delete(String key) => _storage.delete(key: key);
}

class ApiClient extends ChangeNotifier {
  ApiClient({
    http.Client? httpClient,
    TokenStorage? tokenStorage,
  })  : _http = httpClient ?? http.Client(),
        _tokenStorage = tokenStorage ?? SecureTokenStorage();

  static const Duration _timeout = Duration(seconds: 60);
  static const Duration _logoutTimeout = Duration(seconds: 5);

  SharedPreferences? _prefs;
  final TokenStorage _tokenStorage;
  final Map<String, String> _memoryFallback = <String, String>{};
  final String _baseUrl = kDefaultBaseUrl;
  final String _apiKey = kDefaultApiKey;
  String? _accessToken;
  String? _refreshToken;
  String? _impersonatorAccessToken;
  String? _impersonatorRefreshToken;
  String _impersonatedName = '';
  StudentSessionMeta? _studentSession;
  bool _lastExpiredWasTokenSession = false;
  AppUser? _user;
  AuthStatus _status = AuthStatus.initializing;
  Future<_RefreshOutcome>? _refreshing;
  final http.Client _http;
  final List<VoidCallback> _tenantClearListeners = [];

  void addTenantClearListener(VoidCallback listener) {
    if (!_tenantClearListeners.contains(listener)) {
      _tenantClearListeners.add(listener);
    }
  }

  void removeTenantClearListener(VoidCallback listener) {
    _tenantClearListeners.remove(listener);
  }

  void clearTenantCaches() {
    for (final listener in List<VoidCallback>.of(_tenantClearListeners)) {
      listener();
    }
  }

  String get baseUrl => _baseUrl;
  String get apiKey => _apiKey;
  String? get accessToken => _accessToken;
  @visibleForTesting
  String? get refreshTokenForTest => _refreshToken;
  AppUser? get user => _user;
  AuthStatus get status => _status;
  bool get isLoggedIn => _status == AuthStatus.loggedIn;
  StudentSessionMeta? get studentSession => _studentSession;
  bool get isTokenSession =>
      _studentSession != null || jStr(claims['token_scope']).isNotEmpty;
  bool get isCbtExamSession =>
      jStr(claims['token_scope']).trim().toLowerCase() == 'cbt_exam' ||
      (_studentSession?.isCbtExam ?? false);
  String get cbtTargetExamId {
    final fromClaim = jStr(claims['target_entity_id']).trim();
    if (fromClaim.isNotEmpty) return fromClaim;
    return (_studentSession?.targetEntityId ?? '').trim();
  }
  bool get lastExpiredWasTokenSession => _lastExpiredWasTokenSession;
  String get studentId {
    final fromClaim = jStr(claims['student_id']);
    if (fromClaim.isNotEmpty) return fromClaim;
    return _studentSession?.studentId ?? '';
  }

  bool consumeExpiredTokenSessionNotice() {
    final was = _lastExpiredWasTokenSession;
    _lastExpiredWasTokenSession = false;
    return was;
  }

  Map<String, dynamic> get claims => _decodeClaims(_accessToken);

  String get role {
    final fromUser = _user?.role ?? '';
    final raw = fromUser.isNotEmpty ? fromUser : jStr(claims['role']);
    return normalizeRole(raw);
  }

  /// Menormalkan peran legacy (`guru` -> `guru_mapel`) ke 7 peran kanonis Aksara Kelas.
  static String normalizeRole(String raw) {
    final r = raw.trim().toLowerCase();
    if (r == 'guru') return 'guru_mapel';
    return r;
  }

  static String roleLabelFor(String raw) {
    switch (normalizeRole(raw)) {
      case 'super_admin':
        return 'Super Admin';
      case 'admin':
        return 'Admin Sekolah';
      case 'kepsek':
        return 'Kepala Sekolah';
      case 'wali_kelas':
        return 'Wali Kelas';
      case 'guru_mapel':
        return 'Guru Mapel';
      case 'siswa':
        return 'Siswa';
      case 'orang_tua':
        return 'Orang Tua';
      default:
        return raw.isNotEmpty ? raw : 'Pengguna';
    }
  }

  bool get isSuperAdmin => role == 'super_admin';
  bool get isAdmin => role == 'admin';
  bool get isAdminLike => isSuperAdmin || isAdmin;
  bool get isKepsek => role == 'kepsek';
  bool get isWaliKelas => role == 'wali_kelas';
  bool get isGuruMapel => role == 'guru_mapel';
  bool get isSiswa => role == 'siswa';
  bool get isOrangTua => role == 'orang_tua';
  bool get isTeacher => isWaliKelas || isGuruMapel;
  bool get isOversight => isAdminLike || isKepsek;
  bool get isStaffWrite => isAdminLike || isTeacher;
  bool get isReadOnlyRole => isKepsek || isSiswa || isOrangTua;
  String get roleLabel => roleLabelFor(role);

  bool get isImpersonating =>
      _impersonatorAccessToken != null ||
      jStr(claims['impersonated_by']).isNotEmpty;

  /// Nama admin yang sedang mendampingi (dari klaim token).
  String get impersonatedBy => jStr(claims['impersonated_by']);

  /// Nama guru yang sedang didampingi.
  String get impersonatedUserName => _impersonatedName.isNotEmpty
      ? _impersonatedName
      : (_user?.displayName ?? '');

  /// Origin server (tanpa `/api/v1`) untuk memuat foto lewat URL relatif.
  String get origin {
    final uri = Uri.parse(_baseUrl);
    return uri
        .replace(path: '', query: null, fragment: null)
        .toString()
        .replaceAll(RegExp(r'/$'), '');
  }

  /// Header untuk `Image.network` agar foto bukti terautentikasi.
  Map<String, String> get authHeaders => _headers(true);

  String resolveUrl(String fileUrl) {
    if (fileUrl.startsWith('http://') || fileUrl.startsWith('https://')) {
      return fileUrl;
    }
    if (fileUrl.startsWith('/api/v1')) return '$origin$fileUrl';
    return '$_baseUrl${fileUrl.startsWith('/') ? '' : '/'}$fileUrl';
  }

  // ---------------------------------------------------------------- init ---

  Future<String?> _safeSecureRead(String key) async {
    try {
      return await _tokenStorage.read(key);
    } on MissingPluginException {
      return _memoryFallback[key];
    } on UnimplementedError {
      return _memoryFallback[key];
    }
  }

  Future<bool> _safeSecureWrite(String key, String value) async {
    try {
      await _tokenStorage.write(key, value);
      return true;
    } on MissingPluginException {
      _memoryFallback[key] = value;
      return true;
    } on UnimplementedError {
      _memoryFallback[key] = value;
      return true;
    }
  }

  Future<void> _safeSecureDelete(String key) async {
    try {
      await _tokenStorage.delete(key);
    } on MissingPluginException {
      _memoryFallback.remove(key);
    } on UnimplementedError {
      _memoryFallback.remove(key);
    }
  }

  Future<String?> _readWithMigration(String key) async {
    final secureVal = await _safeSecureRead(key);
    final legacyVal = _prefs?.getString(key);
    if (legacyVal != null && legacyVal.isNotEmpty) {
      if (secureVal == null || secureVal.isEmpty) {
        final wrote = await _safeSecureWrite(key, legacyVal);
        if (wrote) {
          await _prefs?.remove(key);
        }
        return legacyVal;
      }
      await _prefs?.remove(key);
    } else if (legacyVal != null) {
      await _prefs?.remove(key);
    }
    return (secureVal == null || secureVal.isEmpty) ? null : secureVal;
  }

  Future<void> init() async {
    _prefs = await SharedPreferences.getInstance();
    // URL server selalu default; hapus override lama dari versi sebelumnya.
    await _prefs?.remove(_kPrefBaseUrl);
    _accessToken = await _readWithMigration(_kPrefAccess);
    _refreshToken = await _readWithMigration(_kPrefRefresh);
    _impersonatorAccessToken = await _readWithMigration(_kPrefImpAccess);
    _impersonatorRefreshToken = await _readWithMigration(_kPrefImpRefresh);
    _impersonatedName = (await _readWithMigration(_kPrefImpName)) ?? '';
    final rawStudentSess = await _readWithMigration(_kPrefStudentSession);
    if (rawStudentSess != null && rawStudentSess.isNotEmpty) {
      try {
        final decoded = jsonDecode(rawStudentSess);
        if (decoded is Map) {
          _studentSession =
              StudentSessionMeta.fromJson(Map<String, dynamic>.from(decoded));
        }
      } catch (_) {
        _studentSession = null;
      }
    }

    if (_accessToken != null && _accessToken!.isNotEmpty && isTokenSession) {
      final expSec = jInt(claims['exp'], 0);
      final nowSec = DateTime.now().millisecondsSinceEpoch ~/ 1000;
      if (expSec > 0 && nowSec >= expSec) {
        await _clearSession();
        _lastExpiredWasTokenSession = true;
        _setStatus(AuthStatus.loggedOut);
        return;
      }
      _user = AppUser(
        id: studentId,
        username: _studentSession?.nis.isNotEmpty == true
            ? _studentSession!.nis
            : 'siswa',
        namaLengkap: _studentSession?.studentName ?? 'Siswa Sesi',
        role: 'siswa',
        schoolId: jStr(claims['school_id']),
      );
      _setStatus(AuthStatus.loggedIn);
      return;
    }

    if (_accessToken == null || _accessToken!.isEmpty) {
      if (_refreshToken != null && _refreshToken!.isNotEmpty) {
        final outcome = await _tryRefreshOutcome();
        if (outcome != _RefreshOutcome.refreshed) {
          if (outcome == _RefreshOutcome.unauthorized) {
            await _onSessionExpired();
          } else {
            _setStatus(AuthStatus.loggedOut);
          }
          return;
        }
      } else {
        _setStatus(AuthStatus.loggedOut);
        return;
      }
    }

    try {
      await loadMe();
      _setStatus(AuthStatus.loggedIn);
    } on ApiException catch (e) {
      if (e.isUnauthorized) {
        if (_accessToken != null &&
            _accessToken!.isNotEmpty &&
            _user != null) {
          _setStatus(AuthStatus.loggedIn);
        } else {
          await _clearSession();
          _setStatus(AuthStatus.loggedOut);
        }
      } else {
        // Server tidak terjangkau: tetap masuk dengan token tersimpan.
        _setStatus(AuthStatus.loggedIn);
      }
    }
  }

  void _setStatus(AuthStatus next) {
    _status = next;
    notifyListeners();
  }

  // ---------------------------------------------------------------- auth ---

  Future<void> login(
    String username,
    String password, {
    bool rememberMe = true,
  }) async {
    final res = await _request(
      (headers) => _http.post(
        _uri('/login'),
        headers: headers,
        body: jsonEncode({
          'username': username.trim(),
          'password': password,
          'remember_me': rememberMe,
          'client_type': 'mobile',
        }),
      ),
      auth: false,
    );
    final data = _decode(res);
    final access =
        jStr(data is Map ? (data['access_token'] ?? data['token']) : null);
    if (access.isEmpty) {
      throw ApiException(
          res.statusCode, 'Token login tidak diterima dari server.');
    }
    _accessToken = access;
    _refreshToken = jStr(data['refresh_token']).isEmpty
        ? null
        : jStr(data['refresh_token']);
    _impersonatorAccessToken = null;
    _impersonatorRefreshToken = null;
    _impersonatedName = '';
    _studentSession = null;
    _lastExpiredWasTokenSession = false;
    await _persistTokens();
    try {
      await loadMe();
    } on ApiException {
      await _clearSession();
      rethrow;
    }
    clearTenantCaches();
    _setStatus(AuthStatus.loggedIn);
  }

  /// Masuk siswa menggunakan kode token sesi 10 karakter (tanpa kata sandi / refresh token).
  Future<StudentSessionMeta> redeemStudentToken(String rawCode) async {
    final formatted = formatStudentTokenCode(rawCode);
    final res = await _request(
      (headers) => _http.post(
        _uri('/student-tokens/redeem'),
        headers: headers,
        body: jsonEncode({'token': formatted}),
      ),
      auth: false,
    );
    if (res.statusCode == 429) {
      var retryAfter = 60;
      try {
        final map = jsonDecode(utf8.decode(res.bodyBytes, allowMalformed: true));
        if (map is Map) {
          final rawRetry = jInt(map['retry_after'], 60);
          if (rawRetry > 0) retryAfter = rawRetry;
        }
      } catch (_) {}
      throw ApiException(
        429,
        'Terlalu banyak percobaan kode salah. Coba lagi dalam $retryAfter detik.',
      );
    }
    final data = _decode(res);
    final map = jMap(data);
    final access = jStr(map['access_token'] ?? map['token']);
    if (access.isEmpty) {
      throw ApiException(
        res.statusCode,
        'Token sesi tidak diterima dari server.',
      );
    }
    final studentMap = jMap(map['student']);
    final sessionMap = jMap(map['session']);
    final sessionType = jStr(sessionMap['session_type'], 'lms_class');
    final rawTargetEntityId = jStr(sessionMap['target_entity_id']);
    final meta = StudentSessionMeta(
      studentId: jStr(studentMap['id']),
      studentName: jStr(studentMap['nama'], 'Siswa'),
      nis: jStr(studentMap['nis']),
      nisn: jStr(studentMap['nisn']),
      classId: jStr(sessionMap['class_id'], jStr(studentMap['class_id'])),
      sessionId: jStr(sessionMap['id']),
      sessionTitle: jStr(sessionMap['title'], 'Sesi Belajar'),
      sessionType: sessionType,
      targetEntityType: jStr(sessionMap['target_entity_type']),
      targetEntityId: rawTargetEntityId.isEmpty ? null : rawTargetEntityId,
      tokenScope: sessionType,
      teachingAssignmentId: jStr(sessionMap['teaching_assignment_id']).isEmpty
          ? null
          : jStr(sessionMap['teaching_assignment_id']),
      expiresAt: jStr(map['expires_at'], jStr(sessionMap['expires_at'])),
    );

    _accessToken = access;
    _refreshToken = null;
    _impersonatorAccessToken = null;
    _impersonatorRefreshToken = null;
    _impersonatedName = '';
    _studentSession = meta;
    _lastExpiredWasTokenSession = false;
    _user = AppUser(
      id: meta.studentId,
      username: meta.nis.isNotEmpty ? meta.nis : 'siswa',
      namaLengkap: meta.studentName,
      role: 'siswa',
      schoolId: jStr(claims['school_id']),
    );
    await _persistTokens();
    clearTenantCaches();
    _setStatus(AuthStatus.loggedIn);
    return meta;
  }

  Future<AppUser> loadMe() async {
    final data = await get('/me');
    final me = AppUser.fromJson(jObject(data));
    _user = me;
    notifyListeners();
    return me;
  }

  Future<void> logout() async {
    final refresh = (_refreshToken != null && _refreshToken!.isNotEmpty)
        ? _refreshToken
        : _impersonatorRefreshToken;
    if (refresh != null && refresh.isNotEmpty) {
      try {
        await _http
            .post(
              _uri('/logout'),
              headers: _headers(true),
              body: jsonEncode({'refresh_token': refresh}),
            )
            .timeout(_logoutTimeout);
      } catch (_) {
        // Best-effort revocation: abaikan error jaringan/timeout saat logout.
      }
    }
    await _clearSession();
    _setStatus(AuthStatus.loggedOut);
  }

  Future<void> _clearSession() async {
    _accessToken = null;
    _refreshToken = null;
    _impersonatorAccessToken = null;
    _impersonatorRefreshToken = null;
    _impersonatedName = '';
    _studentSession = null;
    _user = null;
    await _safeSecureDelete(_kPrefAccess);
    await _safeSecureDelete(_kPrefRefresh);
    await _safeSecureDelete(_kPrefImpAccess);
    await _safeSecureDelete(_kPrefImpRefresh);
    await _safeSecureDelete(_kPrefImpName);
    await _safeSecureDelete(_kPrefStudentSession);
    await _prefs?.remove(_kPrefAccess);
    await _prefs?.remove(_kPrefRefresh);
    await _prefs?.remove(_kPrefImpAccess);
    await _prefs?.remove(_kPrefImpRefresh);
    await _prefs?.remove(_kPrefImpName);
    await _prefs?.remove(_kPrefStudentSession);
    clearTenantCaches();
  }

  Future<void> _persistTokens() async {
    Future<void> put(String key, String? value) async {
      if (value == null || value.isEmpty) {
        await _safeSecureDelete(key);
      } else {
        await _safeSecureWrite(key, value);
      }
      await _prefs?.remove(key);
    }

    await put(_kPrefAccess, _accessToken);
    await put(_kPrefRefresh, _refreshToken);
    await put(_kPrefImpAccess, _impersonatorAccessToken);
    await put(_kPrefImpRefresh, _impersonatorRefreshToken);
    await put(_kPrefImpName, _impersonatedName);
    await put(
      _kPrefStudentSession,
      _studentSession == null ? null : jsonEncode(_studentSession!.toJson()),
    );
  }

  /// Menukar refresh token menjadi access token baru. Hanya satu refresh
  /// berjalan pada satu waktu; request lain menunggu hasil yang sama.
  Future<_RefreshOutcome> _tryRefreshOutcome() {
    final existing = _refreshing;
    if (existing != null) return existing;
    final future = _doRefresh().whenComplete(() => _refreshing = null);
    _refreshing = future;
    return future;
  }

  Future<_RefreshOutcome> _doRefresh() async {
    final refresh = _refreshToken;
    if (refresh == null || refresh.isEmpty) {
      return _RefreshOutcome.unauthorized;
    }
    try {
      final res = await _http
          .post(
            _uri('/refresh'),
            headers: _headers(false),
            body: jsonEncode({'refresh_token': refresh}),
          )
          .timeout(_timeout);
      if (res.statusCode == 401) {
        return _RefreshOutcome.unauthorized;
      }
      if (res.statusCode < 200 || res.statusCode >= 300) {
        return _RefreshOutcome.transientError;
      }
      final data = jsonDecode(utf8.decode(res.bodyBytes));
      final access =
          jStr(data is Map ? (data['access_token'] ?? data['token']) : null);
      if (access.isEmpty) return _RefreshOutcome.transientError;
      _accessToken = access;
      final nextRefresh = jStr(data['refresh_token']);
      if (nextRefresh.isNotEmpty) _refreshToken = nextRefresh;
      await _persistTokens();
      return _RefreshOutcome.refreshed;
    } catch (_) {
      return _RefreshOutcome.transientError;
    }
  }

  Future<void> _onSessionExpired() async {
    if (_impersonatorAccessToken != null) {
      await stopImpersonation();
    } else {
      await _clearSession();
      _setStatus(AuthStatus.loggedOut);
    }
  }

  // --------------------------------------------------- impersonation -------

  /// Admin masuk sebagai pengguna lain. Token admin asli disimpan di secure storage.
  Future<void> startImpersonation(String teacherId,
      {String? teacherName}) async {
    final data = await post('/users/$teacherId/impersonate');
    final map = jMap(data);
    final token = jStr(map['access_token'] ?? map['token']);
    if (token.isEmpty) {
      throw ApiException(200, 'Token pendampingan tidak diterima.');
    }

    final previousAccess = _accessToken;
    final previousRefresh = _refreshToken;
    final previousUser = _user;
    final previousName = _impersonatedName;
    final previousImpAccess = _impersonatorAccessToken;
    final previousImpRefresh = _impersonatorRefreshToken;

    if (_impersonatorAccessToken == null) {
      _impersonatorAccessToken = _accessToken;
      _impersonatorRefreshToken = _refreshToken;
    }
    _accessToken = token;
    _refreshToken = null; // token pendampingan tidak punya refresh token
    final userMap = jMap(map['user']);
    _impersonatedName = jStr(userMap['nama_lengkap']).isNotEmpty
        ? jStr(userMap['nama_lengkap'])
        : (teacherName ?? jStr(userMap['username']));
    await _persistTokens();
    try {
      await loadMe();
      clearTenantCaches();
    } catch (_) {
      _accessToken = previousAccess;
      _refreshToken = previousRefresh;
      _user = previousUser;
      _impersonatedName = previousName;
      _impersonatorAccessToken = previousImpAccess;
      _impersonatorRefreshToken = previousImpRefresh;
      await _persistTokens();
      notifyListeners();
      rethrow;
    }
  }

  /// Kembali ke sesi admin asli.
  Future<void> stopImpersonation() async {
    final original = _impersonatorAccessToken;
    if (original == null) return;
    _accessToken = original;
    _refreshToken = _impersonatorRefreshToken;
    _impersonatorAccessToken = null;
    _impersonatorRefreshToken = null;
    _impersonatedName = '';
    await _persistTokens();
    try {
      await loadMe();
    } on ApiException catch (e) {
      if (e.isUnauthorized) {
        // Token admin kedaluwarsa dan tidak bisa di-refresh.
        await _clearSession();
        _setStatus(AuthStatus.loggedOut);
        return;
      }
    }
    clearTenantCaches();
    notifyListeners();
  }

  // ------------------------------------------------------------ helpers ---

  /// Hapus `school_id` dari payload jika peran bukan `super_admin`.
  /// Guru/admin sekolah mendapat konteks sekolah dari JWT; mengirimnya memicu 400.
  Map<String, dynamic> stripSchoolId(Map<String, dynamic> payload) {
    final copy = Map<String, dynamic>.from(payload);
    if (isSuperAdmin) {
      final sid = copy['school_id'];
      if (sid == null || sid.toString().isEmpty) copy.remove('school_id');
      return copy;
    }
    copy.remove('school_id');
    return copy;
  }

  // -------------------------------------------------------------- HTTP ----

  Uri _uri(String path, [Map<String, dynamic>? query]) {
    final base = Uri.parse('$_baseUrl$path');
    if (query == null || query.isEmpty) return base;
    final params = <String, String>{};
    query.forEach((key, value) {
      if (value == null) return;
      final text = value.toString();
      if (text.isEmpty) return;
      params[key] = text;
    });
    return base.replace(queryParameters: {...base.queryParameters, ...params});
  }

  Map<String, String> _headers(bool auth, {bool json = true}) {
    return {
      if (json) 'Content-Type': 'application/json',
      'Accept': 'application/json',
      if (_apiKey.isNotEmpty) 'X-API-Key': _apiKey,
      if (auth && _accessToken != null) 'Authorization': 'Bearer $_accessToken',
    };
  }

  bool _isNonSessionCredential401(http.Response res) {
    if (res.statusCode != 401 || res.bodyBytes.isEmpty) return false;
    try {
      final text = utf8.decode(res.bodyBytes, allowMalformed: true);
      final data = jsonDecode(text);
      if (data is Map) {
        final err = jStr(data['error']).toLowerCase();
        final msg = jStr(data['message']).toLowerCase();
        if (err == 'current password is incorrect' ||
            msg == 'current password is incorrect') {
          return true;
        }
      }
    } catch (_) {}
    return false;
  }

  Future<http.Response> _request(
    Future<http.Response> Function(Map<String, String> headers) send, {
    bool auth = true,
    bool json = true,
  }) async {
    try {
      var res = await send(_headers(auth, json: json)).timeout(_timeout);
      if (res.statusCode == 401 && auth) {
        if (_isNonSessionCredential401(res)) {
          return res;
        }
        // Token-session siswa tidak memiliki refresh token: jangan pernah memanggil /refresh!
        if (isTokenSession) {
          await _clearSession();
          _lastExpiredWasTokenSession = true;
          _setStatus(AuthStatus.loggedOut);
          throw ApiException(
            401,
            'Sesi token siswa telah berakhir atau ditutup. Masukkan kode baru dari guru.',
          );
        }
        final wasImpersonating = _impersonatorAccessToken != null;
        final outcome = await _tryRefreshOutcome();
        if (outcome == _RefreshOutcome.refreshed) {
          res = await send(_headers(auth, json: json)).timeout(_timeout);
        }
        if (res.statusCode == 401) {
          if (outcome == _RefreshOutcome.refreshed &&
              _isNonSessionCredential401(res)) {
            return res;
          }
          if (outcome == _RefreshOutcome.transientError) {
            throw ApiException(
              0,
              'Gagal memperbarui sesi karena masalah jaringan. Coba lagi.',
            );
          }
          await _onSessionExpired();
          throw ApiException(
            401,
            wasImpersonating
                ? 'Sesi pendampingan berakhir. Anda kembali ke akun admin.'
                : 'Sesi login berakhir. Silakan masuk kembali.',
          );
        }
      }
      return res;
    } on SocketException {
      throw ApiException(
          0, 'Tidak dapat terhubung ke server. Periksa koneksi internet.');
    } on TimeoutException {
      throw ApiException(0, 'Koneksi ke server terlalu lama. Coba lagi.');
    } on http.ClientException {
      throw ApiException(
          0, 'Gagal menghubungi server. Periksa koneksi internet.');
    }
  }

  dynamic _decode(http.Response res) {
    final status = res.statusCode;
    final text = res.bodyBytes.isEmpty
        ? ''
        : utf8.decode(res.bodyBytes, allowMalformed: true);
    if (status >= 200 && status < 300) {
      if (text.isEmpty) return null;
      try {
        return jsonDecode(text);
      } catch (_) {
        return null;
      }
    }
    String? errCode;
    try {
      final decoded = jsonDecode(text);
      if (decoded is Map && decoded['error'] != null) {
        final raw = decoded['error'].toString().trim();
        if (raw.isNotEmpty) errCode = raw;
      }
    } catch (_) {}
    throw ApiException(status, _errorMessage(status, text), errorCode: errCode);
  }

  String _errorMessage(int status, String body) {
    String? errorCode;
    String? message;
    try {
      final data = jsonDecode(body);
      if (data is Map) {
        final rawErr = data['error'];
        final rawMsg = data['message'];
        if (rawErr != null && rawErr.toString().isNotEmpty) {
          errorCode = rawErr.toString();
        }
        if (rawMsg != null && rawMsg.toString().isNotEmpty) {
          message = rawMsg.toString();
        }
      }
    } catch (_) {}
    if (status == 402 || errorCode == 'subscription_expired') {
      return message ??
          'Masa aktif langganan sekolah telah berakhir. Aplikasi dalam mode baca-saja (Read-Only). Hubungi Admin untuk perpanjangan.';
    }
    final serverMessage = message ?? errorCode;
    if (status == 423) {
      return serverMessage ??
          'Rapor sudah difinalisasi (terkunci). Data tidak dapat diubah.';
    }
    if (serverMessage != null && serverMessage.isNotEmpty) return serverMessage;
    switch (status) {
      case 400:
        return 'Permintaan tidak valid.';
      case 401:
        return 'Sesi login berakhir.';
      case 402:
        return 'Masa aktif langganan sekolah telah berakhir.';
      case 403:
        return 'Anda tidak memiliki akses.';
      case 404:
        return 'Data tidak ditemukan.';
      case 413:
        return 'Ukuran berkas terlalu besar.';
      default:
        return 'Terjadi kesalahan server (HTTP $status).';
    }
  }

  Future<dynamic> get(String path, {Map<String, dynamic>? query}) async {
    final res = await _request((h) => _http.get(_uri(path, query), headers: h));
    return _decode(res);
  }

  Future<dynamic> post(String path,
      {Object? body, Map<String, dynamic>? query}) async {
    final res = await _request(
      (h) => _http.post(_uri(path, query),
          headers: h, body: body == null ? null : jsonEncode(body)),
    );
    return _decode(res);
  }

  Future<dynamic> put(String path,
      {Object? body, Map<String, dynamic>? query}) async {
    final res = await _request(
      (h) => _http.put(_uri(path, query),
          headers: h, body: body == null ? null : jsonEncode(body)),
    );
    return _decode(res);
  }

  Future<dynamic> delete(String path, {Map<String, dynamic>? query}) async {
    final res =
        await _request((h) => _http.delete(_uri(path, query), headers: h));
    return _decode(res);
  }

  /// Fase 1: Daftar penugasan mengajar (otomatis di-scope backend sesuai peran).
  Future<List<JsonMap>> getTeachingAssignments({
    Map<String, dynamic> query = const {},
  }) async {
    final res = await get('/teaching-assignments', query: {
      'offset': 0,
      'limit': 200,
      ...query,
    });
    return jList(res);
  }

  /// Fase 1: Daftar jadwal pelajaran mingguan (otomatis di-scope backend sesuai peran).
  Future<List<JsonMap>> getSchedules({
    Map<String, dynamic> query = const {},
  }) async {
    final res = await get('/schedules', query: {
      'offset': 0,
      'limit': 300,
      ...query,
    });
    return jList(res);
  }

  /// Fase 1: Daftar anak tertaut untuk peran `orang_tua`.
  Future<List<JsonMap>> getMyParentLinks() async {
    final res = await get('/parent-links/me');
    return jList(res);
  }

  // ------------------------------------------------------- Fase 2: LMS ----

  Future<List<JsonMap>> getLmsClassrooms({
    Map<String, dynamic> query = const {},
  }) async {
    final res = await get('/lms/classrooms', query: query);
    return jList(res);
  }

  Future<JsonMap> getLmsClassroomDetail(String taId) async {
    final res = await get('/lms/classrooms/$taId');
    return jObject(res);
  }

  Future<List<JsonMap>> getLmsModules(String taId) async {
    final res = await get('/lms/classrooms/$taId/modules');
    return jList(res);
  }

  Future<List<JsonMap>> getLmsAnnouncements(String taId) async {
    final res = await get('/lms/classrooms/$taId/announcements');
    return jList(res);
  }

  Future<JsonMap> markMaterialProgress(
    String materialId, {
    String status = 'completed',
  }) async {
    final res = await post(
      '/lms/materials/$materialId/progress',
      body: {'status': status},
    );
    return jObject(res);
  }

  Future<List<JsonMap>> getLmsAssignments(String taId) async {
    final res = await get('/lms/classrooms/$taId/assignments');
    return jList(res);
  }

  Future<JsonMap> getLmsAssignmentDetail(String assignmentId) async {
    final res = await get('/lms/assignments/$assignmentId');
    return jMap(res);
  }

  Future<JsonMap> submitLmsAssignment(
    String assignmentId, {
    String textAnswer = '',
    List<String> mediaObjectIds = const [],
    bool saveAsDraft = false,
  }) async {
    final res = await post(
      '/lms/assignments/$assignmentId/submissions',
      body: {
        'text_answer': textAnswer,
        'media_object_ids': mediaObjectIds,
        'save_as_draft': saveAsDraft,
      },
    );
    return jMap(res);
  }

  Future<List<JsonMap>> getLmsAssignmentSubmissions(String assignmentId) async {
    final res = await get('/lms/assignments/$assignmentId/submissions');
    return jList(res);
  }

  Future<JsonMap> gradeLmsSubmission(
    String submissionId, {
    double? score,
    String feedback = '',
    String status = 'graded',
  }) async {
    final res = await put(
      '/lms/submissions/$submissionId/grade',
      body: {
        'score': score,
        'feedback': feedback,
        'status': status,
      },
    );
    return jObject(res);
  }

  Future<List<JsonMap>> getLmsAttendanceSessions({
    Map<String, dynamic> query = const {},
  }) async {
    final res = await get('/lms/attendance/sessions', query: query);
    return jList(res);
  }

  Future<JsonMap> getLmsAttendanceSessionDetail(String sessionId) async {
    final res = await get('/lms/attendance/sessions/$sessionId');
    return jObject(res);
  }

  Future<JsonMap> createLmsAttendanceSession(Map<String, dynamic> payload) async {
    final res = await post(
      '/lms/attendance/sessions',
      body: stripSchoolId(payload),
    );
    return jObject(res);
  }

  Future<List<JsonMap>> saveLmsAttendanceRecords(
    String sessionId,
    List<Map<String, dynamic>> records,
  ) async {
    final res = await put(
      '/lms/attendance/sessions/$sessionId/records',
      body: {'records': records},
    );
    return jList(res);
  }

  Future<JsonMap> getLmsAttendanceSummary({
    required String classId,
    required String academicYearId,
    required String semesterId,
    String source = 'derived_from_subjects',
  }) async {
    final res = await get('/lms/attendance/summary', query: {
      'class_id': classId,
      'academic_year_id': academicYearId,
      'semester_id': semesterId,
      'source': source,
    });
    return jMap(res);
  }

  Future<JsonMap> syncLmsAttendanceToReport({
    required String classId,
    required String academicYearId,
    required String semesterId,
    String source = 'derived_from_subjects',
    bool strict = false,
  }) async {
    final res = await post(
      '/lms/attendance/sync-report',
      body: stripSchoolId({
        'class_id': classId,
        'academic_year_id': academicYearId,
        'semester_id': semesterId,
        'source': source,
        'strict': strict,
      }),
    );
    return jMap(res);
  }

  // ------------------------------------------------------- Fase 3: CBT ----

  Future<List<JsonMap>> getClassroomCbtExams(String taId) async {
    final res = await get('/cbt/classrooms/$taId/exams');
    return jList(res);
  }

  Future<JsonMap> getCbtExamDetail(String examId) async {
    final res = await get('/cbt/exams/$examId');
    return jObject(res);
  }

  Future<JsonMap> startOrResumeCbtAttempt(String examId) async {
    final res = await post('/cbt/exams/$examId/attempts', body: const <String, dynamic>{});
    return jObject(res);
  }

  Future<JsonMap> getCbtAttempt(String attemptId) async {
    final res = await get('/cbt/attempts/$attemptId');
    return jObject(res);
  }

  Future<JsonMap> saveCbtAttemptAnswers(
    String attemptId,
    List<Map<String, dynamic>> answers,
  ) async {
    final res = await put(
      '/cbt/attempts/$attemptId/answers',
      body: {'answers': answers},
    );
    return jMap(res);
  }

  Future<JsonMap> submitCbtAttempt(String attemptId) async {
    final res = await post('/cbt/attempts/$attemptId/submit', body: const <String, dynamic>{});
    return jObject(res);
  }

  Future<JsonMap> getCbtAttemptResult(String attemptId) async {
    final res = await get('/cbt/attempts/$attemptId/result');
    return jObject(res);
  }

  // ------------------------------------------ Fase 3: E-Raport Kurmer v2 ---

  /// Ambil snapshot JSON rapor siswa (v2 Kurikulum Merdeka SD-SMP-SMA atau v1 PAUD).
  Future<JsonMap> getStudentReportSnapshot(
    String studentId, {
    required String academicYear,
    required int semester,
    Map<String, dynamic> extraQuery = const {},
  }) async {
    final res = await get(
      '/reports/students/$studentId/snapshot',
      query: {
        'academic_year': academicYear,
        'semester': semester,
        ...extraQuery,
      },
    );
    return jObject(res);
  }

  /// Unduh PDF rapor siswa dengan dukungan ukuran kertas (`a4` | `f4`).
  Future<Uint8List> downloadStudentReportPdf(
    String studentId, {
    required String academicYear,
    required int semester,
    String paper = 'a4',
    bool cover = false,
    Map<String, dynamic> extraQuery = const {},
  }) {
    final normalizedPaper = paper.trim().toLowerCase() == 'f4' ? 'f4' : 'a4';
    final path = cover
        ? '/reports/students/$studentId/cover-pdf'
        : '/reports/students/$studentId/pdf';
    return downloadBytes(
      path,
      query: {
        'academic_year': academicYear,
        'semester': semester,
        if (!cover) 'paper': normalizedPaper,
        ...extraQuery,
      },
    );
  }

  // ------------------------------------ Fase 4: Portal & Notifications ----

  /// Ringkasan Portal Siswa (`siswa` ber-akun; ditolak untuk token sesi siswa).
  Future<JsonMap> getStudentPortalOverview() async {
    final res = await get('/portal/student/overview');
    return jObject(res);
  }

  /// Ringkasan Portal Orang Tua dengan dukungan multi-anak (`student_id` opsional).
  Future<JsonMap> getParentPortalOverview({String? studentId}) async {
    final trimmed = studentId?.trim() ?? '';
    final res = await get(
      '/portal/parent/overview',
      query: trimmed.isEmpty ? null : {'student_id': trimmed},
    );
    return jObject(res);
  }

  /// Daftar notifikasi in-app (`data` + `meta: {offset, limit, total, unread_count}`).
  Future<JsonMap> getNotifications({
    bool unreadOnly = false,
    int limit = 20,
    int offset = 0,
  }) async {
    final res = await get(
      '/notifications',
      query: {
        'unread_only': unreadOnly ? 'true' : 'false',
        'limit': limit,
        'offset': offset,
      },
    );
    return jMap(res);
  }

  /// Tandai satu notifikasi sebagai telah dibaca.
  Future<JsonMap> markNotificationRead(String id) async {
    final res = await put('/notifications/${Uri.encodeComponent(id)}/read',
        body: const <String, dynamic>{});
    return jObject(res);
  }

  /// Tandai seluruh notifikasi pengguna saat ini sebagai telah dibaca.
  Future<JsonMap> markAllNotificationsRead() async {
    final res =
        await put('/notifications/read-all', body: const <String, dynamic>{});
    return jObject(res);
  }

  /// Daftarkan atau perbarui token push perangkat FCM.
  Future<JsonMap> registerFcmToken({
    required String platform,
    required String fcmToken,
    String deviceLabel = '',
  }) async {
    final res = await post(
      '/devices/fcm-token',
      body: {
        'platform': platform,
        'fcm_token': fcmToken,
        if (deviceLabel.trim().isNotEmpty) 'device_label': deviceLabel.trim(),
      },
    );
    return jObject(res);
  }

  /// Cabut token push perangkat FCM (misalnya saat keluar aplikasi).
  Future<JsonMap> revokeFcmToken(String fcmToken) async {
    final res = await delete(
      '/devices/fcm-token',
      query: {'fcm_token': fcmToken.trim()},
    );
    return jObject(res);
  }

  /// Unggah media privat LMS via `/media/upload`.
  Future<JsonMap> uploadMedia({
    required String filePath,
    required String scope,
    String? ownerEntityType,
    String? ownerEntityId,
    String? schoolId,
    String? fileName,
  }) async {
    final res = await _request(
      (h) async {
        final request = http.MultipartRequest('POST', _uri('/media/upload'));
        request.headers.addAll(h..remove('Content-Type'));
        request.fields['scope'] = scope;
        if (ownerEntityType != null && ownerEntityType.isNotEmpty) {
          request.fields['owner_entity_type'] = ownerEntityType;
        }
        if (ownerEntityId != null && ownerEntityId.isNotEmpty) {
          request.fields['owner_entity_id'] = ownerEntityId;
        }
        if (isSuperAdmin && schoolId != null && schoolId.isNotEmpty) {
          request.fields['school_id'] = schoolId;
        }
        request.files.add(await http.MultipartFile.fromPath(
          'file',
          filePath,
          filename: fileName,
        ));
        final streamed = await request.send();
        return http.Response.fromStream(streamed);
      },
      json: false,
    );
    return jMap(_decode(res));
  }

  /// Unduh media privat LMS via `/media/:id/stream` lengkap dengan MIME & nama berkas.
  Future<DownloadedMedia> downloadMediaObject(
    String mediaId, {
    String? fallbackMimeType,
    String? fallbackFileName,
  }) async {
    final res = await _request((h) {
      final headers = Map<String, String>.from(h)..['Accept'] = '*/*';
      return _http.get(_uri('/media/${Uri.encodeComponent(mediaId)}/stream'),
          headers: headers);
    });
    if (res.statusCode < 200 || res.statusCode >= 300) {
      final text = utf8.decode(res.bodyBytes, allowMalformed: true);
      throw ApiException(res.statusCode, _errorMessage(res.statusCode, text));
    }

    final bytes = res.bodyBytes;
    var mime = (res.headers['content-type'] ?? '').split(';').first.trim();
    if (mime.isEmpty || mime == 'application/octet-stream') {
      mime = _sniffMimeType(bytes) ??
          (fallbackMimeType != null && fallbackMimeType.isNotEmpty
              ? fallbackMimeType
              : 'application/octet-stream');
    }

    String? fileName = _parseContentDispositionFilename(
      res.headers['content-disposition'],
    );
    if (fileName == null || fileName.isEmpty) {
      fileName = (fallbackFileName != null && fallbackFileName.trim().isNotEmpty)
          ? fallbackFileName.trim()
          : _defaultFilenameForMime(mediaId, mime);
    }

    return DownloadedMedia(bytes: bytes, mimeType: mime, fileName: fileName);
  }

  static String? _sniffMimeType(Uint8List bytes) {
    if (bytes.length >= 4 &&
        bytes[0] == 0x89 &&
        bytes[1] == 0x50 &&
        bytes[2] == 0x4E &&
        bytes[3] == 0x47) {
      return 'image/png';
    }
    if (bytes.length >= 3 &&
        bytes[0] == 0xFF &&
        bytes[1] == 0xD8 &&
        bytes[2] == 0xFF) {
      return 'image/jpeg';
    }
    if (bytes.length >= 12 &&
        bytes[0] == 0x52 &&
        bytes[1] == 0x49 &&
        bytes[2] == 0x46 &&
        bytes[3] == 0x46 &&
        bytes[8] == 0x57 &&
        bytes[9] == 0x45 &&
        bytes[10] == 0x42 &&
        bytes[11] == 0x50) {
      return 'image/webp';
    }
    if (bytes.length >= 4 &&
        bytes[0] == 0x25 &&
        bytes[1] == 0x50 &&
        bytes[2] == 0x44 &&
        bytes[3] == 0x46) {
      return 'application/pdf';
    }
    return null;
  }

  static String? _parseContentDispositionFilename(String? header) {
    if (header == null || header.isEmpty) return null;
    final utf8Match =
        RegExp(r"filename\*=UTF-8''([^;\s]+)", caseSensitive: false)
            .firstMatch(header);
    if (utf8Match != null) {
      try {
        return Uri.decodeComponent(utf8Match.group(1)!).trim();
      } catch (_) {}
    }
    final quotedMatch =
        RegExp(r'filename="([^"]+)"', caseSensitive: false).firstMatch(header);
    if (quotedMatch != null) return quotedMatch.group(1)!.trim();
    final bareMatch = RegExp(r'filename=([^;\s]+)', caseSensitive: false)
        .firstMatch(header);
    if (bareMatch != null) return bareMatch.group(1)!.trim();
    return null;
  }

  static String _defaultFilenameForMime(String mediaId, String mime) {
    final shortId = mediaId.length > 8 ? mediaId.substring(0, 8) : mediaId;
    final lower = mime.toLowerCase();
    if (lower == 'image/png') return 'lampiran_$shortId.png';
    if (lower == 'image/jpeg' || lower == 'image/jpg') {
      return 'lampiran_$shortId.jpg';
    }
    if (lower == 'image/webp') return 'lampiran_$shortId.webp';
    if (lower == 'application/pdf') return 'lampiran_$shortId.pdf';
    if (lower.contains('wordprocessingml')) return 'lampiran_$shortId.docx';
    return 'lampiran_$shortId';
  }

  /// Unduh berkas biner (mis. PDF rapor).
  Future<Uint8List> downloadBytes(String path,
      {Map<String, dynamic>? query}) async {
    final res = await _request((h) {
      final headers = Map<String, String>.from(h)..['Accept'] = '*/*';
      return _http.get(_uri(path, query), headers: headers);
    });
    if (res.statusCode >= 200 && res.statusCode < 300) return res.bodyBytes;
    final text = utf8.decode(res.bodyBytes, allowMalformed: true);
    throw ApiException(res.statusCode, _errorMessage(res.statusCode, text));
  }

  /// Unggah foto bukti (multipart): `file`, `student_id`, `enrollment_id`,
  /// `book_id`, `semester`, `academic_year` (+ `school_id` untuk super_admin).
  Future<dynamic> uploadEvidence({
    required String filePath,
    required Map<String, String> fields,
    String? fileName,
  }) async {
    final res = await _request(
      (h) async {
        final request =
            http.MultipartRequest('POST', _uri('/student-evidences'));
        request.headers.addAll(h..remove('Content-Type'));
        final cleanFields = Map<String, String>.from(fields);
        if (!isSuperAdmin) cleanFields.remove('school_id');
        request.fields.addAll(cleanFields);
        request.files.add(await http.MultipartFile.fromPath('file', filePath,
            filename: fileName));
        final streamed = await request.send();
        return http.Response.fromStream(streamed);
      },
      json: false,
    );
    return _decode(res);
  }

  // ---------------------------------------------------------- JWT claims ---

  Map<String, dynamic> _decodeClaims(String? token) {
    if (token == null || token.isEmpty) return <String, dynamic>{};
    try {
      final parts = token.split('.');
      if (parts.length < 2) return <String, dynamic>{};
      final payload = base64Url.normalize(parts[1]);
      final decoded = utf8.decode(base64Url.decode(payload));
      final json = jsonDecode(decoded);
      if (json is Map) return Map<String, dynamic>.from(json);
    } catch (_) {}
    return <String, dynamic>{};
  }
}

/// Instans tunggal klien API untuk seluruh aplikasi.
final ApiClient apiClient = ApiClient();
