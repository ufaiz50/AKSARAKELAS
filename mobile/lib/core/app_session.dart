import 'package:flutter/foundation.dart';

import 'api_client.dart';
import 'json_utils.dart';

/// Durasi default masa tenggang langganan (konsisten dengan backend guard).
const int kDefaultSubscriptionGraceDays = 30;

/// Menghitung batas akhir masa tenggang efektif.
/// Bila [graceUntil] kosong namun [expiresAt] tersedia, fallback ke `expiresAt + 30 hari`.
DateTime? effectiveSubscriptionGraceUntil({
  required DateTime? expiresAt,
  DateTime? graceUntil,
}) {
  if (graceUntil != null) return graceUntil;
  if (expiresAt != null) {
    return expiresAt.add(const Duration(days: kDefaultSubscriptionGraceDays));
  }
  return null;
}

/// Mengevaluasi status langganan efektif pada waktu [now] selaras dengan backend guard
/// (`RequireActiveSubscription`) dan Web (`getEffectiveSubscriptionStatus`):
/// - Status eksplisit `'expired'` selalu mengembalikan `'expired'` (kunci manual).
/// - Selama `now <= expiresAt`, status tetap `'trial'` atau `'active'` (walau `graceUntil < expiresAt`).
/// - Lewat `expiresAt` namun `now <= effectiveGrace` (atau fallback `expiresAt + 30 hari`) mengembalikan `'grace'`.
/// - Lewat `effectiveGrace` mengembalikan `'expired'`.
String computeEffectiveSubscriptionStatus({
  required String status,
  required DateTime? expiresAt,
  DateTime? graceUntil,
  DateTime? now,
}) {
  final cur = status.trim().toLowerCase();
  if (cur == 'expired') return 'expired';

  final current = now ?? DateTime.now();

  if (expiresAt != null) {
    if (!current.isAfter(expiresAt)) {
      return cur == 'trial' ? 'trial' : 'active';
    }
    final effectiveGrace = effectiveSubscriptionGraceUntil(
      expiresAt: expiresAt,
      graceUntil: graceUntil,
    );
    if (effectiveGrace != null && !current.isAfter(effectiveGrace)) {
      return 'grace';
    }
    return 'expired';
  }

  if (graceUntil != null && current.isAfter(graceUntil)) {
    return 'expired';
  }
  return cur;
}

/// Menentukan apakah aplikasi berada dalam mode baca-saja:
/// - Tahun ajaran non-aktif selalu baca-saja.
/// - Langganan `expired` mengunci baca-saja, kecuali `super_admin` non-impersonasi
///   (selaras dengan backend `RequireActiveSubscription`).
bool computeAppReadOnly({
  required bool isYearActive,
  required bool isSubscriptionExpired,
  required bool isSuperAdmin,
  required bool isImpersonating,
}) {
  if (!isYearActive) return true;
  if (isSuperAdmin && !isImpersonating) return false;
  return isSubscriptionExpired;
}

/// State lintas-tab: sekolah aktif, tahun ajaran, semester, daftar kelas & siswa.
class AppSession extends ChangeNotifier {
  List<JsonMap> schools = [];
  JsonMap? schoolProfile;
  String? selectedSchoolId;
  List<JsonMap> years = [];
  List<JsonMap> semesters = [];
  String? selectedYearId;
  String? selectedSemesterId;
  List<JsonMap> classes = [];
  List<JsonMap> students = [];

  bool loading = false;
  String? error;

  /// Kelas yang sedang dibuka pada ruang penilaian (null = tampilkan daftar kelas).
  JsonMap? openClass;

  /// Target tab & siswa fokus saat membuka ruang penilaian lewat deep-link.
  int? pendingWorkspaceTab;
  String? pendingFocusStudentId;

  /// Indeks tab bawah (0 beranda, 1 penilaian, 2 rapor, 3 menu/siswa, 4 profil).
  final ValueNotifier<int> tab = ValueNotifier<int>(0);

  int _bootstrapToken = 0;

  void reset() {
    _bootstrapToken++;
    apiClient.clearTenantCaches();
    schools = [];
    schoolProfile = null;
    selectedSchoolId = null;
    years = [];
    semesters = [];
    selectedYearId = null;
    selectedSemesterId = null;
    classes = [];
    students = [];
    loading = false;
    error = null;
    openClass = null;
    pendingWorkspaceTab = null;
    pendingFocusStudentId = null;
    tab.value = 0;
    notifyListeners();
  }

  // ----------------------------------------------------------- derived ----

  JsonMap? get yearObj {
    for (final y in years) {
      if (entityId(y) == selectedYearId) return y;
    }
    return null;
  }

