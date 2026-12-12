import 'dart:math' as math;

import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter/services.dart';

import '../core/api_client.dart';
import '../core/app_session.dart';
import '../core/json_utils.dart';
import 'common.dart';
import 'term_widgets.dart';

/// Logo resmi Aksara Kelas (`assets/logo.png`) di dalam wadah putih membulat.
class BrandLogo extends StatelessWidget {
  const BrandLogo({super.key, this.size = 40, this.radius});

  final double size;
  final double? radius;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: size,
      height: size,
      padding: EdgeInsets.all(size * 0.08),
      decoration: BoxDecoration(
        color: Colors.white,
        borderRadius: BorderRadius.circular(radius ?? size * 0.3),
        boxShadow: const [
          BoxShadow(
              color: Color(0x26000000), blurRadius: 10, offset: Offset(0, 3))
        ],
      ),
      child: Image.asset('assets/logo.png', fit: BoxFit.contain),
    );
  }
}

/// Potongan lengkung halus di sisi bawah header.
class _CurveClipper extends CustomClipper<Path> {
  const _CurveClipper();

  @override
  Path getClip(Size size) {
    final path = Path()..lineTo(0, size.height - 34);
    path.quadraticBezierTo(
        size.width / 2, size.height + 6, size.width, size.height - 34);
    path.lineTo(size.width, 0);
    path.close();
    return path;
  }

  @override
  bool shouldReclip(covariant CustomClipper<Path> oldClipper) => false;
}

/// Header gradien emerald melengkung ala super-app.
class CurvedHeader extends StatelessWidget {
  const CurvedHeader({
    super.key,
    required this.height,
    required this.child,
    this.bottomPadding = 36,
  });

  final double height;
  final Widget child;
  final double bottomPadding;

  @override
  Widget build(BuildContext context) {
    final top = MediaQuery.of(context).padding.top;
    return AnnotatedRegion<SystemUiOverlayStyle>(
      value: SystemUiOverlayStyle.light.copyWith(
          statusBarColor: Colors.transparent,
          statusBarIconBrightness: Brightness.light),
      child: ClipPath(
        clipper: const _CurveClipper(),
        child: Container(
          constraints: BoxConstraints(minHeight: height + top),
          width: double.infinity,
          decoration: const BoxDecoration(gradient: heroGradient),
          child: Stack(children: [
            Positioned(
              right: -40,
              top: -30,
              child: _Bubble(160, Colors.white.withValues(alpha: 0.07)),
            ),
            Positioned(
              left: -50,
              bottom: 10,
              child: _Bubble(140, Colors.white.withValues(alpha: 0.06)),
            ),
            Positioned(
              right: 60,
              bottom: 36,
              child: _Bubble(26, AppColors.coral.withValues(alpha: 0.55)),
            ),
            Padding(
              padding: EdgeInsets.fromLTRB(18, top + 10, 18, bottomPadding),
              child: child,
            ),
          ]),
        ),
      ),
    );
  }
}

class _Bubble extends StatelessWidget {
  const _Bubble(this.size, this.color);

  final double size;
  final Color color;

  @override
  Widget build(BuildContext context) => Container(
      width: size,
      height: size,
      decoration: BoxDecoration(color: color, shape: BoxShape.circle));
}

/// Header + kartu mengambang yang menimpa lengkungan header.
class HeaderWithCard extends StatelessWidget {
  const HeaderWithCard({
    super.key,
    required this.headerHeight,
    required this.header,
    this.card,
    this.overlap = 56,
  });

  final double headerHeight;
  final Widget header;
  final Widget? card;
  final double overlap;

