import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:typed_data';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'package:aksarakelas_mobile/core/api_client.dart';
import 'package:aksarakelas_mobile/core/app_session.dart';
import 'package:aksarakelas_mobile/core/app_version.dart';
import 'package:aksarakelas_mobile/core/assessment_group_tree.dart';
import 'package:aksarakelas_mobile/core/json_utils.dart';
import 'package:aksarakelas_mobile/core/workspace_controller.dart';
import 'package:aksarakelas_mobile/screens/admin_menus_screen.dart';
import 'package:aksarakelas_mobile/screens/cbt_exam_screen.dart';
import 'package:aksarakelas_mobile/screens/dashboard_tab.dart';
import 'package:aksarakelas_mobile/screens/home_shell.dart';
import 'package:aksarakelas_mobile/screens/kurmer_report_snapshot_screen.dart';
import 'package:aksarakelas_mobile/screens/lms_classroom_detail_screen.dart';
import 'package:aksarakelas_mobile/screens/lms_classrooms_screen.dart';
import 'package:aksarakelas_mobile/screens/login_screen.dart';
import 'package:aksarakelas_mobile/screens/notifications_screen.dart';
import 'package:aksarakelas_mobile/screens/profile_teachers_tab.dart';
import 'package:aksarakelas_mobile/screens/report_preview_screen.dart';
import 'package:aksarakelas_mobile/screens/reports_tab.dart';
import 'package:aksarakelas_mobile/screens/subjects_screen.dart';
import 'package:aksarakelas_mobile/screens/workspace/evidence_view.dart';
import 'package:aksarakelas_mobile/screens/workspace/narrative_view.dart';
import 'package:aksarakelas_mobile/widgets/common.dart';
import 'package:aksarakelas_mobile/widgets/kai_widgets.dart';
import 'package:aksarakelas_mobile/widgets/resource_crud.dart';

final Uint8List _kTestPngBytes = Uint8List.fromList(<int>[
  0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A,
  0x00, 0x00, 0x00, 0x0D, 0x49, 0x48, 0x44, 0x52,
  0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
  0x08, 0x06, 0x00, 0x00, 0x00, 0x1F, 0x15, 0xC4,
  0x89, 0x00, 0x00, 0x00, 0x0A, 0x49, 0x44, 0x41,
  0x54, 0x78, 0x9C, 0x63, 0x00, 0x01, 0x00, 0x00,
  0x05, 0x00, 0x01, 0x0D, 0x0A, 0x2D, 0xB4, 0x00,
  0x00, 0x00, 0x00, 0x49, 0x45, 0x4E, 0x44, 0xAE,
  0x42, 0x60, 0x82,
]);

