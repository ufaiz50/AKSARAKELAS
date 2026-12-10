import 'dart:convert';
import 'package:flutter/material.dart';
import 'package:url_launcher/url_launcher.dart';

import '../core/api_client.dart';
import '../core/app_session.dart';
import '../core/app_version.dart';
import '../core/json_utils.dart';
import '../widgets/common.dart';
import '../widgets/kai_widgets.dart';
import 'edit_profile_screen.dart';

/// Membuka tautan WhatsApp untuk perpanjangan lisensi sekolah.
Future<void> openWhatsAppSubscriptionRenew(BuildContext context) async {
  final school =
      appSession.schoolName.isNotEmpty ? appSession.schoolName : 'Sekolah';
  final user = apiClient.user?.displayName ?? 'Pengguna';
  final plan = appSession.subscriptionPlan;
  final text = Uri.encodeComponent(
    'Halo Admin Aksara Kelas, saya $user dari $school ingin memperpanjang lisensi $plan Aksara Kelas.',
  );
  final uri = Uri.parse('https://wa.me/6281234567890?text=$text');
  try {
    if (await canLaunchUrl(uri)) {
      await launchUrl(uri, mode: LaunchMode.externalApplication);
    } else if (context.mounted) {
      showSnack(context, 'Tidak dapat membuka tautan WhatsApp', error: true);
    }
  } catch (_) {
    if (context.mounted) {
      showSnack(context, 'Gagal membuka WhatsApp', error: true);
    }
  }
}

/// Tab 4: Akun pengguna, edit profil, ubah kata sandi, FAQ, dan pendampingan guru.
class ProfileTeachersTab extends StatefulWidget {
  const ProfileTeachersTab({super.key});

  @override
  State<ProfileTeachersTab> createState() => _ProfileTeachersTabState();
}

class _ProfileTeachersTabState extends State<ProfileTeachersTab> {
  List<JsonMap> _teachers = [];
  bool _loading = false;
  String? _error;
  String _query = '';
  String? _busyId;

  bool get _canImpersonate =>
      apiClient.isAdminLike && !apiClient.isImpersonating;

  @override
  void initState() {
    super.initState();
    if (apiClient.isAdminLike) _loadTeachers();
  }

  Future<void> _loadTeachers() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final res = await apiClient.get('/teachers',
          query: {'offset': 0, 'limit': 200, ...appSession.schoolQuery});
      if (!mounted) return;
      final list = jList(res).where((t) {
        final norm = ApiClient.normalizeRole(jStr(t['role']));
        if (norm == 'super_admin') return false;
        if (!apiClient.isSuperAdmin && norm == 'admin') return false;
        return jStr(t['username']) != (apiClient.user?.username ?? '');
      }).toList();
      list.sort(
          (a, b) => _name(a).toLowerCase().compareTo(_name(b).toLowerCase()));
      setState(() => _teachers = list);
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  String _name(JsonMap t) {
    final n = jStr(t['nama_lengkap']).trim();
    return n.isNotEmpty ? n : jStr(t['username'], '-');
  }

  Future<void> _impersonate(JsonMap teacher) async {
    final name = _name(teacher);
    final ok = await confirmDialog(
      context,
      title: 'Masuk sebagai guru?',
      message:
          'Anda akan masuk sebagai $name untuk mendampingi. Semua perubahan tercatat atas nama pendampingan.',
      confirmLabel: 'Masuk',
    );
    if (!ok) return;
    setState(() => _busyId = entityId(teacher));
    try {
      await apiClient.startImpersonation(entityId(teacher), teacherName: name);
      if (mounted) showSnack(context, 'Mode pendampingan: $name');
    } on ApiException catch (e) {
      if (mounted) showSnack(context, e.message, error: true);
    } finally {
      if (mounted) setState(() => _busyId = null);
    }
  }

