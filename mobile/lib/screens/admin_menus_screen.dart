import 'dart:convert';
import 'dart:typed_data';

import 'package:flutter/material.dart';

import '../core/api_client.dart';
import '../core/app_session.dart';
import '../core/json_utils.dart';
import '../widgets/common.dart';
import '../widgets/kai_widgets.dart';
import '../widgets/resource_crud.dart';
import '../widgets/term_widgets.dart';
import 'assessment_groups_screen.dart';
import 'schedules_screen.dart';
import 'subjects_screen.dart';

// ===========================================================================
// Katalog layanan (selaras dengan `menuSections` pada web dashboard-layout).
// ===========================================================================

const _kAll7 = [
  'super_admin',
  'admin',
  'kepsek',
  'wali_kelas',
  'guru_mapel',
  'siswa',
  'orang_tua',
];
const _kStaff = ['super_admin', 'admin', 'kepsek', 'wali_kelas', 'guru_mapel'];
const _kStaffWrite = ['super_admin', 'admin', 'wali_kelas', 'guru_mapel'];
const _kAdmin = ['super_admin', 'admin'];
const _kSuper = ['super_admin'];

const ChipTone _tEmerald =
    ChipTone(Color(0xFFECFDF5), Color(0xFFA7F3D0), Color(0xFF047857));
const ChipTone _tTeal =
    ChipTone(Color(0xFFF0FDFA), Color(0xFF99F6E4), Color(0xFF0F766E));
const ChipTone _tCoral =
    ChipTone(Color(0xFFFFF7ED), Color(0xFFFED7AA), Color(0xFFC2410C));

/// Tipe layanan; `tab` membuka tab bawah, selain itu membuka layar.
final List<ServiceItem> kServices = [
  const ServiceItem(
      label: 'Jadwal Pelajaran',
      icon: Icons.calendar_today_rounded,
      tone: _tTeal,
      roles: _kAll7,
      builder: _schedulesScreen),
  const ServiceItem(
      label: 'Data Siswa',
      icon: Icons.groups_2_rounded,
      tone: _tEmerald,
      roles: _kStaff,
      builder: _studentsScreen),
  const ServiceItem(
      label: 'Kelas & Rombel',
      icon: Icons.meeting_room_rounded,
      tone: toneSky,
      roles: _kAdmin,
      builder: _classesScreen),
  const ServiceItem(
      label: 'Input Penilaian',
      icon: Icons.edit_note_rounded,
      tone: _tCoral,
      roles: _kStaffWrite,
      tab: 1),
  const ServiceItem(
      label: 'Cetak Rapor',
      icon: Icons.picture_as_pdf_rounded,
      tone: toneRose,
      roles: _kAll7,
      tab: 2),
  const ServiceItem(
      label: 'Kelompok Penilaian',
      icon: Icons.layers_rounded,
      tone: toneIndigo,
      roles: _kAdmin,
      builder: _assessmentGroupsScreen),
  const ServiceItem(
      label: 'Elemen & Capaian',
      icon: Icons.account_tree_rounded,
      tone: toneAmber,
      roles: _kAdmin,
      builder: _subjectsScreen),
  const ServiceItem(
      label: 'Pengguna & Pendidik',
      icon: Icons.badge_rounded,
      tone: toneIndigo,
      roles: _kAdmin,
      builder: _teachersScreen),
  const ServiceItem(
      label: 'Tahun Akademik',
      icon: Icons.calendar_month_rounded,
      tone: _tTeal,
      roles: _kAdmin,
      builder: _academicsScreen),
  const ServiceItem(
      label: 'Tipe Penilaian',
      icon: Icons.tune_rounded,
      tone: _tEmerald,
      roles: _kAdmin,
      builder: _assessmentTypesScreen),
  const ServiceItem(
      label: 'Tipe Struktur',
      icon: Icons.folder_copy_rounded,
      tone: toneSky,
      roles: _kAdmin,
      builder: _structureTypesScreen),
  const ServiceItem(
      label: 'Kategori Rapor',
      icon: Icons.category_rounded,
      tone: _tCoral,
      roles: _kAdmin,
      builder: _reportCategoriesScreen),
  const ServiceItem(
      label: 'Profil Sekolah',
      icon: Icons.apartment_rounded,
      tone: toneAmber,
      roles: _kAdmin,
      builder: _schoolProfileScreen),
  const ServiceItem(
      label: 'Kelola Sekolah',
      icon: Icons.domain_add_rounded,
      tone: toneIndigo,
      roles: _kSuper,
      builder: _schoolsScreen),
];

Widget _schedulesScreen(BuildContext c) => const SchedulesScreen();
Widget _studentsScreen(BuildContext c) =>
    ResourceScreen(config: studentsConfig());
Widget _classesScreen(BuildContext c) =>
    ResourceScreen(config: classesConfig());
Widget _assessmentGroupsScreen(BuildContext c) =>
    const AssessmentGroupsClassPickerScreen();
Widget _subjectsScreen(BuildContext c) => const SubjectsScreen();
Widget _teachersScreen(BuildContext c) =>
    ResourceScreen(config: teachersConfig());
Widget _academicsScreen(BuildContext c) => const AcademicsScreen();
Widget _assessmentTypesScreen(BuildContext c) =>
    ResourceScreen(config: assessmentTypesConfig());
Widget _structureTypesScreen(BuildContext c) =>
    ResourceScreen(config: structureTypesConfig());
Widget _reportCategoriesScreen(BuildContext c) =>
    ResourceScreen(config: reportCategoriesConfig());
Widget _schoolProfileScreen(BuildContext c) => const SchoolProfileScreen();
Widget _schoolsScreen(BuildContext c) =>
    ResourceScreen(config: schoolsConfig());

List<ServiceItem> servicesForRole(String role) {
  final norm = ApiClient.normalizeRole(role);
  return kServices.where((s) => s.allowedFor(norm)).toList();
}

/// Buka layanan: pindah tab bawah atau dorong layar CRUD.
void openService(BuildContext context, ServiceItem item) {
  if (item.tab != null) {
    appSession.closeWorkspace();
    appSession.tab.value = item.tab!;
    return;
  }
  final builder = item.builder;
  if (builder == null) return;
  Navigator.of(context).push(MaterialPageRoute<void>(builder: builder));
}

// ===========================================================================
// Cache pendukung (guru, tipe penilaian, kategori, struktur).
// ===========================================================================

List<JsonMap> _teacherCache = [];
List<JsonMap> _assessmentTypeCache = [];
List<JsonMap> _categoryCache = [];
List<JsonMap> _structureCache = [];
List<JsonMap> _subjectFlat = [];
Map<String, List<String>> _classStudentIds = {};

Future<List<JsonMap>> _fetchList(String path,
    {Map<String, dynamic> extra = const {}, bool scoped = true}) async {
  final res = await apiClient.get(path, query: {
    'offset': 0,
    'limit': 1000,
    if (scoped) ...appSession.schoolQuery,
    ...extra,
  });
  return jList(res);
}

Future<void> _loadTeachers() async {
  try {
    _teacherCache = await _fetchList('/teachers');
  } catch (_) {
    _teacherCache = [];
  }
}