  String get yearLabel => jStr(yearObj?['year']);
  bool get isYearActive => jBool(yearObj?['is_active']);

  List<JsonMap> get semestersForYear {
    var list = semesters
        .where((s) => jStr(s['academic_year_id']) == selectedYearId)
        .toList();
    // Fallback: semester tidak boleh kosong bila baris semester ada.
    if (list.isEmpty) list = List<JsonMap>.of(semesters);
    list.sort((a, b) => jInt(a['order_no']).compareTo(jInt(b['order_no'])));
    return list;
  }

  JsonMap? get semesterObj {
    for (final s in semestersForYear) {
      if (entityId(s) == selectedSemesterId) return s;
    }
    return null;
  }

  int get semesterNo => jInt(semesterObj?['order_no'], 1);
  bool get termReady => yearLabel.isNotEmpty && semesterObj != null;

  JsonMap? get _activeSchoolMap {
    if (schoolProfile != null && schoolProfile!.isNotEmpty) {
      return schoolProfile;
    }
    final id =
        apiClient.isSuperAdmin ? selectedSchoolId : apiClient.user?.schoolId;
    for (final s in schools) {
      if (entityId(s) == id) return s;
    }
    return null;
  }

  String get subscriptionStatus {
    return jStr(_activeSchoolMap?['subscription_status']).trim().toLowerCase();
  }

  String get subscriptionPlan {
    final plan = jStr(_activeSchoolMap?['subscription_plan']).trim();
    return plan.isNotEmpty ? plan : 'Paket Tahunan';
  }

  String get subscriptionPlanId {
    return jStr(_activeSchoolMap?['subscription_plan_id']).trim();
  }

  DateTime? get subscriptionExpiresAt {
    final raw = jStr(_activeSchoolMap?['subscription_expires_at']).trim();
    if (raw.isEmpty) return null;
    return DateTime.tryParse(raw)?.toLocal();
  }

  DateTime? get subscriptionGraceUntil {
    final raw = jStr(_activeSchoolMap?['subscription_grace_until']).trim();
    final parsed = raw.isEmpty ? null : DateTime.tryParse(raw)?.toLocal();
    return effectiveSubscriptionGraceUntil(
      expiresAt: subscriptionExpiresAt,
      graceUntil: parsed,
    );
  }

  String get effectiveSubscriptionStatus => computeEffectiveSubscriptionStatus(
        status: subscriptionStatus,
        expiresAt: subscriptionExpiresAt,
        graceUntil: subscriptionGraceUntil,
      );

  bool get hasSubscriptionInfo =>
      subscriptionStatus.isNotEmpty ||
      subscriptionExpiresAt != null ||
      subscriptionGraceUntil != null;

  bool get isSubscriptionGrace => effectiveSubscriptionStatus == 'grace';

  bool get isSubscriptionExpired => effectiveSubscriptionStatus == 'expired';

  String get subscriptionExpiresLabel {
    final exp = subscriptionExpiresAt;
    return exp != null ? formatIndoShortDate(exp) : '-';
  }

  String get subscriptionGraceLabel {
    final grace = subscriptionGraceUntil;
    return grace != null ? formatIndoShortDate(grace) : '-';
  }

  bool get isSubscriptionLocked =>
      isSubscriptionExpired &&
      !(apiClient.isSuperAdmin && !apiClient.isImpersonating);

  /// Arsip tahun ajaran non-aktif atau langganan kedaluwarsa bersifat baca saja.
  /// Masa tenggang (`grace`) dan `super_admin` non-impersonasi tidak dikunci oleh
  /// status langganan, selaras dengan backend guard (`RequireActiveSubscription`).
  bool get isReadOnly => computeAppReadOnly(
        isYearActive: isYearActive,
        isSubscriptionExpired: isSubscriptionExpired,
        isSuperAdmin: apiClient.isSuperAdmin,
        isImpersonating: apiClient.isImpersonating,
      );

  /// Parameter `school_id` hanya dikirim oleh super_admin.
  Map<String, dynamic> get schoolQuery {
    if (apiClient.isSuperAdmin &&
        selectedSchoolId != null &&
        selectedSchoolId!.isNotEmpty) {
      return {'school_id': selectedSchoolId};
    }
    return {};
  }

  String? schoolIdFor(JsonMap cls) {
    final fromClass = jStr(cls['school_id']);
    if (fromClass.isNotEmpty) return fromClass;
    return selectedSchoolId;
  }

  String get termKey =>
      '${apiClient.user?.id}|${apiClient.isImpersonating}|$selectedSchoolId|$selectedYearId|$selectedSemesterId';

