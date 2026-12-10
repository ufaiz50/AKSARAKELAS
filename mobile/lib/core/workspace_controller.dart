import 'dart:async';

import 'package:flutter/foundation.dart';

import 'api_client.dart';
import 'app_session.dart';
import 'json_utils.dart';
import '../widgets/common.dart';

/// Satu baris siswa pada kelas (pendaftaran + data siswa).
class StudentRow {
  StudentRow(this.enrollment, this.student);

  final JsonMap enrollment;
  final JsonMap student;

  String get studentId => entityId(student).isNotEmpty
      ? entityId(student)
      : jStr(enrollment['student_id']);
  String get enrollmentId => entityId(enrollment);
  String get name => jStr(student['nama'], 'Siswa');
  String get nisn => jStr(student['nisn']);
}

/// Pandangan satu elemen/mata pelajaran: indikator daun + tipe penilaian.
class SubjectView {
  SubjectView(
      {required this.book,
      required this.leaves,
      required this.type,
      required this.options});

  final JsonMap book;
  final List<JsonMap> leaves;
  final JsonMap? type;
  final List<String> options;

  String get bookId => entityId(book);
  String get title => jStr(book['title'], 'Tanpa Nama');
  bool get isSelect =>
      jStr(type?['input_type']) == 'select' && options.isNotEmpty;
  bool get isNumber => !isSelect;
  bool get hasLeaves => leaves.isNotEmpty;
  int? get minScore =>
      type?['min_score'] == null ? null : jInt(type?['min_score']);
  int? get maxScore =>
      type?['max_score'] == null ? null : jInt(type?['max_score']);
}

/// Seluruh data & aksi ruang penilaian satu kelas.
class WorkspaceController extends ChangeNotifier {
  WorkspaceController(
    this.cls, {
    Future<dynamic> Function({
      required String filePath,
      required Map<String, String> fields,
      String? fileName,
    })? uploadEvidenceFn,
    Future<dynamic> Function(String path, {Map<String, dynamic>? query})? getFn,
    Future<dynamic> Function(String path, {Object? body})? postFn,
    Future<dynamic> Function(String path, {Object? body})? putFn,
  })  : _uploadEvidenceFn = uploadEvidenceFn ?? apiClient.uploadEvidence,
        _getFn = getFn ?? apiClient.get,
        _postFn = postFn ?? apiClient.post,
        _putFn = putFn ?? apiClient.put,
        yearLabel = appSession.yearLabel,
        semesterNo = appSession.semesterNo,
        semesterId = appSession.selectedSemesterId ?? '',
        readOnly = appSession.isReadOnly;

  final Future<dynamic> Function({
    required String filePath,
    required Map<String, String> fields,
    String? fileName,
  }) _uploadEvidenceFn;
  final Future<dynamic> Function(String path, {Map<String, dynamic>? query})
      _getFn;
  final Future<dynamic> Function(String path, {Object? body}) _postFn;
  final Future<dynamic> Function(String path, {Object? body}) _putFn;

  final JsonMap cls;
  final String yearLabel;
  final int semesterNo;
  final String semesterId;
  final bool readOnly;

  /// Dipanggil untuk menampilkan pesan (snackbar) ke guru.
  void Function(String message, {bool error})? onMessage;

  bool disposed = false;
  bool loading = true;
  String? error;

  List<StudentRow> rows = [];
  List<JsonMap> groups = [];
  List<JsonMap> assessmentTypes = [];
  final Map<String, JsonMap> grades = {};
  final Map<String, dynamic> _confirmed = {};
  final Map<String, SaveState> cellStates = {};
  final Map<String, String> _failedValues = {};
  final Map<String, String> _pending = {};
  final Set<String> _inflight = {};
  bool generating = false;

  Map<String, JsonMap> attendance = {};
  Map<String, JsonMap> notes = {};
  Map<String, JsonMap> health = {};