String _teacherName(JsonMap t) {
  final n = jStr(t['nama_lengkap']).trim();
  return n.isNotEmpty ? n : jStr(t['username'], '-');
}

String _teacherNameById(String id) {
  for (final t in _teacherCache) {
    if (entityId(t) == id) return _teacherName(t);
  }
  return '';
}

List<Opt> _teacherOptions({bool onlyGuru = false}) {
  const homeroomRoles = {'wali_kelas', 'guru_mapel', 'admin', 'kepsek'};
  final list = _teacherCache.where((t) {
    final r = ApiClient.normalizeRole(jStr(t['role']));
    if (!onlyGuru) return homeroomRoles.contains(r) || r.isEmpty;
    return r == 'guru_mapel' || r == 'wali_kelas';
  }).toList()
    ..sort((a, b) =>
        _teacherName(a).toLowerCase().compareTo(_teacherName(b).toLowerCase()));
  return list
      .map((t) => Opt(entityId(t),
          '${_teacherName(t)} (${ApiClient.roleLabelFor(jStr(t['role']))})'))
      .toList();
}

String _className(String? id) {
  for (final c in appSession.classes) {
    if (entityId(c) == id) return jStr(c['name']);
  }
  return '';
}

Payload _dateToIso(Payload p, List<String> keys) {
  for (final k in keys) {
    final v = jStr(p[k]);
    if (v.isNotEmpty && !v.contains('T')) p[k] = '${v}T00:00:00Z';
  }
  return p;
}

// ===========================================================================
// Data Siswa
// ===========================================================================

ResourceConfig studentsConfig() {
  final canWrite = apiClient.isAdminLike;
  const gender = [Opt('male', 'Laki-laki'), Opt('female', 'Perempuan')];
  const status = [
    Opt('active', 'Aktif'),
    Opt('graduated', 'Lulus'),
    Opt('transferred', 'Pindah'),
  ];
  const agama = [
    Opt('Islam', 'Islam'),
    Opt('Kristen', 'Kristen'),
    Opt('Katolik', 'Katolik'),
    Opt('Hindu', 'Hindu'),
    Opt('Buddha', 'Buddha'),
    Opt('Konghucu', 'Konghucu'),
  ];
  final fields = <FieldSpec>[
    const FieldSpec('nama', 'Nama Lengkap', required: true),
    const FieldSpec('nama_panggilan', 'Nama Panggilan'),
    FieldSpec('jenis_kelamin', 'Jenis Kelamin',
        type: FieldType.select, options: () => gender),
    const FieldSpec('nis', 'NIS'),
    const FieldSpec('nisn', 'NISN'),
    const FieldSpec('tempat_lahir', 'Tempat Lahir'),
    const FieldSpec('tanggal_lahir', 'Tanggal Lahir', type: FieldType.date),
    FieldSpec('agama', 'Agama', type: FieldType.select, options: () => agama),
    const FieldSpec('anak_ke', 'Anak Ke', type: FieldType.number),
    const FieldSpec('email', 'Email'),
    FieldSpec('class_id', 'Kelas',
        type: FieldType.select,
        options: () => appSession.classes
            .map((c) => Opt(entityId(c), jStr(c['name'])))
            .toList()),
    FieldSpec('status', 'Status',
        type: FieldType.select, options: () => status, initial: 'active'),
    const FieldSpec('tanggal_diterima', 'Tanggal Diterima',
        type: FieldType.date),
    const FieldSpec('nama_ayah', 'Nama Ayah'),
    const FieldSpec('pekerjaan_ayah', 'Pekerjaan Ayah'),
    const FieldSpec('nama_ibu', 'Nama Ibu'),
    const FieldSpec('pekerjaan_ibu', 'Pekerjaan Ibu'),
    const FieldSpec('no_hp_orangtua', 'No. HP Orang Tua'),
    const FieldSpec('alamat_orangtua_jalan', 'Alamat Orang Tua (Jalan)'),
    const FieldSpec('alamat_orangtua_kecamatan', 'Alamat Orang Tua (Kecamatan)'),
    const FieldSpec('alamat_orangtua_kabupaten', 'Alamat Orang Tua (Kabupaten)'),
    const FieldSpec('alamat_orangtua_provinsi', 'Alamat Orang Tua (Provinsi)'),
    const FieldSpec('nama_wali', 'Nama Wali'),
    const FieldSpec('pekerjaan_wali', 'Pekerjaan Wali'),
    const FieldSpec('no_hp_wali', 'No. HP Wali'),
    const FieldSpec('catatan_guru', 'Catatan Guru', type: FieldType.multiline),
  ];
  return ResourceConfig(
    title: 'Data Siswa',
    icon: Icons.groups_2_rounded,
    path: '/students',
    fields: fields,
    canCreate: canWrite,
    canEdit: canWrite,
    canDelete: canWrite,
    emptyMessage: 'Belum ada siswa.',
    serverKeyword: true,
    titleOf: (s) => jStr(s['nama'], '-'),
    subtitleOf: (s) {
      final parts = <String>[
        if (_className(jStr(s['class_id'])).isNotEmpty)
          _className(jStr(s['class_id'])),
        if (jStr(s['nis']).isNotEmpty) 'NIS ${jStr(s['nis'])}',
      ];
      return parts.join(' · ');
    },
    searchText: (s) =>
        '${jStr(s['nama'])} ${jStr(s['nama_panggilan'])} ${jStr(s['nis'])} ${jStr(s['nisn'])} ${_className(jStr(s['class_id']))}',
    initialValues: (item) {
      final v = defaultInitialValues(fields, item);
      final jk = jStr(item?['jenis_kelamin']);
      if (jk == 'L') v['jenis_kelamin'] = 'male';
      if (jk == 'P') v['jenis_kelamin'] = 'female';
      return v;
    },
    buildPayload: (values, item) {
      final p = defaultPayload(fields, values, item != null);
      return _dateToIso(p, ['tanggal_lahir', 'tanggal_diterima']);
    },
    onChanged: () => appSession.refreshSchoolData(),
  );
}

// ===========================================================================
// Kelas & Rombel
// ===========================================================================

