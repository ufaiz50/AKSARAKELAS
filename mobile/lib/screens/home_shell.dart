import 'package:flutter/material.dart';

import '../core/api_client.dart';
import '../core/app_session.dart';
import '../widgets/common.dart';
import '../widgets/kai_widgets.dart';
import '../widgets/term_widgets.dart';
import 'admin_menus_screen.dart';
import 'class_workspace_screen.dart';
import 'dashboard_tab.dart';
import 'lms_classrooms_screen.dart';
import 'profile_teachers_tab.dart';
import 'reports_tab.dart';
import 'schedules_screen.dart';
import 'workspace/evidence_view.dart';

class _ShellDestination {
  const _ShellDestination({
    required this.navItem,
    required this.headerTitle,
    required this.builder,
    this.isWorkspace = false,
  });

  final KaiNavItem navItem;
  final String headerTitle;
  final Widget Function(String termKey) builder;
  final bool isWorkspace;
}

class HomeShell extends StatefulWidget {
  const HomeShell({super.key, this.skipBootstrap = false});

  final bool skipBootstrap;

  @override
  State<HomeShell> createState() => _HomeShellState();
}

class _HomeShellState extends State<HomeShell> {
  String _userKey = '';

  String _currentKey() => '${apiClient.user?.id}|${apiClient.isImpersonating}';

