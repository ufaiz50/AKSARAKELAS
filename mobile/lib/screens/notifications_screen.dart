import 'dart:async';

import 'package:flutter/material.dart';

import '../core/api_client.dart';
import '../core/json_utils.dart';
import '../widgets/common.dart';

class _NotifCategoryStyle {
  const _NotifCategoryStyle({
    required this.label,
    required this.icon,
    required this.tone,
  });

  final String label;
  final IconData icon;
  final ChipTone tone;
}

_NotifCategoryStyle _categoryStyleFor(String rawCategory) {
  switch (rawCategory.trim().toLowerCase()) {
    case 'material_published':
      return const _NotifCategoryStyle(
        label: 'Materi',
        icon: Icons.menu_book_rounded,
        tone: ChipTone(Color(0xFFF0F9FF), Color(0xFFBAE6FD), Color(0xFF075985)),
      );
    case 'announcement_posted':
      return const _NotifCategoryStyle(
        label: 'Pengumuman',
        icon: Icons.campaign_rounded,
        tone: ChipTone(Color(0xFFFFFBEB), Color(0xFFFDE68A), Color(0xFF92400E)),
      );
    case 'assignment_published':
      return const _NotifCategoryStyle(
        label: 'Tugas',
        icon: Icons.assignment_rounded,
        tone: ChipTone(
          AppColors.terracottaSoft,
          AppColors.terracottaBorder,
          AppColors.terracottaDeep,
        ),
      );
    case 'assignment_graded':
      return const _NotifCategoryStyle(
        label: 'Nilai',
        icon: Icons.workspace_premium_rounded,
        tone: ChipTone(Color(0xFFECFDF5), Color(0xFFA7F3D0), Color(0xFF065F46)),
      );
    case 'cbt_published':
      return const _NotifCategoryStyle(
        label: 'CBT',
        icon: Icons.quiz_rounded,
        tone: ChipTone(Color(0xFFF5F3FF), Color(0xFFDDD6FE), Color(0xFF5B21B6)),
      );
    case 'report_finalized':
      return const _NotifCategoryStyle(
        label: 'Rapor',
        icon: Icons.verified_rounded,
        tone: ChipTone(Color(0xFFF0FDFA), Color(0xFF99F6E4), Color(0xFF115E59)),
      );
    case 'subscription_billing':
      return const _NotifCategoryStyle(
        label: 'Lisensi',
        icon: Icons.credit_card_rounded,
        tone: ChipTone(Color(0xFFFFF1F2), Color(0xFFFECDD3), Color(0xFF9F1239)),
      );
    default:
      return const _NotifCategoryStyle(
        label: 'Sistem',
        icon: Icons.notifications_rounded,
        tone: ChipTone(
          AppColors.ivorySubtle,
          AppColors.warmBorder,
          AppColors.charcoal,
        ),
      );
  }
}

String _formatRelativeTime(String rawIso) {
  final parsed = DateTime.tryParse(rawIso)?.toLocal();
  if (parsed == null) return '';
  final diff = DateTime.now().difference(parsed);
  if (diff.inSeconds < 60) return 'Baru saja';
  if (diff.inMinutes < 60) return '${diff.inMinutes} mnt lalu';
  if (diff.inHours < 24) return '${diff.inHours} jam lalu';
  if (diff.inDays < 7) return '${diff.inDays} hari lalu';
  return formatIndoShortDate(parsed);
}

/// Tombol lonceng notifikasi dengan lencana Terracotta jumlah belum dibaca.
/// Tidak merender apa pun (dan tidak memanggil API) pada sesi token siswa.
class NotificationBellButton extends StatefulWidget {
  const NotificationBellButton({
    super.key,
    this.client,
    this.onDark = false,
    this.pollInterval = const Duration(seconds: 60),
  });

  final ApiClient? client;
  final bool onDark;
  final Duration pollInterval;

  @override
  State<NotificationBellButton> createState() => _NotificationBellButtonState();
}

class _NotificationBellButtonState extends State<NotificationBellButton> {
  ApiClient get _client => widget.client ?? apiClient;

  Timer? _timer;
  int _unread = 0;