ResourceConfig classesConfig() {
  final fields = <FieldSpec>[
    const FieldSpec('name', 'Nama Rombel / Kelas',
        required: true, hint: 'Mis. VII-A, 4B, X IPA 1'),
    const FieldSpec('grade_level', 'Tingkat (1–12)',
        type: FieldType.number, hint: 'SD: 1–6 · SMP: 7–9 · SMA: 10–12'),
    const FieldSpec('level', 'Label Tingkat', hint: 'Mis. Kelas 7'),
    const FieldSpec('jurusan', 'Jurusan (Opsional)', hint: 'Khusus SMA: IPA / IPS'),
    const FieldSpec('capacity', 'Kapasitas Siswa',
        type: FieldType.number, hint: 'Mis. 32'),
    FieldSpec('homeroom_teacher_id', 'Wali Kelas',
        type: FieldType.select, options: () => _teacherOptions()),
  ];
  return ResourceConfig(
    title: 'Kelas & Rombel',
    icon: Icons.meeting_room_rounded,
    path: '/classes',
    fields: fields,
    emptyMessage: 'Belum ada kelas.',
    prepare: () async {
      await _loadTeachers();
      try {
        final students = await _fetchList('/students');
        final map = <String, List<String>>{};
        for (final s in students) {
          final cid = jStr(s['class_id']);
          if (cid.isEmpty) continue;
          map.putIfAbsent(cid, () => []).add(entityId(s));
        }
        _classStudentIds = map;
      } catch (_) {}
    },
    titleOf: (c) => jStr(c['name'], '-'),
    subtitleOf: (c) {
      final id = jStr(c['homeroom_teacher_id']);
      final fromList = _teacherNameById(id);
      final embedded = jStr(jMap(c['homeroom_teacher'])['nama_lengkap']);
      final wali = fromList.isNotEmpty ? fromList : embedded;
      final count = appSession.students
          .where((s) => jStr(s['class_id']) == entityId(c))
          .length;
      return 'Tingkat ${jStr(c['level'], '-')} · $count siswa'
          '${wali.isEmpty ? '' : ' · Wali: $wali'}';
    },
    buildPayload: (values, item) {
      final p = defaultPayload(fields, values, item != null);
      if (item != null) {
        // Backend melepas siswa yang tidak ada di `student_ids`; pertahankan.
        p['student_ids'] = _classStudentIds[entityId(item)] ??
            appSession.students
                .where((s) => jStr(s['class_id']) == entityId(item))
                .map(entityId)
                .toList();
      }
      return p;
    },
    rowActions: [
      RowAction(
        'Kelompok Penilaian',
        Icons.layers_rounded,
        (context, cls) async {
          await Navigator.of(context).push(
            MaterialPageRoute<void>(
              builder: (_) => ClassAssessmentGroupsScreen(cls: cls),
            ),
          );
        },
      ),
    ],
    onChanged: () => appSession.refreshSchoolData(),
  );
}

// ===========================================================================
// Elemen & Capaian (pohon kurikulum)
// ===========================================================================

const _kCategories = [
  Opt('foundation_element', 'Elemen Fase Pondasi'),
  Opt('graduate_profile', 'Profil Lulusan'),
  Opt('kokurikuler', 'Kokurikuler/P5'),
  Opt('ppra', 'PPRA'),
  Opt('pai', 'PAI'),
  Opt('local_content', 'Muatan Lokal'),
  Opt('extracurricular', 'Ekstrakurikuler'),
];

const _kNodeTypes = [
  Opt('subject', 'Mata pelajaran'),
  Opt('element', 'Elemen'),
  Opt('learning_outcome', 'Capaian Pembelajaran (CP)'),
  Opt('learning_objective', 'Tujuan Pembelajaran (TP)'),
  Opt('indicator', 'Indikator'),
  Opt('program', 'Program/Kegiatan'),
];

List<Opt> _codeNameOptions(List<JsonMap> dynamicItems, List<Opt> fallback) {
  if (dynamicItems.isEmpty) return fallback;
  return dynamicItems
      .map((e) => Opt(jStr(e['code']), jStr(e['name'], jStr(e['code']))))
      .where((o) => o.id.isNotEmpty)
      .toList();
}

String _labelOf(List<Opt> opts, String id) {
  for (final o in opts) {
    if (o.id == id) return o.label;
  }
  return id;
}

/// Opsi kategori kurikulum/rapor, menyembunyikan `ppra` untuk jenjang SD/SMP/SMA
/// (selaras dengan Web `subjects/page.tsx`).
List<Opt> subjectCategoryOptions({
  List<JsonMap>? dynamicItems,
  bool? isSdSmpSma,
}) {
  final sdSmpSma = isSdSmpSma ?? appSession.isSdSmpSma;
  final base = _codeNameOptions(dynamicItems ?? _categoryCache, _kCategories);
  if (!sdSmpSma) return base;
  return base.where((o) => o.id.toLowerCase() != 'ppra').toList();
}

/// Label kategori (kode → nama) untuk lencana & filter pohon kurikulum.
String subjectCategoryLabel(String code) =>
    _labelOf(_codeNameOptions(_categoryCache, _kCategories), code);

/// Label tipe struktur (kode → nama).
String subjectNodeTypeLabel(String code) =>
    _labelOf(_codeNameOptions(_structureCache, _kNodeTypes), code);

List<JsonMap> _flattenSubjects(List<JsonMap> nodes, int depth) {
  final out = <JsonMap>[];
  for (final n in nodes) {
    final copy = Map<String, dynamic>.from(n)..['_depth'] = depth;
    out.add(copy);
    out.addAll(_flattenSubjects(jChildren(n['children']), depth + 1));
  }
  return out;
}

ResourceConfig subjectsConfig() {
  final fields = <FieldSpec>[
    const FieldSpec('title', 'Nama Elemen / Capaian / Indikator',
        required: true, type: FieldType.multiline),
    FieldSpec('category', 'Kategori',
        type: FieldType.select,
        initial: 'foundation_element',
        options: () => subjectCategoryOptions()),
    FieldSpec('node_type', 'Tipe Struktur',
        type: FieldType.select,
        initial: 'element',
        options: () => _codeNameOptions(_structureCache, _kNodeTypes)),
    FieldSpec('parent_id', 'Induk (opsional)',
        type: FieldType.select,
        options: () => _subjectFlat
            .map((s) => Opt(entityId(s),
                '${'— ' * jInt(s['_depth'])}${jStr(s['title'], jStr(s['name']))}'))
            .toList()),
    FieldSpec('assessment_type_id', 'Tipe Penilaian',
        type: FieldType.select,
        options: () => _assessmentTypeCache
            .map((a) => Opt(entityId(a), jStr(a['name'])))
            .toList()),
    FieldSpec('semester', 'Berlaku untuk',
        type: FieldType.select,
        initial: '0',
        options: () => const [
              Opt('0', 'Semua semester'),
              Opt('1', 'Semester 1 (Ganjil)'),
              Opt('2', 'Semester 2 (Genap)'),
            ]),
    const FieldSpec('code', 'Kode'),
    const FieldSpec('order_no', 'Urutan', type: FieldType.number),
    const FieldSpec('report_visible', 'Tampil di rapor',
        type: FieldType.toggle, initial: true),
    const FieldSpec('narrative_template', 'Templat Narasi',
        type: FieldType.multiline),
  ];
  return ResourceConfig(
    title: 'Elemen & Capaian',
    icon: Icons.account_tree_rounded,
    path: '/subjects',
    fields: fields,
    emptyMessage: 'Belum ada elemen kurikulum.',
    preserveKeys: const ['teacher_id', 'reference_id', 'phase'],
    prepare: () async {
      try {
        _assessmentTypeCache = await _fetchList('/assessment-types');
      } catch (_) {}
      try {
        _categoryCache = await _fetchList('/report-categories');
      } catch (_) {}
      try {
        _structureCache = await _fetchList('/structure-types');
      } catch (_) {}
    },
    loader: () async {
      final roots = await _fetchList('/subjects', extra: {'roots_only': 'true'});
      _subjectFlat = _flattenSubjects(roots, 0);
      return _subjectFlat;
    },
    titleOf: (s) => jStr(s['title'], jStr(s['name'], '-')),
    subtitleOf: (s) {
      final node = _labelOf(
          _codeNameOptions(_structureCache, _kNodeTypes), jStr(s['node_type']));
      final cat = _labelOf(
          _codeNameOptions(_categoryCache, _kCategories), jStr(s['category']));
      return '$node · $cat';
    },
    badgeOf: (s) => jInt(s['semester']) == 0 ? null : 'Semester ${jInt(s['semester'])}',
    indentOf: (s) => jInt(s['_depth']),
    searchText: (s) =>
        '${jStr(s['title'])} ${jStr(s['name'])} ${jStr(s['code'])} ${jStr(s['category'])}',
    initialValues: (item) => defaultInitialValues(fields, item),
    buildPayload: (values, item) {
      final p = defaultPayload(fields, values, item != null);
      final title = jStr(p['title']);
      p['name'] = title;
      p['semester'] = jInt(values['semester']);
      p['order_no'] = jInt(values['order_no']);
      return p;
    },
    deleteMessage: (s) => jChildren(s['children']).isNotEmpty
        ? '"${jStr(s['title'])}" memiliki turunan. Menghapus dapat memengaruhi struktur kurikulum. Lanjutkan?'
        : null,
  );
}