  List<JsonMap> evidences = [];
  bool evidencesLoaded = false;
  bool evidencesLoading = false;
  String? evidencesError;
  List<JsonMap> narratives = [];
  List<JsonMap> activeNarrativeElements = [];
  Map<String, Map<String, String>> defaultNarratives = {};
  final Map<String, int> narrativeSyncVersions = {};
  bool narrativesLoaded = false;
  bool narrativesLoading = false;
  String? narrativesError;
  final Set<String> busyKeys = {};

  String get classId => entityId(cls);
  String? get schoolId => appSession.schoolIdFor(cls);

  Map<String, dynamic> get _schoolQuery => appSession.schoolQuery;

  @override
  void notifyListeners() {
    if (!disposed) super.notifyListeners();
  }

  @override
  void dispose() {
    disposed = true;
    super.dispose();
  }

  void _msg(String text, {bool error = false}) =>
      onMessage?.call(text, error: error);

  String _err(Object e) =>
      e is ApiException ? e.message : 'Terjadi kesalahan. Coba lagi.';

  Map<String, dynamic> _base() => {
        'semester': semesterNo,
        'academic_year': yearLabel,
      };

  // ----------------------------------------------------------------- load --

  Future<T?> _safe<T>(Future<T> f) async {
    try {
      return await f;
    } catch (_) {
      return null;
    }
  }

  Future<void> load() async {
    loading = true;
    error = null;
    notifyListeners();
    if (!appSession.termReady) {
      loading = false;
      error = 'Tahun ajaran atau semester belum tersedia.';
      notifyListeners();
      return;
    }
    try {
      final first = await Future.wait([
        apiClient.get('/enrollments', query: {
          'offset': 0,
          'limit': 500,
          'class_id': classId,
          'semester': semesterNo,
          'academic_year': yearLabel,
          'is_active': true,
          ..._schoolQuery,
        }),
        apiClient.get('/classes/$classId/assessment-groups',
            query: {'offset': 0, 'limit': 100}),
        apiClient.get('/assessment-types'),
        apiClient.get('/grades', query: {
          'offset': 0,
          'limit': 5000,
          'class_id': classId,
          ..._base(),
          ..._schoolQuery,
        }),
      ]);
      final enrollments = jList(first[0]);
      final built = <StudentRow>[];
      for (final e in enrollments) {
        final s = appSession.studentById(jStr(e['student_id']));
        if (s != null) built.add(StudentRow(e, s));
      }
      built
          .sort((a, b) => a.name.toLowerCase().compareTo(b.name.toLowerCase()));
      rows = built;
      groups = jList(first[1]);
      assessmentTypes = jList(first[2]);
      grades.clear();
      _confirmed.clear();
      for (final g in jList(first[3])) {
        final key = '${jStr(g['student_id'])}:${jStr(g['book_id'])}';
        grades[key] = g;
        _confirmed[key] = jStr(g['final_score']);
      }

      final second = await Future.wait([
        _safe(apiClient.get('/attendances',
            query: {'offset': 0, 'limit': 500, ..._base(), ..._schoolQuery})),
        _safe(apiClient.get('/report-notes',
            query: {'offset': 0, 'limit': 500, ..._base(), ..._schoolQuery})),
        _safe(apiClient.get('/student-health',
            query: {'class_id': classId, ..._base(), ..._schoolQuery})),
      ]);
      attendance = {for (final a in jList(second[0])) jStr(a['student_id']): a};
      notes = {for (final n in jList(second[1])) jStr(n['student_id']): n};
      health = {};
      for (final h in jList(second[2])) {
        final id = jStr(h['student_id']);
        if (!health.containsKey(id) || jInt(h['period']) == 1) health[id] = h;
      }
    } on ApiException catch (e) {
      error = e.message;
    } catch (_) {
      error = 'Gagal memuat data kelas.';
    }
    loading = false;
    notifyListeners();
  }

  // ------------------------------------------------------ subject model ----

  List<JsonMap> subjectsOf(JsonMap group) => jChildren(group['subjects']);

  bool _semesterOk(dynamic raw) {
    if (raw == null) return true;
    final v = jInt(raw);
    return v == 0 || v == semesterNo;
  }