  Future<void> _changePassword() async {
    final curCtrl = TextEditingController();
    final newCtrl = TextEditingController();
    final confCtrl = TextEditingController();
    final formKey = GlobalKey<FormState>();

    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('Ubah Kata Sandi',
            style: TextStyle(fontWeight: FontWeight.w800, fontSize: 17)),
        content: Form(
          key: formKey,
          child: Column(mainAxisSize: MainAxisSize.min, children: [
            TextFormField(
              controller: curCtrl,
              obscureText: true,
              decoration: const InputDecoration(labelText: 'Kata Sandi Saat Ini'),
              validator: (v) => v == null || v.isEmpty ? 'Wajib diisi' : null,
            ),
            const SizedBox(height: 10),
            TextFormField(
              controller: newCtrl,
              obscureText: true,
              decoration: const InputDecoration(labelText: 'Kata Sandi Baru (min. 6 char)'),
              validator: (v) => v == null || v.length < 6 ? 'Minimal 6 karakter' : null,
            ),
            const SizedBox(height: 10),
            TextFormField(
              controller: confCtrl,
              obscureText: true,
              decoration: const InputDecoration(labelText: 'Konfirmasi Kata Sandi Baru'),
              validator: (v) => v != newCtrl.text ? 'Kata sandi konfirmasi tidak cocok' : null,
            ),
          ]),
        ),
        actions: [
          TextButton(onPressed: () => Navigator.of(ctx).pop(false), child: const Text('Batal')),
          FilledButton(
            onPressed: () {
              if (formKey.currentState?.validate() ?? false) {
                Navigator.of(ctx).pop(true);
              }
            },
            child: const Text('Ubah'),
          ),
        ],
      ),
    );

    if (ok != true) return;
    try {
      await apiClient.put('/me', body: {
        'current_password': curCtrl.text,
        'new_password': newCtrl.text,
      });
      if (mounted) showSnack(context, 'Kata sandi berhasil diubah');
    } on ApiException catch (e) {
      if (mounted) showSnack(context, e.message, error: true);
    } catch (_) {
      if (mounted) showSnack(context, 'Gagal mengubah kata sandi', error: true);
    }
  }

  void _showFaq() {
    showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      showDragHandle: true,
      backgroundColor: Colors.white,
      shape: const RoundedRectangleBorder(borderRadius: BorderRadius.vertical(top: Radius.circular(24))),
      builder: (ctx) => DraggableScrollableSheet(
        initialChildSize: 0.7,
        maxChildSize: 0.9,
        expand: false,
        builder: (_, scroll) => ListView(
          controller: scroll,
          padding: const EdgeInsets.fromLTRB(20, 0, 20, 24),
          children: const [
            Text('Tanya Jawab (FAQ)', style: TextStyle(fontSize: 18, fontWeight: FontWeight.w800)),
            SizedBox(height: 14),
            _FaqItem('Bagaimana cara input nilai siswa?',
                'Buka tab Penilaian, pilih mata pelajaran/elemen kurikulum, lalu beri nilai menggunakan tombol BB, MB, BSH, atau BSB per indikator.'),
            _FaqItem('Apa arti skala BB, MB, BSH, dan BSB?',
                'BB: Belum Berkembang, MB: Mulai Berkembang, BSH: Berkembang Sesuai Harapan, BSB: Berkembang Sangat Baik.'),
            _FaqItem('Bagaimana cara cetak atau kirim rapor ke WhatsApp?',
                'Buka tab Rapor, pilih siswa, lalu ketuk tombol "PDF" atau "Word" untuk mengunduh file rapor ke perangkat.'),
            _FaqItem('Bagaimana jika salah simpan narasi?',
                'Buka tab Penilaian > Narasi Perkembangan, ketuk tombol "Kembalikan ke Default" di samping Simpan Narasi untuk mengembalikan ke teks otomatis nilai indikator.'),
            _FaqItem('Apa fungsi Mode Pendampingan?',
                'Admin dapat masuk sebagai akun guru untuk membantu menyelesaikan pengisian rapor tanpa perlu meminta kata sandi guru.'),
          ],
        ),
      ),
    );
  }

  Future<void> _openWhatsAppHelp() async {
    final school = appSession.schoolName.isNotEmpty ? appSession.schoolName : 'Sekolah';
    final user = apiClient.user?.displayName ?? 'Pengguna';
    final text = Uri.encodeComponent(
      'Halo Tim Support Aksara Kelas, saya $user dari $school ingin bertanya terkait aplikasi Aksara Kelas.',
    );
    final uri = Uri.parse('https://wa.me/6281234567890?text=$text');
    try {
      if (await canLaunchUrl(uri)) {
        await launchUrl(uri, mode: LaunchMode.externalApplication);
      } else {
        if (mounted) showSnack(context, 'Tidak dapat membuka tautan WhatsApp', error: true);
      }
    } catch (_) {
      if (mounted) showSnack(context, 'Gagal membuka WhatsApp', error: true);
    }
  }

  Future<void> _openPrivacyPolicy() async {
    final uri = Uri.parse('https://aksarakelas.my.id/privacy-policy');
    try {
      if (await canLaunchUrl(uri)) {
        final launched =
            await launchUrl(uri, mode: LaunchMode.externalApplication);
        if (!launched && mounted) {
          showSnack(context, 'Tidak dapat membuka Kebijakan Privasi', error: true);
        }
      } else if (mounted) {
        showSnack(context, 'Tidak dapat membuka Kebijakan Privasi', error: true);
      }
    } catch (_) {
      if (mounted) {
        showSnack(context, 'Gagal membuka Kebijakan Privasi', error: true);
      }
    }
  }

  Future<void> _openWhatsAppRenew() => openWhatsAppSubscriptionRenew(context);

  Future<void> _logout() async {
    final ok = await confirmDialog(context,
        title: 'Keluar?',
        message: 'Anda perlu masuk kembali untuk menggunakan aplikasi.',
        confirmLabel: 'Keluar');
    if (!ok) return;
    appSession.reset();
    await apiClient.logout();
  }

  String _roleLabel(String role) => ApiClient.roleLabelFor(role);

  Widget _menuTile({
    required IconData icon,
    required String title,
    required String subtitle,
    required VoidCallback onTap,
    Color? iconColor,
  }) {
    return InkWell(
      borderRadius: BorderRadius.circular(16),
      onTap: onTap,
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
        child: Row(children: [
          Container(
            width: 40,
            height: 40,
            decoration: BoxDecoration(
              color: (iconColor ?? AppColors.emerald).withValues(alpha: 0.12),
              borderRadius: BorderRadius.circular(12),
            ),
            child: Icon(icon, color: iconColor ?? AppColors.emerald, size: 22),
          ),
          const SizedBox(width: 14),
          Expanded(
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Text(title, style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 14.5, color: AppColors.slate900)),
              const SizedBox(height: 2),
              Text(subtitle, style: const TextStyle(fontSize: 12, color: AppColors.slate500)),
            ]),
          ),
          const Icon(Icons.chevron_right_rounded, color: AppColors.slate400),
        ]),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final user = apiClient.user;
    final q = _query.trim().toLowerCase();
    final filtered = q.isEmpty
        ? _teachers
        : _teachers
            .where((t) =>
                _name(t).toLowerCase().contains(q) ||
                jStr(t['username']).toLowerCase().contains(q))
            .toList();

    final showSubscriptionCard = !apiClient.isSiswa &&
        !apiClient.isOrangTua &&
        (apiClient.isOversight || appSession.hasSubscriptionInfo);

    return RefreshIndicator(
      onRefresh: () async {
        await apiClient.loadMe();
        await appSession.refreshSchoolData();
        if (apiClient.isAdminLike) await _loadTeachers();
      },
      child: ListView(
        physics: const AlwaysScrollableScrollPhysics(),
        padding: const EdgeInsets.fromLTRB(14, 14, 14, 36),
        children: [
          _IdCard(roleLabel: _roleLabel(user?.role ?? '')),
          const SizedBox(height: 16),

          // Status Lisensi Sekolah (disembunyikan bagi siswa/orang_tua dan bila SEC-08 mengosongkan info billing)
          if (showSubscriptionCard) ...[
            const SectionTitle('Status Lisensi Sekolah'),
            const SizedBox(height: 8),
            _SubscriptionStatusCard(onRenew: _openWhatsAppRenew),
            const SizedBox(height: 18),
          ],

          // Menu Akun Saya
          const SectionTitle('Pengaturan Akun'),
          const SizedBox(height: 8),
          SoftCard(
            padding: const EdgeInsets.symmetric(vertical: 4),
            child: Column(children: [
              _menuTile(
                icon: Icons.person_rounded,
                title: 'Edit Profil & Biodata Diri',
                subtitle: 'Ubah nama lengkap, kontak, dan foto profil',
                onTap: () async {
                  final updated = await Navigator.of(context).push<bool>(
                    MaterialPageRoute(builder: (_) => const EditProfileScreen()),
                  );
                  if (updated == true && mounted) setState(() {});
                },
              ),
              const Divider(height: 1, indent: 68),
              _menuTile(
                icon: Icons.lock_rounded,
                iconColor: AppColors.indigo,
                title: 'Ubah Kata Sandi',
                subtitle: 'Perbarui kata sandi akun Anda secara aman',
                onTap: _changePassword,
              ),
            ]),
          ),
          const SizedBox(height: 18),

          // Informasi & Bantuan
          const SectionTitle('Bantuan & FAQ'),
          const SizedBox(height: 8),
          SoftCard(
            padding: const EdgeInsets.symmetric(vertical: 4),
            child: Column(children: [
              _menuTile(
                icon: Icons.quiz_rounded,
                iconColor: AppColors.coral,
                title: 'Tanya Jawab (FAQ)',
                subtitle: 'Pertanyaan umum seputar pengisian rapor',
                onTap: _showFaq,
              ),
              const Divider(height: 1, indent: 68),
              _menuTile(
                icon: Icons.chat_rounded,
                iconColor: const Color(0xFF25D366),
                title: 'Bantuan WhatsApp',
                subtitle: 'Hubungi pengembang atau operator via WhatsApp',
                onTap: _openWhatsAppHelp,
              ),
              const Divider(height: 1, indent: 68),
              _menuTile(
                icon: Icons.privacy_tip_rounded,
                iconColor: AppColors.indigo,
                title: 'Kebijakan Privasi',
                subtitle: 'Perlindungan data, izin kamera & penghapusan akun',
                onTap: _openPrivacyPolicy,
              ),
            ]),
          ),

          if (apiClient.isAdminLike) ...[
            const SizedBox(height: 20),
            Row(children: [
              const Expanded(
                  child: SectionTitle('Daftar Guru (Mode Pendampingan)')),
              if (_loading)
                const SizedBox(
                    width: 18,
                    height: 18,
                    child: CircularProgressIndicator(strokeWidth: 2)),
            ]),
            const SizedBox(height: 8),
            if (apiClient.isImpersonating)
              const InfoBanner(
                  message:
                      'Anda sedang dalam mode pendampingan. Kembali ke admin untuk memilih guru lain.',
                  icon: Icons.supervisor_account),
            TextField(
              onChanged: (v) => setState(() => _query = v),
              decoration: const InputDecoration(
                  hintText: 'Cari nama guru...',
                  prefixIcon: Icon(Icons.search),
                  isDense: true),
            ),
            const SizedBox(height: 10),
            if (_error != null)
              InfoBanner(
                  message: _error!, icon: Icons.cloud_off, tone: toneRose)
            else if (!_loading && filtered.isEmpty)
              const Padding(
                padding: EdgeInsets.symmetric(vertical: 20),
                child: Center(
                    child: Text('Tidak ada guru ditemukan.',
                        style: TextStyle(color: AppColors.slate500))),
              ),
            for (final t in filtered)
              Padding(
                padding: const EdgeInsets.only(bottom: 8),
                child: SoftCard(
                  padding: const EdgeInsets.fromLTRB(12, 10, 10, 10),
                  child: Row(children: [
                    CircleAvatar(
                      radius: 20,
                      backgroundColor: const Color(0xFFEEF2FF),
                      child: Text(_name(t).characters.first.toUpperCase(),
                          style: const TextStyle(
                              fontWeight: FontWeight.w800,
                              color: AppColors.indigo)),
                    ),
                    const SizedBox(width: 10),
                    Expanded(
                      child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Text(_name(t),
                                style: const TextStyle(
                                    fontWeight: FontWeight.w700, fontSize: 14)),
                            Text('@${jStr(t['username'])}',
                                style: const TextStyle(
                                    fontSize: 12, color: AppColors.slate500)),
                          ]),
                    ),
                    _busyId == entityId(t)
                        ? const Padding(
                            padding: EdgeInsets.all(10),
                            child: SizedBox(
                                width: 20,
                                height: 20,
                                child:
                                    CircularProgressIndicator(strokeWidth: 2)))
                        : FilledButton.tonal(
                            style: FilledButton.styleFrom(
                                minimumSize: const Size(0, 40),
                                padding:
                                    const EdgeInsets.symmetric(horizontal: 12)),
                            onPressed: _canImpersonate && _busyId == null
                                ? () => _impersonate(t)
                                : null,
                            child: const Text('Masuk Sebagai',
                                style: TextStyle(
                                    fontSize: 12.5,
                                    fontWeight: FontWeight.w700)),
                          ),
                  ]),
                ),
              ),
          ],
          const SizedBox(height: 24),
          OutlinedButton.icon(
            style: OutlinedButton.styleFrom(
                minimumSize: const Size(0, 48),
                foregroundColor: const Color(0xFFBE123C),
                side: const BorderSide(color: Color(0xFFFECDD3))),
            onPressed: _logout,
            icon: const Icon(Icons.logout),
            label: const Text('Keluar dari Akun', style: TextStyle(fontWeight: FontWeight.w700)),
          ),
          const SizedBox(height: 14),
          const Center(
            child: AppVersionText(
              prefix: 'Versi Aplikasi · ',
              textAlign: TextAlign.center,
              style: TextStyle(
                fontSize: 11.5,
                fontWeight: FontWeight.w600,
                color: AppColors.slate400,
              ),
            ),
          ),
          const SizedBox(height: 12),
        ],
      ),
    );
  }
}