// ===========================================================================
// Data Guru
// ===========================================================================

ResourceConfig teachersConfig() {
  final roles = <Opt>[
    const Opt('kepsek', 'Kepala Sekolah'),
    const Opt('wali_kelas', 'Wali Kelas'),
    const Opt('guru_mapel', 'Guru Mapel'),
    const Opt('siswa', 'Siswa'),
    const Opt('orang_tua', 'Orang Tua'),
    if (apiClient.isSuperAdmin) const Opt('admin', 'Admin Sekolah'),
  ];
  const gender = [Opt('Laki-laki', 'Laki-laki'), Opt('Perempuan', 'Perempuan')];
  final fields = <FieldSpec>[
    const FieldSpec(
      'nama_lengkap',
      'Nama Lengkap',
      required: true,
      hint: 'Username login dibuat otomatis dari nama lengkap',
    ),
    const FieldSpec('password', 'Kata Sandi',
        type: FieldType.password,
        required: true,
        createOnly: true,
        hint: 'Min. 6 karakter'),
    FieldSpec('role', 'Peran',
        type: FieldType.select, initial: 'guru_mapel', options: () => roles),
    const FieldSpec('email', 'Email'),
    const FieldSpec('nip', 'NIP',
        hint: 'Opsional — tersinkron jika ditunjuk sebagai Kepala Sekolah'),
    const FieldSpec('no_hp', 'No. HP'),
    FieldSpec('jenis_kelamin', 'Jenis Kelamin',
        type: FieldType.select, editOnly: true, options: () => gender),
    const FieldSpec('tempat_lahir', 'Tempat Lahir', editOnly: true),
    const FieldSpec('tanggal_lahir', 'Tanggal Lahir',
        type: FieldType.date, editOnly: true),
    const FieldSpec('alamat', 'Alamat', type: FieldType.multiline, editOnly: true),
    const FieldSpec('new_password', 'Reset Kata Sandi',
        type: FieldType.password,
        editOnly: true,
        hint: 'Kosongkan bila tidak diubah (min. 6 karakter)'),
  ];
  return ResourceConfig(
    title: 'Pengguna & Pendidik',
    icon: Icons.badge_rounded,
    path: '/teachers',
    createPath: '/teachers',
    fields: fields,
    emptyMessage: 'Belum ada pengguna.',
    titleOf: _teacherName,
    subtitleOf: (t) {
      final roleLabel = ApiClient.roleLabelFor(jStr(t['role']));
      final nip = jStr(t['nip']);
      return '@${jStr(t['username'])} · $roleLabel${nip.isEmpty ? '' : ' · NIP $nip'}';
    },
    searchText: (t) => '${_teacherName(t)} ${jStr(t['username'])} ${jStr(t['nip'])}',
    buildPayload: (values, item) {
      final p = defaultPayload(fields, values, item != null);
      if (item == null) {
        return {
          'password': jStr(p['password']),
          'nama_lengkap': jStr(p['nama_lengkap']),
          'role': jStr(p['role'], 'guru_mapel'),
          'email': jStr(p['email']),
          'nip': jStr(p['nip']),
          'no_hp': jStr(p['no_hp']),
        };
      }
      return {
        'nama_lengkap': jStr(p['nama_lengkap']),
        'email': jStr(p['email']),
        'nip': jStr(p['nip']),
        'no_hp': jStr(p['no_hp']),
        'jenis_kelamin': jStr(p['jenis_kelamin']),
        'tempat_lahir': jStr(p['tempat_lahir']),
        'tanggal_lahir': jStr(p['tanggal_lahir']),
        'alamat': jStr(p['alamat']),
        'role': jStr(p['role'], 'guru_mapel'),
        if (jStr(p['new_password']).isNotEmpty)
          'new_password': jStr(p['new_password']),
      };
    },
    rowActions: [
      RowAction(
        'Masuk Sebagai',
        Icons.login_rounded,
        (context, t) async {
          final name = _teacherName(t);
          final ok = await confirmDialog(context,
              title: 'Masuk sebagai pengguna?',
              message:
                  'Anda akan masuk sebagai $name untuk mendampingi. Semua perubahan tercatat atas nama pendampingan.',
              confirmLabel: 'Masuk');
          if (!ok) return;
          await apiClient.startImpersonation(entityId(t), teacherName: name);
          if (context.mounted) {
            showSnack(context, 'Mode pendampingan: $name');
            Navigator.of(context).popUntil((r) => r.isFirst);
          }
        },
        visible: (t) {
          if (apiClient.isImpersonating) return false;
          final targetRole = ApiClient.normalizeRole(jStr(t['role']));
          if (targetRole == 'super_admin') return false;
          if (!apiClient.isSuperAdmin && targetRole == 'admin') return false;
          return jStr(t['username']) != (apiClient.user?.username ?? '');
        },
      ),
    ],
  );
}

// ===========================================================================
// Tahun Akademik (Tahun Ajaran + Semester)
// ===========================================================================

ResourceConfig _yearsConfig() {
  final fields = <FieldSpec>[
    const FieldSpec('year', 'Tahun Ajaran',
        required: true, hint: 'Format 2026/2027'),
    const FieldSpec('is_active', 'Jadikan aktif', type: FieldType.toggle),
  ];
  return ResourceConfig(
    title: 'Tahun Ajaran',
    icon: Icons.calendar_month_rounded,
    path: '/academic-years',
    fields: fields,
    loader: () async =>
        (await appSession.fetchTermList('/academic-years', appSession.schoolQuery))
            .$1,
    titleOf: (y) => jStr(y['year'], '-'),
    badgeOf: (y) => jBool(y['is_active']) ? 'Aktif' : null,
    subtitleOf: (y) => jBool(y['is_active']) ? null : 'Arsip (baca saja)',
    onChanged: () => appSession.refreshSchoolData(),
  );
}