  bool get _blocked => _client.isTokenSession || _client.isCbtExamSession;
  bool get _active => !_blocked && _client.isLoggedIn;

  @override
  void initState() {
    super.initState();
    if (_active) {
      WidgetsBinding.instance.addPostFrameCallback((_) => _refresh());
      _timer = Timer.periodic(widget.pollInterval, (_) => _refresh());
    }
  }

  @override
  void dispose() {
    _timer?.cancel();
    super.dispose();
  }

  Future<void> _refresh() async {
    if (!_active) return;
    try {
      final res = await _client.getNotifications(limit: 1);
      if (!mounted) return;
      setState(() => _unread = jInt(jMap(res['meta'])['unread_count']));
    } catch (_) {
      // Lonceng bersifat best-effort; abaikan kegagalan jaringan.
    }
  }

  Future<void> _open() async {
    await Navigator.of(context).push(MaterialPageRoute<void>(
      builder: (_) => NotificationsScreen(
        client: widget.client,
        onUnreadChanged: (n) {
          if (mounted) setState(() => _unread = n);
        },
      ),
    ));
    _refresh();
  }

  @override
  Widget build(BuildContext context) {
    if (_blocked) return const SizedBox.shrink();
    final fg = widget.onDark ? Colors.white : AppColors.espresso;
    return Semantics(
      label: _unread > 0
          ? 'Notifikasi, $_unread belum dibaca'
          : 'Notifikasi',
      button: true,
      child: SizedBox(
        width: 48,
        height: 48,
        child: Stack(
          alignment: Alignment.center,
          children: [
            IconButton(
              key: const Key('notification-bell'),
              constraints: const BoxConstraints(minWidth: 48, minHeight: 48),
              onPressed: _open,
              icon: Icon(Icons.notifications_none_rounded, color: fg, size: 26),
            ),
            if (_unread > 0)
              Positioned(
                right: 4,
                top: 4,
                child: IgnorePointer(
                  child: Container(
                    key: const Key('notification-bell-badge'),
                    constraints:
                        const BoxConstraints(minWidth: 18, minHeight: 18),
                    padding: const EdgeInsets.symmetric(horizontal: 4),
                    alignment: Alignment.center,
                    decoration: BoxDecoration(
                      color: AppColors.terracotta,
                      borderRadius: BorderRadius.circular(9),
                      border: Border.all(
                          color: widget.onDark
                              ? Colors.white
                              : AppColors.ivory,
                          width: 1.5),
                    ),
                    child: Text(
                      _unread > 99 ? '99+' : '$_unread',
                      style: const TextStyle(
                        fontFeatures: [FontFeature.tabularFigures()],
                        fontSize: 10,
                        fontWeight: FontWeight.w800,
                        color: Colors.white,
                      ),
                    ),
                  ),
                ),
              ),
          ],
        ),
      ),
    );
  }
}

/// Layar Pusat Notifikasi In-App bergaya Terracotta & Kertas Gading.
class NotificationsScreen extends StatefulWidget {
  const NotificationsScreen({
    super.key,
    this.client,
    this.onUnreadChanged,
  });

  final ApiClient? client;
  final ValueChanged<int>? onUnreadChanged;

  @override
  State<NotificationsScreen> createState() => _NotificationsScreenState();
}

class _NotificationsScreenState extends State<NotificationsScreen> {
  static const int _pageSize = 20;
  static const TextStyle _tabular = TextStyle(
    fontFeatures: [FontFeature.tabularFigures()],
  );

  ApiClient get _client => widget.client ?? apiClient;

  bool _unreadOnly = false;
  bool _loading = false;
  bool _loadingMore = false;
  bool _markingAll = false;
  final Set<String> _markingIds = <String>{};
  String? _error;

  List<JsonMap> _items = <JsonMap>[];
  int _total = 0;
  int _unreadCount = 0;

  bool get _isBlockedByTokenSession =>
      _client.isTokenSession || _client.isCbtExamSession;

  @override
  void initState() {
    super.initState();
    if (!_isBlockedByTokenSession) {
      WidgetsBinding.instance.addPostFrameCallback((_) => _load(reset: true));
    }
  }