  @override
  void initState() {
    super.initState();
    _userKey = _currentKey();
    apiClient.addListener(_onAuthChanged);
    if (!widget.skipBootstrap) {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        appSession.reset();
        appSession.bootstrap();
      });
    }
  }

  @override
  void dispose() {
    apiClient.removeListener(_onAuthChanged);
    super.dispose();
  }

  /// Mulai ulang data saat pengguna berganti (mulai/akhiri pendampingan).
  void _onAuthChanged() {
    if (!apiClient.isLoggedIn) {
      clearEvidenceImageCache();
      return;
    }
    final next = _currentKey();
    if (next != _userKey) {
      _userKey = next;
      clearEvidenceImageCache();
      appSession.reset();
      appSession.bootstrap();
    }
  }

  List<_ShellDestination> _destinationsForCurrentRole() {
    final dash = _ShellDestination(
      navItem:
          const KaiNavItem('Beranda', Icons.home_outlined, Icons.home_rounded),
      headerTitle: 'Beranda',
      builder: (key) => DashboardTab(key: ValueKey('dash-$key')),
    );
    final workspace = _ShellDestination(
      navItem: const KaiNavItem(
          'Penilaian', Icons.edit_note_outlined, Icons.edit_note_rounded),
      headerTitle: 'Input Penilaian',
      builder: (key) => ClassPickerOrWorkspace(key: ValueKey('ws-$key')),
      isWorkspace: true,
    );
    final schedules = _ShellDestination(
      navItem: const KaiNavItem('Jadwal', Icons.calendar_today_outlined,
          Icons.calendar_today_rounded),
      headerTitle: 'Jadwal Pelajaran',
      builder: (key) => SchedulesTab(key: ValueKey('sched-$key')),
    );
    final reports = _ShellDestination(
      navItem: const KaiNavItem('Rapor', Icons.picture_as_pdf_outlined,
          Icons.picture_as_pdf_rounded),
      headerTitle: apiClient.isSiswa
          ? 'Rapor Saya'
          : apiClient.isOrangTua
              ? 'Rapor Anak'
              : 'Cetak Rapor',
      builder: (key) => ReportsTab(key: ValueKey('rep-$key')),
    );
    final adminMenus = _ShellDestination(
      navItem: const KaiNavItem(
          'Menu Admin', Icons.grid_view_outlined, Icons.grid_view_rounded),
      headerTitle: 'Menu Admin',
      builder: (key) => AdminMenusTab(key: ValueKey('menu-$key')),
    );
    final students = _ShellDestination(
      navItem: const KaiNavItem(
          'Siswa', Icons.groups_2_outlined, Icons.groups_2_rounded),
      headerTitle: 'Data Siswa',
      builder: (key) => StudentsTab(key: ValueKey('stu-$key')),
    );
    final lmsClassrooms = _ShellDestination(
      navItem: const KaiNavItem(
          'Kelas', Icons.menu_book_outlined, Icons.menu_book_rounded),
      headerTitle: 'Kelas Virtual',
      builder: (key) => LmsClassroomsTab(key: ValueKey('lms-$key')),
    );
    final account = _ShellDestination(
      navItem: const KaiNavItem(
          'Akun', Icons.person_outline_rounded, Icons.person_rounded),
      headerTitle: 'Akun',
      builder: (_) =>
          ProfileTeachersTab(key: ValueKey('prof-${apiClient.user?.id}')),
    );

    if (apiClient.isTokenSession) {
      return [lmsClassrooms, schedules];
    }
    if (apiClient.isAdminLike) {
      return [dash, workspace, reports, adminMenus, account];
    }
    if (apiClient.isKepsek) {
      return [dash, lmsClassrooms, reports, students, account];
    }
    if (apiClient.isSiswa || apiClient.isOrangTua) {
      return [dash, lmsClassrooms, schedules, reports, account];
    }
    // wali_kelas & guru_mapel (workspace stays index 1, reports stays 2, account stays 4)
    return [dash, workspace, reports, lmsClassrooms, account];
  }

  bool get _canExit => appSession.tab.value == 0;

  void _handleBack(List<_ShellDestination> destinations) {
    final currentTab = appSession.tab.value.clamp(0, destinations.length - 1);
    if (destinations[currentTab].isWorkspace && appSession.openClass != null) {
      appSession.closeWorkspace();
      return;
    }
    if (currentTab != 0) {
      appSession.tab.value = 0;
    }
  }

  Future<void> _stopImpersonation() async {
    try {
      await apiClient.stopImpersonation();
      if (mounted) showSnack(context, 'Kembali ke akun admin.');
    } on ApiException catch (e) {
      if (mounted) showSnack(context, e.message, error: true);
    }
  }

  @override
  Widget build(BuildContext context) {
    return ListenableBuilder(
      listenable: Listenable.merge([apiClient, appSession, appSession.tab]),
      builder: (context, _) {
        final destinations = _destinationsForCurrentRole();
        final tab = appSession.tab.value.clamp(0, destinations.length - 1);
        final key = appSession.termKey;
        final isWide = MediaQuery.sizeOf(context).width >= 600;
        final navItems = destinations.map((d) => d.navItem).toList();
        final showSubBanner =
            !apiClient.isSiswa && !apiClient.isOrangTua;

        final mainContent = Column(children: [
          if (tab != 0 || apiClient.isTokenSession)
            _CompactHeader(title: destinations[tab].headerTitle),
          if (apiClient.isTokenSession && apiClient.studentSession != null)
            _StudentTokenSessionBanner(
              meta: apiClient.studentSession!,
              onExit: () => apiClient.logout(),
            ),
          if (apiClient.isImpersonating)
            SafeArea(
                top: tab == 0,
                bottom: false,
                child: _ImpersonationBanner(onBack: _stopImpersonation)),
          if (showSubBanner && appSession.isSubscriptionExpired)
            SafeArea(
                top: tab == 0 && !apiClient.isImpersonating,
                bottom: false,
                child: _SubscriptionExpiredBanner(
                  onRenew: () => openWhatsAppSubscriptionRenew(context),
                ))
          else if (showSubBanner && appSession.isSubscriptionGrace)
            SafeArea(
                top: tab == 0 && !apiClient.isImpersonating,
                bottom: false,
                child: _SubscriptionGraceBanner(
                  graceLabel: appSession.subscriptionGraceUntil != null
                      ? appSession.subscriptionGraceLabel
                      : null,
                  onRenew: () => openWhatsAppSubscriptionRenew(context),
                )),
          if (appSession.loading && appSession.classes.isEmpty)
            const LinearProgressIndicator(minHeight: 2),
          Expanded(
            child: appSession.error != null && appSession.classes.isEmpty
                ? ErrorState(
                    message: appSession.error!,
                    onRetry: appSession.bootstrap)
                : IndexedStack(
                    index: tab,
                    children: [
                      for (final dest in destinations) dest.builder(key),
                    ],
                  ),
          ),
        ]);
        return PopScope(
          canPop: _canExit,
          onPopInvokedWithResult: (didPop, _) {
            if (!didPop) _handleBack(destinations);
          },
          child: Scaffold(
            backgroundColor: AppColors.slate50,
            body: isWide
                ? Row(children: [
                    SafeArea(
                      right: false,
                      child: NavigationRail(
                        selectedIndex: tab,
                        onDestinationSelected: (i) => appSession.tab.value = i,
                        labelType: NavigationRailLabelType.all,
                        backgroundColor: Colors.white,
                        indicatorColor: const Color(0xFFD1FAE5),
                        selectedIconTheme:
                            const IconThemeData(color: AppColors.emeraldDeep),
                        unselectedIconTheme:
                            const IconThemeData(color: AppColors.slate500),
                        selectedLabelTextStyle: const TextStyle(
                          fontSize: 11.5,
                          fontWeight: FontWeight.w800,
                          color: AppColors.emeraldDeep,
                        ),
                        unselectedLabelTextStyle: const TextStyle(
                          fontSize: 11,
                          fontWeight: FontWeight.w600,
                          color: AppColors.slate500,
                        ),
                        destinations: [
                          for (final item in navItems)
                            NavigationRailDestination(
                              icon: Icon(item.icon),
                              selectedIcon: Icon(item.selectedIcon),
                              label: Text(item.label),
                            ),
                        ],
                      ),
                    ),
                    const VerticalDivider(
                        width: 1, thickness: 1, color: AppColors.slate200),
                    Expanded(child: mainContent),
                  ])
                : mainContent,
            bottomNavigationBar: isWide
                ? null
                : KaiBottomBar(
                    index: tab,
                    items: navItems,
                    onChanged: (i) => appSession.tab.value = i,
                  ),
          ),
        );
      },
    );
  }
}