ResourceConfig _semestersConfig() {
  final fields = <FieldSpec>[
    FieldSpec('academic_year_id', 'Tahun Ajaran',
        type: FieldType.select, required: true, options: yearOptions),
    FieldSpec('order_no', 'Urutan Semester',
        type: FieldType.select,
        required: true,
        initial: '1',
        options: () => const [
              Opt('1', 'Semester 1 (Ganjil)'),
              Opt('2', 'Semester 2 (Genap)'),
            ]),
    const FieldSpec('name', 'Nama Semester',
        required: true, hint: 'Mis. Ganjil / Genap', initial: 'Ganjil'),
    const FieldSpec('is_active', 'Jadikan aktif', type: FieldType.toggle),
  ];
  String yearOf(JsonMap s) {
    final id = jStr(s['academic_year_id']);
    for (final y in appSession.years) {
      if (entityId(y) == id) return jStr(y['year']);
    }
    return '';
  }

  return ResourceConfig(
    title: 'Semester',
    icon: Icons.layers_rounded,
    path: '/semesters',
    fields: fields,
    loader: () async =>
        (await appSession.fetchTermList('/semesters', appSession.schoolQuery,
                forceGlobal: false))
            .$1,
    titleOf: (s) => '${semesterLabel(s)}  ${yearOf(s)}'.trim(),
    badgeOf: (s) => jBool(s['is_active']) ? 'Aktif' : null,
    subtitleOf: (s) => jStr(s['name']),
    buildPayload: (values, item) {
      final p = defaultPayload(fields, values, item != null);
      p['order_no'] = jInt(values['order_no'], 1);
      return p;
    },
    onChanged: () => appSession.refreshSchoolData(),
  );
}

class AcademicsScreen extends StatelessWidget {
  const AcademicsScreen({super.key});

  @override
  Widget build(BuildContext context) {
    return DefaultTabController(
      length: 2,
      child: Scaffold(
        backgroundColor: AppColors.slate50,
        appBar: emeraldAppBar(
          'Tahun Akademik',
          bottom: const TabBar(
            indicatorColor: Colors.white,
            labelColor: Colors.white,
            unselectedLabelColor: Color(0xCCFFFFFF),
            labelStyle: TextStyle(fontWeight: FontWeight.w800),
            tabs: [Tab(text: 'Tahun Ajaran'), Tab(text: 'Semester')],
          ),
        ),
        body: TabBarView(children: [
          ResourceBody(config: _yearsConfig()),
          ResourceBody(config: _semestersConfig()),
        ]),
      ),
    );
  }
}

// ===========================================================================
// Tipe Penilaian
// ===========================================================================

List<String> _parseOptions(dynamic raw) {
  dynamic v = raw;
  if (v is String) {
    final decoded = jsonDecodeSafe(v);
    v = decoded ?? [];
  }
  if (v is List) return v.map((e) => e.toString()).toList();
  return [];
}

ResourceConfig assessmentTypesConfig() {
  final fields = <FieldSpec>[
    const FieldSpec('name', 'Nama Tipe', required: true),
    const FieldSpec('category', 'Kategori',
        required: true,
        initial: 'foundation_element',
        hint: 'Huruf kecil, angka, atau _'),
    FieldSpec('input_type', 'Jenis Input',
        type: FieldType.select,
        required: true,
        initial: 'select',
        options: () => const [
              Opt('select', 'Pilihan Kualitatif (BB/MB/BSH/BSB)'),
              Opt('number', 'Angka (numerik)'),
            ]),
    FieldSpec('report_layout', 'Tata Letak Rapor',
        type: FieldType.select,
        initial: 'auto',
        options: () => const [
              Opt('auto', 'Otomatis'),
              Opt('matrix_checklist', 'Matriks Ceklis'),
              Opt('narrative_evidence', 'Narasi + Foto Bukti'),
              Opt('numeric_table', 'Tabel Angka'),
            ]),
    const FieldSpec('options', 'Opsi Predikat',
        initial: 'BB, MB, BSH, BSB',
        hint: 'Pisahkan dengan koma (untuk jenis pilihan)'),
    const FieldSpec('min_score', 'Nilai Minimum', type: FieldType.number),
    const FieldSpec('max_score', 'Nilai Maksimum', type: FieldType.number),
  ];
  return ResourceConfig(
    title: 'Tipe Penilaian',
    icon: Icons.tune_rounded,
    path: '/assessment-types',
    fields: fields,
    loader: () => _fetchList('/assessment-types'),
    titleOf: (a) => jStr(a['name'], '-'),
    subtitleOf: (a) {
      final opts = _parseOptions(a['options']);
      return jStr(a['input_type']) == 'number'
          ? 'Angka ${jStr(a['min_score'])}–${jStr(a['max_score'])}'
          : opts.join(' · ');
    },
    badgeOf: (a) => jStr(a['category']),
    initialValues: (item) {
      final v = defaultInitialValues(fields, item);
      if (item != null) {
        v['options'] = _parseOptions(item['options']).join(', ');
        if (jStr(item['report_layout']).isEmpty) v['report_layout'] = 'auto';
      }
      return v;
    },
    buildPayload: (values, item) {
      final type = jStr(values['input_type'], 'select');
      final p = <String, dynamic>{
        'name': jStr(values['name']).trim(),
        'category': jStr(values['category']).trim().toLowerCase(),
        'input_type': type,
        'report_layout': jStr(values['report_layout'], 'auto'),
      };
      if (type == 'number') {
        p['options'] = <String>[];
        final mn = jDouble(values['min_score']);
        final mx = jDouble(values['max_score']);
        if (mn != null) p['min_score'] = mn;
        if (mx != null) p['max_score'] = mx;
      } else {
        p['options'] = jStr(values['options'])
            .split(',')
            .map((e) => e.trim())
            .where((e) => e.isNotEmpty)
            .toList();
      }
      return p;
    },
  );
}

// ===========================================================================
// Tipe Struktur & Kategori Rapor
// ===========================================================================

ResourceConfig _codeNameConfig(String title, IconData icon, String path) {
  final fields = <FieldSpec>[
    const FieldSpec('code', 'Kode',
        required: true, hint: 'Huruf kecil / angka / _'),
    const FieldSpec('name', 'Nama', required: true),
  ];
  return ResourceConfig(
    title: title,
    icon: icon,
    path: path,
    fields: fields,
    loader: () => _fetchList(path),
    titleOf: (e) => jStr(e['name'], '-'),
    subtitleOf: (e) => jStr(e['code']),
  );
}

ResourceConfig structureTypesConfig() =>
    _codeNameConfig('Tipe Struktur', Icons.folder_copy_rounded, '/structure-types');

ResourceConfig reportCategoriesConfig() =>
    _codeNameConfig('Kategori Rapor', Icons.category_rounded, '/report-categories');

// ===========================================================================
// Kelola Sekolah (super_admin)
// ===========================================================================

const _kJenjangOptions = [
  Opt('SD', 'SD / MI (Fase A–C)'),
  Opt('SMP', 'SMP / MTs (Fase D)'),
  Opt('SMA', 'SMA / MA (Fase E–F)'),
];