  @override
  Widget build(BuildContext context) {
    final top = MediaQuery.of(context).padding.top;
    if (card == null) {
      return CurvedHeader(height: headerHeight, child: header);
    }
    return AnnotatedRegion<SystemUiOverlayStyle>(
      value: SystemUiOverlayStyle.light.copyWith(
          statusBarColor: Colors.transparent,
          statusBarIconBrightness: Brightness.light),
      child: _HeaderCardOverlap(
        minBgHeight: headerHeight + top,
        overlap: overlap,
        children: [
          ClipPath(
            clipper: const _CurveClipper(),
            child: Container(
              decoration: const BoxDecoration(gradient: heroGradient),
              child: Stack(children: [
                Positioned(
                  right: -40,
                  top: -30,
                  child: _Bubble(160, Colors.white.withValues(alpha: 0.07)),
                ),
                Positioned(
                  left: -50,
                  bottom: 10,
                  child: _Bubble(140, Colors.white.withValues(alpha: 0.06)),
                ),
                Positioned(
                  right: 60,
                  bottom: 36,
                  child: _Bubble(26, AppColors.coral.withValues(alpha: 0.55)),
                ),
              ]),
            ),
          ),
          Padding(
            padding: EdgeInsets.fromLTRB(18, top + 10, 18, 14),
            child: header,
          ),
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 16),
            child: card!,
          ),
        ],
      ),
    );
  }
}

class _HeaderCardOverlap extends MultiChildRenderObjectWidget {
  const _HeaderCardOverlap({
    required this.minBgHeight,
    required this.overlap,
    required super.children,
  });

  final double minBgHeight;
  final double overlap;

  @override
  RenderObject createRenderObject(BuildContext context) {
    return _RenderHeaderCardOverlap(minBgHeight: minBgHeight, overlap: overlap);
  }

  @override
  void updateRenderObject(
      BuildContext context, _RenderHeaderCardOverlap renderObject) {
    renderObject
      ..minBgHeight = minBgHeight
      ..overlap = overlap;
  }
}

class _HeaderCardParentData extends ContainerBoxParentData<RenderBox> {}

class _RenderHeaderCardOverlap extends RenderBox
    with
        ContainerRenderObjectMixin<RenderBox, _HeaderCardParentData>,
        RenderBoxContainerDefaultsMixin<RenderBox, _HeaderCardParentData> {
  _RenderHeaderCardOverlap({
    required double minBgHeight,
    required double overlap,
  })  : _minBgHeight = minBgHeight,
        _overlap = overlap;

  double _minBgHeight;
  double get minBgHeight => _minBgHeight;
  set minBgHeight(double value) {
    if (_minBgHeight == value) return;
    _minBgHeight = value;
    markNeedsLayout();
  }

  double _overlap;
  double get overlap => _overlap;
  set overlap(double value) {
    if (_overlap == value) return;
    _overlap = value;
    markNeedsLayout();
  }

  @override
  void setupParentData(RenderBox child) {
    if (child.parentData is! _HeaderCardParentData) {
      child.parentData = _HeaderCardParentData();
    }
  }

  @override
  Size computeDryLayout(BoxConstraints constraints) {
    final bg = firstChild;
    final header = bg != null ? childAfter(bg) : null;
    final card = header != null ? childAfter(header) : null;
    final w = constraints.maxWidth;
    final childConstraints = BoxConstraints(minWidth: w, maxWidth: w);
    final headerSize = header?.getDryLayout(childConstraints) ?? Size.zero;
    final cardSize = card?.getDryLayout(childConstraints) ?? Size.zero;
    final bgHeight = math.max(_minBgHeight, headerSize.height + _overlap);
    final totalHeight = math.max(bgHeight, bgHeight - _overlap + cardSize.height);
    return constraints.constrain(Size(w, totalHeight));
  }

  @override
  void performLayout() {
    final bg = firstChild!;
    final header = childAfter(bg)!;
    final card = childAfter(header)!;
    final w = constraints.maxWidth;
    final childConstraints = BoxConstraints(minWidth: w, maxWidth: w);

    header.layout(childConstraints, parentUsesSize: true);
    card.layout(childConstraints, parentUsesSize: true);

    final bgHeight = math.max(_minBgHeight, header.size.height + _overlap);
    bg.layout(BoxConstraints.tightFor(width: w, height: bgHeight),
        parentUsesSize: true);

    (bg.parentData! as _HeaderCardParentData).offset = Offset.zero;
    (header.parentData! as _HeaderCardParentData).offset = Offset.zero;
    (card.parentData! as _HeaderCardParentData).offset =
        Offset(0, bgHeight - _overlap);

    final totalHeight =
        math.max(bgHeight, bgHeight - _overlap + card.size.height);
    size = constraints.constrain(Size(w, totalHeight));
  }

  @override
  bool hitTestChildren(BoxHitTestResult result, {required Offset position}) {
    return defaultHitTestChildren(result, position: position);
  }

  @override
  void paint(PaintingContext context, Offset offset) {
    defaultPaint(context, offset);
  }
}