/// Header emerald ringkas untuk tab selain Beranda: judul + chip periode.
class _CompactHeader extends StatelessWidget {
  const _CompactHeader({required this.title});

  final String title;

  Widget _chip(BuildContext context,
      {required IconData icon,
      required String text,
      required VoidCallback? onTap}) {
    return InkWell(
      borderRadius: BorderRadius.circular(20),
      onTap: onTap,
      child: Container(
        constraints: const BoxConstraints(minHeight: 36),
        padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 7),
        decoration: BoxDecoration(
          color: Colors.white.withValues(alpha: 0.18),
          borderRadius: BorderRadius.circular(20),
          border: Border.all(color: Colors.white.withValues(alpha: 0.35)),
        ),
        child: Row(mainAxisSize: MainAxisSize.min, children: [
          Icon(icon, size: 14, color: Colors.white),
          const SizedBox(width: 5),
          ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 160),
            child: Text(text,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: const TextStyle(
                    fontSize: 11.5,
                    fontWeight: FontWeight.w800,
                    color: Colors.white)),
          ),
          if (onTap != null) ...[
            const SizedBox(width: 3),
            const Icon(Icons.keyboard_arrow_down_rounded,
                size: 16, color: Colors.white),
          ],
        ]),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final s = appSession;
    final top = MediaQuery.of(context).padding.top;
    final sem = s.semesterObj;
    final school = s.schoolName;
    final jenjang = s.schoolJenjang;
    return Container(
      padding: EdgeInsets.fromLTRB(14, top + 8, 14, 14),
      decoration: const BoxDecoration(
        gradient: heroGradient,
        borderRadius: BorderRadius.vertical(bottom: Radius.circular(24)),
        boxShadow: [
          BoxShadow(
              color: Color(0x26059669), blurRadius: 12, offset: Offset(0, 4))
        ],
      ),
      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        Row(children: [
          const BrandLogo(size: 34, radius: 11),
          const SizedBox(width: 10),
          Expanded(
            child: Text(title,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: const TextStyle(
                    fontSize: 18,
                    fontWeight: FontWeight.w800,
                    color: Colors.white)),
          ),
          if (jenjang.isNotEmpty)
            Container(
              padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 4),
              decoration: BoxDecoration(
                color: Colors.white.withValues(alpha: 0.2),
                borderRadius: BorderRadius.circular(8),
              ),
              child: Text(
                jenjang,
                style: const TextStyle(
                  fontSize: 11,
                  fontWeight: FontWeight.w800,
                  color: Colors.white,
                ),
              ),
            ),
        ]),
        if (!apiClient.isTokenSession) ...[
          const SizedBox(height: 10),
          Wrap(spacing: 6, runSpacing: 6, children: [
            if (school.isNotEmpty)
              _chip(context,
                  icon: Icons.school_rounded,
                  text: school,
                  onTap: canSwitchSchool ? () => pickSchool(context) : null),
            _chip(context,
                icon: Icons.calendar_month_rounded,
                text: s.yearLabel.isEmpty ? 'Tahun ajaran' : s.yearLabel,
                onTap: () => pickYear(context)),
            _chip(context,
                icon: Icons.layers_rounded,
                text: sem == null ? 'Semester' : semesterLabel(sem),
                onTap: () => pickSemester(context)),
          ]),
        ],
      ]),
    );
  }
}