ResourceConfig schoolsConfig() {
  final fields = <FieldSpec>[
    const FieldSpec('name', 'Nama Sekolah', required: true),
    const FieldSpec('code', 'Kode Sekolah', required: true),
    FieldSpec('jenjang', 'Jenjang (SD / SMP / SMA)',
        type: FieldType.select, options: () => _kJenjangOptions),
    const FieldSpec('npsn', 'NPSN'),
    const FieldSpec('nsm', 'NSM'),
    const FieldSpec('unit_type', 'Jenis Satuan', hint: 'SD / SMP / SMA'),
    const FieldSpec('phone', 'Telepon'),
    const FieldSpec('address', 'Alamat', type: FieldType.multiline),
    const FieldSpec('province', 'Provinsi'),
    const FieldSpec('postal_code', 'Kode Pos'),
    const FieldSpec('foundation', 'Yayasan'),
    const FieldSpec('principal_name', 'Kepala Sekolah',
        hint: 'Opsional saat buat baru; tautkan akun guru via menu Profil Sekolah'),
    const FieldSpec('principal_nip', 'NIP Kepala Sekolah',
        hint: 'Tersinkron otomatis dari NIP guru bila ditautkan di Profil Sekolah'),
    const FieldSpec(
      'report_watermark_enabled',
      'Watermark Sampul, Biodata & Isi Rapor',
      type: FieldType.toggle,
      initial: false,
      hint:
          'Tampilkan logo sekolah transparan di tengah halaman sampul, biodata, dan setiap halaman isi rapor (format PNG/JPEG/WebP)',
    ),
  ];
  return ResourceConfig(
    title: 'Kelola Sekolah',
    icon: Icons.domain_add_rounded,
    path: '/schools',
    scoped: false,
    fields: fields,
    canCreate: apiClient.isSuperAdmin,
    canEdit: apiClient.isSuperAdmin,
    canDelete: apiClient.isSuperAdmin,
    titleOf: (s) => jStr(s['name'], '-'),
    subtitleOf: (s) {
      final npsn = jStr(s['npsn']);
      return 'Kode ${jStr(s['code'])}${npsn.isEmpty ? '' : ' · NPSN $npsn'}';
    },
    searchText: (s) => '${jStr(s['name'])} ${jStr(s['code'])} ${jStr(s['npsn'])}',
    onChanged: () => appSession.bootstrap(),
    deleteMessage: (s) =>
        'Sekolah "${jStr(s['name'])}" beserta datanya akan dihapus. Tindakan ini tidak dapat dibatalkan.',
  );
}

// ===========================================================================
// Profil Sekolah + Watermark Sampul
// ===========================================================================

/// Serialisasi field profil sekolah agar `FieldType.toggle` tetap bertipe `bool`.
Map<String, dynamic> buildSchoolProfileFieldPayload(
  List<FieldSpec> fields,
  Payload values,
) {
  return <String, dynamic>{
    for (final f in fields)
      f.key: f.type == FieldType.toggle
          ? (values[f.key] == true)
          : jStr(values[f.key]).trim(),
  };
}

class SchoolProfileScreen extends StatefulWidget {
  const SchoolProfileScreen({super.key});

  static final baseFields = <FieldSpec>[
    const FieldSpec('school_name', 'Nama Sekolah', required: true),
    FieldSpec('jenjang', 'Jenjang (SD / SMP / SMA)',
        type: FieldType.select, options: () => _kJenjangOptions),
    const FieldSpec('npsn', 'NPSN'),
    const FieldSpec('nsm', 'NSM'),
    const FieldSpec('unit_type', 'Jenis Satuan', hint: 'SD / SMP / SMA'),
    const FieldSpec('phone', 'Telepon'),
    const FieldSpec('address', 'Alamat', type: FieldType.multiline),
    const FieldSpec('desa', 'Desa / Kelurahan'),
    const FieldSpec('kecamatan', 'Kecamatan'),
    const FieldSpec('kabupaten', 'Kabupaten / Kota'),
    const FieldSpec('province', 'Provinsi'),
    const FieldSpec('postal_code', 'Kode Pos'),
    const FieldSpec('foundation', 'Yayasan'),
    const FieldSpec('report_place', 'Tempat Rapor', hint: 'Mis. Semarang'),
    const FieldSpec('report_date', 'Tanggal Rapor', hint: 'Mis. 20 Desember 2026'),
    const FieldSpec(
      'report_watermark_enabled',
      'Watermark Sampul, Biodata & Isi Rapor',
      type: FieldType.toggle,
      initial: false,
      hint:
          'Tampilkan logo sekolah transparan di tengah halaman sampul, biodata, dan setiap halaman isi rapor (format PNG/JPEG/WebP)',
    ),
  ];

  @override
  State<SchoolProfileScreen> createState() => _SchoolProfileScreenState();
}

class _SchoolProfileScreenState extends State<SchoolProfileScreen> {
  static final _baseFields = SchoolProfileScreen.baseFields;

  static const _manualPrincipalFields = <FieldSpec>[
    FieldSpec('principal_name', 'Kepala Sekolah'),
    FieldSpec('principal_nip', 'NIP Kepala Sekolah'),
  ];

  JsonMap _profile = {};
  List<JsonMap> _teachers = [];
  bool _teachersLoadFailed = false;
  String _selectedPrincipalUserId = '';
  bool _principalTouched = false;
  bool _loading = true;
  String? _error;
  int _version = 0;

  @override
  void initState() {
    super.initState();
    _load();
  }

  List<Opt> _principalOptions() {
    final seen = <String>{};
    final out = <Opt>[];
    for (final t in _teachers) {
      final id = entityId(t).trim();
      if (id.isEmpty || !seen.add(id)) continue;
      final name = _teacherName(t);
      final nip = jStr(t['nip']).trim();
      out.add(Opt(id, nip.isEmpty ? name : '$name — NIP: $nip'));
    }
    return out;
  }

  JsonMap? _findTeacherById(String id) {
    final target = id.trim();
    if (target.isEmpty) return null;
    for (final t in _teachers) {
      if (entityId(t).trim() == target) return t;
    }
    return null;
  }

  List<FieldSpec> get _activeFields {
    if (_teachersLoadFailed) return _baseFields;
    if (_teachers.isEmpty) {
      return [..._baseFields, ..._manualPrincipalFields];
    }
    return [
      ..._baseFields,
      FieldSpec(
        'principal_user_id',
        'Kepala Sekolah',
        type: FieldType.select,
        options: _principalOptions,
        hint: 'Nama & NIP tersinkron otomatis dari akun guru terpilih',
      ),
    ];
  }

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final profileFuture =
          apiClient.get('/schools/profile', query: appSession.schoolQuery);
      final teachersFuture = apiClient
          .get('/teachers', query: {
            'offset': 0,
            'limit': 200,
            'fields': 'summary',
            ...appSession.schoolQuery,
          })
          .then<List<JsonMap>?>((res) => jList(res))
          .catchError((_) => null);

      final results = await Future.wait<dynamic>([profileFuture, teachersFuture]);
      if (!mounted) return;