  Future<void> _load({bool reset = true}) async {
    if (_isBlockedByTokenSession) return;
    if (reset) {
      setState(() {
        _loading = true;
        _error = null;
      });
    } else {
      if (_loadingMore || _items.length >= _total) return;
      setState(() => _loadingMore = true);
    }

    final offset = reset ? 0 : _items.length;
    try {
      final res = await _client.getNotifications(
        unreadOnly: _unreadOnly,
        limit: _pageSize,
        offset: offset,
      );
      if (!mounted) return;
      final fetched = jList(res);
      final meta = jMap(res['meta']);
      final nextTotal = jInt(meta['total'], fetched.length);
      final nextUnread = jInt(meta['unread_count'], _unreadCount);
      setState(() {
        _items = reset ? fetched : [..._items, ...fetched];
        _total = nextTotal;
        _unreadCount = nextUnread;
        _error = null;
      });
      widget.onUnreadChanged?.call(nextUnread);
    } on ApiException catch (e) {
      if (mounted) {
        if (reset) {
          setState(() => _error = e.message);
        } else {
          showSnack(context, e.message, error: true);
        }
      }
    } catch (_) {
      if (mounted) {
        if (reset) {
          setState(() => _error = 'Gagal memuat notifikasi.');
        } else {
          showSnack(context, 'Gagal memuat notifikasi berikutnya.', error: true);
        }
      }
    } finally {
      if (mounted) {
        setState(() {
          _loading = false;
          _loadingMore = false;
        });
      }
    }
  }

  Future<void> _switchFilter(bool unreadOnly) async {
    if (_unreadOnly == unreadOnly) return;
    setState(() => _unreadOnly = unreadOnly);
    await _load(reset: true);
  }

  Future<void> _markRead(JsonMap item) async {
    final id = jStr(item['id']);
    if (id.isEmpty || jBool(item['is_read']) || _markingIds.contains(id)) {
      return;
    }
    setState(() => _markingIds.add(id));
    try {
      await _client.markNotificationRead(id);
      if (!mounted) return;
      final nextUnread = (_unreadCount - 1).clamp(0, 1 << 30);
      setState(() {
        _unreadCount = nextUnread;
        if (_unreadOnly) {
          _items = _items.where((it) => jStr(it['id']) != id).toList();
          _total = (_total - 1).clamp(0, 1 << 30);
        } else {
          _items = _items.map((it) {
            if (jStr(it['id']) != id) return it;
            return {...it, 'is_read': true};
          }).toList();
        }
      });
      widget.onUnreadChanged?.call(nextUnread);
    } on ApiException catch (e) {
      if (mounted) showSnack(context, e.message, error: true);
    } catch (_) {
      if (mounted) {
        showSnack(context, 'Gagal menandai notifikasi dibaca.', error: true);
      }
    } finally {
      if (mounted) {
        setState(() => _markingIds.remove(id));
      }
    }
  }

  Future<void> _markAllRead() async {
    if (_markingAll || _unreadCount <= 0) return;
    setState(() => _markingAll = true);
    try {
      await _client.markAllNotificationsRead();
      if (!mounted) return;
      setState(() {
        _unreadCount = 0;
        if (_unreadOnly) {
          _items = <JsonMap>[];
          _total = 0;
        } else {
          _items = _items.map((it) => {...it, 'is_read': true}).toList();
        }
      });
      widget.onUnreadChanged?.call(0);
      showSnack(context, 'Semua notifikasi ditandai sudah dibaca.');
    } on ApiException catch (e) {
      if (mounted) showSnack(context, e.message, error: true);
    } catch (_) {
      if (mounted) {
        showSnack(context, 'Gagal menandai semua notifikasi.', error: true);
      }
    } finally {
      if (mounted) setState(() => _markingAll = false);
    }
  }