class _SubscriptionExpiredBanner extends StatelessWidget {
  const _SubscriptionExpiredBanner({required this.onRenew});

  final VoidCallback onRenew;

  @override
  Widget build(BuildContext context) {
    return Material(
      color: const Color(0xFFFFF1F2),
      child: Container(
        width: double.infinity,
        padding: const EdgeInsets.fromLTRB(14, 8, 8, 8),
        decoration: const BoxDecoration(
          border: Border(bottom: BorderSide(color: Color(0xFFFECDD3))),
        ),
        child: Row(children: [
          const Icon(Icons.warning_amber_rounded,
              size: 18, color: Color(0xFF9F1239)),
          const SizedBox(width: 8),
          const Expanded(
            child: Text(
              'Masa aktif langganan sekolah telah berakhir (Mode Baca Saja)',
              style: TextStyle(
                fontSize: 12,
                fontWeight: FontWeight.w700,
                color: Color(0xFF9F1239),
              ),
            ),
          ),
          TextButton(
            style: TextButton.styleFrom(
              foregroundColor: const Color(0xFF9F1239),
              padding: const EdgeInsets.symmetric(horizontal: 10),
              minimumSize: const Size(48, 48),
            ),
            onPressed: onRenew,
            child: const Text(
              'Perpanjang',
              style: TextStyle(fontWeight: FontWeight.w800, fontSize: 12),
            ),
          ),
        ]),
      ),
    );
  }
}

class _SubscriptionGraceBanner extends StatelessWidget {
  const _SubscriptionGraceBanner({
    required this.graceLabel,
    required this.onRenew,
  });

  final String? graceLabel;
  final VoidCallback onRenew;

