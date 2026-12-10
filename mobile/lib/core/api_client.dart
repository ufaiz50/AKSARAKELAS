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

/// Error API dengan pesan siap tampil untuk guru.
class ApiException implements Exception {
  ApiException(this.statusCode, this.message);

  final int statusCode;
  final String message;

  bool get isLocked => statusCode == 423;
  bool get isUnauthorized => statusCode == 401;
  bool get isSubscriptionExpired => statusCode == 402;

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
    _user = null;
    await _safeSecureDelete(_kPrefAccess);
    await _safeSecureDelete(_kPrefRefresh);
    await _safeSecureDelete(_kPrefImpAccess);
    await _safeSecureDelete(_kPrefImpRefresh);
    await _safeSecureDelete(_kPrefImpName);
    await _prefs?.remove(_kPrefAccess);
    await _prefs?.remove(_kPrefRefresh);
    await _prefs?.remove(_kPrefImpAccess);
    await _prefs?.remove(_kPrefImpRefresh);
    await _prefs?.remove(_kPrefImpName);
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
    throw ApiException(status, _errorMessage(status, text));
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