  Widget _buildFilterSegment({
    required Key key,
    required String label,
    required bool selected,
    required VoidCallback onTap,
    int? badgeCount,
  }) {
    return Expanded(
      child: Material(
        color: selected ? AppColors.terracotta : Colors.white,
        borderRadius: BorderRadius.circular(14),
        child: InkWell(
          key: key,
          borderRadius: BorderRadius.circular(14),
          onTap: onTap,
          child: Container(
            constraints: const BoxConstraints(minHeight: 48),
            padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
            decoration: BoxDecoration(
              borderRadius: BorderRadius.circular(14),
              border: Border.all(
                color: selected ? AppColors.terracotta : AppColors.warmBorder,
              ),
            ),
            child: Row(
              mainAxisAlignment: MainAxisAlignment.center,
              children: [
                Flexible(
                  child: Text(
                    label,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      fontSize: 13,
                      fontWeight: FontWeight.w800,
                      color: selected ? Colors.white : AppColors.charcoal,
                    ),
                  ),
                ),
                if (badgeCount != null) ...[
                  const SizedBox(width: 6),
                  Container(
                    padding:
                        const EdgeInsets.symmetric(horizontal: 7, vertical: 2),
                    decoration: BoxDecoration(
                      color: selected
                          ? Colors.white.withValues(alpha: 0.22)
                          : AppColors.terracottaSoft,
                      borderRadius: BorderRadius.circular(10),
                    ),
                    child: Text(
                      '$badgeCount',
                      style: _tabular.copyWith(
                        fontSize: 11,
                        fontWeight: FontWeight.w800,
                        color:
                            selected ? Colors.white : AppColors.terracottaDeep,
                      ),
                    ),
                  ),
                ],
              ],
            ),
          ),
        ),
      ),
    );
  }

  Widget _buildNotificationCard(JsonMap item) {
    final id = jStr(item['id']);
    final isRead = jBool(item['is_read']);
    final title = jStr(item['title'], 'Notifikasi');
    final body = jStr(item['body']);
    final createdAt = _formatRelativeTime(jStr(item['created_at']));
    final style = _categoryStyleFor(jStr(item['category']));
    final busy = _markingIds.contains(id);

    final card = Material(
      color: isRead ? Colors.white : const Color(0xFFFFF8F3),
      borderRadius: BorderRadius.circular(18),
      child: InkWell(
        key: Key('notif-item-$id'),
        borderRadius: BorderRadius.circular(18),
        onTap: () => _markRead(item),
        child: Container(
          constraints: const BoxConstraints(minHeight: 72),
          padding: const EdgeInsets.all(14),
          decoration: BoxDecoration(
            borderRadius: BorderRadius.circular(18),
            border: Border.all(
              color:
                  isRead ? AppColors.warmBorder : AppColors.terracottaBorder,
            ),
          ),
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Container(
                width: 42,
                height: 42,
                decoration: BoxDecoration(
                  color: style.tone.background,
                  borderRadius: BorderRadius.circular(13),
                  border: Border.all(color: style.tone.border),
                ),
                child: Icon(style.icon, size: 20, color: style.tone.foreground),
              ),
              const SizedBox(width: 12),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Row(
                      children: [
                        Container(
                          padding: const EdgeInsets.symmetric(
                              horizontal: 7, vertical: 2),
                          decoration: BoxDecoration(
                            color: style.tone.background,
                            borderRadius: BorderRadius.circular(6),
                            border: Border.all(color: style.tone.border),
                          ),
                          child: Text(
                            style.label,
                            style: TextStyle(
                              fontSize: 10.5,
                              fontWeight: FontWeight.w800,
                              color: style.tone.foreground,
                            ),
                          ),
                        ),
                        if (!isRead) ...[
                          const SizedBox(width: 6),
                          Container(
                            width: 7,
                            height: 7,
                            decoration: const BoxDecoration(
                              color: AppColors.terracotta,
                              shape: BoxShape.circle,
                            ),
                          ),
                        ],
                        const Spacer(),
                        if (createdAt.isNotEmpty)
                          Text(
                            createdAt,
                            style: _tabular.copyWith(
                              fontSize: 11,
                              fontWeight: FontWeight.w600,
                              color: AppColors.slate500,
                            ),
                          ),
                      ],
                    ),
                    const SizedBox(height: 6),
                    Text(
                      title,
                      style: TextStyle(
                        fontSize: 14,
                        fontWeight: isRead ? FontWeight.w600 : FontWeight.w800,
                        color: AppColors.espresso,
                      ),
                    ),
                    if (body.isNotEmpty) ...[
                      const SizedBox(height: 3),
                      Text(
                        body,
                        style: const TextStyle(
                          fontSize: 12.5,
                          height: 1.4,
                          color: AppColors.charcoal,
                        ),
                      ),
                    ],
                    if (!isRead) ...[
                      const SizedBox(height: 8),
                      Align(
                        alignment: Alignment.centerRight,
                        child: TextButton.icon(
                          style: TextButton.styleFrom(
                            foregroundColor: AppColors.terracottaDark,
                            minimumSize: const Size(48, 48),
                            padding:
                                const EdgeInsets.symmetric(horizontal: 10),
                          ),
                          onPressed: busy ? null : () => _markRead(item),
                          icon: busy
                              ? const SizedBox(
                                  width: 14,
                                  height: 14,
                                  child: CircularProgressIndicator(
                                    strokeWidth: 2,
                                  ),
                                )
                              : const Icon(Icons.done_rounded, size: 16),
                          label: const Text(
                            'Tandai Dibaca',
                            style: TextStyle(
                              fontSize: 12,
                              fontWeight: FontWeight.w800,
                            ),
                          ),
                        ),
                      ),
                    ],
                  ],
                ),
              ),
            ],
          ),
        ),
      ),
    );

    if (isRead) {
      return Padding(
        padding: const EdgeInsets.only(bottom: 10),
        child: card,
      );
    }

    return Padding(
      padding: const EdgeInsets.only(bottom: 10),
      child: Dismissible(
        key: ValueKey('dismiss-notif-$id'),
        direction: DismissDirection.endToStart,
        background: Container(
          alignment: Alignment.centerRight,
          padding: const EdgeInsets.symmetric(horizontal: 20),
          decoration: BoxDecoration(
            color: AppColors.terracotta,
            borderRadius: BorderRadius.circular(18),
          ),
          child: const Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              Icon(Icons.done_all_rounded, color: Colors.white, size: 20),
              SizedBox(width: 6),
              Text(
                'Tandai Dibaca',
                style: TextStyle(
                  color: Colors.white,
                  fontWeight: FontWeight.w800,
                  fontSize: 12.5,
                ),
              ),
            ],
          ),
        ),
        confirmDismiss: (_) async {
          await _markRead(item);
          return false;
        },
        child: card,
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      backgroundColor: AppColors.ivory,
      appBar: AppBar(
        backgroundColor: AppColors.ivory,
        surfaceTintColor: Colors.transparent,
        foregroundColor: AppColors.espresso,
        elevation: 0,
        bottom: const PreferredSize(
          preferredSize: Size.fromHeight(1),
          child: Divider(height: 1, color: AppColors.warmBorder),
        ),
        title: Row(
          children: [
            const Text(
              'Notifikasi',
              style: TextStyle(
                fontSize: 18,
                fontWeight: FontWeight.w800,
                color: AppColors.espresso,
              ),
            ),
            if (!_isBlockedByTokenSession && _unreadCount > 0) ...[
              const SizedBox(width: 8),
              Container(
                padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
                decoration: BoxDecoration(
                  color: AppColors.terracottaSoft,
                  borderRadius: BorderRadius.circular(12),
                  border: Border.all(color: AppColors.terracottaBorder),
                ),
                child: Text(
                  '$_unreadCount baru',
                  style: _tabular.copyWith(
                    fontSize: 11,
                    fontWeight: FontWeight.w800,
                    color: AppColors.terracottaDeep,
                  ),
                ),
              ),
            ],
          ],
        ),
        actions: [
          if (!_isBlockedByTokenSession)
            TextButton.icon(
              key: const Key('notif-mark-all-btn'),
              style: TextButton.styleFrom(
                foregroundColor: AppColors.terracottaDark,
                minimumSize: const Size(48, 48),
                padding: const EdgeInsets.symmetric(horizontal: 12),
              ),
              onPressed: (_unreadCount > 0 && !_markingAll)
                  ? _markAllRead
                  : null,
              icon: _markingAll
                  ? const SizedBox(
                      width: 15,
                      height: 15,
                      child: CircularProgressIndicator(strokeWidth: 2),
                    )
                  : const Icon(Icons.done_all_rounded, size: 18),
              label: const Text(
                'Tandai Semua Dibaca',
                style: TextStyle(fontSize: 12, fontWeight: FontWeight.w800),
              ),
            ),
        ],
      ),
      body: _isBlockedByTokenSession
          ? const Padding(
              padding: EdgeInsets.all(16),
              child: InfoBanner(
                message:
                    'Pusat notifikasi tidak tersedia pada mode sesi token sementara siswa.',
                icon: Icons.info_outline_rounded,
                tone: ChipTone(
                  AppColors.terracottaSoft,
                  AppColors.terracottaBorder,
                  AppColors.terracottaDeep,
                ),
              ),
            )
          : Column(
              children: [
                Padding(
                  padding: const EdgeInsets.fromLTRB(16, 12, 16, 10),
                  child: Row(
                    children: [
                      _buildFilterSegment(
                        key: const Key('notif-filter-all'),
                        label: 'Semua',
                        selected: !_unreadOnly,
                        onTap: () => _switchFilter(false),
                      ),
                      const SizedBox(width: 10),
                      _buildFilterSegment(
                        key: const Key('notif-filter-unread'),
                        label: 'Belum Dibaca',
                        selected: _unreadOnly,
                        badgeCount: _unreadCount,
                        onTap: () => _switchFilter(true),
                      ),
                    ],
                  ),
                ),
                Expanded(
                  child: _loading && _items.isEmpty
                      ? const SkeletonList(rows: 5)
                      : _error != null && _items.isEmpty
                          ? ErrorState(
                              message: _error!,
                              onRetry: () => _load(reset: true),
                            )
                          : RefreshIndicator(
                              onRefresh: () => _load(reset: true),
                              child: _items.isEmpty
                                  ? ListView(
                                      physics:
                                          const AlwaysScrollableScrollPhysics(),
                                      padding: const EdgeInsets.all(24),
                                      children: [
                                        const SizedBox(height: 48),
                                        EmptyState(
                                          title: _unreadOnly
                                              ? 'Semua notifikasi sudah dibaca'
                                              : 'Belum ada notifikasi',
                                          message: _unreadOnly
                                              ? 'Tidak ada pemberitahuan baru yang belum dibaca saat ini.'
                                              : 'Pembaruan materi, tugas, nilai, CBT, dan rapor resmi akan tampil di sini.',
                                          icon: Icons.notifications_none_rounded,
                                        ),
                                      ],
                                    )
                                  : ListView.builder(
                                      physics:
                                          const AlwaysScrollableScrollPhysics(),
                                      padding: const EdgeInsets.fromLTRB(
                                          16, 4, 16, 28),
                                      itemCount: _items.length +
                                          (_items.length < _total ? 1 : 0),
                                      itemBuilder: (context, index) {
                                        if (index >= _items.length) {
                                          return Padding(
                                            padding:
                                                const EdgeInsets.only(top: 6),
                                            child: OutlinedButton(
                                              style: OutlinedButton.styleFrom(
                                                minimumSize:
                                                    const Size.fromHeight(48),
                                                foregroundColor:
                                                    AppColors.terracottaDeep,
                                                side: const BorderSide(
                                                  color:
                                                      AppColors.terracottaBorder,
                                                ),
                                              ),
                                              onPressed: _loadingMore
                                                  ? null
                                                  : () => _load(reset: false),
                                              child: _loadingMore
                                                  ? const SizedBox(
                                                      width: 18,
                                                      height: 18,
                                                      child:
                                                          CircularProgressIndicator(
                                                        strokeWidth: 2,
                                                      ),
                                                    )
                                                  : const Text(
                                                      'Muat Lebih Banyak',
                                                      style: TextStyle(
                                                        fontWeight:
                                                            FontWeight.w800,
                                                      ),
                                                    ),
                                            ),
                                          );
                                        }
                                        return _buildNotificationCard(
                                            _items[index]);
                                      },
                                    ),
                            ),
                ),
              ],
            ),
    );
  }
}