/// Baris merek: logo + judul + sekolah + tindakan di kanan.
class BrandBar extends StatelessWidget {
  const BrandBar({super.key, required this.title, this.subtitle, this.trailing});

  final String title;
  final String? subtitle;
  final Widget? trailing;

  @override
  Widget build(BuildContext context) {
    return Row(children: [
      const BrandLogo(size: 42),
      const SizedBox(width: 12),
      Expanded(
        child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            mainAxisSize: MainAxisSize.min,
            children: [
              Text(title,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: const TextStyle(
                      fontSize: 18,
                      fontWeight: FontWeight.w800,
                      color: Colors.white)),
              if (subtitle != null && subtitle!.isNotEmpty)
                Text(subtitle!,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                        fontSize: 12,
                        fontWeight: FontWeight.w600,
                        color: Colors.white.withValues(alpha: 0.85))),
            ]),
      ),
      if (trailing != null) trailing!,
    ]);
  }
}

/// Kartu putih mengambang berisi Sekolah, Tahun Ajaran, dan Semester.
class TermCard extends StatelessWidget {
  const TermCard({super.key});

  Widget _tile(
    BuildContext context, {
    required IconData icon,
    required String label,
    required String value,
    required Color tint,
    Widget? badge,
    VoidCallback? onTap,
  }) {
    return InkWell(
      borderRadius: BorderRadius.circular(16),
      onTap: onTap,
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 9),
        child: Row(children: [
          Container(
            width: 36,
            height: 36,
            decoration: BoxDecoration(
                color: tint.withValues(alpha: 0.12),
                borderRadius: BorderRadius.circular(12)),
            child: Icon(icon, size: 19, color: tint),
          ),
          const SizedBox(width: 10),
          Expanded(
            child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                mainAxisSize: MainAxisSize.min,
                children: [
                  Text(label.toUpperCase(),
                      style: const TextStyle(
                          fontSize: 9.5,
                          fontWeight: FontWeight.w800,
                          letterSpacing: 0.5,
                          color: AppColors.slate500)),
                  const SizedBox(height: 1),
                  Text(value,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(
                          fontSize: 13.5,
                          fontWeight: FontWeight.w800,
                          color: AppColors.slate900)),
                  if (badge != null) ...[
                    const SizedBox(height: 4),
                    badge,
                  ],
                ]),
          ),
          if (onTap != null)
            const Icon(Icons.keyboard_arrow_down_rounded,
                color: AppColors.slate400),
        ]),
      ),
    );
  }

  Widget? _licensePill(AppSession s) {
    if (apiClient.isSiswa || apiClient.isOrangTua) return null;
    final exp = s.subscriptionExpiresAt;
    final grace = s.subscriptionGraceUntil;
    final status = s.effectiveSubscriptionStatus;
    if (exp == null && grace == null && status.isEmpty) return null;

    final ChipTone tone;
    final String text;
    if (s.isSubscriptionExpired) {
      tone = toneRose;
      text = '● Kedaluwarsa';
    } else if (s.isSubscriptionGrace) {
      tone = toneAmber;
      text = grace != null
          ? '● Masa Tenggang s.d. ${s.subscriptionGraceLabel}'
          : '● Masa Tenggang';
    } else if (status == 'trial') {
      tone = toneSky;
      text = exp != null
          ? '● Uji Coba s.d. ${s.subscriptionExpiresLabel}'
          : '● Uji Coba';
    } else {
      tone = toneEmerald;
      text = exp != null
          ? '● Aktif s.d. ${s.subscriptionExpiresLabel}'
          : '● Aktif';
    }

    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 2),
      decoration: BoxDecoration(
        color: tone.background,
        borderRadius: BorderRadius.circular(20),
        border: Border.all(color: tone.border),
      ),
      child: Text(
        text,
        maxLines: 1,
        overflow: TextOverflow.ellipsis,
        style: TextStyle(
          fontSize: 10.5,
          fontWeight: FontWeight.w700,
          color: tone.foreground,
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final s = appSession;
    final yearText = s.yearLabel.isEmpty ? 'Belum ada' : s.yearLabel;
    final sem = s.semesterObj;
    final semText = sem == null ? 'Belum ada' : semesterLabel(sem);
    final school = s.schoolName.isEmpty ? '-' : s.schoolName;
    final canSwitch = canSwitchSchool;
    return Container(
      decoration: BoxDecoration(
        color: Colors.white,
        borderRadius: BorderRadius.circular(22),
        border: Border.all(color: AppColors.slate100),
        boxShadow: const [
          BoxShadow(
              color: Color(0x290F172A), blurRadius: 24, offset: Offset(0, 10))
        ],
      ),
      padding: const EdgeInsets.all(6),
      child: Column(mainAxisSize: MainAxisSize.min, children: [
        _tile(context,
            icon: Icons.school_rounded,
            label: 'Sekolah Aktif',
            value: school,
            tint: AppColors.emerald,
            badge: _licensePill(s),
            onTap: canSwitch ? () => pickSchool(context) : null),
        const Divider(height: 1, indent: 12, endIndent: 12),
        Row(children: [
          Expanded(
            child: _tile(context,
                icon: Icons.calendar_month_rounded,
                label: 'Tahun Ajaran',
                value: yearText,
                tint: AppColors.coral,
                onTap: () => pickYear(context)),
          ),
          Container(width: 1, height: 34, color: AppColors.slate100),
          Expanded(
            child: _tile(context,
                icon: Icons.layers_rounded,
                label: 'Semester',
                value: semText,
                tint: AppColors.emeraldLight,
                onTap: () => pickSemester(context)),
          ),
        ]),
      ]),
    );
  }
}