class _SubscriptionStatusCard extends StatelessWidget {
  const _SubscriptionStatusCard({required this.onRenew});

  final VoidCallback onRenew;

  @override
  Widget build(BuildContext context) {
    final s = appSession;
    final status = s.effectiveSubscriptionStatus;
    final expired = s.isSubscriptionExpired;
    final grace = s.isSubscriptionGrace;
    final exp = s.subscriptionExpiresAt;
    final graceUntil = s.subscriptionGraceUntil;
    final plan = s.subscriptionPlan;

    final String statusLabel;
    final ChipTone statusTone;
    final IconData statusIcon;
    if (expired) {
      statusLabel = 'Kedaluwarsa';
      statusTone = toneRose;
      statusIcon = Icons.warning_amber_rounded;
    } else if (grace) {
      statusLabel = 'Masa Tenggang';
      statusTone = toneAmber;
      statusIcon = Icons.schedule_rounded;
    } else if (status == 'trial') {
      statusLabel = 'Uji Coba';
      statusTone = toneSky;
      statusIcon = Icons.verified_user_rounded;
    } else if (status == 'active' || exp != null) {
      statusLabel = 'Aktif';
      statusTone = toneEmerald;
      statusIcon = Icons.verified_user_rounded;
    } else {
      statusLabel = 'Belum Diatur';
      statusTone = toneNeutral;
      statusIcon = Icons.verified_user_rounded;
    }

    final expiryText = s.subscriptionExpiresLabel;
    final graceText = s.subscriptionGraceLabel;

    return SoftCard(
      padding: const EdgeInsets.all(14),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(children: [
            Container(
              width: 40,
              height: 40,
              decoration: BoxDecoration(
                color: statusTone.background,
                borderRadius: BorderRadius.circular(12),
                border: Border.all(color: statusTone.border),
              ),
              child: Icon(
                statusIcon,
                color: statusTone.foreground,
                size: 22,
              ),
            ),
            const SizedBox(width: 12),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    plan,
                    style: const TextStyle(
                      fontWeight: FontWeight.w800,
                      fontSize: 14.5,
                      color: AppColors.slate900,
                    ),
                  ),
                  const SizedBox(height: 2),
                  Text(
                    'Berlaku s.d. $expiryText',
                    style: const TextStyle(
                      fontSize: 12,
                      fontWeight: FontWeight.w600,
                      color: AppColors.slate500,
                    ),
                  ),
                  if (grace || graceUntil != null) ...[
                    const SizedBox(height: 2),
                    Text(
                      'Batas Masa Tenggang: $graceText',
                      style: TextStyle(
                        fontSize: 12,
                        fontWeight: grace ? FontWeight.w700 : FontWeight.w600,
                        color: grace ? toneAmber.foreground : AppColors.slate500,
                      ),
                    ),
                  ],
                ],
              ),
            ),
            Pill(statusLabel, tone: statusTone),
          ]),
          if (expired) ...[
            const SizedBox(height: 10),
            Container(
              padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
              decoration: BoxDecoration(
                color: toneRose.background,
                borderRadius: BorderRadius.circular(12),
                border: Border.all(color: toneRose.border),
              ),
              child: Text(
                'Masa aktif langganan sekolah telah berakhir. Aplikasi saat ini dalam mode baca saja.',
                style: TextStyle(
                  fontSize: 12,
                  height: 1.35,
                  color: toneRose.foreground,
                  fontWeight: FontWeight.w600,
                ),
              ),
            ),
          ] else if (grace) ...[
            const SizedBox(height: 10),
            Container(
              padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
              decoration: BoxDecoration(
                color: toneAmber.background,
                borderRadius: BorderRadius.circular(12),
                border: Border.all(color: toneAmber.border),
              ),
              child: Text(
                graceUntil != null
                    ? 'Masa aktif langganan telah berakhir. Sekolah berada dalam Masa Tenggang s.d. $graceText. Data masih dapat diisi; segera perpanjang agar tidak berubah ke mode baca saja.'
                    : 'Masa aktif langganan telah berakhir. Sekolah berada dalam Masa Tenggang. Data masih dapat diisi; segera perpanjang agar tidak berubah ke mode baca saja.',
                style: TextStyle(
                  fontSize: 12,
                  height: 1.35,
                  color: toneAmber.foreground,
                  fontWeight: FontWeight.w600,
                ),
              ),
            ),
          ],
          const SizedBox(height: 12),
          FilledButton.icon(
            style: FilledButton.styleFrom(
              minimumSize: const Size(0, 44),
              backgroundColor: const Color(0xFF059669),
              foregroundColor: Colors.white,
              shape: RoundedRectangleBorder(
                borderRadius: BorderRadius.circular(12),
              ),
            ),
            onPressed: onRenew,
            icon: const Icon(Icons.chat_rounded, size: 18),
            label: const Text(
              'Perpanjang Lisensi via WhatsApp',
              style: TextStyle(fontWeight: FontWeight.w700, fontSize: 13),
            ),
          ),
        ],
      ),
    );
  }
}