  /// Kumpulkan hanya simpul daun eksplisit (tanpa anak) yang ID-nya ada di
  /// [assigned] dan sesuai semester aktif. Tidak pernah mengekspansi anak yang
  /// tidak dicentang lewat penugasan induk/kontainer.
  List<JsonMap> _collectLeaves(List<JsonMap> items, Set<String> assigned) {
    final out = <JsonMap>[];
    for (final item in items) {
      final children = jChildren(item['children']);
      if (children.isNotEmpty) {
        out.addAll(_collectLeaves(children, assigned));
      } else {
        final itemId = entityId(item);
        if (itemId.isNotEmpty &&
            assigned.contains(itemId) &&
            _semesterOk(item['semester'])) {
          out.add(item);
        }
      }
    }
    return out;
  }

  /// Benar jika elemen akar memiliki konten aktif untuk semester berjalan:
  /// - Akar daun (tanpa anak di `books`): terpasang eksplisit & cocok semester.
  /// - Akar kontainer (memiliki anak): memiliki >= 1 daun eksplisit terpilih di semester aktif.
  bool _hasActiveAssignedRootContent(JsonMap subject, Set<String> assigned) {
    final book = jMap(subject['book']);
    if (book.isEmpty) return false;
    if (jStr(book['parent_id']).isNotEmpty) return false;
    if (!_semesterOk(book['semester'])) return false;
    final children = jChildren(book['children']);
    if (children.isEmpty) {
      final bookId = jStr(subject['book_id'], entityId(book));
      return bookId.isNotEmpty && assigned.contains(bookId);
    }
    return _collectLeaves(children, assigned).isNotEmpty;
  }

  /// Elemen tingkat atas (tanpa parent) untuk satu kelompok penilaian.
  List<JsonMap> parentSubjects(JsonMap group) {
    final groupSubjects = subjectsOf(group);
    final assigned = groupSubjects.map((s) => jStr(s['book_id'])).toSet();
    final list = groupSubjects
        .where((s) => _hasActiveAssignedRootContent(s, assigned))
        .toList();
    list.sort((a, b) {
      final ba = jMap(a['book']);
      final bb = jMap(b['book']);
      final c = jInt(ba['order_no']).compareTo(jInt(bb['order_no']));
      if (c != 0) return c;
      return jStr(ba['title']).compareTo(jStr(bb['title']));
    });
    return list;
  }

  SubjectView? subjectView(JsonMap group, String bookId) {
    final subject = subjectsOf(group).cast<JsonMap?>().firstWhere(
          (s) => jStr(s?['book_id']) == bookId,
          orElse: () => null,
        );
    if (subject == null) return null;
    final book = jMap(subject['book']);
    if (book.isEmpty) return null;
    final assigned = subjectsOf(group).map((s) => jStr(s['book_id'])).toSet();
    final tree = jChildren(book['children']);
    final leaves = _collectLeaves(tree, assigned);
    JsonMap? type;
    final typeId = jStr(book['assessment_type_id']);
    for (final t in assessmentTypes) {
      if (entityId(t) == typeId) {
        type = t;
        break;
      }
    }
    var options = <String>[];
    if (jStr(type?['input_type']) == 'select') {
      options = _parseOptions(jStr(type?['options']));
    }
    return SubjectView(
        book: book, leaves: leaves, type: type, options: options);
  }

  List<String> _parseOptions(String raw) {
    if (raw.isEmpty) return [];
    try {
      final decoded = _jsonDecode(raw);
      if (decoded is List) return decoded.map((e) => e.toString()).toList();
    } catch (_) {}
    return raw
        .split(',')
        .map((e) => e.trim())
        .where((e) => e.isNotEmpty)
        .toList();
  }

  /// Elemen untuk foto bukti (unik lintas kelompok).
  List<JsonMap> get evidenceElements {
    final out = <String, JsonMap>{};
    for (final g in groups) {
      final groupSubjects = subjectsOf(g);
      final assigned = groupSubjects.map((s) => jStr(s['book_id'])).toSet();
      for (final s in groupSubjects) {
        if (_hasActiveAssignedRootContent(s, assigned)) {
          final book = jMap(s['book']);
          out[jStr(s['book_id'])] = {
            'id': jStr(s['book_id']),
            'title': jStr(book['title'], 'Tanpa Nama')
          };
        }
      }
    }
    return out.values.toList();
  }

