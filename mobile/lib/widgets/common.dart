import 'package:flutter/material.dart';

export '../core/json_utils.dart' show formatIndoShortDate;

/// Palet Aksara Kelas: Terracotta & Kertas Gading untuk ekosistem SD–SMP–SMA.
class AppColors {
  // Primary Terracotta & Secondary Warm Ochre
  static const Color terracotta = Color(0xFFC2410C);
  static const Color terracottaDark = Color(0xFF9A3412);
  static const Color terracottaDeep = Color(0xFF7C2D12);
  static const Color terracottaLight = Color(0xFFEA580C);
  static const Color terracottaSoft = Color(0xFFFFF3EB);
  static const Color terracottaContainer = Color(0xFFFFEDD5);
  static const Color terracottaBorder = Color(0xFFFDBA74);
  static const Color ochre = Color(0xFFB45309);
  static const Color amber = Color(0xFFD97706);

  // Warm Ivory Paper & Stone Neutrals
  static const Color ivory = Color(0xFFFAF7F2);
  static const Color ivorySubtle = Color(0xFFF4EDE2);
  static const Color warmBorder = Color(0xFFE7DFD3);
  static const Color espresso = Color(0xFF1C1917);
  static const Color charcoal = Color(0xFF57534E);

  // Semantic Muted Forest Sage (status positif: Hadir, Tersimpan, Lulus, Aktif)
  static const Color sage = Color(0xFF15803D);
  static const Color sageDark = Color(0xFF166534);

  // Backwards-compatible brand aliases mapped to Terracotta & Warm Stone
  static const Color emerald = terracotta;
  static const Color emeraldDark = terracottaDark;
  static const Color emeraldDeep = terracottaDeep;
  static const Color emeraldLight = amber;
  static const Color coral = Color(0xFFEA580C);
  static const Color indigo = Color(0xFFB45309);
  static const Color slate50 = ivory;
  static const Color slate100 = ivorySubtle;
  static const Color slate200 = warmBorder;
  static const Color slate400 = Color(0xFFA8A29E);
  static const Color slate500 = Color(0xFF78716C);
  static const Color slate600 = charcoal;
  static const Color slate700 = Color(0xFF44403C);
  static const Color slate900 = espresso;
}

const LinearGradient heroGradient = LinearGradient(
  begin: Alignment.topLeft,
  end: Alignment.bottomRight,
  colors: [Color(0xFF7C2D12), Color(0xFFC2410C), Color(0xFFD97706)],
);

/// Lencana kecil transparan di atas gradient.
class GlassBadge extends StatelessWidget {
  const GlassBadge(this.text, {super.key, this.icon});

  final String text;
  final IconData? icon;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 5),
      decoration: BoxDecoration(
        color: Colors.white.withValues(alpha: 0.20),
        borderRadius: BorderRadius.circular(20),
        border: Border.all(color: Colors.white.withValues(alpha: 0.35)),
      ),
      child: Row(mainAxisSize: MainAxisSize.min, children: [
        if (icon != null) ...[
          Icon(icon, size: 13, color: Colors.white),
          const SizedBox(width: 5)
        ],
        Flexible(
            child: Text(text,
                overflow: TextOverflow.ellipsis,
                style: const TextStyle(
                    fontSize: 11.5,
                    fontWeight: FontWeight.w700,
                    color: Colors.white))),
      ]),
    );
  }
}

class ChipTone {
  const ChipTone(this.background, this.border, this.foreground);
  final Color background;
  final Color border;
  final Color foreground;
}

const ChipTone _toneBB =
    ChipTone(Color(0xFFFFF1F2), Color(0xFFFECDD3), Color(0xFF9F1239));
const ChipTone _toneMB =
    ChipTone(Color(0xFFFFFBEB), Color(0xFFFDE68A), Color(0xFF92400E));
const ChipTone _toneBSH =
    ChipTone(Color(0xFFF0F9FF), Color(0xFFBAE6FD), Color(0xFF075985));
const ChipTone _toneBSB =
    ChipTone(Color(0xFFECFDF5), Color(0xFFA7F3D0), Color(0xFF065F46));
const ChipTone _toneNeutral =
    ChipTone(Colors.white, AppColors.slate200, AppColors.slate700);