/// Definisi satu ikon layanan.
class ServiceItem {
  const ServiceItem({
    required this.label,
    required this.icon,
    required this.tone,
    required this.roles,
    this.tab,
    this.builder,
  });

  final String label;
  final IconData icon;
  final ChipTone tone;
  final List<String> roles;
  final int? tab;
  final WidgetBuilder? builder;

  bool allowedFor(String role) => roles.contains(role);
}

/// Satu ikon layanan: squircle berwarna + label 11px.
class ServiceTile extends StatelessWidget {
  const ServiceTile({super.key, required this.item, required this.onTap});

  final ServiceItem item;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return InkWell(
      borderRadius: BorderRadius.circular(16),
      onTap: onTap,
      child: Padding(
        padding: const EdgeInsets.symmetric(vertical: 6),
        child: Column(mainAxisSize: MainAxisSize.min, children: [
          Container(
            width: 56,
            height: 56,
            decoration: BoxDecoration(
              color: item.tone.background,
              borderRadius: BorderRadius.circular(19),
              border: Border.all(color: item.tone.border),
            ),
            child: Icon(item.icon, size: 27, color: item.tone.foreground),
          ),
          const SizedBox(height: 6),
          Text(item.label,
              maxLines: 2,
              textAlign: TextAlign.center,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(
                  fontSize: 11,
                  height: 1.15,
                  fontWeight: FontWeight.w700,
                  color: AppColors.slate700)),
        ]),
      ),
    );
  }
}

/// Grid layanan adaptif (4 kolom di ponsel, 6 di tablet sedang, 8 di tablet lebar).
class ServiceGrid extends StatelessWidget {
  const ServiceGrid({super.key, required this.items, required this.onTap});

  final List<ServiceItem> items;
  final void Function(ServiceItem) onTap;

  @override
  Widget build(BuildContext context) {
    final screenWidth = MediaQuery.sizeOf(context).width;
    final cols = screenWidth >= 900
        ? 8
        : screenWidth >= 600
            ? 6
            : 4;
    return LayoutBuilder(builder: (context, c) {
      final w = c.maxWidth / cols;
      return Wrap(children: [
        for (final it in items)
          SizedBox(
              width: w,
              child: ServiceTile(item: it, onTap: () => onTap(it))),
      ]);
    });
  }
}

/// Judul bagian bergaya super-app.
class SectionTitle extends StatelessWidget {
  const SectionTitle(this.text, {super.key, this.trailing});

  final String text;
  final Widget? trailing;