  String get schoolName {
    final id =
        apiClient.isSuperAdmin ? selectedSchoolId : apiClient.user?.schoolId;
    for (final s in schools) {
      if (entityId(s) == id) {
        final name = jStr(s['name']);
        if (name.isNotEmpty) return name;
      }
    }
    final fromProfile = jStr(schoolProfile?['school_name']);
    if (fromProfile.isNotEmpty) return fromProfile;
    return jStr(schoolProfile?['name']);
  }

  /// Jenjang pendidikan aktif (`SD`, `SMP`, `SMA`, atau kosong untuk legacy PAUD).
  String get schoolJenjang {
    final raw = jStr(_activeSchoolMap?['jenjang']).trim().toUpperCase();
    if (raw == 'SD' || raw == 'SMP' || raw == 'SMA') return raw;
    final unit = jStr(_activeSchoolMap?['unit_type']).trim().toUpperCase();
    if (unit == 'SD' || unit == 'MI') return 'SD';
    if (unit == 'SMP' || unit == 'MTS') return 'SMP';
    if (unit == 'SMA' || unit == 'MA' || unit == 'SMK') return 'SMA';
    return '';
  }

  bool get isSdSmpSma =>
      schoolJenjang == 'SD' || schoolJenjang == 'SMP' || schoolJenjang == 'SMA';

  // -------------------------------------------------------- bootstrap -----

  Future<void> bootstrap() async {
    final token = ++_bootstrapToken;
    loading = true;
    error = null;
    notifyListeners();
    try {
      // Token-session siswa dibatasi ke allowlist LMS / CBT (F2-SEC-01 & F3-SEC-01):
      // jangan memanggil /schools, /schools/profile, /me, /students, /grades, atau /reports.
      if (apiClient.isTokenSession || apiClient.isCbtExamSession) {
        return;
      }
      if (apiClient.isSuperAdmin) {
        final data =
            await apiClient.get('/schools', query: {'offset': 0, 'limit': 200});
        if (token != _bootstrapToken) return;
        schools = jList(data);
        final stillValid = schools.any((s) => entityId(s) == selectedSchoolId);
        if (!stillValid) {
          selectedSchoolId = schools.isEmpty ? null : entityId(schools.first);
        }
      } else if (apiClient.role == 'admin') {
        try {
          final data = await apiClient
              .get('/schools', query: {'offset': 0, 'limit': 200});
          schools = jList(data);
        } catch (_) {
          schools = [];
        }
      }
      await _loadSchoolData(token);
    } on ApiException catch (e) {
      if (token == _bootstrapToken) error = e.message;
    } catch (e) {
      if (token == _bootstrapToken) error = 'Gagal memuat data awal.';
    } finally {
      if (token == _bootstrapToken) {
        loading = false;
        notifyListeners();
      }
    }
  }

  void _pickDefaultTerm() {
    if (years.isEmpty) {
      selectedYearId = null;
      selectedSemesterId = null;
      return;
    }
    if (!years.any((y) => entityId(y) == selectedYearId)) {
      JsonMap? active;
      for (final y in years) {
        if (jBool(y['is_active'])) {
          active = y;
          break;
        }
      }
      selectedYearId = entityId(active ?? years.last);
    }
    _pickDefaultSemester();
  }

  void _pickDefaultSemester() {
    final list = semestersForYear;
    if (list.isEmpty) {
      selectedSemesterId = null;
      return;
    }
    if (list.any((s) => entityId(s) == selectedSemesterId)) return;
    JsonMap? active;
    for (final s in list) {
      if (jBool(s['is_active'])) {
        active = s;
        break;
      }
    }
    selectedSemesterId = entityId(active ?? list.first);
  }

  /// Ambil daftar master (tahun ajaran / semester). Bila filter `school_id`
  /// menghasilkan data kosong (baris global `school_id IS NULL`), ulangi tanpa
  /// filter. Mengembalikan daftar dan penanda apakah fallback dipakai.
  Future<(List<JsonMap>, bool)> fetchTermList(
      String path, Map<String, dynamic> scope,
      {bool forceGlobal = false}) async {
    final base = {'offset': 0, 'limit': 200};
    if (!forceGlobal && scope.isNotEmpty) {
      final scoped = jList(await apiClient.get(path, query: {...base, ...scope}));
      if (scoped.isNotEmpty) return (scoped, false);
    }
    final global = jList(await apiClient.get(path, query: base));
    return (global, scope.isNotEmpty);
  }

  Future<JsonMap?> _fetchSchoolProfile(Map<String, dynamic> query) async {
    try {
      final res = await apiClient.get('/schools/profile', query: query);
      final obj = jObject(res);
      return obj.isEmpty ? null : obj;
    } catch (_) {
      return null;
    }
  }