  // ---------------------------------------------------------------- grades -

  String gradeKey(String studentId, String bookId) => '$studentId:$bookId';

  String scoreOf(String studentId, String bookId) =>
      jStr(grades[gradeKey(studentId, bookId)]?['final_score']);

  SaveState stateOf(String studentId, String bookId) =>
      cellStates[gradeKey(studentId, bookId)] ?? SaveState.idle;

  bool get hasGrades {
    final ids = rows.map((r) => r.studentId).toSet();
    return grades.values.any((g) => ids.contains(jStr(g['student_id'])));
  }

  int get savingCount =>
      cellStates.values.where((s) => s == SaveState.saving).length;
  int get errorCount =>
      cellStates.values.where((s) => s == SaveState.error).length;

  Future<void> setScore(StudentRow row, String bookId, String value) async {
    if (readOnly) return;
    final key = gradeKey(row.studentId, bookId);
    final current = jStr(grades[key]?['final_score']);
    if (value == current && cellStates[key] != SaveState.error) return;

    grades[key] = {
      ...?grades[key],
      'student_id': row.studentId,
      'book_id': bookId,
      'final_score': value,
    };
    cellStates[key] = SaveState.saving;
    _pending[key] = value;
    notifyListeners();
    if (_inflight.contains(key)) return;
    _inflight.add(key);

    Object? failure;
    String? failedValue;
    while (_pending.containsKey(key)) {
      final next = _pending.remove(key)!;
      try {
        await _persistGrade(row, bookId, key, next);
        _confirmed[key] = next;
      } catch (e) {
        failure = e;
        failedValue = next;
        _pending.remove(key);
        break;
      }
    }
    _inflight.remove(key);

    if (failure != null) {
      // Pulihkan sel ke nilai terakhir yang tersimpan di server.
      final confirmed = _confirmed[key];
      if (confirmed == null) {
        grades.remove(key);
      } else {
        grades[key] = {...?grades[key], 'final_score': confirmed};
      }
      cellStates[key] = SaveState.error;
      _failedValues[key] = failedValue ?? '';
      final locked = failure is ApiException && failure.isLocked;
      _msg(locked ? 'Rapor terkunci: ${_err(failure)}' : _err(failure),
          error: true);
    } else {
      cellStates[key] = SaveState.saved;
      _failedValues.remove(key);
      Future<void>.delayed(const Duration(seconds: 3), () {
        if (cellStates[key] == SaveState.saved) {
          cellStates[key] = SaveState.idle;
          notifyListeners();
        }
      });
    }
    notifyListeners();
  }

  Future<void> retryScore(StudentRow row, String bookId) async {
    final key = gradeKey(row.studentId, bookId);
    final value = _failedValues[key];
    if (value == null) return;
    cellStates[key] = SaveState.idle;
    await setScore(row, bookId, value);
  }

  Future<void> _persistGrade(
      StudentRow row, String bookId, String key, String value) async {
    final existingId = jStr(grades[key]?['id']);
    final payload = apiClient.stripSchoolId({
      'school_id': schoolId,
      'semester_id': semesterId,
      ..._base(),
      'book_id': bookId,
      'student_id': row.studentId,
      'enrollment_id': row.enrollmentId,
      'final_score': value,
    });
    if (existingId.isNotEmpty) {
      await apiClient.put('/grades/$existingId', body: payload);
    } else {
      final res = await apiClient.post('/grades', body: payload);
      final created = jObject(res);
      final newId = jStr(created['id']);
      if (newId.isNotEmpty) grades[key] = {...?grades[key], 'id': newId};
    }
  }