  @override
  Widget build(BuildContext context) {
    return Row(children: [
      Container(
          width: 4,
          height: 16,
          decoration: BoxDecoration(
              color: AppColors.emerald,
              borderRadius: BorderRadius.circular(4))),
      const SizedBox(width: 8),
      Expanded(
        child: Text(text,
            style: const TextStyle(
                fontSize: 16,
                fontWeight: FontWeight.w800,
                color: AppColors.slate900)),
      ),
      if (trailing != null) trailing!,
    ]);
  }
}

/// Bilah navigasi bawah mengambang dengan pil aktif.
class KaiBottomBar extends StatelessWidget {
  const KaiBottomBar({
    super.key,
    required this.index,
    required this.onChanged,
    required this.items,
  });

  final int index;
  final ValueChanged<int> onChanged;
  final List<KaiNavItem> items;

  @override
  Widget build(BuildContext context) {
    return SafeArea(
      top: false,
      child: Container(
        margin: const EdgeInsets.fromLTRB(14, 0, 14, 10),
        padding: const EdgeInsets.all(6),
        decoration: BoxDecoration(
          color: Colors.white,
          borderRadius: BorderRadius.circular(26),
          border: Border.all(color: AppColors.warmBorder),
          boxShadow: const [
            BoxShadow(
                color: Color(0x1E1C1917), blurRadius: 24, offset: Offset(0, 8))
          ],
        ),
        child: Row(children: [
          for (var i = 0; i < items.length; i++)
            Expanded(
              child: _NavButton(
                item: items[i],
                selected: i == index,
                onTap: () => onChanged(i),
              ),
            ),
        ]),
      ),
    );
  }
}

class KaiNavItem {
  const KaiNavItem(this.label, this.icon, this.selectedIcon);

  final String label;
  final IconData icon;
  final IconData selectedIcon;
}

class _NavButton extends StatelessWidget {
  const _NavButton(
      {required this.item, required this.selected, required this.onTap});

  final KaiNavItem item;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return InkWell(
      borderRadius: BorderRadius.circular(20),
      onTap: onTap,
      child: AnimatedContainer(
        duration: const Duration(milliseconds: 180),
        padding: const EdgeInsets.symmetric(vertical: 7),
        decoration: BoxDecoration(
          color: selected ? AppColors.terracottaContainer : Colors.transparent,
          borderRadius: BorderRadius.circular(20),
        ),
        child: Column(mainAxisSize: MainAxisSize.min, children: [
          Icon(selected ? item.selectedIcon : item.icon,
              size: 23,
              color: selected ? AppColors.terracottaDeep : AppColors.charcoal),
          const SizedBox(height: 2),
          Text(item.label,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                  fontSize: 10.5,
                  fontWeight: selected ? FontWeight.w800 : FontWeight.w600,
                  color:
                      selected ? AppColors.terracottaDeep : AppColors.charcoal)),
        ]),
      ),
    );
  }
}

/// Peran pengguna dalam label singkat (7 peran kanonis Aksara Kelas).
String roleLabelOf(String role) => ApiClient.roleLabelFor(role);

/// Inisial nama untuk avatar.
String initialsOf(String name) {
  final parts = name.trim().split(RegExp(r'\s+')).where((e) => e.isNotEmpty);
  if (parts.isEmpty) return '?';
  final list = parts.toList();
  final first = list.first[0];
  final second = list.length > 1 ? list[1][0] : '';
  return (first + second).toUpperCase();
}

/// Avatar bulat dengan inisial pengguna aktif.
class UserAvatar extends StatelessWidget {
  const UserAvatar({super.key, this.size = 40});

  final double size;

  @override
  Widget build(BuildContext context) {
    final name = jStr(apiClient.user?.displayName, 'Guru');
    return Container(
      width: size,
      height: size,
      alignment: Alignment.center,
      decoration: BoxDecoration(
          color: Colors.white.withValues(alpha: 0.22),
          shape: BoxShape.circle,
          border: Border.all(color: Colors.white.withValues(alpha: 0.5))),
      child: Text(initialsOf(name),
          style: TextStyle(
              fontSize: size * 0.38,
              fontWeight: FontWeight.w800,
              color: Colors.white)),
    );
  }
}