void main() {
  test('jList membaca respons {data: [...]}', () {
    final list = jList({
      'data': [
        {'id': '1', 'name': 'Kelompok A'},
        {'id': '2', 'name': 'Kelompok B1'},
      ],
    });
    expect(list.length, 2);
    expect(entityId(list.first), '1');
  });

  test('jInt & jDouble toleran terhadap string', () {
    expect(jInt('3'), 3);
    expect(jDouble('12,5'), 12.5);
    expect(formatNumber(12.0), '12');
  });

  test('semestersForYear fallback ke semua semester bila kosong', () {
    final s = AppSession();
    s.years = [
      {'id': 'y1', 'year': '2026/2027', 'is_active': true},
    ];
    s.semesters = [
      {'id': 's1', 'academic_year_id': null, 'order_no': 1, 'name': 'Ganjil'},
      {'id': 's2', 'academic_year_id': null, 'order_no': 2, 'name': 'Genap'},
    ];
    s.selectedYearId = 'y1';
    expect(s.semestersForYear.length, 2);
  });

  test('menu layanan difilter menurut peran', () {
    expect(servicesForRole('super_admin').length, 14);
    expect(servicesForRole('admin').length, 13);
    expect(
      servicesForRole('admin').any((e) => e.label == 'Kelompok Penilaian'),
      isTrue,
    );
    expect(
      servicesForRole('admin').any((e) => e.label == 'Jadwal Pelajaran'),
      isTrue,
    );
    expect(servicesForRole('guru').map((e) => e.label).toList(),
        ['Jadwal Pelajaran', 'Data Siswa', 'Input Penilaian', 'Cetak Rapor']);
    expect(servicesForRole('siswa').map((e) => e.label).toList(),
        ['Jadwal Pelajaran', 'Cetak Rapor']);
    expect(servicesForRole('orang_tua').map((e) => e.label).toList(),
        ['Jadwal Pelajaran', 'Cetak Rapor']);
    expect(servicesForRole('kepsek').map((e) => e.label).toList(),
        ['Jadwal Pelajaran', 'Data Siswa', 'Cetak Rapor']);
  });

  test('AppSession schoolJenjang & isSdSmpSma detection', () {
    final s = AppSession();
    expect(s.isSdSmpSma, isFalse);
    s.schoolProfile = {'jenjang': 'SMP', 'unit_type': 'SMP'};
    expect(s.schoolJenjang, 'SMP');
    expect(s.isSdSmpSma, isTrue);
    s.schoolProfile = {'unit_type': 'TK'};
    expect(s.schoolJenjang, '');
    expect(s.isSdSmpSma, isFalse);
  });

  test('ApiClient 7-role canonical helpers & legacy guru normalization', () {
    expect(ApiClient.normalizeRole('guru'), 'guru_mapel');
    expect(ApiClient.roleLabelFor('kepsek'), 'Kepala Sekolah');
    expect(ApiClient.roleLabelFor('wali_kelas'), 'Wali Kelas');
    expect(ApiClient.roleLabelFor('guru_mapel'), 'Guru Mapel');
    expect(ApiClient.roleLabelFor('siswa'), 'Siswa');
    expect(ApiClient.roleLabelFor('orang_tua'), 'Orang Tua');
  });

  test('SubjectTreeIndex tri-state toggle & ancestor reconciliation', () {
    final tree = SubjectTreeIndex.fromNodes([
      {
        'id': 'el1',
        'title': 'Nilai Agama',
        'node_type': 'element',
        'category': 'foundation_element',
        'children': [
          {
            'id': 'cp1',
            'parent_id': 'el1',
            'title': 'CP 1',
            'node_type': 'learning_outcome',
            'children': [
              {
                'id': 'tp1',
                'parent_id': 'cp1',
                'title': 'TP 1',
                'node_type': 'learning_objective',
              },
              {
                'id': 'tp2',
                'parent_id': 'cp1',
                'title': 'TP 2',
                'node_type': 'learning_objective',
              },
            ],
          },
        ],
      },
    ]);

    expect(tree.totalLeaves, 2);

    // Centang 1 daun -> leluhur ikut terpilih dan statusnya partial
    var selected = tree.toggleNode('tp1', <String>{});
    expect(selected, {'tp1', 'cp1', 'el1'});
    expect(tree.selectionState('el1', selected), NodeSelectionState.partial);
    expect(tree.selectionState('cp1', selected), NodeSelectionState.partial);
    expect(tree.selectionState('tp1', selected), NodeSelectionState.all);
    expect(tree.selectionState('tp2', selected), NodeSelectionState.none);
    expect(tree.countSelectedLeaves(selected), 1);

    // Centang root dari partial -> semua turunan terpilih
    selected = tree.toggleNode('el1', selected);
    expect(selected, {'el1', 'cp1', 'tp1', 'tp2'});
    expect(tree.selectionState('el1', selected), NodeSelectionState.all);
    expect(tree.countSelectedLeaves(selected), 2);

    // Hapus centang semua daun -> leluhur ikut terhapus
    selected = tree.toggleNode('tp1', selected);
    expect(selected.contains('el1'), isTrue);
    selected = tree.toggleNode('tp2', selected);
    expect(selected, isEmpty);
  });

  test('SubjectTreeIndex strict leaf-explicit: 0-leaf container is none & pruned without expanding children', () {
    final tree = SubjectTreeIndex.fromNodes([
      {
        'id': 'el1',
        'title': 'Jati Diri',
        'children': [
          {
            'id': 'subA',
            'parent_id': 'el1',
            'title': 'Sub-elemen (A)',
            'children': [
              {'id': 'a1', 'parent_id': 'subA', 'title': 'A.1'},
              {'id': 'a2', 'parent_id': 'subA', 'title': 'A.2'},
            ],
          },
          {
            'id': 'subB',
            'parent_id': 'el1',
            'title': 'Sub-elemen (B)',
            'children': [
              {'id': 'b1', 'parent_id': 'subB', 'title': 'B.1'},
              {'id': 'b2', 'parent_id': 'subB', 'title': 'B.2'},
            ],
          },
        ],
      },
      {
        'id': 'mulok1',
        'title': 'Mulok Leaf Level-1',
      },
    ]);

    // Raw selection with orphan container (A) and 0 leaves under it MUST render as none (never partial).
    expect(
      tree.selectionState('subA', {'el1', 'subA'}),
      NodeSelectionState.none,
    );
    expect(
      tree.selectionState('el1', {'el1', 'subA'}),
      NodeSelectionState.none,
    );

    // normalizeSelection drops orphan containers instead of auto-expanding their children.
    expect(tree.normalizeSelection(['el1', 'subA']), isEmpty);

    // Mixed selection: keeps explicit leaf b1 + its ancestors (subB, el1), drops orphan subA.
    final mixed = tree.normalizeSelection(['el1', 'subA', 'subB', 'b1']);
    expect(mixed, {'el1', 'subB', 'b1'});
    expect(tree.selectionState('subA', mixed), NodeSelectionState.none);
    expect(tree.selectionState('subB', mixed), NodeSelectionState.partial);
    expect(tree.selectionState('el1', mixed), NodeSelectionState.partial);

    // Leaf Level-1 subject (no children) remains selectable and preserved.
    final leafRoot = tree.normalizeSelection(['mulok1']);
    expect(leafRoot, {'mulok1'});
    expect(tree.selectionState('mulok1', leafRoot), NodeSelectionState.all);
  });

  test('WorkspaceController strict leaf-explicit: no ancestor auto-expansion, keeps leaf Level-1', () {
    appSession.years = [
      {'id': 'y1', 'year': '2026/2027', 'is_active': true},
    ];
    appSession.semesters = [
      {'id': 's1', 'academic_year_id': 'y1', 'order_no': 1, 'name': 'Ganjil'},
    ];
    appSession.selectedYearId = 'y1';
    appSession.selectedSemesterId = 's1';

    final ctrl = WorkspaceController({'id': 'cls1', 'name': 'Kelas B1'});
    final el1Book = {
      'id': 'el1',
      'title': 'Nilai Agama',
      'semester': 0,
      'order_no': 1,
      'children': [
        {
          'id': 'subA',
          'parent_id': 'el1',
          'title': 'Sub-elemen (A)',
          'semester': 0,
          'children': [
            {'id': 'a1', 'parent_id': 'subA', 'title': 'A.1', 'semester': 1},
            {'id': 'a2', 'parent_id': 'subA', 'title': 'A.2', 'semester': 1},
          ],
        },
        {
          'id': 'subB',
          'parent_id': 'el1',
          'title': 'Sub-elemen (B)',
          'semester': 0,
          'children': [
            {'id': 'b1', 'parent_id': 'subB', 'title': 'B.1', 'semester': 1},
            {'id': 'b2', 'parent_id': 'subB', 'title': 'B.2', 'semester': 2},
          ],
        },
      ],
    };
    final orphanRootBook = {
      'id': 'elOrphan',
      'title': 'Orphan Container Root',
      'semester': 0,
      'order_no': 2,
      'children': [
        {'id': 'o1', 'parent_id': 'elOrphan', 'title': 'O.1', 'semester': 1},
      ],
    };
    final leafRootBook = {
      'id': 'mulok1',
      'title': 'Ekskul Level-1 Leaf',
      'semester': 0,
      'order_no': 3,
      'children': <dynamic>[],
    };

    final group = {
      'id': 'g1',
      'name': 'Intrakurikuler',
      'subjects': [
        {'book_id': 'el1', 'book': el1Book},
        {'book_id': 'subA'}, // orphan container with 0 A.* leaves selected
        {'book_id': 'subB'},
        {'book_id': 'b1'}, // explicitly assigned leaf for semester 1
        {'book_id': 'b2'}, // explicitly assigned leaf for semester 2 (filtered out in sem 1)
        {'book_id': 'elOrphan', 'book': orphanRootBook}, // 0 leaves assigned
        {'book_id': 'mulok1', 'book': leafRootBook}, // leaf Level-1 subject
      ],
    };

    // parentSubjects keeps el1 (has active leaf b1) and mulok1 (leaf Level-1), drops elOrphan.
    final parents = ctrl.parentSubjects(group);
    expect(parents.map((p) => jStr(p['book_id'])).toList(), ['el1', 'mulok1']);

    // subjectView for el1 returns ONLY b1 (never A.1/A.2 from orphan subA, never sem-2 b2).
    final view = ctrl.subjectView(group, 'el1');
    expect(view, isNotNull);
    expect(view!.leaves.map(entityId).toList(), ['b1']);

    // Leaf Level-1 subject remains displayable with empty leaves list (direct score).
    final leafView = ctrl.subjectView(group, 'mulok1');
    expect(leafView, isNotNull);
    expect(leafView!.hasLeaves, isFalse);
  });

  test('extractGroupSubjects aman terhadap null & omitempty', () {
    expect(extractGroupSubjects({'id': 'g1', 'name': 'Kosong'}), isEmpty);
    expect(
      extractGroupSubjects({'id': 'g1', 'name': 'Null', 'subjects': null}),
      isEmpty,
    );
    expect(
      extractGroupSubjects({
        'id': 'g1',
        'subjects': [
          {'id': 's1', 'book_id': 'b1'}
        ],
      }).length,
      1,
    );
  });

  test('formatAssessmentGroupError memetakan 409, 403, 402 dengan jelas', () {
    expect(
      formatAssessmentGroupError(
        ApiException(409, 'group name already exists in this class'),
      ),
      contains('sudah digunakan'),
    );
    expect(
      formatAssessmentGroupError(
        ApiException(403, 'target class belongs to a different school'),
      ),
      contains('sekolah yang berbeda'),
    );
    expect(
      formatAssessmentGroupError(
        ApiException(402, 'Masa aktif langganan berakhir'),
      ),
      'Masa aktif langganan berakhir',
    );
  });

  group('Subscription grace period & effective status', () {
    final expiresAt = DateTime.utc(2026, 11, 15, 16, 59, 59);
    final graceUntil = DateTime.utc(2026, 12, 15, 16, 59, 59);

    test('sebelum expiresAt tetap active (bukan grace, bukan expired)', () {
      final status = computeEffectiveSubscriptionStatus(
        status: 'active',
        expiresAt: expiresAt,
        graceUntil: graceUntil,
        now: DateTime.utc(2026, 11, 10),
      );
      expect(status, 'active');
    });

    test('lewat expiresAt sebelum graceUntil menjadi grace dan tidak expired', () {
      final status = computeEffectiveSubscriptionStatus(
        status: 'active',
        expiresAt: expiresAt,
        graceUntil: graceUntil,
        now: DateTime.utc(2026, 12, 1),
      );
      expect(status, 'grace');
    });

    test('lewat graceUntil menjadi expired', () {
      final status = computeEffectiveSubscriptionStatus(
        status: 'grace',
        expiresAt: expiresAt,
        graceUntil: graceUntil,
        now: DateTime.utc(2026, 12, 16),
      );
      expect(status, 'expired');
    });

    test('status manual expired selalu expired walau belum lewat graceUntil', () {
      final status = computeEffectiveSubscriptionStatus(
        status: 'expired',
        expiresAt: DateTime.utc(2027, 6, 30),
        graceUntil: DateTime.utc(2027, 7, 30),
        now: DateTime.utc(2026, 12, 1),
      );
      expect(status, 'expired');
    });

    test('fallback graceUntil null memakai expiresAt + 30 hari', () {
      final fallback = effectiveSubscriptionGraceUntil(
        expiresAt: expiresAt,
        graceUntil: null,
      );
      expect(fallback, expiresAt.add(const Duration(days: 30)));

      final inGrace = computeEffectiveSubscriptionStatus(
        status: 'active',
        expiresAt: expiresAt,
        graceUntil: null,
        now: expiresAt.add(const Duration(days: 15)),
      );
      expect(inGrace, 'grace');

      final pastGrace = computeEffectiveSubscriptionStatus(
        status: 'active',
        expiresAt: expiresAt,
        graceUntil: null,
        now: expiresAt.add(const Duration(days: 31)),
      );
      expect(pastGrace, 'expired');
    });

    test('AppSession tidak mengunci isReadOnly saat masa tenggang dan parse field baru', () {
      final s = AppSession();
      s.years = [
        {'id': 'y1', 'year': '2026/2027', 'is_active': true},
      ];
      s.selectedYearId = 'y1';

      final now = DateTime.now().toUtc();
      final pastExpires = now.subtract(const Duration(days: 5));
      final futureGrace = now.add(const Duration(days: 25));

      s.schoolProfile = {
        'subscription_status': 'grace',
        'subscription_plan': 'Paket Tahunan',
        'subscription_plan_id': 'plan-uuid-123',
        'subscription_expires_at': pastExpires.toIso8601String(),
        'subscription_grace_until': futureGrace.toIso8601String(),
      };

      expect(s.subscriptionPlanId, 'plan-uuid-123');
      expect(s.effectiveSubscriptionStatus, 'grace');
      expect(s.isSubscriptionGrace, isTrue);
      expect(s.isSubscriptionExpired, isFalse);
      expect(s.isReadOnly, isFalse);
      expect(s.subscriptionGraceLabel, formatIndoShortDate(futureGrace));

      // Fallback ketika subscription_grace_until kosong di payload
      s.schoolProfile = {
        'subscription_status': 'active',
        'subscription_expires_at': pastExpires.toIso8601String(),
        'subscription_grace_until': null,
      };
      expect(s.isSubscriptionGrace, isTrue);
      expect(s.isSubscriptionExpired, isFalse);
      expect(s.isReadOnly, isFalse);
      expect(
        s.subscriptionGraceUntil,
        pastExpires.toLocal().add(const Duration(days: 30)),
      );
    });

    test('SEC-05: graceUntil < expiresAt saat now <= expiresAt tetap active/trial (bukan expired)', () {
      final futureExpires = DateTime.utc(2026, 12, 31, 16, 59, 59);
      final staleGrace = DateTime.utc(2026, 11, 1, 16, 59, 59);
      final now = DateTime.utc(2026, 12, 1);

      expect(
        computeEffectiveSubscriptionStatus(
          status: 'active',
          expiresAt: futureExpires,
          graceUntil: staleGrace,
          now: now,
        ),
        'active',
      );
      expect(
        computeEffectiveSubscriptionStatus(
          status: 'trial',
          expiresAt: futureExpires,
          graceUntil: staleGrace,
          now: now,
        ),
        'trial',
      );
    });

    test('SEC-05: super_admin non-impersonasi tidak dikunci read-only oleh subscription expired', () {
      expect(
        computeAppReadOnly(
          isYearActive: true,
          isSubscriptionExpired: true,
          isSuperAdmin: true,
          isImpersonating: false,
        ),
        isFalse,
      );
      expect(
        computeAppReadOnly(
          isYearActive: false,
          isSubscriptionExpired: true,
          isSuperAdmin: true,
          isImpersonating: false,
        ),
        isTrue,
      );
      expect(
        computeAppReadOnly(
          isYearActive: true,
          isSubscriptionExpired: true,
          isSuperAdmin: true,
          isImpersonating: true,
        ),
        isTrue,
      );
      expect(
        computeAppReadOnly(
          isYearActive: true,
          isSubscriptionExpired: true,
          isSuperAdmin: false,
          isImpersonating: false,
        ),
        isTrue,
      );
    });
  });

  group('AppSession Non-Wali class isolation & deep-link targeting', () {
    final sampleClasses = <JsonMap>[
      {'id': 'cls-b', 'name': 'Kelas B', 'homeroom_teacher_id': 'guru-2'},
      {'id': 'cls-a', 'name': 'Kelas A', 'homeroom_teacher_id': 'guru-1'},
    ];

    test('Non-Wali mendapat daftar kelas kosong (tidak bocor ke kelas lain)', () {
      final nonWali = AppSession.filterClassesForRole(
        sampleClasses,
        isAdminLike: false,
        userId: 'guru-non-wali',
      );
      expect(nonWali, isEmpty);

      final noUser = AppSession.filterClassesForRole(
        sampleClasses,
        isAdminLike: false,
        userId: null,
      );
      expect(noUser, isEmpty);
    });

    test('Wali Kelas hanya mendapat kelas ampuan sendiri', () {
      final wali = AppSession.filterClassesForRole(
        sampleClasses,
        isAdminLike: false,
        userId: 'guru-1',
      );
      expect(wali.map(entityId).toList(), ['cls-a']);
    });

    test('Admin mendapat seluruh kelas terurut nama', () {
      final admin = AppSession.filterClassesForRole(
        sampleClasses,
        isAdminLike: true,
        userId: 'admin-1',
      );
      expect(admin.map(entityId).toList(), ['cls-a', 'cls-b']);
    });

    test('openWorkspace menyimpan dan consumePendingWorkspaceTarget menghabiskan target', () {
      final s = AppSession();
      s.openWorkspace({'id': 'cls-a', 'name': 'Kelas A'},
          initialTab: 2, focusStudentId: 'stu-1');
      expect(s.tab.value, 1);
      expect(s.pendingWorkspaceTab, 2);
      expect(s.pendingFocusStudentId, 'stu-1');

      final consumed = s.consumePendingWorkspaceTarget();
      expect(consumed.tab, 2);
      expect(consumed.studentId, 'stu-1');
      expect(s.pendingWorkspaceTab, isNull);
      expect(s.pendingFocusStudentId, isNull);
    });

    test('workspaceTabIndexFor memetakan nama tab ke indeks yang benar', () {
      expect(workspaceTabIndexFor('grades'), 0);
      expect(workspaceTabIndexFor('evidence'), 1);
      expect(workspaceTabIndexFor('health'), 2);
      expect(workspaceTabIndexFor('notes'), 3);
      expect(workspaceTabIndexFor('narratives'), 4);
    });
  });

  group('DashboardTab role-based rendering & deep-linking', () {
    setUp(() {
      appSession.reset();
    });

    testWidgets('Admin melihat KPI sekolah, distribusi capaian, profil sekolah, pengingat, dan progress kelas',
        (WidgetTester tester) async {
      final adminSummary = <String, dynamic>{
        'role_scope': 'admin',
        'academic_year': '2026/2027',
        'semester': 1,
        'totals': {
          'students': 24,
          'classes': 2,
          'ready_students': 18,
          'finalized_students': 10,
        },
        'admin_kpis': {
          'active_students': 24,
          'active_classes': 2,
          'ready_reports': 18,
          'finalized_reports': 10,
          'incomplete_students': 6,
          'school_profile': {
            'complete': false,
            'filled_count': 3,
            'total_required': 5,
            'has_npsn_or_nsm': true,
            'has_principal_name': true,
            'has_report_date': true,
            'has_headmaster_sign': false,
            'has_school_stamp': false,
          },
        },
        'capaian_distribution': {'bb': 2, 'mb': 4, 'bsh': 10, 'bsb': 4, 'total': 20},
        'class_completeness': [
          {
            'class_id': 'cls-1',
            'class_name': 'Kelas Melati',
            'homeroom_teacher_name': 'Guru Satu',
            'total_students': 12,
            'ready_students': 9,
            'grade_pct': 90,
            'evidence_pct': 70,
            'health_pct': 80,
            'attendance_pct': 100,
            'report_note_pct': 80,
            'narrative_pct': 75,
            'completeness_pct': 85,
          },
        ],
        'reminders': [
          {
            'code': 'missing_stamp',
            'severity': 'warning',
            'title': 'Stempel Sekolah Belum Diunggah',
            'description': 'Unggah stempel untuk keabsahan PDF rapor.',
            'count': 1,
            'action_href': '/school-profile',
            'action_label': 'Lengkapi Profil',
          },
        ],
      };

      await tester.pumpWidget(
        MaterialApp(
          home: Scaffold(
            body: DashboardTab(
              initialSummary: adminSummary,
              isAdminOverride: true,
              classesOverride: const [
                {'id': 'cls-1', 'name': 'Kelas Melati'},
              ],
              termReadyOverride: true,
            ),
          ),
        ),
      );

      await tester.scrollUntilVisible(find.text('Kelas'), 200);
      expect(find.text('Kelas'), findsOneWidget);
      expect(find.text('Rapor Siap'), findsOneWidget);

      await tester.scrollUntilVisible(
          find.text('Distribusi Capaian (BB/MB/BSH/BSB)'), 200);
      expect(find.text('Distribusi Capaian (BB/MB/BSH/BSB)'), findsOneWidget);

      await tester.scrollUntilVisible(find.text('Kelengkapan Profil Sekolah'), 200);
      expect(find.text('Kelengkapan Profil Sekolah'), findsOneWidget);
      expect(find.text('2 Kurang'), findsOneWidget);
      expect(find.text('Stempel Sekolah Belum Diunggah'), findsOneWidget);

      await tester.scrollUntilVisible(find.text('Kelas Melati'), 300);
      expect(find.text('Kelas Melati'), findsOneWidget);
      expect(find.text('Wali: Guru Satu'), findsOneWidget);
      expect(find.text('Nilai 90%'), findsOneWidget);
    });

    testWidgets('Admin melihat klarifikasi tuntas pada kelas dengan nilai parsial & tanpa field grades_ready_students',
        (WidgetTester tester) async {
      final adminSummary = <String, dynamic>{
        'role_scope': 'admin',
        'academic_year': '2026/2027',
        'semester': 1,
        'totals': {'students': 13, 'classes': 1, 'ready_students': 0},
        'admin_kpis': {'active_students': 13, 'active_classes': 1, 'ready_reports': 0},
        'class_completeness': [
          {
            'class_id': 'cls-1',
            'class_name': 'Kelompok A',
            'total_students': 13,
            'ready_students': 0,
            'grades_ready_students': 0,
            'grade_pct': 76,
            'evidence_pct': 0,
            'health_pct': 100,
            'attendance_pct': 100,
            'report_note_pct': 100,
            'narrative_pct': 0,
            'completeness_pct': 50,
          },
        ],
      };

      await tester.pumpWidget(
        MaterialApp(
          home: Scaffold(
            body: DashboardTab(
              initialSummary: adminSummary,
              isAdminOverride: true,
              classesOverride: const [
                {'id': 'cls-1', 'name': 'Kelompok A'},
              ],
              termReadyOverride: true,
            ),
          ),
        ),
      );

      await tester.scrollUntilVisible(find.text('Kelompok A'), 300);
      expect(find.text('Nilai 76% (0/13 tuntas)'), findsOneWidget);
    });

    testWidgets('Wali Kelas melihat progres indikator Belum: Nilai (110/145) dan fallback Belum: Nilai',
        (WidgetTester tester) async {
      final waliSummary = <String, dynamic>{
        'role_scope': 'homeroom_teacher',
        'academic_year': '2026/2027',
        'semester': 1,
        'totals': {'students': 2, 'classes': 1, 'ready_students': 0},
        'teacher_kpis': {
          'students': 2,
          'grades_ready_students': 0,
          'grades_pct': 76,
          'support_ready_students': 2,
          'ready_reports': 0,
        },
        'students_checklist': [
          {
            'student_id': 'stu-1',
            'student_name': 'Siswa Parsial',
            'class_id': 'cls-1',
            'class_name': 'Kelompok A',
            'complete': false,
            'completeness_pct': 60,
            'required_grades': 145,
            'completed_grades': 110,
            'checks': {
              'grades': false,
              'evidence': true,
              'health': true,
              'attendance': true,
              'report_note': true,
              'narratives': false,
            },
            'missing_chips': ['Nilai', 'Narasi'],
            'primary_missing_tab': 'grades',
          },
          {
            'student_id': 'stu-2',
            'student_name': 'Siswa Legacy',
            'class_id': 'cls-1',
            'class_name': 'Kelompok A',
            'complete': false,
            'completeness_pct': 40,
            'checks': {
              'grades': false,
              'evidence': true,
              'health': true,
              'attendance': true,
              'report_note': true,
              'narratives': true,
            },
            'missing_chips': ['Nilai'],
            'primary_missing_tab': 'grades',
          },
        ],
      };

      await tester.pumpWidget(
        MaterialApp(
          home: Scaffold(
            body: DashboardTab(
              initialSummary: waliSummary,
              isAdminOverride: false,
              classesOverride: const [
                {'id': 'cls-1', 'name': 'Kelompok A'},
              ],
              termReadyOverride: true,
            ),
          ),
        ),
      );

      await tester.scrollUntilVisible(find.text('Siswa Parsial'), 200);
      expect(find.text('Belum: Nilai (110/145)'), findsOneWidget);
      expect(find.text('Belum: Narasi'), findsOneWidget);

      await tester.scrollUntilVisible(find.text('Siswa Legacy'), 200);
      expect(find.text('Belum: Nilai'), findsOneWidget);
    });

    testWidgets('Guru Wali Kelas menyembunyikan kartu Kelas & deep-link Lengkapi ke tab target',
        (WidgetTester tester) async {
      final waliSummary = <String, dynamic>{
        'role_scope': 'homeroom_teacher',
        'academic_year': '2026/2027',
        'semester': 1,
        'totals': {
          'students': 2,
          'classes': 1,
          'ready_students': 1,
        },
        'teacher_kpis': {
          'students': 2,
          'grades_ready_students': 2,
          'grades_pct': 100,
          'support_ready_students': 1,
          'ready_reports': 1,
        },
        'class_completeness': [
          {
            'class_id': 'cls-1',
            'class_name': 'Kelas Melati',
            'total_students': 2,
            'ready_students': 1,
            'completeness_pct': 75,
          },
        ],
        'students_checklist': [
          {
            'student_id': 'stu-1',
            'student_name': 'Siswa Satu',
            'class_id': 'cls-1',
            'class_name': 'Kelas Melati',
            'complete': false,
            'completeness_pct': 75,
            'checks': {'grades': true, 'evidence': false, 'health': false, 'attendance': true, 'report_note': true, 'narratives': true},
            'missing_chips': ['Kesehatan'],
            'primary_missing_tab': 'health',
          },
          {
            'student_id': 'stu-2',
            'student_name': 'Siswa Dua',
            'class_id': 'cls-1',
            'class_name': 'Kelas Melati',
            'complete': true,
            'completeness_pct': 100,
            'checks': {'grades': true, 'evidence': true, 'health': true, 'attendance': true, 'report_note': true, 'narratives': true},
            'missing_chips': <String>[],
            'primary_missing_tab': 'grades',
          },
        ],
      };

      const classes = <JsonMap>[
        {'id': 'cls-1', 'name': 'Kelas Melati'},
      ];

      await tester.pumpWidget(
        MaterialApp(
          home: Scaffold(
            body: DashboardTab(
              initialSummary: waliSummary,
              isAdminOverride: false,
              classesOverride: classes,
              termReadyOverride: true,
            ),
          ),
        ),
      );

      await tester.scrollUntilVisible(find.text('Siswa Ampuan'), 200);
      expect(find.text('Siswa Ampuan'), findsOneWidget);
      expect(find.text('Nilai Indikator'), findsOneWidget);
      expect(find.text('Kelas'), findsNothing);

      await tester.scrollUntilVisible(find.text('Siswa Satu'), 200);
      expect(
        find.text(
            'Menampilkan 1 dari 2 siswa yang belum lengkap — 1 siswa sudah lengkap & siap cetak'),
        findsOneWidget,
      );
      expect(find.text('Belum: Kesehatan'), findsOneWidget);
      expect(find.text('Belum ada foto'), findsOneWidget);
      expect(find.text('Siswa Dua'), findsNothing);

      await tester.scrollUntilVisible(find.text('Lengkapi →'), 200);
      await tester.ensureVisible(find.text('Lengkapi →'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Lengkapi →'));
      await tester.pump();

      expect(appSession.tab.value, 1);
      expect(entityId(appSession.openClass), 'cls-1');
      expect(appSession.pendingWorkspaceTab, 2); // health -> tab index 2
      expect(appSession.pendingFocusStudentId, 'stu-1');

      // Toggle ke Semua menampilkan Siswa Dua juga.
      await tester.scrollUntilVisible(find.text('Semua (2)'), -200);
      await tester.ensureVisible(find.text('Semua (2)'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Semua (2)'));
      await tester.pump();
      await tester.scrollUntilVisible(find.text('Siswa Dua'), 200);
      expect(find.text('Siswa Dua'), findsOneWidget);
    });

    testWidgets('Guru Non-Wali melihat kartu informasi penugasan & tombol ke tab Akun',
        (WidgetTester tester) async {
      final nonWaliSummary = <String, dynamic>{
        'role_scope': 'non_homeroom_teacher',
        'academic_year': '2026/2027',
        'semester': 1,
      };

      await tester.pumpWidget(
        MaterialApp(
          home: Scaffold(
            body: DashboardTab(
              initialSummary: nonWaliSummary,
              isAdminOverride: false,
              classesOverride: const [],
              termReadyOverride: true,
            ),
          ),
        ),
      );

      expect(find.text('Belum Ditugaskan sebagai Wali Kelas'), findsOneWidget);
      expect(find.text('Siswa Ampuan'), findsNothing);
      expect(find.text('Progress Kelas'), findsNothing);

      await tester.tap(find.text('Buka Tab Akun'));
      await tester.pump();
      expect(appSession.tab.value, 4);
    });
  });

  group('WorkspaceController.uploadEvidence busyKeys hardening', () {
    setUp(() {
      appSession.reset();
      appSession.years = [
        {'id': 'y1', 'year': '2026/2027', 'is_active': true},
      ];
      appSession.semesters = [
        {'id': 's1', 'academic_year_id': 'y1', 'order_no': 1, 'name': 'Ganjil'},
      ];
      appSession.selectedYearId = 'y1';
      appSession.selectedSemesterId = 's1';
    });

    test('membersihkan busyKeys dan notifyListeners sebelum ensureEvidences(force: true) selesai saat sukses',
        () async {
      final uploadCompleter = Completer<dynamic>();
      final refreshCompleter = Completer<dynamic>();
      var getCalled = false;
      final events = <String>[];
      String? lastMsg;
      var lastMsgError = false;

      final ctrl = WorkspaceController(
        {'id': 'cls-1', 'name': 'Kelas Melati'},
        uploadEvidenceFn: ({required filePath, required fields, fileName}) {
          return uploadCompleter.future;
        },
        getFn: (path, {query}) {
          getCalled = true;
          return refreshCompleter.future;
        },
      );
      ctrl.onMessage = (message, {error = false}) {
        lastMsg = message;
        lastMsgError = error;
      };

      const key = 'ev:stu-1:book-1';
      ctrl.addListener(() {
        events.add('busy=${ctrl.busyKeys.contains(key)},loading=${ctrl.evidencesLoading}');
      });

      final row = StudentRow(
        {'id': 'enr-1', 'student_id': 'stu-1'},
        {'id': 'stu-1', 'nama': 'Siswa Satu'},
      );

      final future = ctrl.uploadEvidence(row, 'book-1', '/tmp/photo.jpg',
          fileName: 'photo.jpg');

      // Saat upload berjalan, busyKeys terkunci.
      expect(ctrl.busyKeys.contains(key), isTrue);
      expect(getCalled, isFalse);

      // Panggilan ganda saat masih busy diabaikan.
      final duplicate = await ctrl.uploadEvidence(
          row, 'book-1', '/tmp/photo2.jpg',
          fileName: 'photo2.jpg');
      expect(duplicate, isFalse);
      expect(ctrl.busyKeys.contains(key), isTrue);

      // Selesaikan upload, biarkan refresh daftar foto masih pending.
      uploadCompleter.complete({'data': {'id': 'ev-1'}});
      await Future<void>.delayed(Duration.zero);

      // busyKeys wajib sudah dibersihkan SEBELUM refresh ensureEvidences selesai.
      expect(ctrl.busyKeys.contains(key), isFalse);
      expect(getCalled, isTrue);
      expect(ctrl.evidencesLoading, isTrue);
      expect(events.any((e) => e == 'busy=false,loading=false'), isTrue);

      refreshCompleter.complete({
        'data': [
          {'id': 'ev-1', 'student_id': 'stu-1', 'book_id': 'book-1'}
        ]
      });
      final ok = await future;
      expect(ok, isTrue);
      expect(ctrl.busyKeys.contains(key), isFalse);
      expect(ctrl.evidences.length, 1);
      expect(lastMsg, 'Foto berhasil diunggah.');
      expect(lastMsgError, isFalse);
    });

    test('membersihkan busyKeys dan menampilkan pesan error saat upload gagal atau timeout',
        () async {
      var refreshCalled = false;
      String? lastMsg;
      var lastMsgError = false;
      var notifyCount = 0;

      final ctrl = WorkspaceController(
        {'id': 'cls-1', 'name': 'Kelas Melati'},
        uploadEvidenceFn: ({required filePath, required fields, fileName}) async {
          throw ApiException(0, 'Koneksi ke server terlalu lama. Coba lagi.');
        },
        getFn: (path, {query}) async {
          refreshCalled = true;
          return {'data': []};
        },
      );
      ctrl.onMessage = (message, {error = false}) {
        lastMsg = message;
        lastMsgError = error;
      };
      ctrl.addListener(() => notifyCount++);

      final row = StudentRow(
        {'id': 'enr-1', 'student_id': 'stu-1'},
        {'id': 'stu-1', 'nama': 'Siswa Satu'},
      );

      final ok = await ctrl.uploadEvidence(row, 'book-1', '/tmp/photo.jpg');
      expect(ok, isFalse);
      expect(ctrl.busyKeys.contains('ev:stu-1:book-1'), isFalse);
      expect(refreshCalled, isFalse);
      expect(notifyCount, greaterThanOrEqualTo(2));
      expect(lastMsg, 'Koneksi ke server terlalu lama. Coba lagi.');
      expect(lastMsgError, isTrue);
    });

    test('readOnly menolak uploadEvidence tanpa mengunci busyKeys', () async {
      appSession.years = [
        {'id': 'y1', 'year': '2025/2026', 'is_active': false},
      ];
      var uploadCalled = false;
      final ctrl = WorkspaceController(
        {'id': 'cls-1', 'name': 'Kelas Melati'},
        uploadEvidenceFn: ({required filePath, required fields, fileName}) async {
          uploadCalled = true;
          return {};
        },
      );
      final row = StudentRow(
        {'id': 'enr-1', 'student_id': 'stu-1'},
        {'id': 'stu-1', 'nama': 'Siswa Satu'},
      );

      final ok = await ctrl.uploadEvidence(row, 'book-1', '/tmp/photo.jpg');
      expect(ok, isFalse);
      expect(uploadCalled, isFalse);
      expect(ctrl.busyKeys, isEmpty);
    });
  });

  group('SchoolProfile & schoolsConfig report_watermark_enabled boolean serialization', () {
    test('buildSchoolProfileFieldPayload mempertahankan bool untuk FieldType.toggle', () {
      final initialTrue = defaultInitialValues(
        SchoolProfileScreen.baseFields,
        {'school_name': 'TK Melati', 'report_watermark_enabled': true},
      );
      expect(initialTrue['report_watermark_enabled'], isA<bool>());
      expect(initialTrue['report_watermark_enabled'], isTrue);

      final initialMissing = defaultInitialValues(
        SchoolProfileScreen.baseFields,
        {'school_name': 'TK Melati'},
      );
      expect(initialMissing['report_watermark_enabled'], isA<bool>());
      expect(initialMissing['report_watermark_enabled'], isFalse);

      final payloadTrue = buildSchoolProfileFieldPayload(
        SchoolProfileScreen.baseFields,
        {
          'school_name': '  TK Melati  ',
          'npsn': ' 20358520 ',
          'report_watermark_enabled': true,
        },
      );
      expect(payloadTrue['school_name'], 'TK Melati');
      expect(payloadTrue['npsn'], '20358520');
      expect(payloadTrue['report_watermark_enabled'], isA<bool>());
      expect(payloadTrue['report_watermark_enabled'], isTrue);

      final payloadFalse = buildSchoolProfileFieldPayload(
        SchoolProfileScreen.baseFields,
        {
          'school_name': 'TK Melati',
          'report_watermark_enabled': false,
        },
      );
      expect(payloadFalse['report_watermark_enabled'], isA<bool>());
      expect(payloadFalse['report_watermark_enabled'], isFalse);
    });

    test('schoolsConfig menyertakan toggle report_watermark_enabled dan defaultPayload mengirim bool', () {
      final cfg = schoolsConfig();
      final wmField = cfg.fields.firstWhere((f) => f.key == 'report_watermark_enabled');
      expect(wmField.type, FieldType.toggle);
      expect(wmField.label, contains('Sampul, Biodata & Isi Rapor'));
      expect(wmField.hint, contains('sampul, biodata'));

      final profileWmField = SchoolProfileScreen.baseFields
          .firstWhere((f) => f.key == 'report_watermark_enabled');
      expect(profileWmField.label, contains('Sampul, Biodata & Isi Rapor'));
      expect(profileWmField.hint, contains('sampul, biodata'));

      final createInit = defaultInitialValues(cfg.fields, null);
      expect(createInit['report_watermark_enabled'], isFalse);

      final payload = defaultPayload(
        cfg.fields,
        {'name': 'TK Baru', 'code': 'TKB', 'report_watermark_enabled': true},
        false,
      );
      expect(payload['report_watermark_enabled'], isA<bool>());
      expect(payload['report_watermark_enabled'], isTrue);
    });
  });

  testWidgets('ProfileTeachersTab menampilkan menu Kebijakan Privasi di Bantuan & FAQ',
      (WidgetTester tester) async {
    appSession.reset();
    await tester.pumpWidget(
      const MaterialApp(
        home: Scaffold(
          body: ProfileTeachersTab(),
        ),
      ),
    );

    await tester.scrollUntilVisible(find.text('Bantuan & FAQ'), 200);
    expect(find.text('Bantuan & FAQ'), findsOneWidget);

    await tester.scrollUntilVisible(find.text('Kebijakan Privasi'), 200);
    expect(find.text('Kebijakan Privasi'), findsOneWidget);
  });

  group('EvidenceImageCache & EvidenceView thumbnail reactivity', () {
    WorkspaceController buildEvidenceCtrl() {
      appSession.years = [
        {'id': 'y1', 'year': '2026/2027', 'is_active': true},
      ];
      appSession.semesters = [
        {'id': 's1', 'academic_year_id': 'y1', 'order_no': 1, 'name': 'Ganjil'},
      ];
      appSession.selectedYearId = 'y1';
      appSession.selectedSemesterId = 's1';

      final ctrl = WorkspaceController({'id': 'cls-1', 'name': 'Kelas Melati'});
      ctrl.loading = false;
      ctrl.groups = [
        {
          'id': 'g1',
          'name': 'Intrakurikuler',
          'subjects': [
            {
              'book_id': 'el1',
              'book': {'id': 'el1', 'title': 'Nilai Agama', 'order_no': 1},
            },
          ],
        },
      ];
      ctrl.rows = [
        StudentRow(
          {'id': 'enr-1', 'student_id': 'stu-1'},
          {'id': 'stu-1', 'nama': 'Siswa Satu'},
        ),
      ];
      ctrl.evidencesLoaded = true;
      return ctrl;
    }

    setUp(() {
      appSession.reset();
      clearEvidenceImageCache();
    });

    test('load(force: true) bypasses stale in-flight future and ignores stale completion',
        () async {
      final staleCompleter = Completer<Uint8List>();
      final freshCompleter = Completer<Uint8List>();
      var calls = 0;
      final cache = EvidenceImageCache(downloader: (apiPath) {
        calls++;
        return calls == 1 ? staleCompleter.future : freshCompleter.future;
      });

      final firstFuture = cache.load('/student-evidences/ev-1/file');
      final forcedFuture =
          cache.load('/student-evidences/ev-1/file', force: true);
      expect(calls, 2);

      final freshBytes = Uint8List.fromList([1, 2, 3, 4]);
      final staleBytes = Uint8List.fromList([9, 9, 9, 9]);

      freshCompleter.complete(freshBytes);
      expect(await forcedFuture, freshBytes);
      expect(cache.get('/student-evidences/ev-1/file'), freshBytes);

      // Stale request finishes later (with different bytes) -> must NOT overwrite fresh cache.
      staleCompleter.complete(staleBytes);
      expect(await firstFuture, staleBytes);
      expect(cache.get('/student-evidences/ev-1/file'), freshBytes);
    });

    test('clear() and apiClient.clearTenantCaches() evict cached bytes and ignore stale in-flight',
        () async {
      final pending = Completer<Uint8List>();
      final cache = evidenceImageCacheForTest;
      cache.setDownloaderForTest((_) => pending.future);
      addTearDown(() {
        cache.setDownloaderForTest(null);
        clearEvidenceImageCache();
      });

      cache.put('/student-evidences/old/file', _kTestPngBytes);
      expect(cache.hasEntry('/student-evidences/old/file'), isTrue);

      final inflight = cache.load('/student-evidences/inflight/file');
      apiClient.clearTenantCaches();

      expect(cache.entryCount, 0);
      expect(cache.inflightCount, 0);

      pending.complete(_kTestPngBytes);
      await inflight;
      expect(cache.hasEntry('/student-evidences/inflight/file'), isFalse);
    });

    testWidgets('initial load transitions from spinner to Image.memory without Refresh',
        (WidgetTester tester) async {
      final ctrl = buildEvidenceCtrl();
      ctrl.evidences = [
        {
          'id': 'ev-1',
          'student_id': 'stu-1',
          'book_id': 'el1',
          'display_order': 1,
          'file_url': '/api/v1/student-evidences/ev-1/file',
          'caption': '',
        },
      ];
      final completer = Completer<Uint8List>();
      final cache = EvidenceImageCache(downloader: (_) => completer.future);

      await tester.pumpWidget(
        MaterialApp(
          home: Scaffold(
            body: EvidenceView(ctrl: ctrl, imageCache: cache),
          ),
        ),
      );

      expect(find.byType(CircularProgressIndicator), findsOneWidget);
      expect(find.byType(Image), findsNothing);

      completer.complete(_kTestPngBytes);
      await tester.pump();
      await tester.pump();

      expect(find.byType(CircularProgressIndicator), findsNothing);
      expect(find.byType(Image), findsOneWidget);
    });

    testWidgets('post-upload item added to controller renders Image.memory automatically',
        (WidgetTester tester) async {
      final ctrl = buildEvidenceCtrl();
      final completer = Completer<Uint8List>();
      final cache = EvidenceImageCache(downloader: (_) => completer.future);

      await tester.pumpWidget(
        MaterialApp(
          home: Scaffold(
            body: EvidenceView(ctrl: ctrl, imageCache: cache),
          ),
        ),
      );
      expect(find.byType(Image), findsNothing);

      // Simulate ensureEvidences(force: true) completing after upload.
      ctrl.evidences = [
        {
          'id': 'ev-new',
          'student_id': 'stu-1',
          'book_id': 'el1',
          'display_order': 1,
          'file_url': '/api/v1/student-evidences/ev-new/file',
          'caption': '',
        },
      ];
      await tester.pumpWidget(
        MaterialApp(
          home: Scaffold(
            body: EvidenceView(ctrl: ctrl, imageCache: cache),
          ),
        ),
      );
      expect(find.byType(CircularProgressIndicator), findsOneWidget);

      completer.complete(_kTestPngBytes);
      await tester.pump();
      await tester.pump();

      expect(find.byType(CircularProgressIndicator), findsNothing);
      expect(find.byType(Image), findsOneWidget);
    });

    testWidgets('mid-flight unmount and remount shares in-flight load and renders image',
        (WidgetTester tester) async {
      final ctrl = buildEvidenceCtrl();
      ctrl.evidences = [
        {
          'id': 'ev-mid',
          'student_id': 'stu-1',
          'book_id': 'el1',
          'display_order': 1,
          'file_url': '/api/v1/student-evidences/ev-mid/file',
          'caption': '',
        },
      ];
      var downloads = 0;
      final completer = Completer<Uint8List>();
      final cache = EvidenceImageCache(downloader: (_) {
        downloads++;
        return completer.future;
      });

      await tester.pumpWidget(
        MaterialApp(
          home: Scaffold(
            body: EvidenceView(ctrl: ctrl, imageCache: cache),
          ),
        ),
      );
      expect(downloads, 1);
      expect(find.byType(CircularProgressIndicator), findsOneWidget);

      // Unmount while request is still in flight.
      await tester.pumpWidget(const MaterialApp(home: Scaffold(body: SizedBox())));
      // Remount before completion.
      await tester.pumpWidget(
        MaterialApp(
          home: Scaffold(
            body: EvidenceView(ctrl: ctrl, imageCache: cache),
          ),
        ),
      );
      expect(downloads, 1);
      expect(find.byType(CircularProgressIndicator), findsOneWidget);

      completer.complete(_kTestPngBytes);
      await tester.pump();
      await tester.pump();

      expect(find.byType(CircularProgressIndicator), findsNothing);
      expect(find.byType(Image), findsOneWidget);
    });

    testWidgets('error and retry transitions deterministically to Image.memory',
        (WidgetTester tester) async {
      final ctrl = buildEvidenceCtrl();
      ctrl.evidences = [
        {
          'id': 'ev-err',
          'student_id': 'stu-1',
          'book_id': 'el1',
          'display_order': 1,
          'file_url': '/api/v1/student-evidences/ev-err/file',
          'caption': '',
        },
      ];
      var attempt = 0;
      final firstCompleter = Completer<Uint8List>();
      final retryCompleter = Completer<Uint8List>();
      final cache = EvidenceImageCache(downloader: (_) {
        attempt++;
        return attempt == 1 ? firstCompleter.future : retryCompleter.future;
      });

      await tester.pumpWidget(
        MaterialApp(
          home: Scaffold(
            body: EvidenceView(ctrl: ctrl, imageCache: cache),
          ),
        ),
      );

      firstCompleter.completeError(ApiException(500, 'Server error'));
      await tester.pump();
      await tester.pump();

      expect(find.text('Muat ulang'), findsOneWidget);
      expect(find.byType(Image), findsNothing);

      await tester.tap(find.text('Muat ulang'));
      await tester.pump();
      expect(attempt, 2);
      expect(find.byType(CircularProgressIndicator), findsOneWidget);

      retryCompleter.complete(_kTestPngBytes);
      await tester.pump();
      await tester.pump();

      expect(find.byType(CircularProgressIndicator), findsNothing);
      expect(find.byType(Image), findsOneWidget);
    });
  });

  group('AppVersion dynamic display on LoginScreen & ProfileTeachersTab', () {
    tearDown(() {
      AppVersion.resetForTest();
    });

    test('AppVersionInfo.formatted dan resolveFallback memformat versi secara konsisten',
        () {
      expect(
        const AppVersionInfo(version: '1.0.26', buildNumber: '26').formatted,
        'v1.0.26 (Build 26)',
      );
      expect(
        const AppVersionInfo(version: 'v1.0.26', buildNumber: '').formatted,
        'v1.0.26',
      );
      expect(
        AppVersion.resolveFallback(envVersion: '1.2.3', envBuildNumber: '45')
            .formatted,
        'v1.2.3 (Build 45)',
      );
      expect(
        AppVersion.resolveFallback(envVersion: '', envBuildNumber: '')
            .formatted,
        'v1.0.0 (Build 1)',
      );
    });

    test('AppVersion.load fallback aman ketika platform loader gagal', () async {
      AppVersion.resetForTest(
        loader: () async => throw StateError('MissingPluginException'),
      );

      final info = await AppVersion.load();
      expect(info.formatted, 'v1.0.0 (Build 1)');
    });

    testWidgets('LoginScreen menampilkan versi & build dinamis di footer',
        (WidgetTester tester) async {
      AppVersion.resetForTest(
        loader: () async =>
            const AppVersionInfo(version: '1.0.26', buildNumber: '26'),
      );

      await tester.pumpWidget(
        const MaterialApp(
          home: LoginScreen(),
        ),
      );
      await tester.pump();

      expect(find.text('v1.0.26 (Build 26)'), findsOneWidget);
      expect(find.text('v1.0.0'), findsNothing);
    });

    testWidgets('ProfileTeachersTab menampilkan versi & build dinamis di footer Akun',
        (WidgetTester tester) async {
      appSession.reset();
      AppVersion.resetForTest(
        loader: () async =>
            const AppVersionInfo(version: '1.0.26', buildNumber: '26'),
      );

      await tester.pumpWidget(
        const MaterialApp(
          home: Scaffold(
            body: ProfileTeachersTab(),
          ),
        ),
      );
      await tester.pump();

      await tester.scrollUntilVisible(
          find.text('Versi Aplikasi · v1.0.26 (Build 26)'), 300);
      expect(find.text('Versi Aplikasi · v1.0.26 (Build 26)'), findsOneWidget);
    });

    testWidgets('LoginScreen & ProfileTeachersTab fallback aman tanpa exception saat channel absen',
        (WidgetTester tester) async {
      appSession.reset();
      AppVersion.resetForTest(
        loader: () async => throw Exception('No platform channel'),
      );

      await tester.pumpWidget(
        const MaterialApp(
          home: LoginScreen(),
        ),
      );
      await tester.pump();
      expect(find.text('v1.0.0 (Build 1)'), findsOneWidget);
      expect(find.textContaining('Exception'), findsNothing);

      await tester.pumpWidget(
        const MaterialApp(
          home: Scaffold(
            body: ProfileTeachersTab(),
          ),
        ),
      );
      await tester.pump();
      await tester.scrollUntilVisible(
          find.text('Versi Aplikasi · v1.0.0 (Build 1)'), 300);
      expect(find.text('Versi Aplikasi · v1.0.0 (Build 1)'), findsOneWidget);
      expect(find.textContaining('Exception'), findsNothing);
    });
  });

  group('ApiClient refresh tokens, secure storage migration & LoginScreen remember_me', () {
    setUp(() {
      SharedPreferences.setMockInitialValues(<String, Object>{});
    });

    test('init() migrates legacy SharedPreferences refresh_token and performs silent refresh when access_token empty',
        () async {
      SharedPreferences.setMockInitialValues(<String, Object>{
        'eraport_refresh_token': 'legacy-rt-1',
      });
      final secureStorage = _FakeTokenStorage();
      final requests = <String>[];

      final client = ApiClient(
        tokenStorage: secureStorage,
        httpClient: MockClient((req) async {
          requests.add('${req.method} ${req.url.path}');
          if (req.url.path.endsWith('/refresh')) {
            final body = jsonDecode(req.body) as Map<String, dynamic>;
            expect(body['refresh_token'], 'legacy-rt-1');
            return http.Response(
              jsonEncode({
                'access_token': 'new-at-1',
                'refresh_token': 'new-rt-2',
              }),
              200,
            );
          }
          if (req.url.path.endsWith('/me')) {
            expect(req.headers['Authorization'], 'Bearer new-at-1');
            return http.Response(
              jsonEncode({
                'data': {
                  'id': 'u1',
                  'username': 'guru.satu',
                  'nama_lengkap': 'Guru Satu',
                  'role': 'guru',
                  'school_id': 'sch-1',
                },
              }),
              200,
            );
          }
          return http.Response('not found', 404);
        }),
      );

      await client.init();

      expect(client.status, AuthStatus.loggedIn);
      expect(client.accessToken, 'new-at-1');
      expect(client.refreshTokenForTest, 'new-rt-2');
      expect(client.user?.username, 'guru.satu');
      expect(requests, ['POST /api/v1/refresh', 'GET /api/v1/me']);

      // Secure storage updated & legacy SharedPreferences key cleared.
      expect(await secureStorage.read('eraport_access_token'), 'new-at-1');
      expect(await secureStorage.read('eraport_refresh_token'), 'new-rt-2');
      final prefs = await SharedPreferences.getInstance();
      expect(prefs.getString('eraport_refresh_token'), isNull);
    });

    test('login() defaults to remember_me: true and client_type: mobile', () async {
      final secureStorage = _FakeTokenStorage();
      Map<String, dynamic>? capturedLoginBody;

      final client = ApiClient(
        tokenStorage: secureStorage,
        httpClient: MockClient((req) async {
          if (req.url.path.endsWith('/login')) {
            capturedLoginBody = jsonDecode(req.body) as Map<String, dynamic>;
            return http.Response(
              jsonEncode({
                'access_token': 'at-login',
                'refresh_token': 'rt-login',
                'remember_me': true,
                'client_type': 'mobile',
              }),
              200,
            );
          }
          if (req.url.path.endsWith('/me')) {
            return http.Response(
              jsonEncode({
                'data': {
                  'id': 'u1',
                  'username': 'guru.satu',
                  'nama_lengkap': 'Guru Satu',
                  'role': 'guru',
                  'school_id': 'sch-1',
                },
              }),
              200,
            );
          }
          return http.Response('not found', 404);
        }),
      );

      await client.init();
      await client.login(' guru.satu ', 'rahasia');

      expect(capturedLoginBody, {
        'username': 'guru.satu',
        'password': 'rahasia',
        'remember_me': true,
        'client_type': 'mobile',
      });
      expect(client.status, AuthStatus.loggedIn);
      expect(await secureStorage.read('eraport_refresh_token'), 'rt-login');
    });

    test('logout() posts refresh_token to /logout before clearing session', () async {
      final secureStorage = _FakeTokenStorage({
        'eraport_access_token': 'at-active',
        'eraport_refresh_token': 'rt-active',
      });
      Map<String, dynamic>? capturedLogoutBody;
      String? capturedAuthHeader;

      final client = ApiClient(
        tokenStorage: secureStorage,
        httpClient: MockClient((req) async {
          if (req.url.path.endsWith('/me')) {
            return http.Response(
              jsonEncode({
                'data': {
                  'id': 'u1',
                  'username': 'guru.satu',
                  'nama_lengkap': 'Guru Satu',
                  'role': 'guru',
                  'school_id': 'sch-1',
                },
              }),
              200,
            );
          }
          if (req.url.path.endsWith('/logout')) {
            capturedAuthHeader = req.headers['Authorization'];
            capturedLogoutBody = jsonDecode(req.body) as Map<String, dynamic>;
            return http.Response(jsonEncode({'ok': true}), 200);
          }
          return http.Response('not found', 404);
        }),
      );

      await client.init();
      expect(client.status, AuthStatus.loggedIn);

      await client.logout();

      expect(capturedAuthHeader, 'Bearer at-active');
      expect(capturedLogoutBody, {'refresh_token': 'rt-active'});
      expect(client.status, AuthStatus.loggedOut);
      expect(client.accessToken, isNull);
      expect(client.refreshTokenForTest, isNull);
      expect(await secureStorage.read('eraport_access_token'), isNull);
      expect(await secureStorage.read('eraport_refresh_token'), isNull);
    });

    test('transient network error on _tryRefresh preserves refresh_token, whereas 401 clears session',
        () async {
      final secureStorage = _FakeTokenStorage({
        'eraport_access_token': 'at-expired',
        'eraport_refresh_token': 'rt-keep-me',
      });
      var failWithNetwork = true;

      final client = ApiClient(
        tokenStorage: secureStorage,
        httpClient: MockClient((req) async {
          if (req.url.path.endsWith('/me')) {
            return http.Response(
              jsonEncode({
                'data': {
                  'id': 'u1',
                  'username': 'guru.satu',
                  'nama_lengkap': 'Guru Satu',
                  'role': 'guru',
                  'school_id': 'sch-1',
                },
              }),
              200,
            );
          }
          if (req.url.path.endsWith('/students')) {
            return http.Response(jsonEncode({'error': 'unauthorized'}), 401);
          }
          if (req.url.path.endsWith('/refresh')) {
            if (failWithNetwork) {
              throw const SocketException('Offline');
            }
            return http.Response(jsonEncode({'error': 'invalid_refresh'}), 401);
          }
          return http.Response('not found', 404);
        }),
      );

      await client.init();
      expect(client.status, AuthStatus.loggedIn);

      // 1. Transient error during refresh -> throws non-401 ApiException, refresh_token preserved!
      await expectLater(
        client.get('/students'),
        throwsA(isA<ApiException>().having((e) => e.statusCode, 'statusCode', 0)),
      );
      expect(client.refreshTokenForTest, 'rt-keep-me');
      expect(await secureStorage.read('eraport_refresh_token'), 'rt-keep-me');
      expect(client.status, AuthStatus.loggedIn);

      // 2. Definitive 401 from /refresh -> clears session & sets loggedOut!
      failWithNetwork = false;
      await expectLater(
        client.get('/students'),
        throwsA(isA<ApiException>().having((e) => e.isUnauthorized, 'isUnauthorized', isTrue)),
      );
      expect(client.status, AuthStatus.loggedOut);
      expect(client.accessToken, isNull);
      expect(client.refreshTokenForTest, isNull);
      expect(await secureStorage.read('eraport_refresh_token'), isNull);
    });

    test('impersonation 401 expiry stops impersonation, refreshes expired admin token, and loads /me without deadlock',
        () async {
      final secureStorage = _FakeTokenStorage({
        'eraport_access_token': 'imp-at-expired',
        'eraport_impersonator_access_token': 'admin-at-expired',
        'eraport_impersonator_refresh_token': 'admin-rt-valid',
        'eraport_impersonated_name': 'Guru Didampingi',
      });
      var initMeDone = false;
      var refreshCalls = 0;

      final client = ApiClient(
        tokenStorage: secureStorage,
        httpClient: MockClient((req) async {
          if (req.url.path.endsWith('/me')) {
            if (!initMeDone) {
              initMeDone = true;
              return http.Response(
                jsonEncode({
                  'data': {
                    'id': 'u-guru',
                    'username': 'guru.satu',
                    'nama_lengkap': 'Guru Satu',
                    'role': 'guru',
                    'school_id': 'sch-1',
                  },
                }),
                200,
              );
            }
            if (req.headers['Authorization'] == 'Bearer admin-at-expired') {
              return http.Response(jsonEncode({'error': 'expired'}), 401);
            }
            if (req.headers['Authorization'] == 'Bearer admin-at-fresh') {
              return http.Response(
                jsonEncode({
                  'data': {
                    'id': 'u-admin',
                    'username': 'admin.sekolah',
                    'nama_lengkap': 'Admin Sekolah',
                    'role': 'admin',
                    'school_id': 'sch-1',
                  },
                }),
                200,
              );
            }
            return http.Response(jsonEncode({'error': 'unauthorized'}), 401);
          }
          if (req.url.path.endsWith('/students')) {
            return http.Response(jsonEncode({'error': 'imp_expired'}), 401);
          }
          if (req.url.path.endsWith('/refresh')) {
            refreshCalls++;
            final body = jsonDecode(req.body) as Map<String, dynamic>;
            expect(body['refresh_token'], 'admin-rt-valid');
            return http.Response(
              jsonEncode({
                'access_token': 'admin-at-fresh',
                'refresh_token': 'admin-rt-fresh',
              }),
              200,
            );
          }
          return http.Response('not found', 404);
        }),
      );

      await client.init();
      expect(client.isImpersonating, isTrue);

      await expectLater(
        client.get('/students').timeout(const Duration(seconds: 2)),
        throwsA(
          isA<ApiException>()
              .having((e) => e.isUnauthorized, 'isUnauthorized', isTrue)
              .having((e) => e.message, 'message', contains('Sesi pendampingan berakhir')),
        ),
      );

      expect(refreshCalls, 1);
      expect(client.isImpersonating, isFalse);
      expect(client.status, AuthStatus.loggedIn);
      expect(client.accessToken, 'admin-at-fresh');
      expect(client.refreshTokenForTest, 'admin-rt-fresh');
      expect(client.user?.username, 'admin.sekolah');
      expect(await secureStorage.read('eraport_impersonator_access_token'), isNull);
      expect(await secureStorage.read('eraport_impersonator_refresh_token'), isNull);
    });

    test('impersonation 401 expiry when admin has no valid refresh token logs out cleanly without deadlock',
        () async {
      final secureStorage = _FakeTokenStorage({
        'eraport_access_token': 'imp-at-expired',
        'eraport_impersonator_access_token': 'admin-at-expired',
        // no admin refresh token
      });
      var initMeDone = false;

      final client = ApiClient(
        tokenStorage: secureStorage,
        httpClient: MockClient((req) async {
          if (req.url.path.endsWith('/me')) {
            if (!initMeDone) {
              initMeDone = true;
              return http.Response(
                jsonEncode({
                  'data': {
                    'id': 'u-guru',
                    'username': 'guru.satu',
                    'nama_lengkap': 'Guru Satu',
                    'role': 'guru',
                    'school_id': 'sch-1',
                  },
                }),
                200,
              );
            }
            return http.Response(jsonEncode({'error': 'admin_expired'}), 401);
          }
          if (req.url.path.endsWith('/students')) {
            return http.Response(jsonEncode({'error': 'imp_expired'}), 401);
          }
          return http.Response('not found', 404);
        }),
      );

      await client.init();
      expect(client.isImpersonating, isTrue);

      await expectLater(
        client.get('/students').timeout(const Duration(seconds: 2)),
        throwsA(isA<ApiException>().having((e) => e.isUnauthorized, 'isUnauthorized', isTrue)),
      );

      expect(client.status, AuthStatus.loggedOut);
      expect(client.isImpersonating, isFalse);
      expect(client.accessToken, isNull);
      expect(client.refreshTokenForTest, isNull);
      expect(await secureStorage.read('eraport_access_token'), isNull);
      expect(await secureStorage.read('eraport_impersonator_access_token'), isNull);
    });

    test('PUT /me returning 401 current password is incorrect throws ApiException without wiping session',
        () async {
      final secureStorage = _FakeTokenStorage({
        'eraport_access_token': 'at-valid',
        'eraport_refresh_token': 'rt-valid',
      });
      var refreshCalls = 0;

      final client = ApiClient(
        tokenStorage: secureStorage,
        httpClient: MockClient((req) async {
          if (req.method == 'GET' && req.url.path.endsWith('/me')) {
            return http.Response(
              jsonEncode({
                'data': {
                  'id': 'u1',
                  'username': 'guru.satu',
                  'nama_lengkap': 'Guru Satu',
                  'role': 'guru',
                  'school_id': 'sch-1',
                },
              }),
              200,
            );
          }
          if (req.method == 'PUT' && req.url.path.endsWith('/me')) {
            return http.Response(
              jsonEncode({'error': 'current password is incorrect'}),
              401,
            );
          }
          if (req.url.path.endsWith('/refresh')) {
            refreshCalls++;
            return http.Response(jsonEncode({'error': 'unexpected'}), 500);
          }
          return http.Response('not found', 404);
        }),
      );

      await client.init();
      expect(client.status, AuthStatus.loggedIn);

      await expectLater(
        client.put('/me', body: {'current_password': 'wrong', 'password': 'new'}),
        throwsA(
          isA<ApiException>()
              .having((e) => e.statusCode, 'statusCode', 401)
              .having((e) => e.message, 'message', 'current password is incorrect'),
        ),
      );

      expect(refreshCalls, 0);
      expect(client.status, AuthStatus.loggedIn);
      expect(client.accessToken, 'at-valid');
      expect(client.refreshTokenForTest, 'rt-valid');
      expect(await secureStorage.read('eraport_access_token'), 'at-valid');
      expect(await secureStorage.read('eraport_refresh_token'), 'rt-valid');
    });

    test('logout() while impersonating revokes _impersonatorRefreshToken best-effort',
        () async {
      final secureStorage = _FakeTokenStorage({
        'eraport_access_token': 'imp-at',
        'eraport_impersonator_access_token': 'admin-at',
        'eraport_impersonator_refresh_token': 'admin-rt',
      });
      Map<String, dynamic>? capturedLogoutBody;

      final client = ApiClient(
        tokenStorage: secureStorage,
        httpClient: MockClient((req) async {
          if (req.url.path.endsWith('/me')) {
            return http.Response(
              jsonEncode({
                'data': {
                  'id': 'u-guru',
                  'username': 'guru.satu',
                  'nama_lengkap': 'Guru Satu',
                  'role': 'guru',
                  'school_id': 'sch-1',
                },
              }),
              200,
            );
          }
          if (req.url.path.endsWith('/logout')) {
            capturedLogoutBody = jsonDecode(req.body) as Map<String, dynamic>;
            return http.Response(jsonEncode({'ok': true}), 200);
          }
          return http.Response('not found', 404);
        }),
      );

      await client.init();
      await client.logout();

      expect(capturedLogoutBody, {'refresh_token': 'admin-rt'});
      expect(client.status, AuthStatus.loggedOut);
      expect(await secureStorage.read('eraport_impersonator_refresh_token'), isNull);
    });

    testWidgets('LoginScreen does not show Remember Me checkbox',
        (WidgetTester tester) async {
      AppVersion.resetForTest(
        loader: () async =>
            const AppVersionInfo(version: '1.0.26', buildNumber: '26'),
      );
      addTearDown(AppVersion.resetForTest);

      await tester.pumpWidget(
        const MaterialApp(
          home: LoginScreen(),
        ),
      );
      await tester.pump();

      expect(find.byType(Checkbox), findsNothing);
      expect(find.textContaining('Ingat saya'), findsNothing);
    });
  });

  group('ApiClient _errorMessage priority & fallbacks (409/423/402)', () {
    test('409 dan 423 memprioritaskan data[message] daripada data[error]', () async {
      final secureStorage = _FakeTokenStorage({
        'eraport_access_token': 'at-valid',
        'eraport_refresh_token': 'rt-valid',
      });

      final client = ApiClient(
        tokenStorage: secureStorage,
        httpClient: MockClient((req) async {
          if (req.url.path.endsWith('/me')) {
            return http.Response(
              jsonEncode({
                'data': {
                  'id': 'u1',
                  'username': 'admin.tk',
                  'nama_lengkap': 'Admin TK',
                  'role': 'admin',
                  'school_id': 'sch-1',
                },
              }),
              200,
            );
          }
          if (req.url.path.endsWith('/subjects/s-conflict')) {
            return http.Response(
              jsonEncode({
                'error': 'subject_in_use',
                'message': 'Elemen kurikulum tidak dapat dihapus karena masih digunakan pada nilai siswa.',
              }),
              409,
            );
          }
          if (req.url.path.endsWith('/subjects/s-locked')) {
            return http.Response(
              jsonEncode({
                'error': 'report_locked',
                'message': 'Rapor semester ini sudah dikunci sehingga elemen tidak dapat dihapus.',
              }),
              423,
            );
          }
          if (req.url.path.endsWith('/subjects/s-fallback-err')) {
            return http.Response(
              jsonEncode({
                'error': 'group name already exists in this class',
              }),
              409,
            );
          }
          if (req.url.path.endsWith('/subjects/s-locked-empty')) {
            return http.Response(jsonEncode({}), 423);
          }
          if (req.url.path.endsWith('/subjects/s-expired')) {
            return http.Response(
              jsonEncode({
                'error': 'subscription_expired',
                'message': 'Masa aktif langganan sekolah telah berakhir.',
              }),
              402,
            );
          }
          return http.Response('not found', 404);
        }),
      );

      await client.init();

      await expectLater(
        client.delete('/subjects/s-conflict'),
        throwsA(
          isA<ApiException>()
              .having((e) => e.statusCode, 'statusCode', 409)
              .having(
                (e) => e.message,
                'message',
                'Elemen kurikulum tidak dapat dihapus karena masih digunakan pada nilai siswa.',
              ),
        ),
      );

      await expectLater(
        client.delete('/subjects/s-locked'),
        throwsA(
          isA<ApiException>()
              .having((e) => e.isLocked, 'isLocked', isTrue)
              .having(
                (e) => e.message,
                'message',
                'Rapor semester ini sudah dikunci sehingga elemen tidak dapat dihapus.',
              ),
        ),
      );

      await expectLater(
        client.delete('/subjects/s-fallback-err'),
        throwsA(
          isA<ApiException>()
              .having((e) => e.statusCode, 'statusCode', 409)
              .having(
                (e) => e.message,
                'message',
                'group name already exists in this class',
              ),
        ),
      );

      await expectLater(
        client.delete('/subjects/s-locked-empty'),
        throwsA(
          isA<ApiException>()
              .having((e) => e.isLocked, 'isLocked', isTrue)
              .having(
                (e) => e.message,
                'message',
                'Rapor sudah difinalisasi (terkunci). Data tidak dapat diubah.',
              ),
        ),
      );

      await expectLater(
        client.delete('/subjects/s-expired'),
        throwsA(
          isA<ApiException>()
              .having((e) => e.isSubscriptionExpired, 'isSubscriptionExpired', isTrue)
              .having(
                (e) => e.message,
                'message',
                'Masa aktif langganan sekolah telah berakhir.',
              ),
        ),
      );
    });
  });

  group('SubjectsScreen sibling reordering (PUT /subjects/reorder)', () {
    setUp(() {
      SharedPreferences.setMockInitialValues(<String, Object>{});
    });

    testWidgets('Naik/Turun menukar ID sibling (root & child) dan memanggil PUT /subjects/reorder',
        (WidgetTester tester) async {
      final secureStorage = _FakeTokenStorage({
        'eraport_access_token': 'at-admin',
        'eraport_refresh_token': 'rt-admin',
      });
      final reorderCalls = <Map<String, dynamic>>[];
      var getSubjectsCount = 0;

      final initialRoots = [
        {
          'id': 'el-1',
          'title': 'Elemen Satu',
          'node_type': 'element',
          'category': 'foundation_element',
          'order_no': 1,
          'children': [
            {
              'id': 'cp-1',
              'parent_id': 'el-1',
              'title': 'CP Satu',
              'node_type': 'learning_outcome',
              'category': 'foundation_element',
              'order_no': 1,
            },
            {
              'id': 'cp-2',
              'parent_id': 'el-1',
              'title': 'CP Dua',
              'node_type': 'learning_outcome',
              'category': 'foundation_element',
              'order_no': 2,
            },
          ],
        },
        {
          'id': 'el-2',
          'title': 'Elemen Dua',
          'node_type': 'element',
          'category': 'foundation_element',
          'order_no': 2,
          'children': <dynamic>[],
        },
      ];

      final client = ApiClient(
        tokenStorage: secureStorage,
        httpClient: MockClient((req) async {
          if (req.url.path.endsWith('/me')) {
            return http.Response(
              jsonEncode({
                'data': {
                  'id': 'u-admin',
                  'username': 'admin.tk',
                  'nama_lengkap': 'Admin TK',
                  'role': 'admin',
                  'school_id': 'sch-1',
                },
              }),
              200,
            );
          }
          if (req.method == 'GET' && req.url.path.endsWith('/subjects')) {
            getSubjectsCount++;
            return http.Response(jsonEncode({'data': initialRoots}), 200);
          }
          if (req.method == 'PUT' && req.url.path.endsWith('/subjects/reorder')) {
            final body = jsonDecode(req.body) as Map<String, dynamic>;
            reorderCalls.add(body);
            return http.Response(
              jsonEncode({
                'data': {'updated_count': (body['ordered_ids'] as List).length},
              }),
              200,
            );
          }
          return http.Response('not found', 404);
        }),
      );

      await client.init();

      final session = AppSession()
        ..years = [
          {'id': 'y1', 'year': '2026/2027', 'is_active': true},
        ]
        ..selectedYearId = 'y1';

      await tester.pumpWidget(
        MaterialApp(
          home: SubjectsScreen(client: client, session: session),
        ),
      );
      await tester.pumpAndSettle();

      expect(getSubjectsCount, 1);
      expect(find.text('Elemen Satu'), findsOneWidget);
      expect(find.text('Elemen Dua'), findsOneWidget);

      // Buka menu pada root pertama (el-1): hanya Turun yang tampil, Naik tidak tampil.
      await tester.tap(find.byType(PopupMenuButton<String>).first);
      await tester.pumpAndSettle();
      expect(find.text('Naik'), findsNothing);
      expect(find.text('Turun'), findsOneWidget);

      // Tap Turun pada el-1 -> ordered_ids: ['el-2', 'el-1'], parent_id: null, school_id ter-strip untuk admin.
      await tester.tap(find.text('Turun'));
      await tester.pumpAndSettle();

      expect(reorderCalls.length, 1);
      expect(reorderCalls[0].containsKey('school_id'), isFalse);
      expect(reorderCalls[0]['parent_id'], isNull);
      expect(reorderCalls[0]['ordered_ids'], ['el-2', 'el-1']);
      expect(getSubjectsCount, 2);

      // Buka cabang Elemen Satu untuk menguji reorder antar anak (cp-1 & cp-2).
      await tester.tap(find.text('Elemen Satu'));
      await tester.pumpAndSettle();
      expect(find.text('CP Satu'), findsOneWidget);
      expect(find.text('CP Dua'), findsOneWidget);

      // Menu pada anak kedua (cp-2, indeks ke-2 dari 4 kartu yang tampil): hanya Naik yang tampil.
      await tester.tap(find.byType(PopupMenuButton<String>).at(2));
      await tester.pumpAndSettle();
      expect(find.text('Naik'), findsOneWidget);
      expect(find.text('Turun'), findsNothing);

      await tester.tap(find.text('Naik'));
      await tester.pumpAndSettle();

      expect(reorderCalls.length, 2);
      expect(reorderCalls[1].containsKey('school_id'), isFalse);
      expect(reorderCalls[1]['parent_id'], 'el-1');
      expect(reorderCalls[1]['ordered_ids'], ['cp-2', 'cp-1']);
      expect(getSubjectsCount, 3);
    });

    testWidgets('Mode read-only menyembunyikan opsi Naik dan Turun',
        (WidgetTester tester) async {
      final secureStorage = _FakeTokenStorage({
        'eraport_access_token': 'at-admin',
        'eraport_refresh_token': 'rt-admin',
      });

      final client = ApiClient(
        tokenStorage: secureStorage,
        httpClient: MockClient((req) async {
          if (req.url.path.endsWith('/me')) {
            return http.Response(
              jsonEncode({
                'data': {
                  'id': 'u-admin',
                  'username': 'admin.tk',
                  'nama_lengkap': 'Admin TK',
                  'role': 'admin',
                  'school_id': 'sch-1',
                },
              }),
              200,
            );
          }
          if (req.method == 'GET' && req.url.path.endsWith('/subjects')) {
            return http.Response(
              jsonEncode({
                'data': [
                  {'id': 'el-1', 'title': 'Elemen Satu', 'node_type': 'element'},
                  {'id': 'el-2', 'title': 'Elemen Dua', 'node_type': 'element'},
                ],
              }),
              200,
            );
          }
          return http.Response('not found', 404);
        }),
      );

      await client.init();

      final readOnlySession = AppSession()
        ..years = [
          {'id': 'y0', 'year': '2025/2026', 'is_active': false},
        ]
        ..selectedYearId = 'y0';

      await tester.pumpWidget(
        MaterialApp(
          home: SubjectsScreen(client: client, session: readOnlySession),
        ),
      );
      await tester.pumpAndSettle();

      await tester.tap(find.byType(PopupMenuButton<String>).first);
      await tester.pumpAndSettle();
      expect(find.text('Naik'), findsNothing);
      expect(find.text('Turun'), findsNothing);
      expect(find.text('Ubah'), findsOneWidget);
    });
  });

  group('NarrativeView & WorkspaceController direct manual narratives', () {
    setUp(() {
      appSession.reset();
      appSession.years = [
        {'id': 'y1', 'year': '2026/2027', 'is_active': true},
      ];
      appSession.semesters = [
        {'id': 's1', 'academic_year_id': 'y1', 'order_no': 1, 'name': 'Ganjil'},
      ];
      appSession.selectedYearId = 'y1';
      appSession.selectedSemesterId = 's1';
    });

    testWidgets(
        'NarrativeView renders editable text field per active_elements when narratives is empty (0 rows, 0 grades) and saves via PUT /development-narratives/manual',
        (WidgetTester tester) async {
      final putCalls = <Map<String, dynamic>>[];

      final ctrl = WorkspaceController(
        {'id': 'cls-1', 'name': 'Kelas Melati'},
        getFn: (path, {query}) async {
          expect(path, '/development-narratives');
          return {
            'data': <dynamic>[],
            'active_elements': [
              {
                'book_id': 'el1',
                'title': 'Nilai Agama',
                'category': 'foundation_element',
                'order_no': 1,
              },
              {
                'book_id': 'el2',
                'title': 'Jati Diri',
                'category': 'foundation_element',
                'order_no': 2,
              },
            ],
            'default_narratives': <String, dynamic>{},
          };
        },
        putFn: (path, {body}) async {
          putCalls.add({
            'path': path,
            'body': Map<String, dynamic>.from(body as Map),
          });
          return {
            'data': {
              'id': 'nar-new-1',
              'student_id': 'stu-1',
              'book_id': 'el1',
              'final_text': (body)['final_text'],
              'generated_text': '',
              'manually_edited': true,
              'status': 'manual',
            },
          };
        },
      );
      ctrl.loading = false;
      ctrl.rows = [
        StudentRow(
          {'id': 'enr-1', 'student_id': 'stu-1'},
          {'id': 'stu-1', 'nama': 'Siswa Satu'},
        ),
      ];

      await tester.pumpWidget(
        MaterialApp(
          home: Scaffold(
            body: NarrativeView(ctrl: ctrl, focusStudentId: 'stu-1'),
          ),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('NILAI AGAMA'), findsOneWidget);
      expect(find.text('JATI DIRI'), findsOneWidget);
      expect(find.byType(TextField), findsNWidgets(2));
      expect(find.text('Simpan Narasi'), findsNWidgets(2));
      expect(find.text('0/2 narasi'), findsOneWidget);

      // Expand Lihat teks otomatis awal saat 0 nilai indikator -> tampil pesan helper.
      await tester.tap(find.text('Lihat teks otomatis awal').first);
      await tester.pumpAndSettle();
      expect(
        find.text(
            'Belum ada teks otomatis (nilai indikator belum diisi). Anda tetap dapat menulis narasi manual di atas.'),
        findsOneWidget,
      );

      await tester.enterText(
          find.byType(TextField).first, 'Ananda sangat santun.');
      await tester.pump();
      expect(find.text('Belum disimpan'), findsOneWidget);

      await tester.ensureVisible(find.text('Simpan Narasi').first);
      await tester.tap(find.text('Simpan Narasi').first);
      await tester.pumpAndSettle();

      expect(putCalls.length, 1);
      expect(putCalls[0]['path'], '/development-narratives/manual');
      final sentBody = putCalls[0]['body'] as Map<String, dynamic>;
      expect(sentBody['student_id'], 'stu-1');
      expect(sentBody['enrollment_id'], 'enr-1');
      expect(sentBody['book_id'], 'el1');
      expect(sentBody['academic_year'], '2026/2027');
      expect(sentBody['semester'], 1);
      expect(sentBody['final_text'], 'Ananda sangat santun.');

      expect(ctrl.narratives.length, 1);
      expect(find.text('1/2 narasi'), findsOneWidget);
      expect(find.text('Diedit guru'), findsOneWidget);
      expect(find.text('Kembalikan ke Default'), findsOneWidget);
    });

    testWidgets(
        'NarrativeView displays default_narratives preview in Lihat teks otomatis awal even when generated_text is empty',
        (WidgetTester tester) async {
      const defaultPreview =
          'Pada elemen Nilai Agama, Ananda Siswa Satu menunjukkan capaian yang baik.';

      final ctrl = WorkspaceController(
        {'id': 'cls-1', 'name': 'Kelas Melati'},
        getFn: (path, {query}) async => {
          'data': <dynamic>[],
          'active_elements': [
            {
              'book_id': 'el1',
              'title': 'Nilai Agama',
              'category': 'foundation_element',
              'order_no': 1,
            },
          ],
          'default_narratives': {
            'stu-1': {
              'el1': defaultPreview,
            },
          },
        },
      );
      ctrl.loading = false;
      ctrl.rows = [
        StudentRow(
          {'id': 'enr-1', 'student_id': 'stu-1'},
          {'id': 'stu-1', 'nama': 'Siswa Satu'},
        ),
      ];

      await tester.pumpWidget(
        MaterialApp(
          home: Scaffold(
            body: NarrativeView(ctrl: ctrl, focusStudentId: 'stu-1'),
          ),
        ),
      );
      await tester.pumpAndSettle();

      await tester.tap(find.text('Lihat teks otomatis awal'));
      await tester.pumpAndSettle();

      expect(find.text(defaultPreview), findsOneWidget);
    });

    test(
        'WorkspaceController.narrativeElements falls back to non-table active groups when active_elements is absent',
        () async {
      final ctrl = WorkspaceController(
        {'id': 'cls-1', 'name': 'Kelas Melati'},
        getFn: (path, {query}) async => {
          'data': <dynamic>[],
        },
      );
      ctrl.assessmentTypes = [
        {
          'id': 'at-nar',
          'name': 'Skala PAUD',
          'input_type': 'select',
          'report_layout': 'narrative_evidence',
        },
        {
          'id': 'at-tbl',
          'name': 'Matriks Ceklis',
          'input_type': 'select',
          'report_layout': 'matrix_checklist',
        },
      ];
      ctrl.groups = [
        {
          'id': 'g1',
          'name': 'Intrakurikuler',
          'subjects': [
            {
              'book_id': 'el-nar',
              'book': {
                'id': 'el-nar',
                'title': 'Nilai Agama',
                'category': 'foundation_element',
                'order_no': 1,
                'assessment_type_id': 'at-nar',
                'semester': 0,
                'children': <dynamic>[],
              },
            },
            {
              'book_id': 'el-tbl',
              'book': {
                'id': 'el-tbl',
                'title': 'KAIH',
                'category': 'kokurikuler',
                'order_no': 2,
                'assessment_type_id': 'at-tbl',
                'semester': 0,
                'children': <dynamic>[],
              },
            },
          ],
        },
      ];

      await ctrl.ensureNarratives();
      expect(
        ctrl.narrativeElements.map((e) => jStr(e['book_id'])).toList(),
        ['el-nar'],
      );
    });
  });

  group('ReportsTab Word export & Bagikan removal', () {
    setUp(() {
      appSession.reset();
      appSession.years = [
        {'id': 'y1', 'year': '2026/2027', 'is_active': true},
      ];
      appSession.semesters = [
        {'id': 's1', 'academic_year_id': 'y1', 'order_no': 1, 'name': 'Ganjil'},
      ];
      appSession.selectedYearId = 'y1';
      appSession.selectedSemesterId = 's1';
    });

    final sampleSummary = <String, dynamic>{
      'totals': {'students': 1, 'ready_students': 1},
      'classes': [
        {
          'class_id': 'cls-1',
          'class_name': 'Kelompok B1',
          'total_students': 1,
          'ready_students': 1,
          'completeness_pct': 100,
        },
      ],
    };

    final sampleChecklists = <String, JsonMap>{
      'cls-1': {
        'school_complete': true,
        'students': [
          {
            'student_id': 'stu-1',
            'student_name': 'Budi Santoso',
            'complete': true,
            'missing': <String>[],
          },
        ],
      },
    };

    testWidgets(
        'renders Preview/PDF/Word on Isi Rapor, Preview/Unduh on Sampul & Biodata, and NO Bagikan at 360px width',
        (WidgetTester tester) async {
      tester.view.physicalSize = const Size(360, 780);
      tester.view.devicePixelRatio = 1.0;
      addTearDown(tester.view.reset);

      await tester.pumpWidget(
        MaterialApp(
          home: Scaffold(
            body: ReportsTab(
              initialSummary: sampleSummary,
              initialChecklists: sampleChecklists,
            ),
          ),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('Cetak & Unduh Rapor'), findsOneWidget);
      expect(find.text('Cetak & Bagikan Rapor'), findsNothing);
      expect(find.text('Isi Rapor'), findsOneWidget);
      expect(find.text('Sampul & Biodata'), findsOneWidget);

      // Isi Rapor: Preview, PDF, Word
      // Sampul & Biodata: Preview, Unduh
      expect(find.text('Preview'), findsNWidgets(2));
      expect(find.text('PDF'), findsOneWidget);
      expect(find.text('Word'), findsOneWidget);
      expect(find.text('Unduh'), findsOneWidget);
      expect(find.text('Bagikan'), findsNothing);
      expect(find.byIcon(Icons.share_outlined), findsNothing);
      expect(tester.takeException(), isNull);
    });

    testWidgets('tapping Word downloads /reports/students/:id/docx and handles save, cancel, and error',
        (WidgetTester tester) async {
      String? capturedPath;
      Map<String, dynamic>? capturedQuery;
      String? savedFileName;
      String? saveReturnValue = '/downloads/rapor.docx';
      Object? downloadError;

      await tester.pumpWidget(
        MaterialApp(
          home: Scaffold(
            body: ReportsTab(
              initialSummary: sampleSummary,
              initialChecklists: sampleChecklists,
              downloadBytesFn: (path, {query}) async {
                capturedPath = path;
                capturedQuery = query;
                final err = downloadError;
                if (err != null) throw err;
                return Uint8List.fromList([0x50, 0x4B, 0x03, 0x04]);
              },
              saveFileFn: ({required bytes, required fileName}) async {
                savedFileName = fileName;
                return saveReturnValue;
              },
            ),
          ),
        ),
      );
      await tester.pumpAndSettle();

      // 1. Success flow
      await tester.ensureVisible(find.text('Word'));
      await tester.tap(find.text('Word'));
      await tester.pumpAndSettle();

      expect(capturedPath, '/reports/students/stu-1/docx');
      expect(capturedQuery, {
        'semester': 1,
        'academic_year': '2026/2027',
      });
      expect(savedFileName, 'rapor_siswa_Budi_Santoso_s1_2026_2027.docx');
      expect(
        find.text('Word tersimpan: rapor_siswa_Budi_Santoso_s1_2026_2027.docx'),
        findsOneWidget,
      );

      // 2. User cancels save dialog
      saveReturnValue = null;
      await tester.tap(find.text('Word'));
      await tester.pumpAndSettle();
      expect(find.text('Penyimpanan file Word dibatalkan.'), findsOneWidget);

      // 3. API error surfaces friendly message
      downloadError = ApiException(404, 'Rapor belum tersedia');
      await tester.tap(find.text('Word'));
      await tester.pumpAndSettle();
      expect(find.text('Rapor belum tersedia'), findsOneWidget);
    });

    testWidgets('ReportPreviewScreen hides Bagikan button',
        (WidgetTester tester) async {
      await tester.pumpWidget(
        MaterialApp(
          home: ReportPreviewScreen(
            title: 'Rapor · Budi Santoso',
            bytes: Uint8List.fromList([0x25, 0x50, 0x44, 0x46]),
            onDownload: () async {},
          ),
        ),
      );
      await tester.pump();

      expect(find.byTooltip('Unduh PDF'), findsOneWidget);
      expect(find.byTooltip('Bagikan'), findsNothing);
      expect(find.byIcon(Icons.share_rounded), findsNothing);
    });
  });

  group('Phase 2 Native Conformance & Touch Targets', () {
    setUp(() {
      appSession.reset();
      appSession.years = [
        {'id': 'y1', 'year': '2026/2027', 'is_active': true},
      ];
      appSession.semesters = [
        {'id': 's1', 'academic_year_id': 'y1', 'order_no': 1, 'name': 'Ganjil'},
      ];
      appSession.selectedYearId = 'y1';
      appSession.selectedSemesterId = 's1';
    });

    testWidgets(
        'HomeShell renders NavigationRail at 800x600 tablet width and KaiBottomBar at 390x844 phone width',
        (WidgetTester tester) async {
      addTearDown(tester.view.reset);

      // 1. Tablet viewport (800x600) -> NavigationRail, no KaiBottomBar
      tester.view.physicalSize = const Size(800, 600);
      tester.view.devicePixelRatio = 1.0;

      await tester.pumpWidget(
        const MaterialApp(
          home: HomeShell(skipBootstrap: true),
        ),
      );
      await tester.pump();

      expect(find.byType(NavigationRail), findsOneWidget);
      expect(find.byType(KaiBottomBar), findsNothing);
      expect(tester.takeException(), isNull);

      // 2. Phone viewport (390x844) -> KaiBottomBar, no NavigationRail
      tester.view.physicalSize = const Size(390, 844);
      tester.view.devicePixelRatio = 1.0;

      await tester.pumpWidget(
        const MaterialApp(
          home: HomeShell(skipBootstrap: true),
        ),
      );
      await tester.pump();

      expect(find.byType(KaiBottomBar), findsOneWidget);
      expect(find.byType(NavigationRail), findsNothing);
      expect(tester.takeException(), isNull);
    });

    testWidgets(
        'DashboardTab + CurvedHeader renders at font_scale 1.3 with zero overflow exceptions',
        (WidgetTester tester) async {
      tester.view.physicalSize = const Size(390, 844);
      tester.view.devicePixelRatio = 1.0;
      addTearDown(tester.view.reset);

      final summary = <String, dynamic>{
        'role_scope': 'admin',
        'academic_year': '2026/2027',
        'semester': 1,
        'totals': {
          'students': 12,
          'classes': 1,
          'ready_students': 6,
          'finalized_students': 2,
        },
        'admin_kpis': {
          'active_students': 12,
          'active_classes': 1,
          'ready_reports': 6,
          'finalized_reports': 2,
        },
        'class_completeness': [
          {
            'class_id': 'cls-1',
            'class_name': 'Kelompok B1',
            'total_students': 12,
            'ready_students': 6,
            'grade_pct': 75,
            'evidence_pct': 50,
            'health_pct': 60,
            'attendance_pct': 100,
            'report_note_pct': 80,
            'narrative_pct': 50,
            'completeness_pct': 65,
          },
        ],
      };

      await tester.pumpWidget(
        MaterialApp(
          home: MediaQuery(
            data: const MediaQueryData(
              size: Size(390, 844),
              textScaler: TextScaler.linear(1.3),
            ),
            child: Scaffold(
              body: DashboardTab(
                initialSummary: summary,
                isAdminOverride: true,
                classesOverride: const [
                  {'id': 'cls-1', 'name': 'Kelompok B1'},
                ],
                termReadyOverride: true,
              ),
            ),
          ),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.byType(HeaderWithCard), findsOneWidget);
      expect(tester.takeException(), isNull);
    });

    testWidgets(
        'ReportsTab renders Pill chips for missing items and 48dp action buttons without overflow',
        (WidgetTester tester) async {
      tester.view.physicalSize = const Size(360, 780);
      tester.view.devicePixelRatio = 1.0;
      addTearDown(tester.view.reset);

      final incompleteSummary = <String, dynamic>{
        'totals': {'students': 1, 'ready_students': 0},
        'classes': [
          {
            'class_id': 'cls-1',
            'class_name': 'Kelompok B1',
            'total_students': 1,
            'ready_students': 0,
            'completeness_pct': 40,
          },
        ],
      };

      final incompleteChecklists = <String, JsonMap>{
        'cls-1': {
          'school_complete': true,
          'students': [
            {
              'student_id': 'stu-1',
              'student_name': 'Budi Santoso',
              'complete': false,
              'missing': ['Nilai: Nilai Agama (1/2)', 'Kesehatan', 'Narasi'],
            },
          ],
        },
      };

      await tester.pumpWidget(
        MaterialApp(
          home: Scaffold(
            body: ReportsTab(
              initialSummary: incompleteSummary,
              initialChecklists: incompleteChecklists,
            ),
          ),
        ),
      );
      await tester.pumpAndSettle();

      // Missing items rendered as Pill chips (not concatenated "Kurang: ...")
      expect(find.textContaining('Kurang:'), findsNothing);
      expect(find.byType(Pill), findsWidgets);
      expect(find.text('Belum: Nilai: Nilai Agama (1/2)'), findsOneWidget);
      expect(find.text('Belum: Kesehatan'), findsOneWidget);
      expect(find.text('Belum: Narasi'), findsOneWidget);

      // Action buttons are at least 48dp tall
      final previewButton = find.widgetWithText(FilledButton, 'Preview').first;
      expect(tester.getSize(previewButton).height, greaterThanOrEqualTo(48));

      final pdfButton = find.widgetWithText(OutlinedButton, 'PDF').first;
      expect(tester.getSize(pdfButton).height, greaterThanOrEqualTo(48));

      expect(tester.takeException(), isNull);
    });
  });

  group('QA D-04, D-01, D-06 & SEC-08 fixes', () {
    setUp(() {
      appSession.reset();
      appSession.years = [
        {'id': 'y1', 'year': '2026/2027', 'is_active': true},
      ];
      appSession.semesters = [
        {'id': 's1', 'academic_year_id': 'y1', 'order_no': 1, 'name': 'Ganjil'},
      ];
      appSession.selectedYearId = 'y1';
      appSession.selectedSemesterId = 's1';
    });

    testWidgets(
        'ReportsTab for siswa & orang_tua loads /reports/summary only and renders scoped student cards with 48dp actions',
        (WidgetTester tester) async {
      final calledPaths = <String>[];
      String? downloadedPath;

      final scopedSummary = <String, dynamic>{
        'totals': {
          'students': 1,
          'ready_students': 1,
          'finalized_students': 1,
          'classes': 1,
        },
        'classes': [
          {
            'class_id': 'cls-7a',
            'class_name': 'VII-A',
            'total_students': 1,
            'ready_students': 1,
            'finalized_students': 1,
            'completeness_pct': 100,
          },
        ],
        'students': [
          {
            'student_id': 'stu-own',
            'student_name': 'Aisyah Putri',
            'class_id': 'cls-7a',
            'class_name': 'VII-A',
            'finalized': true,
            'completeness_pct': 100,
          },
        ],
      };

      await tester.pumpWidget(
        MaterialApp(
          home: Scaffold(
            body: ReportsTab(
              roleOverride: 'siswa',
              getFn: (path, {query}) async {
                calledPaths.add(path);
                return {'data': scopedSummary};
              },
              downloadBytesFn: (path, {query}) async {
                downloadedPath = path;
                return Uint8List.fromList([0x25, 0x50, 0x44, 0x46]);
              },
              saveFileFn: ({required bytes, required fileName}) async =>
                  '/downloads/$fileName',
            ),
          ),
        ),
      );
      await tester.pumpAndSettle();

      // Must only call /reports/summary; never staff/class checklist endpoints
      expect(calledPaths, ['/reports/summary']);
      expect(find.text('Rapor Saya'), findsOneWidget);
      expect(find.text('Aisyah Putri'), findsOneWidget);
      expect(find.text('VII-A'), findsOneWidget);
      expect(find.text('Final'), findsOneWidget);

      // 48dp per-student action buttons intact
      final pdfBtn = find.widgetWithText(OutlinedButton, 'PDF').first;
      expect(tester.getSize(pdfBtn).height, greaterThanOrEqualTo(48));

      await tester.tap(pdfBtn);
      await tester.pumpAndSettle();
      expect(downloadedPath, '/reports/students/stu-own/pdf');

      // Orang Tua renders "Rapor Anak" without calling checklist
      calledPaths.clear();
      await tester.pumpWidget(
        MaterialApp(
          home: Scaffold(
            body: ReportsTab(
              key: const ValueKey('orang_tua'),
              roleOverride: 'orang_tua',
              getFn: (path, {query}) async {
                calledPaths.add(path);
                return {'data': scopedSummary};
              },
            ),
          ),
        ),
      );
      await tester.pumpAndSettle();

      expect(calledPaths, ['/reports/summary']);
      expect(find.text('Rapor Anak'), findsOneWidget);
      expect(find.text('Aisyah Putri'), findsOneWidget);
      expect(tester.takeException(), isNull);
    });

    test('D-06: subjectCategoryOptions hides ppra for SD/SMP/SMA schools and retains it for legacy PAUD', () {
      // Fallback static list with SD/SMP/SMA
      final sdFallback = subjectCategoryOptions(dynamicItems: const [], isSdSmpSma: true);
      expect(sdFallback.any((o) => o.id.toLowerCase() == 'ppra'), isFalse);
      expect(sdFallback.any((o) => o.id == 'kokurikuler'), isTrue);

      // Dynamic list containing ppra still filtered out for SD/SMP/SMA
      final sdDynamic = subjectCategoryOptions(
        dynamicItems: const [
          {'code': 'kokurikuler', 'name': 'Kokurikuler/P5'},
          {'code': 'PPRA', 'name': 'PPRA'},
          {'code': 'extracurricular', 'name': 'Ekstrakurikuler'},
        ],
        isSdSmpSma: true,
      );
      expect(sdDynamic.map((o) => o.id).toList(), ['kokurikuler', 'extracurricular']);

      // Legacy PAUD keeps ppra
      final paudFallback = subjectCategoryOptions(dynamicItems: const [], isSdSmpSma: false);
      expect(paudFallback.any((o) => o.id == 'ppra'), isTrue);
    });

    test('SEC-08: AppSession handles stripped school_profile without billing or signature fields', () {
      final session = AppSession();
      session.schoolProfile = {
        'school_id': 'sch-1',
        'school_name': 'SMPN 1 Nusantara',
        'jenjang': 'SMP',
      };
      expect(session.isSdSmpSma, isTrue);
      expect(session.hasSubscriptionInfo, isFalse);
      expect(session.isSubscriptionExpired, isFalse);
      expect(session.isSubscriptionGrace, isFalse);
      expect(session.subscriptionExpiresAt, isNull);
    });
  });

  group('Fase 2: Student Token Auth, 401 Expiry & LMS Classrooms', () {
    setUp(() {
      SharedPreferences.setMockInitialValues(<String, Object>{});
    });

    test('redeemStudentToken authenticates without /me and 401 NEVER calls /refresh',
        () async {
      final storage = _FakeTokenStorage();
      final calledPaths = <String>[];

      // Minimal unsigned JWT carrying token_scope & student_id claims for decoding
      final payloadJson = jsonEncode({
        'role': 'siswa',
        'student_id': 'stu-99',
        'session_id': 'sess-99',
        'token_scope': 'lms_class',
        'school_id': 'sch-1',
        'exp': DateTime.now().millisecondsSinceEpoch ~/ 1000 + 3600,
      });
      final fakeJwt =
          'eyJhbGciOiJIUzI1NiJ9.${base64Url.encode(utf8.encode(payloadJson)).replaceAll('=', '')}.sig';

      final client = ApiClient(
        tokenStorage: storage,
        httpClient: MockClient((req) async {
          calledPaths.add('${req.method} ${req.url.path}');
          if (req.url.path.endsWith('/student-tokens/redeem')) {
            final body = jsonDecode(req.body) as Map<String, dynamic>;
            expect(body['token'], 'ABCDE-23456');
            return http.Response(
              jsonEncode({
                'token': fakeJwt,
                'access_token': fakeJwt,
                'expires_in': 3600,
                'expires_at': '2026-12-10T12:00:00Z',
                'student': {
                  'id': 'stu-99',
                  'nama': 'Budi Pratama',
                  'nis': '2026001',
                  'class_id': 'cls-7a',
                },
                'session': {
                  'id': 'sess-99',
                  'title': 'Sesi Matematika VII-A',
                  'session_type': 'lms_class',
                  'class_id': 'cls-7a',
                  'teaching_assignment_id': 'ta-math-7a',
                  'expires_at': '2026-12-10T12:00:00Z',
                },
              }),
              200,
            );
          }
          if (req.url.path.endsWith('/lms/classrooms')) {
            return http.Response(jsonEncode({'error': 'token_revoked'}), 401);
          }
          if (req.url.path.endsWith('/refresh')) {
            fail('Token-session 401 MUST NOT call /refresh');
          }
          return http.Response('not found', 404);
        }),
      );

      final meta = await client.redeemStudentToken('abcde23456');
      expect(meta.studentName, 'Budi Pratama');
      expect(meta.teachingAssignmentId, 'ta-math-7a');
      expect(client.status, AuthStatus.loggedIn);
      expect(client.isTokenSession, isTrue);
      expect(client.isSiswa, isTrue);
      expect(client.refreshTokenForTest, isNull);
      expect(calledPaths, ['POST /api/v1/student-tokens/redeem']);

      // Subsequent 401 on LMS endpoint clears session immediately without calling /refresh
      await expectLater(
        client.getLmsClassrooms(),
        throwsA(isA<ApiException>().having((e) => e.isUnauthorized, '401', isTrue)),
      );
      expect(client.status, AuthStatus.loggedOut);
      expect(client.isTokenSession, isFalse);
      expect(client.lastExpiredWasTokenSession, isTrue);
      expect(calledPaths.any((p) => p.contains('/refresh')), isFalse);
    });

    testWidgets('LoginScreen toggles to Token Siswa mode and auto-formats XXXXX-XXXXX',
        (WidgetTester tester) async {
      AppVersion.resetForTest(
        loader: () async =>
            const AppVersionInfo(version: '1.0.26', buildNumber: '26'),
      );
      addTearDown(AppVersion.resetForTest);

      await tester.pumpWidget(
        const MaterialApp(
          home: LoginScreen(),
        ),
      );
      await tester.pump();

      expect(find.text('Akun Staf / Wali'), findsOneWidget);
      expect(find.text('Token Siswa'), findsOneWidget);

      await tester.tap(find.text('Token Siswa'));
      await tester.pumpAndSettle();

      expect(find.text('Masuk Siswa dengan Token'), findsOneWidget);
      final tokenField = find.byKey(const Key('student-token-field'));
      expect(tokenField, findsOneWidget);

      await tester.enterText(tokenField, 'ab234cd567');
      await tester.pump();
      expect(find.text('AB234-CD567'), findsOneWidget);
      expect(find.text('10/10 karakter'), findsOneWidget);
    });

    testWidgets('LmsClassroomsTab renders classrooms list with tabular counts and search filter',
        (WidgetTester tester) async {
      final sampleClassrooms = <JsonMap>[
        {
          'id': 'ta-1',
          'class_id': 'cls-7a',
          'class_name': 'VII-A',
          'subject_title': 'Matematika',
          'teacher_name': 'Ibu Sari',
          'module_count': 4,
          'material_count': 12,
          'assignment_count': 3,
        },
        {
          'id': 'ta-2',
          'class_id': 'cls-7b',
          'class_name': 'VII-B',
          'subject_title': 'Ilmu Pengetahuan Alam',
          'teacher_name': 'Pak Budi',
          'module_count': 2,
          'material_count': 5,
          'assignment_count': 1,
        },
      ];

      await tester.pumpWidget(
        MaterialApp(
          home: Scaffold(
            body: LmsClassroomsTab(initialClassrooms: sampleClassrooms),
          ),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('Matematika'), findsOneWidget);
      expect(find.text('Ilmu Pengetahuan Alam'), findsOneWidget);
      expect(find.text('4 Modul'), findsOneWidget);
      expect(find.text('12 Materi'), findsOneWidget);
      expect(find.text('3 Tugas'), findsOneWidget);

      // Search filters cleanly
      await tester.enterText(find.byType(TextField), 'Matematika');
      await tester.pump();
      expect(find.text('Ibu Sari'), findsOneWidget);
      expect(find.text('Ilmu Pengetahuan Alam'), findsNothing);
      expect(tester.takeException(), isNull);
    });
  });

  group('Stage 3 QA & Security Fixes (D-04, D-08, D-09, D-10, D-11, F2-SEC-01)', () {
    setUp(() {
      SharedPreferences.setMockInitialValues(<String, Object>{});
      appSession.reset();
    });

    test('D-08: formatSessionDateIso menormalkan ISO timestamp ke YYYY-MM-DD', () {
      expect(formatSessionDateIso('2026-12-10T00:00:00Z'), '2026-12-10');
      expect(formatSessionDateIso('2026-12-10 07:30:00'), '2026-12-10');
      expect(formatSessionDateIso('2026-12-10'), '2026-12-10');
      expect(formatSessionDateIso(''), '-');
    });

    testWidgets(
        'D-04, D-08, D-09: Siswa melihat lampiran terautentikasi di Stream & Materi, status Sudah Selesai terhidrasi, dan tanggal presensi bersih',
        (WidgetTester tester) async {
      final storage = _FakeTokenStorage({
        'eraport_access_token': 'at-siswa',
        'eraport_refresh_token': 'rt-siswa',
      });
      final mediaRequests = <String>[];
      String? capturedMediaAuth;

      final client = ApiClient(
        tokenStorage: storage,
        httpClient: MockClient((req) async {
          if (req.url.path.endsWith('/me')) {
            return http.Response(
              jsonEncode({
                'data': {
                  'id': 'u-siswa',
                  'username': 'budi.siswa',
                  'nama_lengkap': 'Budi Pratama',
                  'role': 'siswa',
                  'school_id': 'sch-1',
                },
              }),
              200,
            );
          }
          if (req.url.path.endsWith('/lms/classrooms/ta-1')) {
            return http.Response(
              jsonEncode({
                'data': {
                  'classroom': {
                    'id': 'ta-1',
                    'school_id': 'sch-1',
                    'academic_year_id': 'ay-1',
                    'semester_id': 'sem-1',
                    'class_id': 'cls-7a',
                    'class_name': 'VII-A',
                    'subject_title': 'Matematika',
                  },
                  'modules': [
                    {'id': 'mod-1', 'title': 'Bab 1 Aljabar'},
                  ],
                  'materials': [
                    {
                      'id': 'mat-1',
                      'module_id': 'mod-1',
                      'title': 'Ringkasan Persamaan Linear',
                      'content_type': 'file',
                      'body_html': '<p>Pelajari lampiran PDF berikut.</p>',
                      'media_object_id': 'media-mat-1',
                    },
                  ],
                  'announcements': [
                    {
                      'id': 'ann-1',
                      'title': 'Jadwal Ulangan',
                      'body_html': '<p>Bawa penggaris.</p>',
                      'is_pinned': true,
                      'media_object_id': 'media-ann-1',
                      'created_at': '2026-12-10T08:00:00Z',
                    },
                  ],
                  'completed_material_ids': ['mat-1'],
                },
              }),
              200,
            );
          }
          if (req.url.path.endsWith('/lms/classrooms/ta-1/assignments')) {
            return http.Response(jsonEncode({'data': <dynamic>[]}), 200);
          }
          if (req.url.path.endsWith('/lms/attendance/sessions')) {
            return http.Response(
              jsonEncode({
                'data': [
                  {
                    'id': 'att-1',
                    'teaching_assignment_id': 'ta-1',
                    'scope': 'subject_session',
                    'session_date': '2026-12-10T00:00:00Z',
                    'meeting_no': 1,
                    'topic': 'Pertemuan Perdana',
                  },
                ],
              }),
              200,
            );
          }
          if (req.url.path.contains('/media/media-ann-1/stream')) {
            mediaRequests.add(req.url.path);
            capturedMediaAuth = req.headers['Authorization'];
            return http.Response.bytes(
              _kTestPngBytes,
              200,
              headers: {'content-type': 'image/png'},
            );
          }
          return http.Response('not found', 404);
        }),
      );

      await client.init();

      await tester.pumpWidget(
        MaterialApp(
          home: LmsClassroomDetailScreen(
            taId: 'ta-1',
            subjectTitle: 'Matematika',
            className: 'VII-A',
            client: client,
          ),
        ),
      );
      await tester.pumpAndSettle();

      // 1. Stream tab: announcement shows 48dp authenticated attachment button
      final annBtn = find.widgetWithText(OutlinedButton, 'Lihat / Unduh Lampiran');
      expect(annBtn, findsOneWidget);
      expect(tester.getSize(annBtn).height, greaterThanOrEqualTo(48));

      await tester.tap(annBtn);
      await tester.pumpAndSettle();
      expect(mediaRequests, ['/api/v1/media/media-ann-1/stream']);
      expect(capturedMediaAuth, 'Bearer at-siswa');
      expect(find.byType(Image), findsOneWidget);

      // Close media viewer bottom sheet
      await tester.tap(find.byIcon(Icons.close_rounded).last);
      await tester.pumpAndSettle();

      // 2. Materials tab: D-04 attachment button + D-09 hydrated "Sudah Selesai"
      await tester.tap(find.text('Materi'));
      await tester.pumpAndSettle();
      expect(find.text('Ringkasan Persamaan Linear'), findsOneWidget);
      expect(find.widgetWithText(OutlinedButton, 'Lihat / Unduh Lampiran'), findsOneWidget);
      expect(find.text('Sudah Selesai'), findsOneWidget);
      expect(find.text('Tandai Selesai'), findsNothing);

      // 3. Attendance tab: D-08 formatted YYYY-MM-DD (no T00:00:00Z)
      await tester.tap(find.text('Presensi'));
      await tester.pumpAndSettle();
      expect(find.text('2026-12-10'), findsOneWidget);
      expect(find.textContaining('T00:00:00Z'), findsNothing);
    });

    testWidgets(
        'D-10: Orang Tua melihat tombol Lihat Detail baca-saja pada kartu Tugas tanpa form kumpul',
        (WidgetTester tester) async {
      final storage = _FakeTokenStorage({
        'eraport_access_token': 'at-parent',
        'eraport_refresh_token': 'rt-parent',
      });

      final client = ApiClient(
        tokenStorage: storage,
        httpClient: MockClient((req) async {
          if (req.url.path.endsWith('/me')) {
            return http.Response(
              jsonEncode({
                'data': {
                  'id': 'u-parent',
                  'username': 'ortu.budi',
                  'nama_lengkap': 'Ibu Budi',
                  'role': 'orang_tua',
                  'school_id': 'sch-1',
                },
              }),
              200,
            );
          }
          if (req.url.path.endsWith('/lms/classrooms/ta-1')) {
            return http.Response(
              jsonEncode({
                'data': {
                  'classroom': {
                    'id': 'ta-1',
                    'school_id': 'sch-1',
                    'academic_year_id': 'ay-1',
                    'semester_id': 'sem-1',
                    'class_id': 'cls-7a',
                    'class_name': 'VII-A',
                    'subject_title': 'IPA',
                  },
                  'modules': <dynamic>[],
                  'materials': <dynamic>[],
                  'announcements': <dynamic>[],
                },
              }),
              200,
            );
          }
          if (req.url.path.endsWith('/lms/classrooms/ta-1/assignments')) {
            return http.Response(
              jsonEncode({
                'data': [
                  {
                    'id': 'asgn-1',
                    'title': 'Laporan Pengamatan Fotosintesis',
                    'instructions_html': '<p>Amati daun selama 3 hari.</p>',
                    'max_score': 100,
                    'status': 'published',
                    'rubric_json': jsonEncode([
                      {'criterion': 'Ketepatan Data', 'max_points': 60},
                      {'criterion': 'Kerapian Laporan', 'max_points': 40},
                    ]),
                  },
                ],
              }),
              200,
            );
          }
          if (req.url.path.endsWith('/lms/assignments/asgn-1')) {
            return http.Response(
              jsonEncode({
                'data': {
                  'id': 'asgn-1',
                  'title': 'Laporan Pengamatan Fotosintesis',
                  'instructions_html': '<p>Amati daun selama 3 hari.</p>',
                  'max_score': 100,
                  'status': 'published',
                  'rubric_json': jsonEncode([
                    {'criterion': 'Ketepatan Data', 'max_points': 60},
                    {'criterion': 'Kerapian Laporan', 'max_points': 40},
                  ]),
                },
              }),
              200,
            );
          }
          if (req.url.path.endsWith('/lms/attendance/sessions')) {
            return http.Response(jsonEncode({'data': <dynamic>[]}), 200);
          }
          return http.Response('not found', 404);
        }),
      );

      await client.init();

      await tester.pumpWidget(
        MaterialApp(
          home: LmsClassroomDetailScreen(
            taId: 'ta-1',
            subjectTitle: 'IPA',
            className: 'VII-A',
            client: client,
          ),
        ),
      );
      await tester.pumpAndSettle();

      await tester.tap(find.text('Tugas'));
      await tester.pumpAndSettle();

      final detailBtn = find.widgetWithText(OutlinedButton, 'Lihat Detail');
      expect(detailBtn, findsOneWidget);
      expect(tester.getSize(detailBtn).height, greaterThanOrEqualTo(48));
      expect(find.text('Buka & Kumpulkan Tugas'), findsNothing);
      expect(find.text('Periksa & Nilai Kiriman'), findsNothing);

      await tester.tap(detailBtn);
      await tester.pumpAndSettle();

      expect(find.text('Amati daun selama 3 hari.'), findsOneWidget);
      expect(find.text('Ketepatan Data'), findsOneWidget);
      expect(find.text('Kumpulkan Tugas'), findsNothing);
      expect(find.byType(TextField), findsNothing);
    });

    testWidgets(
        'D-04 & D-11: Guru melihat lampiran siswa di dialog Nilai dan Super Admin menyertakan school_id saat memuat roster presensi',
        (WidgetTester tester) async {
      final storage = _FakeTokenStorage({
        'eraport_access_token': 'at-sa',
        'eraport_refresh_token': 'rt-sa',
      });
      Uri? capturedStudentsUri;
      String? capturedAttachmentPath;
      appSession.selectedSchoolId = 'sch-target-99';

      final client = ApiClient(
        tokenStorage: storage,
        httpClient: MockClient((req) async {
          if (req.url.path.endsWith('/me')) {
            return http.Response(
              jsonEncode({
                'data': {
                  'id': 'u-sa',
                  'username': 'superadmin',
                  'nama_lengkap': 'Super Admin',
                  'role': 'super_admin',
                  'school_id': '',
                },
              }),
              200,
            );
          }
          if (req.url.path.endsWith('/lms/classrooms/ta-sa')) {
            return http.Response(
              jsonEncode({
                'data': {
                  'classroom': {
                    'id': 'ta-sa',
                    'school_id': 'sch-target-99',
                    'academic_year_id': 'ay-1',
                    'semester_id': 'sem-1',
                    'class_id': 'cls-8a',
                    'class_name': 'VIII-A',
                    'subject_title': 'Bahasa Indonesia',
                  },
                  'modules': <dynamic>[],
                  'materials': <dynamic>[],
                  'announcements': <dynamic>[],
                },
              }),
              200,
            );
          }
          if (req.url.path.endsWith('/lms/classrooms/ta-sa/assignments')) {
            return http.Response(
              jsonEncode({
                'data': [
                  {
                    'id': 'asgn-sa-1',
                    'title': 'Esai Cerpen',
                    'max_score': 100,
                    'status': 'published',
                  },
                ],
              }),
              200,
            );
          }
          if (req.url.path.endsWith('/lms/assignments/asgn-sa-1/submissions')) {
            return http.Response(
              jsonEncode({
                'data': [
                  {
                    'student_id': 'stu-1',
                    'student_name': 'Siti Aminah',
                    'status': 'submitted',
                    'submission': {
                      'id': 'sub-1',
                      'text_answer': '<p>Terlampir foto tugas saya.</p>',
                      'status': 'submitted',
                    },
                    'attachments': [
                      {
                        'id': 'att-link-1',
                        'media_object_id': 'media-hw-1',
                        'original_name': 'cerpen_siti.png',
                        'mime_type': 'image/png',
                        'size_bytes': 204800,
                      },
                    ],
                  },
                ],
              }),
              200,
            );
          }
          if (req.url.path.contains('/media/media-hw-1/stream')) {
            capturedAttachmentPath = req.url.path;
            return http.Response.bytes(
              _kTestPngBytes,
              200,
              headers: {'content-type': 'image/png'},
            );
          }
          if (req.url.path.endsWith('/lms/attendance/sessions')) {
            return http.Response(
              jsonEncode({
                'data': [
                  {
                    'id': 'att-sa-1',
                    'teaching_assignment_id': 'ta-sa',
                    'scope': 'subject_session',
                    'session_date': '2026-12-10T00:00:00Z',
                    'meeting_no': 1,
                    'topic': 'Sesi Evaluasi',
                  },
                ],
              }),
              200,
            );
          }
          if (req.url.path.endsWith('/lms/attendance/sessions/att-sa-1')) {
            return http.Response(
              jsonEncode({
                'data': {
                  'session': {
                    'id': 'att-sa-1',
                    'session_date': '2026-12-10T00:00:00Z',
                    'topic': 'Sesi Evaluasi',
                  },
                  'records': <dynamic>[],
                },
              }),
              200,
            );
          }
          if (req.url.path.endsWith('/students')) {
            capturedStudentsUri = req.url;
            return http.Response(
              jsonEncode({
                'data': [
                  {'id': 'stu-1', 'nama': 'Siti Aminah'},
                ],
              }),
              200,
            );
          }
          return http.Response('not found', 404);
        }),
      );

      await client.init();

      await tester.pumpWidget(
        MaterialApp(
          home: LmsClassroomDetailScreen(
            taId: 'ta-sa',
            subjectTitle: 'Bahasa Indonesia',
            className: 'VIII-A',
            client: client,
          ),
        ),
      );
      await tester.pumpAndSettle();

      // 1. D-04 Teacher grading sheet shows student attachments & authenticated preview
      await tester.tap(find.text('Tugas'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Periksa & Nilai Kiriman'));
      await tester.pumpAndSettle();

      expect(find.text('1 Lampiran'), findsOneWidget);
      await tester.tap(find.widgetWithText(FilledButton, 'Nilai'));
      await tester.pumpAndSettle();

      expect(find.text('Lampiran Siswa (1)'), findsOneWidget);
      expect(find.text('cerpen_siti.png'), findsOneWidget);
      expect(find.text('PNG · 200.0 KB'), findsOneWidget);

      final viewAttBtn = find.widgetWithText(OutlinedButton, 'Lihat');
      expect(viewAttBtn, findsOneWidget);
      expect(tester.getSize(viewAttBtn).height, greaterThanOrEqualTo(48));

      await tester.tap(viewAttBtn);
      await tester.pumpAndSettle();
      expect(capturedAttachmentPath, '/api/v1/media/media-hw-1/stream');
      expect(find.byType(Image), findsOneWidget);

      // Dismiss media viewer, grading dialog, and grading sheet
      await tester.tap(find.byIcon(Icons.close_rounded).last);
      await tester.pumpAndSettle();
      await tester.tap(find.text('Batal'));
      await tester.pumpAndSettle();
      await tester.tap(find.byIcon(Icons.close_rounded).last);
      await tester.pumpAndSettle();

      // 2. D-11 Super admin attendance roster includes school_id query param
      await tester.tap(find.text('Presensi'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('2026-12-10'));
      await tester.pumpAndSettle();

      expect(capturedStudentsUri, isNotNull);
      expect(capturedStudentsUri!.queryParameters['class_id'], 'cls-8a');
      expect(capturedStudentsUri!.queryParameters['school_id'], 'sch-target-99');
      expect(find.text('Presensi · 2026-12-10'), findsOneWidget);
    });
  });

  group('Fase 3 Slice 3.1: CBT Token Isolation & Distraction-Free Runner', () {
    setUp(() {
      SharedPreferences.setMockInitialValues(<String, Object>{});
      appSession.reset();
    });

    test(
        'redeemStudentToken detects cbt_exam token session with target_entity_id and zero /me calls',
        () async {
      final calledPaths = <String>[];
      final headerB64 = base64Url.encode(utf8.encode('{"alg":"HS256"}'));
      final payloadB64 = base64Url.encode(utf8.encode(jsonEncode({
        'role': 'siswa',
        'student_id': 'stu-cbt-1',
        'school_id': 'sch-1',
        'token_scope': 'cbt_exam',
        'target_entity_type': 'cbt_exam',
        'target_entity_id': 'exam-math-01',
        'exp': DateTime.now().add(const Duration(hours: 2)).millisecondsSinceEpoch ~/ 1000,
      })));
      final fakeJwt = '$headerB64.$payloadB64.sig';

      final client = ApiClient(
        tokenStorage: _FakeTokenStorage(),
        httpClient: MockClient((req) async {
          calledPaths.add('${req.method} ${req.url.path}');
          if (req.url.path.endsWith('/student-tokens/redeem')) {
            return http.Response(
              jsonEncode({
                'token': fakeJwt,
                'access_token': fakeJwt,
                'expires_in': 7200,
                'expires_at': DateTime.now().add(const Duration(hours: 2)).toUtc().toIso8601String(),
                'student': {
                  'id': 'stu-cbt-1',
                  'nama': 'Rani Wijaya',
                  'nis': '2026001',
                  'class_id': 'cls-8a',
                },
                'session': {
                  'id': 'sess-cbt-1',
                  'title': 'Sesi CBT: Sumatif Matematika',
                  'session_type': 'cbt_exam',
                  'target_entity_type': 'cbt_exam',
                  'target_entity_id': 'exam-math-01',
                  'class_id': 'cls-8a',
                  'teaching_assignment_id': 'ta-math-8a',
                  'expires_at': DateTime.now().add(const Duration(hours: 2)).toUtc().toIso8601String(),
                },
              }),
              200,
            );
          }
          return http.Response('not found', 404);
        }),
      );

      final meta = await client.redeemStudentToken('AB234-CD567');
      expect(meta.isCbtExam, isTrue);
      expect(meta.targetEntityType, 'cbt_exam');
      expect(meta.targetEntityId, 'exam-math-01');
      expect(meta.tokenScope, 'cbt_exam');
      expect(client.isTokenSession, isTrue);
      expect(client.isCbtExamSession, isTrue);
      expect(client.cbtTargetExamId, 'exam-math-01');
      expect(calledPaths, ['POST /api/v1/student-tokens/redeem']);
    });

    testWidgets(
        'HomeShell in cbt_exam token session mounts CbtExamScreen directly without /lms/classrooms or /schedules calls',
        (WidgetTester tester) async {
      final calledPaths = <String>[];
      final headerB64 = base64Url.encode(utf8.encode('{"alg":"HS256"}'));
      final payloadB64 = base64Url.encode(utf8.encode(jsonEncode({
        'role': 'siswa',
        'student_id': 'stu-cbt-2',
        'school_id': 'sch-1',
        'token_scope': 'cbt_exam',
        'target_entity_type': 'cbt_exam',
        'target_entity_id': 'exam-direct-99',
        'exp': DateTime.now().add(const Duration(hours: 2)).millisecondsSinceEpoch ~/ 1000,
      })));
      final fakeJwt = '$headerB64.$payloadB64.sig';

      final storage = _FakeTokenStorage({
        'eraport_access_token': fakeJwt,
        'eraport_student_session': jsonEncode({
          'student_id': 'stu-cbt-2',
          'student_name': 'Dimas Putra',
          'class_id': 'cls-9a',
          'session_id': 'sess-99',
          'session_title': 'Sesi CBT: UAS IPA',
          'session_type': 'cbt_exam',
          'target_entity_type': 'cbt_exam',
          'target_entity_id': 'exam-direct-99',
          'token_scope': 'cbt_exam',
          'expires_at': DateTime.now().add(const Duration(hours: 2)).toUtc().toIso8601String(),
        }),
      });

      final nowIso = DateTime.now().toUtc().toIso8601String();
      final opensIso = DateTime.now().subtract(const Duration(minutes: 10)).toUtc().toIso8601String();
      final closesIso = DateTime.now().add(const Duration(hours: 2)).toUtc().toIso8601String();

      final client = ApiClient(
        tokenStorage: storage,
        httpClient: MockClient((req) async {
          calledPaths.add(req.url.path);
          if (req.url.path.endsWith('/cbt/exams/exam-direct-99')) {
            return http.Response(
              jsonEncode({
                'data': {
                  'exam': {
                    'id': 'exam-direct-99',
                    'title': 'UAS IPA Terpadu',
                    'assessment_category': 'sas_sat',
                    'duration_minutes': 90,
                    'opens_at': opensIso,
                    'closes_at': closesIso,
                    'max_attempts': 1,
                    'require_session_token': true,
                    'status': 'published',
                    'question_count': 2,
                    'total_points': 10,
                  },
                  'my_attempts': <dynamic>[],
                  'server_now': nowIso,
                },
              }),
              200,
            );
          }
          return http.Response('forbidden', 403);
        }),
      );

      await client.init();
      expect(client.isCbtExamSession, isTrue);

      await tester.pumpWidget(
        MaterialApp(
          home: HomeShell(client: client),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.byType(CbtExamScreen), findsOneWidget);
      expect(find.text('UAS IPA Terpadu'), findsAtLeastNWidgets(1));
      expect(find.text('Mulai Ujian Sekarang'), findsOneWidget);
      expect(calledPaths, ['/api/v1/cbt/exams/exam-direct-99']);
      expect(calledPaths.any((p) => p.contains('/lms/classrooms')), isFalse);
      expect(calledPaths.any((p) => p.contains('/schedules')), isFalse);
      expect(calledPaths.any((p) => p.contains('/me')), isFalse);
    });

    testWidgets(
        'CbtExamScreen renders sanitized questions, selects answer, flushes autosave payload with monotonic client_seq, and submits',
        (WidgetTester tester) async {
      final autosavePayloads = <Map<String, dynamic>>[];
      var submitted = false;

      final headerB64 = base64Url.encode(utf8.encode('{"alg":"HS256"}'));
      final payloadB64 = base64Url.encode(utf8.encode(jsonEncode({
        'role': 'siswa',
        'student_id': 'stu-cbt-3',
        'school_id': 'sch-1',
        'token_scope': 'cbt_exam',
        'target_entity_type': 'cbt_exam',
        'target_entity_id': 'exam-run-1',
        'exp': DateTime.now().add(const Duration(hours: 2)).millisecondsSinceEpoch ~/ 1000,
      })));
      final fakeJwt = '$headerB64.$payloadB64.sig';

      final storage = _FakeTokenStorage({
        'eraport_access_token': fakeJwt,
        'eraport_student_session': jsonEncode({
          'student_id': 'stu-cbt-3',
          'student_name': 'Siti Aminah',
          'class_id': 'cls-7a',
          'session_id': 'sess-run-1',
          'session_title': 'Sesi CBT: Kuis Aljabar',
          'session_type': 'cbt_exam',
          'target_entity_type': 'cbt_exam',
          'target_entity_id': 'exam-run-1',
          'token_scope': 'cbt_exam',
          'expires_at': DateTime.now().add(const Duration(hours: 2)).toUtc().toIso8601String(),
        }),
      });

      final now = DateTime.now().toUtc();
      final expires = now.add(const Duration(minutes: 45));

      final client = ApiClient(
        tokenStorage: storage,
        httpClient: MockClient((req) async {
          if (req.method == 'GET' && req.url.path.endsWith('/cbt/exams/exam-run-1')) {
            return http.Response(
              jsonEncode({
                'data': {
                  'exam': {
                    'id': 'exam-run-1',
                    'title': 'Kuis Aljabar Dasar',
                    'assessment_category': 'formatif',
                    'duration_minutes': 45,
                    'opens_at': now.subtract(const Duration(minutes: 5)).toIso8601String(),
                    'closes_at': now.add(const Duration(hours: 2)).toIso8601String(),
                    'max_attempts': 1,
                    'require_session_token': true,
                    'show_result_mode': 'after_submit',
                    'status': 'published',
                    'question_count': 2,
                    'total_points': 10,
                  },
                  'my_attempts': <dynamic>[],
                  'server_now': now.toIso8601String(),
                },
              }),
              200,
            );
          }
          if (req.method == 'POST' && req.url.path.endsWith('/cbt/exams/exam-run-1/attempts')) {
            return http.Response(
              jsonEncode({
                'data': {
                  'id': 'att-run-1',
                  'exam_id': 'exam-run-1',
                  'exam_title': 'Kuis Aljabar Dasar',
                  'attempt_no': 1,
                  'status': 'in_progress',
                  'started_at': now.toIso8601String(),
                  'expires_at': expires.toIso8601String(),
                  'grace_seconds': 15,
                  'questions': [
                    {
                      'exam_question_id': 'eq-1',
                      'question_id': 'q-1',
                      'order': 1,
                      'question_type': 'mcq_single',
                      'stem_html': '<p>Berapakah hasil dari 3 + 4?</p>',
                      'points': 5,
                      'options': [
                        {'key': 'A', 'text_html': '6'},
                        {'key': 'B', 'text_html': '7'},
                      ],
                    },
                    {
                      'exam_question_id': 'eq-2',
                      'question_id': 'q-2',
                      'order': 2,
                      'question_type': 'true_false',
                      'stem_html': '<p>Angka 2 adalah bilangan prima.</p>',
                      'points': 5,
                    },
                  ],
                  'saved_answers': <dynamic>[],
                  'server_now': now.toIso8601String(),
                },
              }),
              201,
            );
          }
          if (req.method == 'PUT' && req.url.path.endsWith('/cbt/attempts/att-run-1/answers')) {
            final decoded = jsonDecode(req.body) as Map<String, dynamic>;
            autosavePayloads.add(decoded);
            return http.Response(
              jsonEncode({
                'saved_count': (decoded['answers'] as List).length,
                'attempt_id': 'att-run-1',
                'server_now': now.toIso8601String(),
              }),
              200,
            );
          }
          if (req.method == 'POST' && req.url.path.endsWith('/cbt/attempts/att-run-1/submit')) {
            submitted = true;
            return http.Response(
              jsonEncode({
                'data': {
                  'id': 'att-run-1',
                  'exam_id': 'exam-run-1',
                  'status': 'graded',
                  'final_score': 100,
                  'server_now': now.toIso8601String(),
                },
              }),
              200,
            );
          }
          if (req.method == 'GET' && req.url.path.endsWith('/cbt/attempts/att-run-1/result')) {
            return http.Response(
              jsonEncode({
                'data': {
                  'attempt_id': 'att-run-1',
                  'exam_id': 'exam-run-1',
                  'exam_title': 'Kuis Aljabar Dasar',
                  'status': 'graded',
                  'auto_score': 10,
                  'manual_score': 0,
                  'max_score': 10,
                  'final_score': 100,
                  'needs_essay_grading': false,
                  'result_hidden': false,
                  'items': <dynamic>[],
                  'server_now': now.toIso8601String(),
                },
              }),
              200,
            );
          }
          return http.Response('not found', 404);
        }),
      );

      await client.init();

      await tester.pumpWidget(
        MaterialApp(
          home: CbtExamScreen(
            examId: 'exam-run-1',
            client: client,
            isStandaloneSession: true,
            autosaveDebounce: const Duration(milliseconds: 50),
          ),
        ),
      );
      await tester.pumpAndSettle();

      // 1. Briefing -> Start exam
      expect(find.text('Kuis Aljabar Dasar'), findsAtLeastNWidgets(1));
      await tester.tap(find.text('Mulai Ujian Sekarang'));
      await tester.pumpAndSettle();

      // 2. Question 1 rendered -> select option B ('7')
      expect(find.text('Berapakah hasil dari 3 + 4?'), findsOneWidget);
      await tester.tap(find.text('7'));
      await tester.pump(const Duration(milliseconds: 100));
      await tester.pumpAndSettle();

      expect(autosavePayloads.length, 1);
      final firstBatch = autosavePayloads.first['answers'] as List<dynamic>;
      expect(firstBatch.length, 1);
      expect(firstBatch.first['exam_question_id'], 'eq-1');
      expect(firstBatch.first['answer'], {'selected_key': 'B'});
      expect(firstBatch.first['client_seq'], 1);

      // 3. Navigate to Question 2 -> select 'Benar' -> flush on submit
      await tester.tap(find.text('Berikutnya'));
      await tester.pumpAndSettle();
      expect(find.text('Angka 2 adalah bilangan prima.'), findsOneWidget);

      await tester.tap(find.text('Benar'));
      await tester.pump(const Duration(milliseconds: 100));
      await tester.pumpAndSettle();

      expect(autosavePayloads.length, 2);
      final secondBatch = autosavePayloads.last['answers'] as List<dynamic>;
      expect(secondBatch.first['exam_question_id'], 'eq-2');
      expect(secondBatch.first['answer'], {'value': true});
      expect(secondBatch.first['client_seq'], 1);

      // 4. Submit exam -> confirm dialog -> Result screen shown
      await tester.tap(find.text('Kumpulkan').first);
      await tester.pumpAndSettle();
      await tester.tap(find.text('Ya, Kumpulkan'));
      await tester.pumpAndSettle();

      expect(submitted, isTrue);
      expect(find.text('Ujian Dikumpulkan'), findsOneWidget);
      expect(find.text('100.0'), findsOneWidget);
    });
  });

  group('Fase 3 Slice 3.3: KurmerReportSnapshotScreen & SD-SMP-SMA ReportsTab', () {
    setUp(() {
      appSession.reset();
      appSession.schoolProfile = {
        'school_id': 'sch-smp',
        'school_name': 'SMPN 1 Nusantara',
        'jenjang': 'SMP',
      };
      appSession.years = [
        {'id': 'y1', 'year': '2026/2027', 'is_active': true},
      ];
      appSession.semesters = [
        {'id': 's2', 'academic_year_id': 'y1', 'order_no': 2, 'name': 'Genap'},
      ];
      appSession.selectedYearId = 'y1';
      appSession.selectedSemesterId = 's2';
    });

    final sampleSnapshotV2 = <String, dynamic>{
      'status': 'finalized',
      'snapshot_version': 2,
      'snapshot_hash': 'a1b2c3d4e5f67890abcdef1234567890',
      'snapshot_verified': true,
      'report': {
        'snapshot_version': 2,
        'status': 'finalized',
        'academic_year': '2026/2027',
        'semester': 2,
        'semester_label': '2 (Genap)',
        'school': {
          'id': 'sch-smp',
          'name': 'SMPN 1 Nusantara',
          'jenjang': 'SMP',
          'npsn': '20109988',
          'address': 'Jl. Pendidikan No. 1',
          'report_place': 'Bandung',
          'report_date': '20 Juni 2027',
          'principal_name': 'Drs. Hendra Wijaya',
          'principal_nip': '198001012005011001',
          'homeroom_teacher_name': 'Ibu Sari Rahayu',
          'homeroom_teacher_nip': '-',
        },
        'student': {
          'id': 'stu-8a-1',
          'name': 'Rani Kartika',
          'nis': '2026088',
          'nisn': '0091234567',
          'class_id': 'cls-8a',
          'class_name': 'VIII-A',
          'grade_level': 8,
          'fase': 'D',
          'parent_name': 'Bapak Surya Kartika',
        },
        'intrakurikuler': [
          {
            'group_key': 'wajib',
            'group_label': 'Kelompok Mata Pelajaran Wajib',
            'subjects': [
              {
                'no': 1,
                'subject_id': 'sub-mat',
                'subject_name': 'Matematika',
                'final_score_rounded': 92,
                'final_description':
                    'Menunjukkan penguasaan sangat baik pada persamaan linear dan geometri.',
              },
            ],
          },
          {
            'group_key': 'muatan_lokal',
            'group_label': 'Muatan Lokal',
            'subjects': [
              {
                'no': 2,
                'subject_id': 'sub-sunda',
                'subject_name': 'Bahasa Sunda',
                'final_score_rounded': 88,
                'final_description': 'Mampu menyusun teks narasi berbahasa Sunda dengan baik.',
              },
            ],
          },
        ],
        'p5_projects': [
          {
            'project_id': 'p5-1',
            'theme': 'Gaya Hidup Berkelanjutan',
            'title': 'Bank Sampah Sekolah',
            'description': 'Pengelolaan sampah organik dan anorganik di lingkungan kelas.',
            'dimension_ratings': [
              {
                'code': 'D1',
                'dimension': 'Bergotong Royong',
                'sub_element': 'Kolaborasi',
                'rating': 'SAB',
              },
              {
                'code': 'D2',
                'dimension': 'Bernalar Kritis',
                'sub_element': 'Evaluasi gagasan',
                'rating': 'BSH',
              },
            ],
            'process_notes': 'Rani aktif memimpin kelompok pemilahan kompos.',
          },
        ],
        'extracurriculars': [
          {
            'no': 1,
            'activity_name': 'Pramuka',
            'predicate': 'Sangat Baik',
            'description': 'Disiplin dan aktif dalam kegiatan regu.',
          },
        ],
        'attendance': {
          'sick_days': 1,
          'permission_days': 2,
          'absent_days': 0,
        },
        'homeroom_note': 'Pertahankan semangat belajar dan kepedulian terhadap teman.',
        'promotion_decision': {
          'decision': 'naik_kelas',
          'decision_label': 'Naik ke Kelas IX (9)',
          'target_grade_level': 9,
          'decision_note': 'Memenuhi seluruh kriteria kenaikan kelas.',
        },
      },
    };

    testWidgets(
        'KurmerReportSnapshotScreen renders SHA-256 verified badge, grouped Intrakurikuler, P5, Ekskul, Promotion, conditional NIP suppression, and A4/F4 PDF download',
        (WidgetTester tester) async {
      String? capturedPath;
      Map<String, dynamic>? capturedQuery;
      String? capturedFileName;

      await tester.pumpWidget(
        MaterialApp(
          home: KurmerReportSnapshotScreen(
            studentId: 'stu-8a-1',
            studentName: 'Rani Kartika',
            academicYear: '2026/2027',
            semester: 2,
            initialSnapshot: sampleSnapshotV2,
            downloadPdfFn: (path, {query}) async {
              capturedPath = path;
              capturedQuery = query;
              return Uint8List.fromList([0x25, 0x50, 0x44, 0x46]);
            },
            saveFileFn: ({required bytes, required fileName}) async {
              capturedFileName = fileName;
              return '/downloads/$fileName';
            },
          ),
        ),
      );
      await tester.pumpAndSettle();

      // 1. SHA-256 verified pill & hash snippet
      expect(find.text('Final & Terkunci · SHA-256 Terverifikasi'), findsOneWidget);
      expect(find.text('SHA-256: a1b2c3d4e5f6…'), findsOneWidget);

      // 2. A4 / F4 toggle touch target >= 48dp + switching to F4 passes paper=f4
      final f4Btn = find.byKey(const Key('paper-toggle-f4'));
      expect(f4Btn, findsOneWidget);
      expect(tester.getSize(f4Btn).height, greaterThanOrEqualTo(48));

      await tester.tap(f4Btn);
      await tester.pumpAndSettle();

      final downloadBtn = find.byKey(const Key('snapshot-download-pdf-btn'));
      expect(tester.getSize(downloadBtn).height, greaterThanOrEqualTo(48));
      await tester.tap(downloadBtn);
      await tester.pumpAndSettle();

      expect(capturedPath, '/reports/students/stu-8a-1/pdf');
      expect(capturedQuery?['paper'], 'f4');
      expect(capturedFileName, endsWith('_F4.pdf'));

      // 3. Scroll through Grouped Intrakurikuler, P5, Ekskul, Attendance, Homeroom Note, Promotion & Conditional NIP
      await tester.scrollUntilVisible(
        find.text('Kelompok Mata Pelajaran Wajib'),
        250,
        scrollable: find.byType(Scrollable).first,
      );
      expect(find.text('Matematika'), findsOneWidget);
      expect(find.text('92'), findsOneWidget);

      await tester.scrollUntilVisible(
        find.text('Muatan Lokal'),
        250,
        scrollable: find.byType(Scrollable).first,
      );
      expect(find.text('Muatan Lokal'), findsOneWidget);
      expect(find.text('Bahasa Sunda'), findsOneWidget);
      expect(find.text('88'), findsOneWidget);

      await tester.scrollUntilVisible(
        find.text('1. Bank Sampah Sekolah'),
        250,
        scrollable: find.byType(Scrollable).first,
      );
      expect(find.text('Gaya Hidup Berkelanjutan'), findsOneWidget);
      expect(find.text('Bergotong Royong'), findsOneWidget);
      expect(find.text('SAB'), findsOneWidget);

      await tester.scrollUntilVisible(
        find.text('Pramuka'),
        250,
        scrollable: find.byType(Scrollable).first,
      );
      expect(find.text('Sangat Baik'), findsOneWidget);

      await tester.scrollUntilVisible(
        find.text('KEPUTUSAN'),
        250,
        scrollable: find.byType(Scrollable).first,
      );
      expect(find.textContaining('Naik ke Kelas IX (9)'), findsOneWidget);
      expect(
        find.text('Pertahankan semangat belajar dan kepedulian terhadap teman.'),
        findsOneWidget,
      );

      // 4. Conditional NIP: Principal NIP shown; Homeroom "-" NIP suppressed (NEVER "NIP. -")
      await tester.scrollUntilVisible(
        find.text('Drs. Hendra Wijaya'),
        250,
        scrollable: find.byType(Scrollable).first,
      );
      expect(find.text('Ibu Sari Rahayu'), findsOneWidget);
      expect(find.text('NIP. 198001012005011001'), findsOneWidget);
      expect(find.text('NIP. -'), findsNothing);
      expect(find.textContaining('NIP. -'), findsNothing);
      expect(tester.takeException(), isNull);
    });

    testWidgets(
        'ReportsTab in SD-SMP-SMA mode renders A4/F4 toggle and Lihat Rapor for siswa without calling staff endpoints',
        (WidgetTester tester) async {
      final calledGetPaths = <String>[];
      Map<String, dynamic>? pdfQuery;

      await tester.pumpWidget(
        MaterialApp(
          home: Scaffold(
            body: ReportsTab(
              roleOverride: 'siswa',
              initialSummary: const {
                'students': [
                  {
                    'student_id': 'stu-8a-1',
                    'student_name': 'Rani Kartika',
                    'class_id': 'cls-8a',
                    'class_name': 'VIII-A',
                    'finalized': true,
                    'completeness_pct': 100,
                  },
                ],
              },
              getFn: (path, {query}) async {
                calledGetPaths.add(path);
                return <String, dynamic>{};
              },
              downloadBytesFn: (path, {query}) async {
                pdfQuery = query;
                return Uint8List.fromList([0x25, 0x50, 0x44, 0x46]);
              },
              saveFileFn: ({required bytes, required fileName}) async =>
                  '/downloads/$fileName',
            ),
          ),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('Rapor Saya'), findsOneWidget);
      expect(find.text('F4 (215×330)'), findsOneWidget);
      expect(find.text('Lihat Rapor'), findsOneWidget);
      expect(find.text('Word'), findsNothing);

      // Switch paper to F4 and tap PDF (F4)
      await tester.tap(find.text('F4 (215×330)'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('PDF (F4)'));
      await tester.pumpAndSettle();

      expect(pdfQuery?['paper'], 'f4');
      expect(calledGetPaths, isEmpty);
      expect(tester.takeException(), isNull);
    });
  });

  group('Fase 4 Slice 4.1: NotificationsScreen & Orang Tua Multi-Child Portal', () {
    setUp(() {
      SharedPreferences.setMockInitialValues(<String, Object>{});
      appSession.reset();
      appSession.schoolProfile = {
        'school_id': 'sch-smp',
        'school_name': 'SMPN 1 Nusantara',
        'jenjang': 'SMP',
      };
      appSession.years = [
        {'id': 'y1', 'year': '2026/2027', 'is_active': true},
      ];
      appSession.semesters = [
        {'id': 's1', 'academic_year_id': 'y1', 'order_no': 1, 'name': 'Ganjil'},
      ];
      appSession.selectedYearId = 'y1';
      appSession.selectedSemesterId = 's1';
    });

    testWidgets(
        'NotificationsScreen lists notifications, filters Belum Dibaca, marks single read, and marks all read',
        (WidgetTester tester) async {
      final calledRequests = <String>[];
      var notif1Read = false;
      var notif2Read = false;

      final storage = _FakeTokenStorage({
        'eraport_access_token': 'at-siswa',
        'eraport_refresh_token': 'rt-siswa',
      });

      final client = ApiClient(
        tokenStorage: storage,
        httpClient: MockClient((req) async {
          calledRequests.add('${req.method} ${req.url.path}${req.url.hasQuery ? '?${req.url.query}' : ''}');
          if (req.url.path.endsWith('/me')) {
            return http.Response(
              jsonEncode({
                'data': {
                  'id': 'u-siswa',
                  'username': 'siswa.rani',
                  'nama_lengkap': 'Rani Kartika',
                  'role': 'siswa',
                  'school_id': 'sch-smp',
                },
              }),
              200,
            );
          }
          if (req.method == 'GET' && req.url.path.endsWith('/notifications')) {
            final unreadOnly = req.url.queryParameters['unread_only'] == 'true';
            final all = [
              {
                'id': 'notif-1',
                'category': 'assignment_published',
                'title': 'Tugas Baru: Aljabar Linear',
                'body': 'Kumpulkan paling lambat Jumat pukul 21.00.',
                'action_url': '/kelas/ta-1',
                'is_read': notif1Read,
                'created_at': DateTime.now().subtract(const Duration(minutes: 5)).toUtc().toIso8601String(),
              },
              {
                'id': 'notif-2',
                'category': 'assignment_graded',
                'title': 'Nilai Tugas Fisika Terbit',
                'body': 'Anda memperoleh nilai 94 pada Praktikum Gerak.',
                'action_url': '/kelas/ta-2',
                'is_read': notif2Read,
                'created_at': DateTime.now().subtract(const Duration(hours: 2)).toUtc().toIso8601String(),
              },
              {
                'id': 'notif-3',
                'category': 'report_finalized',
                'title': 'E-Raport Semester Ganjil Final',
                'body': 'Rapor resmi telah ditandatangani dan dapat diunduh.',
                'action_url': '/reports',
                'is_read': true,
                'created_at': DateTime.now().subtract(const Duration(days: 2)).toUtc().toIso8601String(),
              },
            ];
            final filtered = unreadOnly ? all.where((e) => e['is_read'] == false).toList() : all;
            final unreadCount = all.where((e) => e['is_read'] == false).length;
            return http.Response(
              jsonEncode({
                'data': filtered,
                'meta': {
                  'offset': 0,
                  'limit': 20,
                  'total': filtered.length,
                  'unread_count': unreadCount,
                },
              }),
              200,
            );
          }
          if (req.method == 'PUT' && req.url.path.endsWith('/notifications/notif-1/read')) {
            notif1Read = true;
            return http.Response(
              jsonEncode({'data': {'id': 'notif-1', 'is_read': true}}),
              200,
            );
          }
          if (req.method == 'PUT' && req.url.path.endsWith('/notifications/read-all')) {
            notif1Read = true;
            notif2Read = true;
            return http.Response(
              jsonEncode({'data': {'updated': 1, 'unread_count': 0}}),
              200,
            );
          }
          return http.Response('not found', 404);
        }),
      );

      await client.init();

      int? lastReportedUnread;
      await tester.pumpWidget(
        MaterialApp(
          home: NotificationsScreen(
            client: client,
            onUnreadChanged: (n) => lastReportedUnread = n,
          ),
        ),
      );
      await tester.pumpAndSettle();

      // 1. Initial load shows all 3 notifications & unread count = 2
      expect(find.text('Tugas Baru: Aljabar Linear'), findsOneWidget);
      expect(find.text('Nilai Tugas Fisika Terbit'), findsOneWidget);
      expect(find.text('E-Raport Semester Ganjil Final'), findsOneWidget);
      expect(find.text('2 baru'), findsOneWidget);
      expect(lastReportedUnread, 2);

      // 2. Filter buttons meet 48dp minimum touch target
      final unreadTab = find.byKey(const Key('notif-filter-unread'));
      expect(tester.getSize(unreadTab).height, greaterThanOrEqualTo(48));

      // 3. Switch to Belum Dibaca -> only unread items rendered
      await tester.tap(unreadTab);
      await tester.pumpAndSettle();
      expect(find.text('Tugas Baru: Aljabar Linear'), findsOneWidget);
      expect(find.text('Nilai Tugas Fisika Terbit'), findsOneWidget);
      expect(find.text('E-Raport Semester Ganjil Final'), findsNothing);

      // 4. Tap first unread notification -> marks single read & removes from Belum Dibaca
      await tester.tap(find.byKey(const Key('notif-item-notif-1')));
      await tester.pumpAndSettle();
      expect(notif1Read, isTrue);
      expect(find.text('Tugas Baru: Aljabar Linear'), findsNothing);
      expect(find.text('1 baru'), findsOneWidget);
      expect(lastReportedUnread, 1);

      // 5. Tap Tandai Semua Dibaca -> marks remaining read & shows empty state in Belum Dibaca
      await tester.tap(find.byKey(const Key('notif-mark-all-btn')));
      await tester.pumpAndSettle();
      expect(notif2Read, isTrue);
      expect(lastReportedUnread, 0);
      expect(find.text('Semua notifikasi sudah dibaca'), findsOneWidget);
      expect(
        calledRequests.any((r) => r.startsWith('PUT /api/v1/notifications/notif-1/read')),
        isTrue,
      );
      expect(
        calledRequests.any((r) => r.startsWith('PUT /api/v1/notifications/read-all')),
        isTrue,
      );
    });

    testWidgets(
        'Token session blocks NotificationsScreen and NotificationBellButton from calling /notifications',
        (WidgetTester tester) async {
      final calledPaths = <String>[];
      final headerB64 = base64Url.encode(utf8.encode('{"alg":"HS256"}'));
      final payloadB64 = base64Url.encode(utf8.encode(jsonEncode({
        'role': 'siswa',
        'student_id': 'stu-tok-1',
        'school_id': 'sch-smp',
        'token_scope': 'lms_class',
        'exp': DateTime.now().add(const Duration(hours: 2)).millisecondsSinceEpoch ~/ 1000,
      })));
      final fakeJwt = '$headerB64.$payloadB64.sig';

      final storage = _FakeTokenStorage({
        'eraport_access_token': fakeJwt,
        'eraport_student_session': jsonEncode({
          'student_id': 'stu-tok-1',
          'student_name': 'Sesi Token Siswa',
          'class_id': 'cls-7a',
          'session_id': 'sess-1',
          'session_title': 'Sesi Kelas',
          'session_type': 'lms_class',
          'token_scope': 'lms_class',
          'expires_at': DateTime.now().add(const Duration(hours: 2)).toUtc().toIso8601String(),
        }),
      });

      final client = ApiClient(
        tokenStorage: storage,
        httpClient: MockClient((req) async {
          calledPaths.add(req.url.path);
          return http.Response('forbidden', 403);
        }),
      );
      await client.init();

      await tester.pumpWidget(
        MaterialApp(
          home: Column(
            children: [
              NotificationBellButton(client: client),
              Expanded(child: NotificationsScreen(client: client)),
            ],
          ),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.byKey(const Key('notification-bell')), findsNothing);
      expect(calledPaths, isEmpty);
    });

    testWidgets(
        'DashboardTab for orang_tua renders multi-child switcher and switches child overview via GET /portal/parent/overview?student_id=...',
        (WidgetTester tester) async {
      final requestedStudentIds = <String?>[];
      final storage = _FakeTokenStorage({
        'eraport_access_token': 'at-ortu',
        'eraport_refresh_token': 'rt-ortu',
      });

      final childrenPayload = [
        {
          'student_id': 'stu-1',
          'nama': 'Alya Putri',
          'nis': '2026001',
          'class_name': 'VIII-A',
          'relationship': 'ibu',
          'is_primary': true,
        },
        {
          'student_id': 'stu-2',
          'nama': 'Bagas Pratama',
          'nis': '2026002',
          'class_name': 'VII-B',
          'relationship': 'ibu',
          'is_primary': false,
        },
      ];

      Map<String, dynamic> overviewFor(String sid) {
        if (sid == 'stu-2') {
          return {
            'student': {
              'id': 'stu-2',
              'nama': 'Bagas Pratama',
              'nis': '2026002',
              'class_name': 'VII-B',
              'fase': 'D',
            },
            'term': {'academic_year': '2026/2027', 'semester_order': 1},
            'today_schedule': [
              {
                'id': 'sch-2',
                'teaching_assignment_id': 'ta-ipa-7b',
                'subject_title': 'IPA Terpadu',
                'teacher_name': 'Pak Budi',
                'day_of_week': 1,
                'start_time': '08:00',
                'end_time': '09:30',
              },
            ],
            'upcoming_assignments': [
              {
                'id': 'asgn-2',
                'teaching_assignment_id': 'ta-ipa-7b',
                'subject_title': 'IPA Terpadu',
                'title': 'Observasi Ekosistem Kolam',
                'assessment_category': 'formatif',
                'max_score': 100,
                'due_at': '2026-12-20T12:00:00Z',
                'submission_status': 'not_submitted',
                'is_overdue': false,
              },
            ],
            'upcoming_cbt_exams': <dynamic>[],
            'recent_grades': [
              {
                'source': 'cbt_exam',
                'entity_id': 'ex-2',
                'teaching_assignment_id': 'ta-ipa-7b',
                'subject_title': 'IPA Terpadu',
                'title': 'Kuis Sel Hewan',
                'score': 88,
                'max_score': 100,
                'graded_at': '2026-12-10T10:00:00Z',
              },
            ],
            'attendance_summary': {'hadir': 42, 'sakit': 2, 'izin': 1, 'alfa': 0},
            'finalized_reports': [
              {
                'report_card_id': 'rc-2',
                'academic_year': '2025/2026',
                'semester': 2,
                'snapshot_version': 2,
              },
            ],
            'unread_notifications': 1,
          };
        }
        return {
          'student': {
            'id': 'stu-1',
            'nama': 'Alya Putri',
            'nis': '2026001',
            'class_name': 'VIII-A',
            'fase': 'D',
          },
          'term': {'academic_year': '2026/2027', 'semester_order': 1},
          'today_schedule': [
            {
              'id': 'sch-1',
              'teaching_assignment_id': 'ta-mat-8a',
              'subject_title': 'Matematika',
              'teacher_name': 'Ibu Sari',
              'day_of_week': 1,
              'start_time': '07:30',
              'end_time': '09:00',
            },
          ],
          'upcoming_assignments': [
            {
              'id': 'asgn-1',
              'teaching_assignment_id': 'ta-mat-8a',
              'subject_title': 'Matematika',
              'title': 'Latihan Persamaan Garis',
              'assessment_category': 'sumatif',
              'max_score': 100,
              'due_at': '2026-12-18T12:00:00Z',
              'submission_status': 'submitted',
              'is_overdue': false,
            },
          ],
          'upcoming_cbt_exams': [
            {
              'id': 'ex-1',
              'teaching_assignment_id': 'ta-mat-8a',
              'subject_title': 'Matematika',
              'title': 'SAS Matematika Ganjil',
              'duration_minutes': 60,
              'opens_at': '2026-12-19T01:00:00Z',
              'closes_at': '2026-12-19T03:00:00Z',
              'attempt_status': 'not_started',
            },
          ],
          'recent_grades': [
            {
              'source': 'lms_assignment',
              'entity_id': 'asgn-prev',
              'teaching_assignment_id': 'ta-mat-8a',
              'subject_title': 'Matematika',
              'title': 'Ulangan Bab Relasi',
              'score': 95,
              'max_score': 100,
              'graded_at': '2026-12-09T10:00:00Z',
            },
          ],
          'attendance_summary': {'hadir': 45, 'sakit': 1, 'izin': 0, 'alfa': 0},
          'finalized_reports': [
            {
              'report_card_id': 'rc-1',
              'academic_year': '2025/2026',
              'semester': 2,
              'snapshot_version': 2,
            },
          ],
          'unread_notifications': 3,
        };
      }

      final client = ApiClient(
        tokenStorage: storage,
        httpClient: MockClient((req) async {
          if (req.url.path.endsWith('/me')) {
            return http.Response(
              jsonEncode({
                'data': {
                  'id': 'u-ortu',
                  'username': 'ibu.alya',
                  'nama_lengkap': 'Ibu Alya',
                  'role': 'orang_tua',
                  'school_id': 'sch-smp',
                },
              }),
              200,
            );
          }
          if (req.url.path.endsWith('/notifications')) {
            return http.Response(
              jsonEncode({
                'data': <dynamic>[],
                'meta': {'offset': 0, 'limit': 1, 'total': 0, 'unread_count': 3},
              }),
              200,
            );
          }
          if (req.url.path.endsWith('/portal/parent/overview')) {
            final requested = req.url.queryParameters['student_id'];
            requestedStudentIds.add(requested);
            final activeId = (requested != null && requested.isNotEmpty) ? requested : 'stu-1';
            return http.Response(
              jsonEncode({
                'data': {
                  'children': childrenPayload,
                  'selected_student_id': activeId,
                  'overview': overviewFor(activeId),
                },
              }),
              200,
            );
          }
          return http.Response('not found', 404);
        }),
      );

      await client.init();

      await tester.pumpWidget(
        MaterialApp(
          home: Scaffold(
            body: DashboardTab(client: client),
          ),
        ),
      );
      await tester.pumpAndSettle();

      // 1. Primary child (Alya Putri) is active and her overview is rendered
      expect(find.byKey(const Key('child-switcher')), findsOneWidget);
      final child2Chip = find.byKey(const Key('child-chip-stu-2'));
      expect(child2Chip, findsOneWidget);
      expect(tester.getSize(child2Chip).height, greaterThanOrEqualTo(48));

      await tester.scrollUntilVisible(
        find.text('Latihan Persamaan Garis'),
        250,
        scrollable: find.byType(Scrollable).first,
      );
      expect(find.text('Latihan Persamaan Garis'), findsOneWidget);

      await tester.scrollUntilVisible(
        find.text('Lihat Rapor Anak'),
        250,
        scrollable: find.byType(Scrollable).first,
      );
      expect(find.text('Lihat Rapor Anak'), findsOneWidget);

      // Scroll back up to child switcher & switch to Bagas Pratama (stu-2)
      await tester.scrollUntilVisible(
        child2Chip,
        -250,
        scrollable: find.byType(Scrollable).first,
      );
      await tester.tap(child2Chip);
      await tester.pumpAndSettle();

      expect(requestedStudentIds, [null, 'stu-2']);

      await tester.scrollUntilVisible(
        find.text('Observasi Ekosistem Kolam'),
        250,
        scrollable: find.byType(Scrollable).first,
      );
      expect(find.text('Observasi Ekosistem Kolam'), findsOneWidget);
      expect(find.text('Latihan Persamaan Garis'), findsNothing);
      expect(tester.takeException(), isNull);
    });
  });
}

class _FakeTokenStorage implements TokenStorage {
  _FakeTokenStorage([Map<String, String>? initial])
      : _store = Map<String, String>.from(initial ?? const {});

  final Map<String, String> _store;

  @override
  Future<void> delete(String key) async {
    _store.remove(key);
  }

  @override
  Future<String?> read(String key) async => _store[key];

  @override
  Future<void> write(String key, String value) async {
    _store[key] = value;
  }
}