  Future<void> generateGrades() async {
    if (readOnly || generating) return;
    generating = true;
    notifyListeners();
    try {
      await apiClient.post('/grades/generate',
          body: apiClient.stripSchoolId({
            'school_id': schoolId,
            'class_id': classId,
            'semester_id': semesterId
          }));
      _msg('Berhasil membuat daftar penilaian.');
      generating = false;
      await load();
      return;
    } catch (e) {
      _msg(_err(e), error: true);
    }
    generating = false;
    notifyListeners();
  }

  // ------------------------------------------------------------ evidences ---

  Future<void> ensureEvidences({bool force = false}) async {
    if ((evidencesLoaded && !force) || evidencesLoading) return;
    evidencesLoading = true;
    evidencesError = null;
    notifyListeners();
    try {
      final res = await _getFn('/student-evidences', query: {
        'class_id': classId,
        ..._base(),
        if (appSession.schoolQuery.isNotEmpty) 'school_id': schoolId,
      });
      evidences = jList(res);
      evidencesLoaded = true;
    } catch (e) {
      evidencesError = _err(e);
    } finally {
      evidencesLoading = false;
      notifyListeners();
    }
  }

  List<JsonMap> evidencesFor(String studentId, String bookId) {
    final list = evidences
        .where((e) =>
            jStr(e['student_id']) == studentId && jStr(e['book_id']) == bookId)
        .toList();
    list.sort(
        (a, b) => jInt(a['display_order']).compareTo(jInt(b['display_order'])));
    return list;
  }

  int evidenceCount(String studentId) =>
      evidences.where((e) => jStr(e['student_id']) == studentId).length;

  Future<bool> uploadEvidence(StudentRow row, String bookId, String path,
      {String? fileName}) async {
    if (readOnly) return false;
    final key = 'ev:${row.studentId}:$bookId';
    if (busyKeys.contains(key)) return false;
    busyKeys.add(key);
    notifyListeners();
    var uploaded = false;
    try {
      await _uploadEvidenceFn(
        filePath: path,
        fileName: fileName,
        fields: {
          'student_id': row.studentId,
          'enrollment_id': row.enrollmentId,
          'book_id': bookId,
          'semester': semesterNo.toString(),
          'academic_year': yearLabel,
          if (schoolId != null) 'school_id': schoolId!,
        },
      );
      uploaded = true;
      _msg('Foto berhasil diunggah.');
    } catch (e) {
      _msg(_err(e), error: true);
    } finally {
      busyKeys.remove(key);
      notifyListeners();
    }
    if (uploaded) {
      await ensureEvidences(force: true);
    }
    return uploaded;
  }

  Future<void> saveCaption(JsonMap item, String caption) async {
    if (readOnly) return;
    try {
      await apiClient.put('/student-evidences/${entityId(item)}',
          body: apiClient.stripSchoolId({
            'school_id': schoolId,
            'caption': caption,
            'display_order': jInt(item['display_order'])
          }));
      item['caption'] = caption;
      _msg('Keterangan foto tersimpan.');
    } catch (e) {
      _msg(_err(e), error: true);
    }
    notifyListeners();
  }

  Future<void> deleteEvidence(JsonMap item) async {
    if (readOnly) return;
    try {
      await apiClient.delete('/student-evidences/${entityId(item)}');
      evidences.removeWhere((e) => entityId(e) == entityId(item));
      _msg('Foto dihapus.');
    } catch (e) {
      _msg(_err(e), error: true);
    }
    notifyListeners();
  }

  // --------------------------------------------------------------- health ---

  static const List<String> healthKeys = [
    'nutrition_status',
    'hair_head',
    'vision_eyes',
    'hearing_ears',
    'nose',
    'mouth_teeth',
    'skin',
    'nails',
    'body_hygiene',
    'clothing_hygiene',
  ];