      final profile = jObject(results[0]);
      final rawTeachers = results[1] as List<JsonMap>?;
      final teachersFailed = rawTeachers == null;
      final seen = <String>{};
      final deduped = <JsonMap>[];
      if (rawTeachers != null) {
        for (final t in rawTeachers) {
          final id = entityId(t).trim();
          if (id.isEmpty || !seen.add(id)) continue;
          deduped.add(t);
        }
        deduped.sort((a, b) =>
            _teacherName(a).toLowerCase().compareTo(_teacherName(b).toLowerCase()));
      }

      final rawPid = jStr(profile['principal_user_id']).trim();
      final validPid =
          deduped.any((t) => entityId(t).trim() == rawPid) ? rawPid : '';

      setState(() {
        _profile = profile;
        _teachers = deduped;
        _teachersLoadFailed = teachersFailed;
        _selectedPrincipalUserId = validPid;
        _principalTouched = false;
        _version++;
      });
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  Future<void> _save(Payload values) async {
    final fields = _activeFields;
    final body = buildSchoolProfileFieldPayload(fields, values);

    if (_teachersLoadFailed) {
      final rawPid = jStr(_profile['principal_user_id']).trim();
      body['principal_user_id'] = rawPid.isEmpty ? null : rawPid;
      body['principal_name'] = jStr(_profile['principal_name']).trim();
      body['principal_nip'] = jStr(_profile['principal_nip']).trim();
    } else if (_teachers.isEmpty) {
      body['principal_user_id'] = null;
    } else {
      final pid = jStr(values['principal_user_id']).trim();
      body['principal_user_id'] = pid.isEmpty ? null : pid;
      final matched = _findTeacherById(pid);
      if (matched != null) {
        body['principal_name'] = _teacherName(matched);
        body['principal_nip'] = jStr(matched['nip']).trim();
      } else if (_principalTouched) {
        body['principal_name'] = '';
        body['principal_nip'] = '';
      } else {
        body['principal_name'] = jStr(_profile['principal_name']).trim();
        body['principal_nip'] = jStr(_profile['principal_nip']).trim();
      }
    }

    final sid = jStr(_profile['school_id'], appSession.selectedSchoolId ?? '');
    if (apiClient.isSuperAdmin && sid.isNotEmpty) body['school_id'] = sid;
    await apiClient.put('/schools/profile',
        body: body, query: appSession.schoolQuery);
    if (!mounted) return;
    showSnack(context, 'Profil sekolah tersimpan.');
    await appSession.bootstrap();
    await _load();
  }

  Widget _buildPrincipalSection() {
    if (_teachersLoadFailed) {
      final savedName = jStr(_profile['principal_name']).trim();
      final savedNip = jStr(_profile['principal_nip']).trim();
      return Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          const InfoBanner(
            message:
                'Gagal memuat daftar guru untuk pemilihan Kepala Sekolah. Data kepala sekolah saat ini tetap dipertahankan.',
            icon: Icons.cloud_off_rounded,
            tone: toneRose,
          ),
          Align(
            alignment: Alignment.centerRight,
            child: TextButton.icon(
              onPressed: _load,
              icon: const Icon(Icons.refresh_rounded, size: 16),
              label: const Text('Muat Ulang Daftar Guru'),
            ),
          ),
          const SizedBox(height: 6),
          _principalSummaryBox(
            name: savedName,
            nip: savedNip,
            linked: jStr(_profile['principal_user_id']).trim().isNotEmpty,
            showNipHint: false,
          ),
        ],
      );
    }

    if (_teachers.isEmpty) {
      return const InfoBanner(
        message:
            'Sekolah belum memiliki akun guru. Isi nama & NIP kepala sekolah secara manual, atau tambahkan akun guru melalui menu Data Guru.',
        icon: Icons.info_outline_rounded,
        tone: toneAmber,
      );
    }

    final matched = _findTeacherById(_selectedPrincipalUserId);
    final resolvedName = matched != null
        ? _teacherName(matched)
        : (_principalTouched ? '' : jStr(_profile['principal_name']).trim());
    final resolvedNip = matched != null
        ? jStr(matched['nip']).trim()
        : (_principalTouched ? '' : jStr(_profile['principal_nip']).trim());

    return _principalSummaryBox(
      name: resolvedName,
      nip: resolvedNip,
      linked: _selectedPrincipalUserId.isNotEmpty,
      showNipHint: _selectedPrincipalUserId.isNotEmpty && resolvedNip.isEmpty,
    );
  }

  Widget _principalSummaryBox({
    required String name,
    required String nip,
    required bool linked,
    required bool showNipHint,
  }) {
    return Container(
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: AppColors.slate50,
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: AppColors.slate200),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              const Expanded(
                child: Text(
                  'Ringkasan Kepala Sekolah',
                  style: TextStyle(
                    fontSize: 12.5,
                    fontWeight: FontWeight.w800,
                    color: AppColors.slate700,
                  ),
                ),
              ),
              if (linked)
                const Pill('Tertaut akun guru', tone: toneEmerald)
              else if (name.isNotEmpty)
                const Pill('Belum tertaut', tone: toneAmber),
            ],
          ),
          const SizedBox(height: 8),
          Text(
            'Nama: ${name.isEmpty ? 'Belum dipilih' : name}',
            style: TextStyle(
              fontSize: 13.5,
              fontWeight: FontWeight.w700,
              color: name.isEmpty ? AppColors.slate400 : AppColors.slate900,
            ),
          ),
          const SizedBox(height: 3),
          Text(
            'NIP: ${nip.isEmpty ? 'Belum diisi' : nip}',
            style: TextStyle(
              fontSize: 13,
              color: nip.isEmpty ? AppColors.slate400 : AppColors.slate700,
            ),
          ),
          if (showNipHint) ...[
            const SizedBox(height: 6),
            const Text(
              'NIP guru terpilih masih kosong. Lengkapi NIP pada menu Data Guru agar tampil di rapor.',
              style: TextStyle(fontSize: 11.5, color: AppColors.slate500),
            ),
          ],
        ],
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    Widget body;
    if (_loading && _profile.isEmpty) {
      body = const SkeletonList(rows: 6);
    } else if (_error != null && _profile.isEmpty) {
      body = ErrorState(message: _error!, onRetry: _load);
    } else {
      final fields = _activeFields;
      final initial = defaultInitialValues(fields, _profile);
      initial['report_watermark_enabled'] =
          jBool(_profile['report_watermark_enabled']);
      if (!_teachersLoadFailed && _teachers.isNotEmpty) {
        initial['principal_user_id'] = _selectedPrincipalUserId;
      }
      body = ListView(
        padding: const EdgeInsets.all(14),
        children: [
          SoftCard(
            padding: const EdgeInsets.all(16),
            child: ResourceForm(
              key: ValueKey('profile-$_version'),
              fields: fields,
              values: initial,
              editing: true,
              onValuesChanged: (vals) {
                if (_teachersLoadFailed || _teachers.isEmpty) return;
                final nextPid = jStr(vals['principal_user_id']).trim();
                if (nextPid != _selectedPrincipalUserId) {
                  setState(() {
                    _selectedPrincipalUserId = nextPid;
                    _principalTouched = true;
                  });
                }
              },
              beforeSubmit: _buildPrincipalSection(),
              onSubmit: _save,
              submitLabel: 'Simpan Profil',
            ),
          ),
          const SizedBox(height: 16),
          const SectionTitle('Watermark Sampul'),
          const SizedBox(height: 8),
          _WatermarkSection(key: ValueKey('wm-$_version')),
        ],
      );
    }
    return Scaffold(
      backgroundColor: AppColors.slate50,
      appBar: emeraldAppBar('Profil Sekolah'),
      body: body,
    );
  }
}