  static List<JsonMap> sortClassesByName(List<JsonMap> classList) {
    final sorted = List<JsonMap>.of(classList);
    sorted.sort((a, b) => jStr(a['name']).compareTo(jStr(b['name'])));
    return sorted;
  }

  /// Dipertahankan untuk kompatibilitas pengujian unit; runtime mempercayai scoping backend `GET /classes`.
  static List<JsonMap> filterClassesForRole(
    List<JsonMap> classList, {
    required bool isAdminLike,
    required String? userId,
  }) {
    final filtered = isAdminLike
        ? List<JsonMap>.of(classList)
        : (userId == null || userId.isEmpty)
            ? <JsonMap>[]
            : classList
                .where((c) => jStr(c['homeroom_teacher_id']) == userId)
                .toList();
    filtered.sort((a, b) => jStr(a['name']).compareTo(jStr(b['name'])));
    return filtered;
  }

  Future<void> _loadSchoolData(int token) async {
    final query = <String, dynamic>{...schoolQuery};
    final classesFuture = apiClient
        .get('/classes', query: {'offset': 0, 'limit': 200, ...query})
        .then<List<JsonMap>>((res) => jList(res))
        .catchError((_) => <JsonMap>[]);
    final studentsFuture = apiClient
        .get('/students', query: {'offset': 0, 'limit': 1000, ...query})
        .then<List<JsonMap>>((res) => jList(res))
        .catchError((_) => <JsonMap>[]);
    final results = await Future.wait([
      classesFuture,
      studentsFuture,
      fetchTermList('/academic-years', query),
      _fetchSchoolProfile(query),
    ]);
    final yearResult = results[2] as (List<JsonMap>, bool);
    final profileResult = results[3] as JsonMap?;
    final semResult = await fetchTermList('/semesters', query,
        forceGlobal: yearResult.$2);
    if (token != _bootstrapToken) return;
    schoolProfile = profileResult;
    // Percayai hasil GET /classes yang sudah di-scope oleh backend untuk seluruh 7 peran
    // (termasuk guru_mapel via teaching_assignments, siswa, dan orang_tua).
    final classList = sortClassesByName(results[0] as List<JsonMap>);
    students = results[1] as List<JsonMap>;
    years = yearResult.$1;
    semesters = semResult.$1;
    _pickDefaultTerm();

    classes = classList;
    if (openClass != null &&
        !classes.any((c) => entityId(c) == entityId(openClass))) {
      openClass = null;
    }
  }

  Future<void> refreshSchoolData() async {
    final token = ++_bootstrapToken;
    loading = true;
    notifyListeners();
    try {
      await _loadSchoolData(token);
      error = null;
    } on ApiException catch (e) {
      error = e.message;
    } finally {
      if (token == _bootstrapToken) {
        loading = false;
        notifyListeners();
      }
    }
  }

  // ---------------------------------------------------------- selectors ---

  Future<void> selectSchool(String id) async {
    if (id == selectedSchoolId) return;
    apiClient.clearTenantCaches();
    selectedSchoolId = id;
    schoolProfile = null;
    openClass = null;
    pendingWorkspaceTab = null;
    pendingFocusStudentId = null;
    classes = [];
    students = [];
    years = [];
    semesters = [];
    selectedYearId = null;
    selectedSemesterId = null;
    notifyListeners();
    await refreshSchoolData();
  }

  void selectYear(String id) {
    if (id == selectedYearId) return;
    selectedYearId = id;
    selectedSemesterId = null;
    _pickDefaultSemester();
    notifyListeners();
  }

  void selectSemester(String id) {
    if (id == selectedSemesterId) return;
    selectedSemesterId = id;
    notifyListeners();
  }

  void openWorkspace(JsonMap cls, {int? initialTab, String? focusStudentId}) {
    openClass = cls;
    pendingWorkspaceTab = initialTab;
    pendingFocusStudentId = focusStudentId;
    tab.value = 1;
    notifyListeners();
  }

  ({int? tab, String? studentId}) consumePendingWorkspaceTarget() {
    final target = (tab: pendingWorkspaceTab, studentId: pendingFocusStudentId);
    pendingWorkspaceTab = null;
    pendingFocusStudentId = null;
    return target;
  }

  void closeWorkspace() {
    openClass = null;
    pendingWorkspaceTab = null;
    pendingFocusStudentId = null;
    notifyListeners();
  }

  JsonMap? studentById(String id) {
    for (final s in students) {
      if (entityId(s) == id) return s;
    }
    return null;
  }
}

final AppSession appSession = AppSession();