  Future<bool> saveHealth(StudentRow row, Map<String, int> ratings,
      double? weight, double? height, double? head) async {
    if (readOnly) return false;
    final key = 'health:${row.studentId}';
    busyKeys.add(key);
    notifyListeners();
    try {
      final item = <String, dynamic>{
        'student_id': row.studentId,
        'enrollment_id': row.enrollmentId,
        ..._base(),
        'period': 1,
        'examination_date': null,
        'notes': '',
        ...ratings,
        'weight_kg': weight,
        'height_cm': height,
        'head_circumference_cm': head,
      };
      await apiClient.put('/student-health/bulk',
          body: apiClient.stripSchoolId({
            'school_id': schoolId,
            ..._base(),
            'items': [item]
          }));
      health[row.studentId] = {
        ...?health[row.studentId],
        ...item,
      };
      _msg('Pemeriksaan ${row.name} tersimpan.');
      busyKeys.remove(key);
      notifyListeners();
      return true;
    } catch (e) {
      _msg(_err(e), error: true);
    }
    busyKeys.remove(key);
    notifyListeners();
    return false;
  }

  // ------------------------------------------------- attendance + notes ----

  Future<bool> saveAttendanceAndNote(StudentRow row,
      {required int sick,
      required int permission,
      required int absent,
      required String comment}) async {
    if (readOnly) return false;
    final key = 'att:${row.studentId}';
    busyKeys.add(key);
    notifyListeners();
    try {
      final existingAtt = attendance[row.studentId];
      final attPayload = apiClient.stripSchoolId({
        'student_id': row.studentId,
        'school_id': schoolId,
        'enrollment_id': jStr(existingAtt?['enrollment_id']).isNotEmpty
            ? jStr(existingAtt?['enrollment_id'])
            : row.enrollmentId,
        ..._base(),
        'sick_days': sick,
        'permission_days': permission,
        'absent_days': absent,
        'present_days': jInt(existingAtt?['present_days']),
      });
      final existingNote = notes[row.studentId];
      final notePayload = apiClient.stripSchoolId({
        'student_id': row.studentId,
        'school_id': schoolId,
        'enrollment_id': jStr(existingNote?['enrollment_id']).isNotEmpty
            ? jStr(existingNote?['enrollment_id'])
            : row.enrollmentId,
        ..._base(),
        'homeroom_comment': comment,
      });
      await apiClient.put('/attendances', body: attPayload);
      await apiClient.put('/report-notes', body: notePayload);
      attendance[row.studentId] = {...?existingAtt, ...attPayload};
      notes[row.studentId] = {...?existingNote, ...notePayload};
      _msg('Absensi & catatan ${row.name} tersimpan.');
      busyKeys.remove(key);
      notifyListeners();
      return true;
    } catch (e) {
      _msg(_err(e), error: true);
    }
    busyKeys.remove(key);
    notifyListeners();
    return false;
  }

  // ------------------------------------------------------------ narratives --

  void _parseNarrativeMeta(dynamic res) {
    if (res is! Map) return;
    if (res.containsKey('active_elements')) {
      final rawEls = res['active_elements'];
      if (rawEls is List) {
        activeNarrativeElements = rawEls
            .whereType<Map>()
            .map((e) => Map<String, dynamic>.from(e))
            .toList();
      } else {
        activeNarrativeElements = [];
      }
    }
    final rawDefaults = res['default_narratives'];
    if (rawDefaults is Map) {
      final parsed = <String, Map<String, String>>{};
      for (final entry in rawDefaults.entries) {
        final stuId = entry.key.toString();
        final val = entry.value;
        if (val is Map) {
          parsed[stuId] = {
            for (final sub in val.entries) sub.key.toString(): jStr(sub.value),
          };
        }
      }
      defaultNarratives = parsed;
    }
  }

  bool _isTableReportLayout(JsonMap group, String bookId, JsonMap book) {
    JsonMap? findType(String id) {
      if (id.isEmpty) return null;
      for (final t in assessmentTypes) {
        if (entityId(t) == id) return t;
      }
      return null;
    }

    bool isTableLayout(JsonMap? t) {
      if (t == null) return false;
      final layout = jStr(t['report_layout']).trim().toLowerCase();
      return layout == 'matrix_checklist' || layout == 'numeric_table';
    }

    final directType = findType(jStr(book['assessment_type_id']));
    if (directType != null) return isTableLayout(directType);

    final view = subjectView(group, bookId);
    if (view != null && view.leaves.isNotEmpty) {
      final leafTypes = view.leaves
          .map((l) => findType(jStr(l['assessment_type_id'])))
          .whereType<JsonMap>()
          .toList();
      if (leafTypes.isNotEmpty && leafTypes.every(isTableLayout)) {
        return true;
      }
    }
    return false;
  }