class _WatermarkSection extends StatefulWidget {
  const _WatermarkSection({super.key});

  @override
  State<_WatermarkSection> createState() => _WatermarkSectionState();
}

class _WatermarkSectionState extends State<_WatermarkSection> {
  List<JsonMap> _items = [];
  bool _loading = true;
  String? _error;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final res = await apiClient.get('/report-watermarks',
          query: appSession.schoolQuery);
      if (mounted) setState(() => _items = jList(res));
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  Uint8List? _bytes(String dataUrl) {
    try {
      final i = dataUrl.indexOf(',');
      return base64Decode(i >= 0 ? dataUrl.substring(i + 1) : dataUrl);
    } catch (_) {
      return null;
    }
  }

  Future<void> _assign(JsonMap wm) async {
    final selected = <String>{
      ...(wm['class_ids'] is List
          ? (wm['class_ids'] as List).map((e) => e.toString())
          : const <String>[])
    };
    final result = await showDialog<Set<String>>(
      context: context,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setLocal) => AlertDialog(
          title: Text('Kelas untuk ${jStr(wm['name'])}'),
          content: SizedBox(
            width: double.maxFinite,
            child: ListView(
              shrinkWrap: true,
              children: [
                for (final c in appSession.classes)
                  CheckboxListTile(
                    dense: true,
                    value: selected.contains(entityId(c)),
                    activeColor: AppColors.emerald,
                    title: Text(jStr(c['name'])),
                    onChanged: (v) => setLocal(() {
                      if (v == true) {
                        selected.add(entityId(c));
                      } else {
                        selected.remove(entityId(c));
                      }
                    }),
                  ),
              ],
            ),
          ),
          actions: [
            TextButton(
                onPressed: () => Navigator.of(ctx).pop(),
                child: const Text('Batal')),
            FilledButton(
                onPressed: () => Navigator.of(ctx).pop(selected),
                child: const Text('Simpan')),
          ],
        ),
      ),
    );
    if (result == null) return;
    try {
      await apiClient.put('/report-watermarks/${entityId(wm)}',
          body: {'class_ids': result.toList()}, query: appSession.schoolQuery);
      if (mounted) showSnack(context, 'Pemetaan watermark tersimpan.');
      await _load();
    } on ApiException catch (e) {
      if (mounted) showSnack(context, e.message, error: true);
    }
  }

  @override
  Widget build(BuildContext context) {
    if (_loading && _items.isEmpty) {
      return const Padding(
          padding: EdgeInsets.all(20),
          child: Center(child: CircularProgressIndicator()));
    }
    if (_error != null && _items.isEmpty) {
      return InfoBanner(message: _error!, icon: Icons.cloud_off, tone: toneRose);
    }
    if (_items.isEmpty) {
      return const InfoBanner(
          message: 'Belum ada watermark sampul untuk sekolah ini.');
    }
    return Column(children: [
      for (final wm in _items)
        Padding(
          padding: const EdgeInsets.only(bottom: 10),
          child: SoftCard(
            child: Row(children: [
              ClipRRect(
                borderRadius: BorderRadius.circular(12),
                child: Container(
                  width: 64,
                  height: 84,
                  color: AppColors.slate100,
                  child: Builder(builder: (_) {
                    final b = _bytes(jStr(wm['image_data']));
                    if (b == null) {
                      return const Icon(Icons.image_not_supported_outlined,
                          color: AppColors.slate400);
                    }
                    return Image.memory(b,
                        fit: BoxFit.cover,
                        cacheWidth: 160,
                        gaplessPlayback: true,
                        errorBuilder: (_, __, ___) => const Icon(
                            Icons.broken_image_outlined,
                            color: AppColors.slate400));
                  }),
                ),
              ),
              const SizedBox(width: 12),
              Expanded(
                child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(jStr(wm['name'], '-'),
                          style: const TextStyle(
                              fontWeight: FontWeight.w800, fontSize: 14.5)),
                      const SizedBox(height: 4),
                      Wrap(spacing: 4, runSpacing: 4, children: [
                        for (final c in jChildren(wm['classes']))
                          Pill(jStr(c['name']), tone: toneEmerald),
                        if (jChildren(wm['classes']).isEmpty)
                          const Pill('Belum dipetakan', tone: toneNeutral),
                      ]),
                    ]),
              ),
              IconButton(
                tooltip: 'Atur kelas',
                icon: const Icon(Icons.edit_outlined,
                    color: AppColors.emeraldDark),
                onPressed: () => _assign(wm),
              ),
            ]),
          ),
        ),
    ]);
  }
}

// ===========================================================================
// Tab "Menu Admin" (admin) / "Siswa" (guru)
// ===========================================================================

class AdminMenusTab extends StatelessWidget {
  const AdminMenusTab({super.key});

  static const _sections = <(String, List<String>)>[
    ('Akademik', ['Jadwal Pelajaran', 'Data Siswa', 'Kelas & Rombel']),
    (
      'Penilaian & Rapor',
      [
        'Input Penilaian',
        'Cetak Rapor',
        'Kelompok Penilaian',
        'Elemen & Capaian',
      ]
    ),
    ('Master Data', ['Tipe Penilaian', 'Tipe Struktur', 'Kategori Rapor']),
    (
      'Administrasi Lembaga',
      [
        'Pengguna & Pendidik',
        'Tahun Akademik',
        'Profil Sekolah',
        'Kelola Sekolah',
      ]
    ),
  ];

  @override
  Widget build(BuildContext context) {
    final allowed = servicesForRole(apiClient.role);
    return ListView(
      padding: const EdgeInsets.fromLTRB(14, 14, 14, 110),
      children: [
        for (final sec in _sections)
          Builder(builder: (context) {
            final items = allowed
                .where((s) => sec.$2.contains(s.label))
                .toList();
            if (items.isEmpty) return const SizedBox.shrink();
            return Padding(
              padding: const EdgeInsets.only(bottom: 14),
              child: SoftCard(
                padding: const EdgeInsets.fromLTRB(8, 14, 8, 8),
                child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Padding(
                          padding: const EdgeInsets.fromLTRB(8, 0, 8, 6),
                          child: SectionTitle(sec.$1)),
                      ServiceGrid(
                          items: items,
                          onTap: (it) => openService(context, it)),
                    ]),
              ),
            );
          }),
      ],
    );
  }
}

/// Tab "Siswa" untuk guru: daftar siswa kelas yang diampu (baca saja).
class StudentsTab extends StatelessWidget {
  const StudentsTab({super.key});

  @override
  Widget build(BuildContext context) =>
      ResourceBody(config: studentsConfig());
}