const List<ChipTone> _extraTones = [
  ChipTone(Color(0xFFEEF2FF), Color(0xFFC7D2FE), Color(0xFF3730A3)),
  ChipTone(Color(0xFFF5F3FF), Color(0xFFDDD6FE), Color(0xFF5B21B6)),
  ChipTone(Color(0xFFF0FDFA), Color(0xFF99F6E4), Color(0xFF115E59)),
];

/// Warna lembut per capaian: BB rose, MB amber, BSH sky, BSB emerald.
ChipTone toneForScore(String option, {int index = 0, int total = 4}) {
  final v = option.trim().toUpperCase();
  if (v.startsWith('BB') || v.startsWith('PERLU') || v == 'KURANG') {
    return _toneBB;
  }
  if (v.startsWith('MB') || v.startsWith('CUKUP')) return _toneMB;
  if (v.startsWith('BSH') || v == 'BAIK') return _toneBSH;
  if (v.startsWith('BSB') || v.startsWith('MAMPU') || v.startsWith('SANGAT')) {
    return _toneBSB;
  }
  if (total == 2) return index == 0 ? _toneBB : _toneBSB;
  if (total == 3) return [_toneMB, _toneBSH, _toneBSB][index.clamp(0, 2)];
  if (v.isEmpty) return _toneNeutral;
  return _extraTones[index % _extraTones.length];
}

void showSnack(BuildContext context, String message, {bool error = false}) {
  final messenger = ScaffoldMessenger.maybeOf(context);
  if (messenger == null) return;
  messenger
    ..hideCurrentSnackBar()
    ..showSnackBar(
      SnackBar(
        content: Text(message),
        behavior: SnackBarBehavior.floating,
        backgroundColor:
            error ? const Color(0xFF9F1239) : AppColors.espresso,
        duration: Duration(seconds: error ? 5 : 2),
      ),
    );
}

enum SaveState { idle, saving, saved, error }

/// Indikator simpan: Tersimpan (centang), Menyimpan... (spinner), Gagal (coba lagi).
class SaveIndicator extends StatelessWidget {
  const SaveIndicator(
      {super.key, required this.state, this.onRetry, this.showText = false});

  final SaveState state;
  final VoidCallback? onRetry;
  final bool showText;

  @override
  Widget build(BuildContext context) {
    switch (state) {
      case SaveState.idle:
        return Semantics(
          label: 'Belum disimpan atau tidak ada perubahan',
          excludeSemantics: true,
          child: const SizedBox(width: 24, height: 24),
        );
      case SaveState.saving:
        return Semantics(
          label: 'Menyimpan penilaian',
          liveRegion: true,
          excludeSemantics: true,
          child: Row(mainAxisSize: MainAxisSize.min, children: [
            const SizedBox(
                width: 16,
                height: 16,
                child: CircularProgressIndicator(strokeWidth: 2)),
            if (showText)
              const Padding(
                  padding: EdgeInsets.only(left: 6),
                  child: Text('Menyimpan...', style: TextStyle(fontSize: 12))),
          ]),
        );
      case SaveState.saved:
        return Semantics(
          label: 'Penilaian tersimpan',
          liveRegion: true,
          excludeSemantics: true,
          child: Row(mainAxisSize: MainAxisSize.min, children: [
            const Icon(Icons.check_circle, size: 18, color: AppColors.sage),
            if (showText)
              const Padding(
                padding: EdgeInsets.only(left: 4),
                child: Text('Tersimpan',
                    style: TextStyle(fontSize: 12, color: AppColors.sageDark)),
              ),
          ]),
        );
      case SaveState.error:
        return Semantics(
          button: true,
          label: 'Gagal menyimpan penilaian, ketuk untuk mengulangi',
          excludeSemantics: true,
          child: InkWell(
            onTap: onRetry,
            borderRadius: BorderRadius.circular(12),
            child: ConstrainedBox(
              constraints: const BoxConstraints(minHeight: 44),
              child: Container(
                alignment: Alignment.center,
                padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 6),
                decoration: BoxDecoration(
                  color: const Color(0xFFFFF1F2),
                  borderRadius: BorderRadius.circular(12),
                  border: Border.all(color: const Color(0xFFFECDD3)),
                ),
                child: const Row(mainAxisSize: MainAxisSize.min, children: [
                  Icon(Icons.refresh, size: 14, color: Color(0xFF9F1239)),
                  SizedBox(width: 4),
                  Text('Gagal · Ulangi',
                      style: TextStyle(
                          fontSize: 11,
                          color: Color(0xFF9F1239),
                          fontWeight: FontWeight.w700)),
                ]),
              ),
            ),
          ),
        );
    }
  }
}