  /// Elemen narasi aktif untuk kelas & semester ini (dari server atau fallback
  /// dari kelompok penilaian & tipe penilaian non-tabel).
  List<JsonMap> get narrativeElements {
    if (activeNarrativeElements.isNotEmpty) return activeNarrativeElements;
    final out = <String, JsonMap>{};
    for (final g in groups) {
      for (final s in parentSubjects(g)) {
        final book = jMap(s['book']);
        final bookId = jStr(s['book_id'], entityId(book));
        if (bookId.isEmpty || out.containsKey(bookId)) continue;
        if (_isTableReportLayout(g, bookId, book)) continue;
        final cat = jStr(book['category']).trim();
        final directTypeId = jStr(book['assessment_type_id']);
        final isNarrativeLayout = assessmentTypes.any(
          (t) =>
              entityId(t) == directTypeId &&
              jStr(t['report_layout']).trim().toLowerCase() ==
                  'narrative_evidence',
        );
        if (cat.isNotEmpty &&
            cat != 'foundation_element' &&
            cat != 'graduate_profile' &&
            !isNarrativeLayout) {
          continue;
        }
        out[bookId] = {
          'book_id': bookId,
          'title': jStr(book['title'], 'Elemen'),
          'category': cat,
          'order_no': jInt(book['order_no']),
        };
      }
    }
    final list = out.values.toList();
    list.sort((a, b) {
      final c = jInt(a['order_no']).compareTo(jInt(b['order_no']));
      if (c != 0) return c;
      return jStr(a['title']).compareTo(jStr(b['title']));
    });
    return list;
  }

  JsonMap? narrativeEntryFor(String studentId, String bookId) {
    for (final n in narratives) {
      if (jStr(n['student_id']) != studentId) continue;
      final nBookId = jStr(n['book_id'], entityId(jMap(n['book'])));
      if (nBookId == bookId) return n;
    }
    return null;
  }

  String defaultNarrativeFor(String studentId, String bookId) =>
      defaultNarratives[studentId]?[bookId] ?? '';

  int narrativeSyncVersionFor(String studentId) =>
      narrativeSyncVersions[studentId] ?? 0;

  Future<void> ensureNarratives({bool force = false}) async {
    if ((narrativesLoaded && !force) || narrativesLoading) return;
    narrativesLoading = true;
    narrativesError = null;
    notifyListeners();
    try {
      final res = await _getFn('/development-narratives', query: {
        'class_id': classId,
        ..._base(),
        if (appSession.schoolQuery.isNotEmpty) 'school_id': schoolId,
      });
      _parseNarrativeMeta(res);
      narratives = jList(res);
      narrativesLoaded = true;
    } catch (e) {
      narrativesError = _err(e);
    } finally {
      narrativesLoading = false;
      notifyListeners();
    }
  }

  List<JsonMap> narrativesFor(String studentId) =>
      narratives.where((n) => jStr(n['student_id']) == studentId).toList();

  Future<void> _reloadNarrativesFor(StudentRow row) async {
    try {
      final res = await _getFn('/development-narratives', query: {
        'student_id': row.studentId,
        ..._base(),
        if (appSession.schoolQuery.isNotEmpty) 'school_id': schoolId,
      });
      narratives.removeWhere((n) => jStr(n['student_id']) == row.studentId);
      narratives.addAll(jList(res));
      if (res is Map && res['default_narratives'] is Map) {
        final rawDefaults = res['default_narratives'] as Map;
        final stuMap = rawDefaults[row.studentId];
        if (stuMap is Map) {
          defaultNarratives[row.studentId] = {
            for (final sub in stuMap.entries) sub.key.toString(): jStr(sub.value),
          };
        }
      }
    } catch (_) {}
  }