class _FaqItem extends StatelessWidget {
  const _FaqItem(this.q, this.a);

  final String q;
  final String a;

  @override
  Widget build(BuildContext context) {
    return ExpansionTile(
      tilePadding: EdgeInsets.zero,
      title: Text(q, style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 14)),
      children: [
        Padding(
          padding: const EdgeInsets.only(bottom: 12),
          child: Text(a, style: const TextStyle(fontSize: 13, color: AppColors.slate600, height: 1.4)),
        ),
      ],
    );
  }
}

/// Kartu ID Digital Pendidik (gaya kartu anggota super-app).
class _IdCard extends StatelessWidget {
  const _IdCard({required this.roleLabel});

  final String roleLabel;

  Widget _badge(String text, {IconData? icon, bool strong = false}) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 5),
      decoration: BoxDecoration(
        color: strong
            ? Colors.white
            : Colors.white.withValues(alpha: 0.18),
        borderRadius: BorderRadius.circular(20),
        border: Border.all(
            color: strong
                ? Colors.white
                : Colors.white.withValues(alpha: 0.35)),
      ),
      child: Row(mainAxisSize: MainAxisSize.min, children: [
        if (icon != null) ...[
          Icon(icon,
              size: 13,
              color: strong ? AppColors.emeraldDeep : Colors.white),
          const SizedBox(width: 5),
        ],
        Flexible(
          child: Text(text,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                  fontSize: 11,
                  fontWeight: FontWeight.w800,
                  letterSpacing: 0.4,
                  color: strong ? AppColors.emeraldDeep : Colors.white)),
        ),
      ]),
    );
  }

  @override
  Widget build(BuildContext context) {
    final user = apiClient.user;
    final name = user?.displayName ?? '-';
    final username = user?.username ?? '-';
    final s = appSession;
    final school = s.schoolName.isEmpty ? 'Aksara Kelas' : s.schoolName;
    return Container(
      width: double.infinity,
      decoration: BoxDecoration(
        gradient: heroGradient,
        borderRadius: BorderRadius.circular(24),
        boxShadow: const [
          BoxShadow(
              color: Color(0x3D059669), blurRadius: 20, offset: Offset(0, 8))
        ],
      ),
      padding: const EdgeInsets.all(18),
      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        Row(mainAxisAlignment: MainAxisAlignment.spaceBetween, children: [
          Row(children: [
            const BrandLogo(size: 32, radius: 10),
            const SizedBox(width: 8),
            ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 190),
              child: Text(school,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: const TextStyle(
                      color: Colors.white,
                      fontWeight: FontWeight.w800,
                      fontSize: 13)),
            ),
          ]),
          _badge(roleLabel.toUpperCase(), strong: true),
        ]),
        const SizedBox(height: 18),
        Row(children: [
          CircleAvatar(
            radius: 26,
            backgroundColor: Colors.white,
            backgroundImage: (user?.avatar.isNotEmpty ?? false)
                ? MemoryImage(base64Decode(user!.avatar.split(',').last))
                : null,
            child: (user?.avatar.isEmpty ?? true)
                ? Text(initialsOf(name),
                    style: const TextStyle(
                        fontSize: 18,
                        fontWeight: FontWeight.w800,
                        color: AppColors.emeraldDeep))
                : null,
          ),
          const SizedBox(width: 14),
          Expanded(
            child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(name,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(
                          fontSize: 18,
                          fontWeight: FontWeight.w800,
                          color: Colors.white)),
                  const SizedBox(height: 2),
                  Text('@$username',
                      style: TextStyle(
                          fontSize: 12.5,
                          fontWeight: FontWeight.w600,
                          color: Colors.white.withValues(alpha: 0.82))),
                ]),
          ),
        ]),
        const SizedBox(height: 14),
        Wrap(spacing: 6, runSpacing: 6, children: [
          if (s.termReady)
            _badge('TA ${s.yearLabel} · Sem ${s.semesterNo}',
                icon: Icons.calendar_today_rounded),
          if (user?.nip.isNotEmpty ?? false)
            _badge('NIP: ${user!.nip}', icon: Icons.badge_outlined),
        ]),
      ]),
    );
  }
}