  @override
  Widget build(BuildContext context) {
    final text = graceLabel != null
        ? 'Masa aktif berakhir. Masa Tenggang s.d. $graceLabel — data masih bisa diisi, segera perpanjang.'
        : 'Masa aktif berakhir. Sekolah dalam Masa Tenggang — data masih bisa diisi, segera perpanjang.';
    return Material(
      color: const Color(0xFFFFFBEB),
      child: Container(
        width: double.infinity,
        padding: const EdgeInsets.fromLTRB(14, 8, 8, 8),
        decoration: const BoxDecoration(
          border: Border(bottom: BorderSide(color: Color(0xFFFDE68A))),
        ),
        child: Row(children: [
          const Icon(Icons.schedule_rounded,
              size: 18, color: Color(0xFF92400E)),
          const SizedBox(width: 8),
          Expanded(
            child: Text(
              text,
              style: const TextStyle(
                fontSize: 12,
                fontWeight: FontWeight.w700,
                color: Color(0xFF92400E),
              ),
            ),
          ),
          TextButton(
            style: TextButton.styleFrom(
              foregroundColor: const Color(0xFF92400E),
              padding: const EdgeInsets.symmetric(horizontal: 10),
              minimumSize: const Size(48, 48),
            ),
            onPressed: onRenew,
            child: const Text(
              'Perpanjang',
              style: TextStyle(fontWeight: FontWeight.w800, fontSize: 12),
            ),
          ),
        ]),
      ),
    );
  }
}

class _ImpersonationBanner extends StatelessWidget {
  const _ImpersonationBanner({required this.onBack});

  final VoidCallback onBack;

  @override
  Widget build(BuildContext context) {
    final name = apiClient.impersonatedUserName;
    return Material(
      color: const Color(0xFFFEF3C7),
      child: Container(
        width: double.infinity,
        padding: const EdgeInsets.fromLTRB(14, 8, 8, 8),
        decoration: const BoxDecoration(
            border: Border(bottom: BorderSide(color: Color(0xFFFCD34D)))),
        child: Row(children: [
          const Icon(Icons.supervisor_account,
              size: 20, color: Color(0xFF92400E)),
          const SizedBox(width: 8),
          Expanded(
            child: Text(
              'Mode Pendampingan: Masuk sebagai ${name.isEmpty ? apiClient.roleLabel : name}',
              style: const TextStyle(
                  fontSize: 12.5,
                  fontWeight: FontWeight.w700,
                  color: Color(0xFF78350F)),
            ),
          ),
          TextButton(
            style: TextButton.styleFrom(
              foregroundColor: const Color(0xFF78350F),
              padding: const EdgeInsets.symmetric(horizontal: 10),
              minimumSize: const Size(48, 48),
            ),
            onPressed: onBack,
            child: const Text('Kembali ke Admin',
                style: TextStyle(fontWeight: FontWeight.w800, fontSize: 12.5)),
          ),
        ]),
      ),
    );
  }
}

class _StudentTokenSessionBanner extends StatelessWidget {
  const _StudentTokenSessionBanner({
    required this.meta,
    required this.onExit,
  });

  final StudentSessionMeta meta;
  final VoidCallback onExit;

  @override
  Widget build(BuildContext context) {
    return Material(
      color: const Color(0xFFEEF2FF),
      child: Container(
        width: double.infinity,
        padding: const EdgeInsets.fromLTRB(14, 6, 8, 6),
        decoration: const BoxDecoration(
          border: Border(bottom: BorderSide(color: Color(0xFFC7D2FE))),
        ),
        child: Row(
          children: [
            const Icon(Icons.key_rounded, size: 18, color: AppColors.indigo),
            const SizedBox(width: 8),
            Expanded(
              child: Text(
                '${meta.studentName} · ${meta.sessionTitle}',
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: const TextStyle(
                  fontSize: 12,
                  fontWeight: FontWeight.w700,
                  color: Color(0xFF312E81),
                ),
              ),
            ),
            TextButton(
              style: TextButton.styleFrom(
                foregroundColor: const Color(0xFF312E81),
                minimumSize: const Size(48, 48),
              ),
              onPressed: onExit,
              child: const Text(
                'Keluar Sesi',
                style: TextStyle(fontWeight: FontWeight.w800, fontSize: 12),
              ),
            ),
          ],
        ),
      ),
    );
  }
}