class Pill extends StatelessWidget {
  const Pill(this.text, {super.key, this.tone = _toneNeutral, this.icon});

  final String text;
  final ChipTone tone;
  final IconData? icon;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 3),
      decoration: BoxDecoration(
        color: tone.background,
        borderRadius: BorderRadius.circular(20),
        border: Border.all(color: tone.border),
      ),
      child: Row(mainAxisSize: MainAxisSize.min, children: [
        if (icon != null) ...[
          Icon(icon, size: 13, color: tone.foreground),
          const SizedBox(width: 4)
        ],
        Flexible(
          child: Text(
            text,
            overflow: TextOverflow.ellipsis,
            style: TextStyle(
                fontSize: 11.5,
                fontWeight: FontWeight.w700,
                color: tone.foreground),
          ),
        ),
      ]),
    );
  }
}

const ChipTone toneEmerald = _toneBSB;
const ChipTone toneAmber = _toneMB;
const ChipTone toneSky = _toneBSH;
const ChipTone toneRose = _toneBB;
const ChipTone toneNeutral = _toneNeutral;
const ChipTone toneIndigo =
    ChipTone(Color(0xFFEEF2FF), Color(0xFFC7D2FE), Color(0xFF3730A3));

/// Palet avatar pastel: Emerald, Indigo, Sky, Violet, Amber, Rose.
const List<ChipTone> kAvatarTones = [
  ChipTone(Color(0xFFFFEDD5), Color(0xFFFDBA74), Color(0xFF9A3412)),
  ChipTone(Color(0xFFE0E7FF), Color(0xFFC7D2FE), Color(0xFF3730A3)),
  ChipTone(Color(0xFFE0F2FE), Color(0xFFBAE6FD), Color(0xFF075985)),
  ChipTone(Color(0xFFEDE9FE), Color(0xFFDDD6FE), Color(0xFF5B21B6)),
  ChipTone(Color(0xFFFEF3C7), Color(0xFFFDE68A), Color(0xFF92400E)),
  ChipTone(Color(0xFFFFE4E6), Color(0xFFFECDD3), Color(0xFF9F1239)),
];

/// Warna avatar stabil dari teks (hash deterministik, bukan `hashCode`).
ChipTone avatarToneFor(String text) {
  var h = 0;
  for (final u in text.trim().toLowerCase().codeUnits) {
    h = (h * 31 + u) & 0x7fffffff;
  }
  return kAvatarTones[h % kAvatarTones.length];
}

/// Kartu putih lembut dengan ring tipis.
class SoftCard extends StatelessWidget {
  const SoftCard(
      {super.key,
      required this.child,
      this.padding = const EdgeInsets.all(14),
      this.margin});

  final Widget child;
  final EdgeInsetsGeometry padding;
  final EdgeInsetsGeometry? margin;

  @override
  Widget build(BuildContext context) {
    return Container(
      margin: margin,
      padding: padding,
      decoration: BoxDecoration(
        color: Colors.white,
        borderRadius: BorderRadius.circular(20),
        border: Border.all(color: AppColors.slate200),
        boxShadow: const [
          BoxShadow(
              color: Color(0x0F0F172A), blurRadius: 14, offset: Offset(0, 4))
        ],
      ),
      child: child,
    );
  }
}

class EmptyState extends StatelessWidget {
  const EmptyState(
      {super.key,
      required this.title,
      this.message,
      this.icon = Icons.child_care,
      this.actionLabel,
      this.onAction});

  final String title;
  final String? message;
  final IconData icon;
  final String? actionLabel;
  final VoidCallback? onAction;

  @override
  Widget build(BuildContext context) {
    return Center(
      child: Padding(
        padding: const EdgeInsets.all(28),
        child: Column(mainAxisSize: MainAxisSize.min, children: [
          Container(
            width: 72,
            height: 72,
            decoration: const BoxDecoration(
                color: AppColors.terracottaSoft, shape: BoxShape.circle),
            child: Icon(icon, size: 36, color: AppColors.terracotta),
          ),
          const SizedBox(height: 14),
          Text(title,
              textAlign: TextAlign.center,
              style: const TextStyle(
                  fontSize: 16,
                  fontWeight: FontWeight.w700,
                  color: AppColors.slate900)),
          if (message != null) ...[
            const SizedBox(height: 6),
            Text(message!,
                textAlign: TextAlign.center,
                style: const TextStyle(color: AppColors.slate600, height: 1.4)),
          ],
          if (actionLabel != null && onAction != null) ...[
            const SizedBox(height: 14),
            FilledButton.icon(
                onPressed: onAction,
                icon: const Icon(Icons.refresh),
                label: Text(actionLabel!)),
          ],
        ]),
      ),
    );
  }
}