  void _upsertNarrativeInMemory(StudentRow row, String bookId, JsonMap saved) {
    final savedId = entityId(saved);
    final savedBookId = jStr(saved['book_id'], bookId);
    final idx = narratives.indexWhere((n) =>
        (savedId.isNotEmpty && entityId(n) == savedId) ||
        (jStr(n['student_id']) == row.studentId &&
            jStr(n['book_id'], entityId(jMap(n['book']))) == savedBookId));
    if (idx >= 0) {
      if (jMap(saved['book']).isEmpty &&
          jMap(narratives[idx]['book']).isNotEmpty) {
        saved['book'] = narratives[idx]['book'];
      }
      narratives[idx] = saved;
    } else {
      narratives.add(saved);
    }
  }

  Future<void> generateNarrative(StudentRow row,
      {bool useAi = false, String notesText = ''}) async {
    if (readOnly) return;
    final key = 'nar:${row.studentId}';
    busyKeys.add(key);
    notifyListeners();
    try {
      await _postFn('/development-narratives/generate',
          body: apiClient.stripSchoolId({
            'school_id': schoolId,
            'student_id': row.studentId,
            'enrollment_id': row.enrollmentId,
            ..._base(),
            'use_ai': useAi,
            if (useAi) 'teacher_notes': notesText,
            if (useAi) 'tone': 'warm_encouraging',
          }));
      await _reloadNarrativesFor(row);
      narrativeSyncVersions[row.studentId] =
          narrativeSyncVersionFor(row.studentId) + 1;
      _msg('Narasi ${row.name} berhasil dibuat.');
    } catch (e) {
      _msg(_err(e), error: true);
    } finally {
      busyKeys.remove(key);
      notifyListeners();
    }
  }

  Future<bool> saveNarrative(StudentRow row, JsonMap narrative, String text,
      {bool reset = false}) async {
    if (readOnly) return false;
    final key = 'nar:${row.studentId}';
    busyKeys.add(key);
    notifyListeners();
    var ok = false;
    try {
      final res = await _putFn('/development-narratives/${entityId(narrative)}',
          body: apiClient.stripSchoolId({
            'school_id': schoolId,
            'final_text': reset ? '' : text,
            if (reset) 'reset_to_default': true,
          }));
      final saved = jObject(res);
      final bookId = jStr(narrative['book_id'], entityId(jMap(narrative['book'])));
      if (entityId(saved).isNotEmpty || jStr(saved['book_id']).isNotEmpty) {
        _upsertNarrativeInMemory(row, bookId, saved);
      } else {
        await _reloadNarrativesFor(row);
      }
      _msg(reset ? 'Narasi dikembalikan ke default.' : 'Narasi tersimpan.');
      ok = true;
    } catch (e) {
      _msg(_err(e), error: true);
    } finally {
      busyKeys.remove(key);
      notifyListeners();
    }
    return ok;
  }

  Future<bool> saveManualNarrative(
      StudentRow row, String bookId, String text) async {
    if (readOnly) return false;
    final key = 'nar:${row.studentId}';
    busyKeys.add(key);
    notifyListeners();
    var ok = false;
    try {
      final res = await _putFn('/development-narratives/manual',
          body: apiClient.stripSchoolId({
            'school_id': schoolId,
            'student_id': row.studentId,
            'enrollment_id': row.enrollmentId,
            'book_id': bookId,
            ..._base(),
            'final_text': text,
          }));
      final saved = jObject(res);
      if (entityId(saved).isNotEmpty || jStr(saved['book_id']).isNotEmpty) {
        _upsertNarrativeInMemory(row, bookId, saved);
      } else {
        await _reloadNarrativesFor(row);
      }
      _msg('Narasi tersimpan.');
      ok = true;
    } catch (e) {
      _msg(_err(e), error: true);
    } finally {
      busyKeys.remove(key);
      notifyListeners();
    }
    return ok;
  }
}

dynamic _jsonDecode(String raw) => jsonDecodeSafe(raw);