class ErrorState extends StatelessWidget {
  const ErrorState({super.key, required this.message, this.onRetry});

  final String message;
  final VoidCallback? onRetry;

  @override
  Widget build(BuildContext context) {
    return EmptyState(
      title: 'Data belum dapat dimuat',
      message: message,
      icon: Icons.cloud_off,
      actionLabel: onRetry == null ? null : 'Coba Lagi',
      onAction: onRetry,
    );
  }
}

/// Skeleton loader berbentuk baris kartu.
class SkeletonList extends StatelessWidget {
  const SkeletonList({super.key, this.rows = 6});

  final int rows;

  @override
  Widget build(BuildContext context) {
    return ListView.builder(
      physics: const NeverScrollableScrollPhysics(),
      padding: const EdgeInsets.all(14),
      itemCount: rows,
      itemBuilder: (_, __) => Container(
        height: 64,
        margin: const EdgeInsets.only(bottom: 10),
        decoration: BoxDecoration(
          color: AppColors.slate100,
          borderRadius: BorderRadius.circular(16),
        ),
      ),
    );
  }
}

class InfoBanner extends StatelessWidget {
  const InfoBanner(
      {super.key,
      required this.message,
      this.icon = Icons.lock_outline,
      this.tone = toneAmber});

  final String message;
  final IconData icon;
  final ChipTone tone;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: double.infinity,
      margin: const EdgeInsets.only(bottom: 10),
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: tone.background,
        borderRadius: BorderRadius.circular(14),
        border: Border.all(color: tone.border),
      ),
      child: Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
        Icon(icon, size: 20, color: tone.foreground),
        const SizedBox(width: 10),
        Expanded(
            child: Text(message,
                style: TextStyle(
                    color: tone.foreground, fontSize: 12.5, height: 1.4))),
      ]),
    );
  }
}

/// Header siswa bernomor untuk kartu per siswa.
class StudentTitle extends StatelessWidget {
  const StudentTitle(
      {super.key,
      required this.index,
      required this.name,
      this.subtitle,
      this.trailing});

  final int index;
  final String name;
  final String? subtitle;
  final Widget? trailing;

  @override
  Widget build(BuildContext context) {
    return Row(children: [
      Builder(builder: (_) {
        final tone = avatarToneFor(name);
        return CircleAvatar(
          radius: 16,
          backgroundColor: tone.background,
          child: Text('${index + 1}',
              style: TextStyle(
                  fontSize: 12,
                  fontWeight: FontWeight.w800,
                  color: tone.foreground)),
        );
      }),
      const SizedBox(width: 10),
      Expanded(
        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Text(name,
              maxLines: 2,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(
                  fontWeight: FontWeight.w700,
                  fontSize: 14.5,
                  color: AppColors.slate900)),
          if (subtitle != null && subtitle!.isNotEmpty)
            Text(subtitle!,
                style:
                    const TextStyle(fontSize: 11.5, color: AppColors.slate500)),
        ]),
      ),
      if (trailing != null) trailing!,
    ]);
  }
}

Future<bool> confirmDialog(BuildContext context,
    {required String title,
    required String message,
    String confirmLabel = 'Ya',
    bool danger = false}) async {
  final result = await showDialog<bool>(
    context: context,
    builder: (ctx) => AlertDialog(
      title: Text(title),
      content: Text(message),
      actions: [
        TextButton(
            onPressed: () => Navigator.of(ctx).pop(false),
            child: const Text('Batal')),
        FilledButton(
          style: danger
              ? FilledButton.styleFrom(backgroundColor: const Color(0xFFBE123C))
              : null,
          onPressed: () => Navigator.of(ctx).pop(true),
          child: Text(confirmLabel),
        ),
      ],
    ),
  );
  return result ?? false;
}

String safeFileName(String input) {
  final cleaned = input
      .trim()
      .replaceAll(RegExp(r'[^A-Za-z0-9_\- ]'), '')
      .replaceAll(RegExp(r'\s+'), '_');
  return cleaned.isEmpty ? 'rapor' : cleaned;
}
