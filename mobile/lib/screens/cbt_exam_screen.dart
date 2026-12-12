import 'dart:async';
import 'dart:convert';
import 'dart:typed_data';

import 'package:flutter/material.dart';
import 'package:shared_preferences/shared_preferences.dart';

import '../core/api_client.dart';
import '../core/json_utils.dart';
import '../widgets/common.dart';

String _cleanHtmlText(String raw) {
  return raw
      .replaceAll(RegExp(r'<br\s*/?>', caseSensitive: false), '\n')
      .replaceAll(RegExp(r'</p\s*>', caseSensitive: false), '\n\n')
      .replaceAll(RegExp(r'<[^>]*>'), '')
      .replaceAll('&nbsp;', ' ')
      .replaceAll('&amp;', '&')
      .replaceAll('&lt;', '<')
      .replaceAll('&gt;', '>')
      .replaceAll('&quot;', '"')
      .trim();
}

String _formatCountdown(int totalSeconds) {
  final safe = totalSeconds < 0 ? 0 : totalSeconds;
  final hrs = safe ~/ 3600;
  final mins = (safe % 3600) ~/ 60;
  final secs = safe % 60;
  final mm = mins.toString().padLeft(2, '0');
  final ss = secs.toString().padLeft(2, '0');
  if (hrs > 0) {
    return '${hrs.toString().padLeft(2, '0')}:$mm:$ss';
  }
  return '$mm:$ss';
}

String _shortDateTime(String raw) {
  final parsed = DateTime.tryParse(raw)?.toLocal();
  if (parsed == null) return raw.isEmpty ? '-' : raw;
  final hh = parsed.hour.toString().padLeft(2, '0');
  final mm = parsed.minute.toString().padLeft(2, '0');
  return '${formatIndoShortDate(parsed)} · $hh:$mm';
}

String _questionTypeLabel(String type) {
  switch (type) {
    case 'mcq_single':
      return 'Pilihan Ganda';
    case 'mcq_multi':
      return 'Pilihan Ganda Majemuk';
    case 'true_false':
      return 'Benar / Salah';
    case 'short_answer':
      return 'Isian Singkat';
    case 'essay':
      return 'Esai / Uraian';
    default:
      return type;
  }
}

String _categoryLabel(String cat) {
  switch (cat) {
    case 'sumatif':
      return 'Sumatif';
    case 'sas_sat':
      return 'SAS / SAT';
    default:
      return 'Formatif';
  }
}

bool _isAnswerFilled(String questionType, Map<String, dynamic>? answer) {
  if (answer == null || answer.isEmpty) return false;
  switch (questionType) {
    case 'mcq_single':
      return jStr(answer['selected_key']).trim().isNotEmpty;
    case 'mcq_multi':
      final keys = answer['selected_keys'];
      return keys is List && keys.isNotEmpty;
    case 'true_false':
      return answer['value'] is bool;
    case 'short_answer':
    case 'essay':
      return jStr(answer['text']).trim().isNotEmpty;
    default:
      return false;
  }
}

String _formatAnswerText(dynamic raw) {
  if (raw == null) return '(Tidak dijawab)';
  if (raw is Map) {
    final m = Map<String, dynamic>.from(raw);
    if (m['selected_key'] != null) return jStr(m['selected_key']);
    if (m['correct_key'] != null) return jStr(m['correct_key']);
    if (m['selected_keys'] is List) {
      return (m['selected_keys'] as List).map((e) => e.toString()).join(', ');
    }
    if (m['correct_keys'] is List) {
      return (m['correct_keys'] as List).map((e) => e.toString()).join(', ');
    }
    if (m['value'] is bool) return (m['value'] as bool) ? 'Benar' : 'Salah';
    if (m['text'] != null) {
      final t = jStr(m['text']).trim();
      return t.isEmpty ? '(Kosong)' : t;
    }
    if (m['accepted'] is List) {
      return (m['accepted'] as List).map((e) => e.toString()).join(' / ');
    }
  }
  return raw.toString();
}

enum _CbtViewMode { briefing, runner, result }

enum _AutosaveStatus { saved, saving, offlineQueued, error }

class _LocalAnswerEntry {
  _LocalAnswerEntry({
    required this.answer,
    required this.isFlagged,
    required this.clientSeq,
  });

  factory _LocalAnswerEntry.fromJson(Map<String, dynamic> json) {
    final rawAns = json['answer'];
    return _LocalAnswerEntry(
      answer: rawAns is Map ? Map<String, dynamic>.from(rawAns) : null,
      isFlagged: jBool(json['is_flagged']),
      clientSeq: jInt(json['client_seq'], 0),
    );
  }

  final Map<String, dynamic>? answer;
  final bool isFlagged;
  final int clientSeq;

  Map<String, dynamic> toJson() => <String, dynamic>{
        'answer': answer,
        'is_flagged': isFlagged,
        'client_seq': clientSeq,
      };
}

/// Layar Ujian CBT bebas distraksi (Material 3):
/// mendukung semua 5 tipe soal, timer tersinkron server, autosave + antrean offline
/// (`SharedPreferences` + monotonic `client_seq`), navigasi soal bottom sheet,
/// proteksi tombol Back (`PopScope`), serta ringkasan hasil.
class CbtExamScreen extends StatefulWidget {
  const CbtExamScreen({
    super.key,
    required this.examId,
    this.client,
    this.isStandaloneSession = false,
    this.onExitSession,
    this.autosaveDebounce = const Duration(milliseconds: 1500),
  });

  final String examId;
  final ApiClient? client;
  final bool isStandaloneSession;
  final VoidCallback? onExitSession;
  final Duration autosaveDebounce;

  @override
  State<CbtExamScreen> createState() => _CbtExamScreenState();
}

class _CbtExamScreenState extends State<CbtExamScreen>
    with WidgetsBindingObserver {
  ApiClient get _client => widget.client ?? apiClient;

  _CbtViewMode _mode = _CbtViewMode.briefing;
  bool _loading = true;
  String? _error;

  // Briefing data
  JsonMap _exam = {};
  List<JsonMap> _myAttempts = [];

  // Active runner state
  JsonMap _attempt = {};
  List<JsonMap> _questions = [];
  int _currentIndex = 0;
  final Map<String, _LocalAnswerEntry> _answers = {};
  final Set<String> _dirtyIds = {};
  _AutosaveStatus _saveStatus = _AutosaveStatus.saved;
  bool _starting = false;
  bool _submitting = false;
  bool _flushing = false;
  bool _expiredHandled = false;
  bool _expiredNotice = false;

  int _serverOffsetMs = 0;
  int _remainingSeconds = 0;
  Timer? _countdownTimer;
  Timer? _debounceTimer;

  // Text controller synced to current short_answer / essay question
  final TextEditingController _textAnswerCtrl = TextEditingController();
  String _boundTextQuestionId = '';

  // Result state
  JsonMap _result = {};

  // Cached authenticated question images
  final Map<String, Uint8List> _mediaBytes = {};
  final Set<String> _mediaLoading = {};
  final Set<String> _mediaFailed = {};

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    _loadExamBriefing();
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    _countdownTimer?.cancel();
    _debounceTimer?.cancel();
    _textAnswerCtrl.dispose();
    super.dispose();
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state == AppLifecycleState.paused ||
        state == AppLifecycleState.inactive) {
      if (_mode == _CbtViewMode.runner && _dirtyIds.isNotEmpty) {
        _flushDirtyAnswers();
      }
    } else if (state == AppLifecycleState.resumed) {
      if (_mode == _CbtViewMode.runner && _dirtyIds.isNotEmpty) {
        _flushDirtyAnswers();
      }
    }
  }

  void _syncServerClock(dynamic serverNowRaw) {
    final parsed = DateTime.tryParse(jStr(serverNowRaw));
    if (parsed != null) {
      _serverOffsetMs = parsed.toUtc().millisecondsSinceEpoch -
          DateTime.now().toUtc().millisecondsSinceEpoch;
    }
  }

  String _queuePrefKey(String attemptId) => 'aksarakelas_cbt_queue_$attemptId';

  Future<void> _persistQueue(String attemptId) async {
    try {
      final prefs = await SharedPreferences.getInstance();
      final payload = <String, dynamic>{
        'entries': {
          for (final e in _answers.entries) e.key: e.value.toJson(),
        },
        'dirty_ids': _dirtyIds.toList(),
      };
      await prefs.setString(_queuePrefKey(attemptId), jsonEncode(payload));
    } catch (_) {
      // ignore storage failures
    }
  }

  Future<void> _clearPersistedQueue(String attemptId) async {
    try {
      final prefs = await SharedPreferences.getInstance();
      await prefs.remove(_queuePrefKey(attemptId));
    } catch (_) {}
  }

  Future<void> _mergePersistedQueue(String attemptId) async {
    try {
      final prefs = await SharedPreferences.getInstance();
      final raw = prefs.getString(_queuePrefKey(attemptId));
      if (raw == null || raw.isEmpty) return;
      final decoded = jsonDecode(raw);
      if (decoded is! Map) return;
      final entriesRaw = decoded['entries'];
      if (entriesRaw is Map) {
        for (final kv in entriesRaw.entries) {
          final eqId = kv.key.toString();
          if (kv.value is Map) {
            final local = _LocalAnswerEntry.fromJson(
              Map<String, dynamic>.from(kv.value as Map),
            );
            final server = _answers[eqId];
            if (server == null || local.clientSeq > server.clientSeq) {
              _answers[eqId] = local;
              _dirtyIds.add(eqId);
            }
          }
        }
      }
      final dirtyRaw = decoded['dirty_ids'];
      if (dirtyRaw is List) {
        for (final id in dirtyRaw) {
          final s = id.toString();
          if (_answers.containsKey(s)) _dirtyIds.add(s);
        }
      }
    } catch (_) {}
  }

  Future<void> _loadExamBriefing() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final data = await _client.getCbtExamDetail(widget.examId);
      _syncServerClock(data['server_now']);
      if (!mounted) return;
      setState(() {
        _exam = jMap(data['exam']);
        _myAttempts = jList(data['my_attempts']);
        _mode = _CbtViewMode.briefing;
      });
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } catch (_) {
      if (mounted) setState(() => _error = 'Gagal memuat informasi ujian CBT.');
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  Future<void> _startOrResumeAttempt() async {
    setState(() => _starting = true);
    try {
      final dto = await _client.startOrResumeCbtAttempt(widget.examId);
      await _hydrateAttempt(dto);
    } on ApiException catch (e) {
      if (mounted) showSnack(context, e.message, error: true);
    } catch (_) {
      if (mounted) {
        showSnack(context, 'Gagal memulai percobaan ujian.', error: true);
      }
    } finally {
      if (mounted) setState(() => _starting = false);
    }
  }

  Future<void> _hydrateAttempt(JsonMap dto) async {
    _syncServerClock(dto['server_now']);
    final attemptId = entityId(dto);
    final status = jStr(dto['status'], 'in_progress');
    if (status != 'in_progress') {
      _attempt = dto;
      await _loadAttemptResult(attemptId);
      return;
    }

    _answers.clear();
    _dirtyIds.clear();
    for (final saved in jList(dto['saved_answers'])) {
      final eqId = jStr(saved['exam_question_id']);
      if (eqId.isEmpty) continue;
      final rawAns = saved['answer'];
      _answers[eqId] = _LocalAnswerEntry(
        answer: rawAns is Map ? Map<String, dynamic>.from(rawAns) : null,
        isFlagged: jBool(saved['is_flagged']),
        clientSeq: jInt(saved['client_seq'], 0),
      );
    }

    await _mergePersistedQueue(attemptId);

    _expiredHandled = false;
    _expiredNotice = false;
    final questions = jList(dto['questions']);

    if (!mounted) return;
    setState(() {
      _attempt = dto;
      _questions = questions;
      _currentIndex = 0;
      _mode = _CbtViewMode.runner;
      _saveStatus = _dirtyIds.isNotEmpty
          ? _AutosaveStatus.offlineQueued
          : _AutosaveStatus.saved;
      _remainingSeconds = _computeRemainingSeconds();
    });
    _bindTextControllerForCurrentQuestion();
    _startCountdownTimer();

    if (_dirtyIds.isNotEmpty) {
      unawaited(_flushDirtyAnswers());
    }
  }

  int _computeRemainingSeconds() {
    final exp = DateTime.tryParse(jStr(_attempt['expires_at']));
    if (exp == null) return 0;
    final nowServerMs =
        DateTime.now().toUtc().millisecondsSinceEpoch + _serverOffsetMs;
    final diffSec =
        ((exp.toUtc().millisecondsSinceEpoch - nowServerMs) / 1000).floor();
    return diffSec < 0 ? 0 : diffSec;
  }

  void _startCountdownTimer() {
    _countdownTimer?.cancel();
    _countdownTimer = Timer.periodic(const Duration(seconds: 1), (_) {
      if (!mounted || _mode != _CbtViewMode.runner) return;
      final rem = _computeRemainingSeconds();
      if (rem != _remainingSeconds) {
        setState(() => _remainingSeconds = rem);
      }
      if (rem <= 0 && !_expiredHandled) {
        _handleExpiredTransition();
      }
    });
  }

  void _bindTextControllerForCurrentQuestion() {
    if (_questions.isEmpty) return;
    final q = _questions[_currentIndex];
    final eqId = jStr(q['exam_question_id']);
    final qType = jStr(q['question_type']);
    if (qType == 'short_answer' || qType == 'essay') {
      final text = jStr(_answers[eqId]?.answer?['text']);
      if (_boundTextQuestionId != eqId || _textAnswerCtrl.text != text) {
        _boundTextQuestionId = eqId;
        _textAnswerCtrl.text = text;
        _textAnswerCtrl.selection = TextSelection.collapsed(
          offset: text.length,
        );
      }
    } else {
      _boundTextQuestionId = '';
    }
  }

  void _updateLocalAnswer(
    String eqId, {
    Map<String, dynamic>? answer,
    bool clearAnswer = false,
    bool? isFlagged,
  }) {
    if (_mode != _CbtViewMode.runner) return;
    final attemptId = entityId(_attempt);
    if (attemptId.isEmpty) return;

    final prev = _answers[eqId];
    final nextSeq = (prev?.clientSeq ?? 0) + 1;
    final nextAns = clearAnswer ? null : (answer ?? prev?.answer);
    final nextFlag = isFlagged ?? prev?.isFlagged ?? false;

    setState(() {
      _answers[eqId] = _LocalAnswerEntry(
        answer: nextAns,
        isFlagged: nextFlag,
        clientSeq: nextSeq,
      );
      _dirtyIds.add(eqId);
      _saveStatus = _AutosaveStatus.saving;
    });

    unawaited(_persistQueue(attemptId));
    _debounceTimer?.cancel();
    _debounceTimer = Timer(widget.autosaveDebounce, () {
      unawaited(_flushDirtyAnswers());
    });
  }

  Future<bool> _flushDirtyAnswers() async {
    final attemptId = entityId(_attempt);
    if (attemptId.isEmpty || _mode != _CbtViewMode.runner) return true;
    if (_dirtyIds.isEmpty) {
      if (mounted) setState(() => _saveStatus = _AutosaveStatus.saved);
      return true;
    }
    if (_flushing) return false;
    _flushing = true;

    if (mounted) setState(() => _saveStatus = _AutosaveStatus.saving);

    final snapshotIds = _dirtyIds.toList();
    final batch = <Map<String, dynamic>>[];
    final sentSeqs = <String, int>{};
    for (final eqId in snapshotIds) {
      final entry = _answers[eqId];
      if (entry == null) continue;
      batch.add({
        'exam_question_id': eqId,
        'answer': entry.answer,
        'client_seq': entry.clientSeq,
        'is_flagged': entry.isFlagged,
      });
      sentSeqs[eqId] = entry.clientSeq;
    }

    if (batch.isEmpty) {
      _flushing = false;
      if (mounted) setState(() => _saveStatus = _AutosaveStatus.saved);
      return true;
    }

    try {
      final res = await _client.saveCbtAttemptAnswers(attemptId, batch);
      _syncServerClock(res['server_now']);
      for (final kv in sentSeqs.entries) {
        final latest = _answers[kv.key];
        if (latest == null || latest.clientSeq <= kv.value) {
          _dirtyIds.remove(kv.key);
        }
      }
      await _persistQueue(attemptId);
      if (mounted) {
        setState(() {
          _saveStatus = _dirtyIds.isEmpty
              ? _AutosaveStatus.saved
              : _AutosaveStatus.saving;
        });
      }
      return true;
    } on ApiException catch (e) {
      if (e.isAttemptExpired) {
        await _handleExpiredTransition();
        return false;
      }
      if (mounted) {
        setState(() {
          _saveStatus = e.statusCode == 0
              ? _AutosaveStatus.offlineQueued
              : _AutosaveStatus.error;
        });
      }
      return false;
    } catch (_) {
      if (mounted) {
        setState(() => _saveStatus = _AutosaveStatus.offlineQueued);
      }
      return false;
    } finally {
      _flushing = false;
    }
  }

  Future<void> _handleExpiredTransition() async {
    if (_expiredHandled) return;
    _expiredHandled = true;
    _countdownTimer?.cancel();
    _debounceTimer?.cancel();
    final attemptId = entityId(_attempt);
    _dirtyIds.clear();
    if (attemptId.isNotEmpty) {
      await _clearPersistedQueue(attemptId);
      try {
        await _client.submitCbtAttempt(attemptId);
      } catch (_) {}
      if (mounted) setState(() => _expiredNotice = true);
      await _loadAttemptResult(attemptId);
    }
  }

  Future<void> _loadAttemptResult(String attemptId) async {
    try {
      final res = await _client.getCbtAttemptResult(attemptId);
      if (!mounted) return;
      _countdownTimer?.cancel();
      setState(() {
        _result = res;
        _mode = _CbtViewMode.result;
      });
    } on ApiException catch (e) {
      if (mounted) showSnack(context, e.message, error: true);
    }
  }

  void _navigateToQuestion(int index) {
    if (_questions.isEmpty) return;
    final clamped = index.clamp(0, _questions.length - 1);
    if (_dirtyIds.isNotEmpty) {
      _debounceTimer?.cancel();
      unawaited(_flushDirtyAnswers());
    }
    setState(() => _currentIndex = clamped);
    _bindTextControllerForCurrentQuestion();
  }

  Future<void> _ensureMediaLoaded(String mediaId) async {
    if (mediaId.isEmpty ||
        _mediaBytes.containsKey(mediaId) ||
        _mediaLoading.contains(mediaId) ||
        _mediaFailed.contains(mediaId)) {
      return;
    }
    _mediaLoading.add(mediaId);
    try {
      final downloaded = await _client.downloadMediaObject(mediaId);
      if (!mounted) return;
      setState(() {
        _mediaBytes[mediaId] = downloaded.bytes;
        _mediaLoading.remove(mediaId);
      });
    } catch (_) {
      if (!mounted) return;
      setState(() {
        _mediaLoading.remove(mediaId);
        _mediaFailed.add(mediaId);
      });
    }
  }

  int _countAnswered() {
    var count = 0;
    for (final q in _questions) {
      final eqId = jStr(q['exam_question_id']);
      if (_isAnswerFilled(jStr(q['question_type']), _answers[eqId]?.answer)) {
        count++;
      }
    }
    return count;
  }

  int _countFlagged() {
    var count = 0;
    for (final q in _questions) {
      final eqId = jStr(q['exam_question_id']);
      if (_answers[eqId]?.isFlagged ?? false) count++;
    }
    return count;
  }

  Future<void> _confirmAndSubmit() async {
    final answered = _countAnswered();
    final flagged = _countFlagged();
    final unanswered = _questions.length - answered;

    final confirmed = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('Kumpulkan Ujian?'),
        content: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            const Text(
              'Setelah dikumpulkan, jawaban Anda tidak dapat diubah kembali.',
              style: TextStyle(fontSize: 13, color: AppColors.slate600),
            ),
            const SizedBox(height: 12),
            Text(
              'Dijawab: $answered / ${_questions.length} · Ragu-ragu: $flagged · Kosong: $unanswered',
              style: const TextStyle(
                fontSize: 12.5,
                fontWeight: FontWeight.w800,
                color: AppColors.slate900,
                fontFeatures: [FontFeature.tabularFigures()],
              ),
            ),
            if (unanswered > 0) ...[
              const SizedBox(height: 10),
              InfoBanner(
                message: 'Masih ada $unanswered soal belum dijawab.',
                icon: Icons.warning_amber_rounded,
                tone: toneAmber,
              ),
            ],
          ],
        ),
        actions: [
          TextButton(
            style: TextButton.styleFrom(minimumSize: const Size(48, 48)),
            onPressed: () => Navigator.of(ctx).pop(false),
            child: const Text('Periksa Lagi'),
          ),
          FilledButton(
            style: FilledButton.styleFrom(
              minimumSize: const Size(48, 48),
              backgroundColor: AppColors.emeraldDark,
            ),
            onPressed: () => Navigator.of(ctx).pop(true),
            child: const Text('Ya, Kumpulkan'),
          ),
        ],
      ),
    );

    if (confirmed != true) return;

    setState(() => _submitting = true);
    try {
      _debounceTimer?.cancel();
      if (_dirtyIds.isNotEmpty) {
        final ok = await _flushDirtyAnswers();
        if (!ok && !_expiredHandled) {
          if (mounted) {
            showSnack(
              context,
              'Jawaban belum tersinkron. Periksa koneksi lalu coba kumpulkan lagi.',
              error: true,
            );
          }
          return;
        }
      }
      if (_expiredHandled) return;
      final attemptId = entityId(_attempt);
      await _client.submitCbtAttempt(attemptId);
      await _clearPersistedQueue(attemptId);
      _dirtyIds.clear();
      if (mounted) showSnack(context, 'Ujian berhasil dikumpulkan.');
      await _loadAttemptResult(attemptId);
    } on ApiException catch (e) {
      if (mounted) showSnack(context, e.message, error: true);
    } finally {
      if (mounted) setState(() => _submitting = false);
    }
  }

  Future<void> _handleBackPressed() async {
    if (_mode != _CbtViewMode.runner) {
      if (widget.isStandaloneSession) {
        await _confirmExitStandaloneSession();
      } else if (mounted) {
        Navigator.of(context).pop();
      }
      return;
    }

    final leave = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('Keluar dari Lembar Ujian?'),
        content: Text(
          widget.isStandaloneSession
              ? 'Waktu ujian terus berjalan di server. Keluar sesi akan mengeluarkan akun token Anda.'
              : 'Waktu ujian tetap berjalan di server. Jawaban yang tersimpan dapat dilanjutkan kembali selama waktu masih tersedia.',
          style: const TextStyle(fontSize: 13, color: AppColors.slate600),
        ),
        actions: [
          TextButton(
            style: TextButton.styleFrom(minimumSize: const Size(48, 48)),
            onPressed: () => Navigator.of(ctx).pop(false),
            child: const Text('Tetap di Ujian'),
          ),
          FilledButton(
            style: FilledButton.styleFrom(
              minimumSize: const Size(48, 48),
              backgroundColor: const Color(0xFFBE123C),
            ),
            onPressed: () => Navigator.of(ctx).pop(true),
            child: Text(widget.isStandaloneSession ? 'Keluar Sesi' : 'Kembali'),
          ),
        ],
      ),
    );
    if (leave != true) return;
    if (_dirtyIds.isNotEmpty) {
      await _flushDirtyAnswers();
    }
    if (widget.isStandaloneSession) {
      widget.onExitSession?.call();
    } else if (mounted) {
      Navigator.of(context).pop();
    }
  }

  Future<void> _confirmExitStandaloneSession() async {
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('Keluar dari Sesi Ujian?'),
        content: const Text(
          'Anda akan keluar dari sesi token ujian ini. Pastikan ujian telah dikumpulkan.',
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(ctx).pop(false),
            child: const Text('Batal'),
          ),
          FilledButton(
            onPressed: () => Navigator.of(ctx).pop(true),
            child: const Text('Keluar Sesi'),
          ),
        ],
      ),
    );
    if (ok == true) {
      widget.onExitSession?.call();
    }
  }

  void _openNavigatorSheet() {
    final answered = _countAnswered();
    final flagged = _countFlagged();
    final unanswered = _questions.length - answered;

    showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      backgroundColor: Colors.white,
      shape: const RoundedRectangleBorder(
        borderRadius: BorderRadius.vertical(top: Radius.circular(24)),
      ),
      builder: (ctx) => Padding(
        padding: const EdgeInsets.fromLTRB(18, 16, 18, 22),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Row(
              children: [
                const Expanded(
                  child: Text(
                    'Navigasi Soal',
                    style: TextStyle(
                      fontSize: 16,
                      fontWeight: FontWeight.w800,
                      color: AppColors.slate900,
                    ),
                  ),
                ),
                IconButton(
                  onPressed: () => Navigator.of(ctx).pop(),
                  icon: const Icon(Icons.close_rounded),
                ),
              ],
            ),
            Text(
              'Dijawab $answered · Ragu-ragu $flagged · Belum $unanswered',
              style: const TextStyle(
                fontSize: 12,
                fontWeight: FontWeight.w700,
                color: AppColors.slate600,
                fontFeatures: [FontFeature.tabularFigures()],
              ),
            ),
            const SizedBox(height: 14),
            ConstrainedBox(
              constraints: const BoxConstraints(maxHeight: 340),
              child: GridView.builder(
                shrinkWrap: true,
                gridDelegate: const SliverGridDelegateWithFixedCrossAxisCount(
                  crossAxisCount: 5,
                  mainAxisSpacing: 8,
                  crossAxisSpacing: 8,
                  childAspectRatio: 1.1,
                ),
                itemCount: _questions.length,
                itemBuilder: (_, idx) {
                  final q = _questions[idx];
                  final eqId = jStr(q['exam_question_id']);
                  final entry = _answers[eqId];
                  final isAns = _isAnswerFilled(
                    jStr(q['question_type']),
                    entry?.answer,
                  );
                  final isFlag = entry?.isFlagged ?? false;
                  final isCurr = idx == _currentIndex;

                  Color bg = AppColors.slate100;
                  Color fg = AppColors.slate700;
                  Color border = AppColors.slate200;
                  if (isFlag) {
                    bg = const Color(0xFFFEF3C7);
                    fg = const Color(0xFF92400E);
                    border = const Color(0xFFF59E0B);
                  } else if (isAns) {
                    bg = AppColors.emeraldDark;
                    fg = Colors.white;
                    border = AppColors.emeraldDark;
                  }
                  if (isCurr) {
                    border = AppColors.indigo;
                  }

                  return Material(
                    color: bg,
                    borderRadius: BorderRadius.circular(12),
                    child: InkWell(
                      borderRadius: BorderRadius.circular(12),
                      onTap: () {
                        Navigator.of(ctx).pop();
                        _navigateToQuestion(idx);
                      },
                      child: Container(
                        alignment: Alignment.center,
                        decoration: BoxDecoration(
                          borderRadius: BorderRadius.circular(12),
                          border: Border.all(
                            color: border,
                            width: isCurr ? 2.5 : 1,
                          ),
                        ),
                        child: Text(
                          '${jInt(q['order'], idx + 1)}',
                          style: TextStyle(
                            fontSize: 13.5,
                            fontWeight: FontWeight.w800,
                            color: fg,
                            fontFeatures: const [FontFeature.tabularFigures()],
                          ),
                        ),
                      ),
                    ),
                  );
                },
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildMediaPreview(String mediaId) {
    if (mediaId.isEmpty) return const SizedBox.shrink();
    _ensureMediaLoaded(mediaId);

    final bytes = _mediaBytes[mediaId];
    if (bytes != null) {
      return Padding(
        padding: const EdgeInsets.only(top: 12),
        child: GestureDetector(
          onTap: () {
            showDialog<void>(
              context: context,
              builder: (ctx) => Dialog(
                backgroundColor: Colors.black,
                insetPadding: const EdgeInsets.all(12),
                child: Stack(
                  children: [
                    InteractiveViewer(
                      child: Center(child: Image.memory(bytes)),
                    ),
                    Positioned(
                      top: 8,
                      right: 8,
                      child: IconButton.filled(
                        onPressed: () => Navigator.of(ctx).pop(),
                        icon: const Icon(Icons.close_rounded),
                      ),
                    ),
                  ],
                ),
              ),
            );
          },
          child: ClipRRect(
            borderRadius: BorderRadius.circular(14),
            child: Container(
              constraints: const BoxConstraints(maxHeight: 220),
              decoration: BoxDecoration(
                border: Border.all(color: AppColors.slate200),
                borderRadius: BorderRadius.circular(14),
                color: Colors.white,
              ),
              child: Image.memory(bytes, fit: BoxFit.contain),
            ),
          ),
        ),
      );
    }

    if (_mediaFailed.contains(mediaId)) {
      return const Padding(
        padding: EdgeInsets.only(top: 10),
        child: Text(
          'Gambar soal tidak dapat dimuat.',
          style: TextStyle(fontSize: 12, color: AppColors.slate500),
        ),
      );
    }

    return const Padding(
      padding: EdgeInsets.only(top: 12),
      child: SizedBox(
        height: 80,
        child: Center(child: CircularProgressIndicator(strokeWidth: 2.2)),
      ),
    );
  }

  Widget _buildAutosavePill() {
    switch (_saveStatus) {
      case _AutosaveStatus.saved:
        return const Pill(
          'Tersimpan',
          tone: toneEmerald,
          icon: Icons.check_rounded,
        );
      case _AutosaveStatus.saving:
        return const Pill(
          'Menyimpan...',
          tone: toneIndigo,
          icon: Icons.sync_rounded,
        );
      case _AutosaveStatus.offlineQueued:
        return InkWell(
          borderRadius: BorderRadius.circular(20),
          onTap: _flushDirtyAnswers,
          child: const Pill(
            'Antre Simpan',
            tone: toneAmber,
            icon: Icons.cloud_off_rounded,
          ),
        );
      case _AutosaveStatus.error:
        return InkWell(
          borderRadius: BorderRadius.circular(20),
          onTap: _flushDirtyAnswers,
          child: const Pill(
            'Gagal · Ulang',
            tone: toneRose,
            icon: Icons.refresh_rounded,
          ),
        );
    }
  }

  @override
  Widget build(BuildContext context) {
    return PopScope(
      canPop: false,
      onPopInvokedWithResult: (didPop, _) {
        if (!didPop) {
          unawaited(_handleBackPressed());
        }
      },
      child: Scaffold(
        backgroundColor: AppColors.slate50,
        appBar: _buildAppBar(),
        body: SafeArea(
          top: false,
          child: _loading
              ? const Center(child: CircularProgressIndicator())
              : _error != null
                  ? ErrorState(message: _error!, onRetry: _loadExamBriefing)
                  : _mode == _CbtViewMode.briefing
                      ? _buildBriefingBody()
                      : _mode == _CbtViewMode.runner
                          ? _buildRunnerBody()
                          : _buildResultBody(),
        ),
      ),
    );
  }

  PreferredSizeWidget _buildAppBar() {
    if (_mode == _CbtViewMode.runner) {
      final isCritical = _remainingSeconds <= 60;
      final isWarning = _remainingSeconds > 60 && _remainingSeconds <= 300;
      return AppBar(
        backgroundColor: Colors.white,
        foregroundColor: AppColors.slate900,
        automaticallyImplyLeading: false,
        titleSpacing: 12,
        title: Row(
          children: [
            Container(
              padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 6),
              decoration: BoxDecoration(
                color: isCritical
                    ? const Color(0xFFFFF1F2)
                    : isWarning
                        ? const Color(0xFFFFFBEB)
                        : AppColors.slate100,
                borderRadius: BorderRadius.circular(10),
                border: Border.all(
                  color: isCritical
                      ? const Color(0xFFFDA4AF)
                      : isWarning
                          ? const Color(0xFFFCD34D)
                          : AppColors.slate200,
                ),
              ),
              child: Row(
                mainAxisSize: MainAxisSize.min,
                children: [
                  Icon(
                    Icons.timer_outlined,
                    size: 16,
                    color: isCritical
                        ? const Color(0xFFBE123C)
                        : isWarning
                            ? const Color(0xFFB45309)
                            : AppColors.slate900,
                  ),
                  const SizedBox(width: 5),
                  Text(
                    _formatCountdown(_remainingSeconds),
                    style: TextStyle(
                      fontSize: 15,
                      fontWeight: FontWeight.w800,
                      color: isCritical
                          ? const Color(0xFFBE123C)
                          : isWarning
                              ? const Color(0xFFB45309)
                              : AppColors.slate900,
                      fontFeatures: const [FontFeature.tabularFigures()],
                    ),
                  ),
                ],
              ),
            ),
            const SizedBox(width: 8),
            _buildAutosavePill(),
          ],
        ),
        actions: [
          Padding(
            padding: const EdgeInsets.only(right: 10),
            child: FilledButton(
              style: FilledButton.styleFrom(
                backgroundColor: AppColors.emeraldDark,
                minimumSize: const Size(48, 40),
                padding: const EdgeInsets.symmetric(horizontal: 14),
              ),
              onPressed: _submitting ? null : _confirmAndSubmit,
              child: _submitting
                  ? const SizedBox(
                      width: 16,
                      height: 16,
                      child: CircularProgressIndicator(
                        strokeWidth: 2,
                        color: Colors.white,
                      ),
                    )
                  : const Text(
                      'Kumpulkan',
                      style:
                          TextStyle(fontSize: 12.5, fontWeight: FontWeight.w800),
                    ),
            ),
          ),
        ],
      );
    }

    return AppBar(
      backgroundColor: AppColors.emeraldDeep,
      foregroundColor: Colors.white,
      leading: widget.isStandaloneSession
          ? null
          : IconButton(
              icon: const Icon(Icons.arrow_back_rounded),
              onPressed: () => unawaited(_handleBackPressed()),
            ),
      automaticallyImplyLeading: !widget.isStandaloneSession,
      title: Text(
        jStr(_exam['title'], 'Ujian CBT'),
        maxLines: 1,
        overflow: TextOverflow.ellipsis,
        style: const TextStyle(fontSize: 16, fontWeight: FontWeight.w800),
      ),
      actions: [
        if (widget.isStandaloneSession)
          TextButton(
            style: TextButton.styleFrom(
              foregroundColor: Colors.white,
              minimumSize: const Size(48, 48),
            ),
            onPressed: _confirmExitStandaloneSession,
            child: const Text(
              'Keluar Sesi',
              style: TextStyle(fontWeight: FontWeight.w800, fontSize: 12.5),
            ),
          ),
      ],
    );
  }

  Widget _buildBriefingBody() {
    final title = jStr(_exam['title'], 'Ujian CBT');
    final category = _categoryLabel(jStr(_exam['assessment_category']));
    final duration = jInt(_exam['duration_minutes'], 60);
    final qCount = jInt(_exam['question_count'], 0);
    final maxAttempts = jInt(_exam['max_attempts'], 1);
    final instructions = _cleanHtmlText(jStr(_exam['instructions_html']));
    final requireToken = jBool(_exam['require_session_token']);
    final status = jStr(_exam['status'], 'published');

    JsonMap? inProgress;
    JsonMap? latestFinished;
    for (final a in _myAttempts) {
      if (jStr(a['status']) == 'in_progress') {
        inProgress = a;
      } else {
        latestFinished = a;
      }
    }

    final needsToken = requireToken && !_client.isCbtExamSession;
    final exhausted = inProgress == null && _myAttempts.length >= maxAttempts;
    final canStart =
        _client.isSiswa && status == 'published' && !needsToken && !exhausted;

    return ListView(
      padding: const EdgeInsets.all(16),
      children: [
        SoftCard(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Wrap(
                spacing: 6,
                runSpacing: 6,
                children: [
                  Pill(category, tone: toneIndigo),
                  if (requireToken)
                    const Pill(
                      'Wajib Token CBT',
                      tone: toneAmber,
                      icon: Icons.key_rounded,
                    ),
                ],
              ),
              const SizedBox(height: 10),
              Text(
                title,
                style: const TextStyle(
                  fontSize: 19,
                  fontWeight: FontWeight.w800,
                  color: AppColors.slate900,
                ),
              ),
              const SizedBox(height: 14),
              Row(
                children: [
                  Expanded(
                    child: _MetricBox(label: 'Durasi', value: '$duration mnt'),
                  ),
                  const SizedBox(width: 8),
                  Expanded(
                    child: _MetricBox(label: 'Jumlah Soal', value: '$qCount'),
                  ),
                  const SizedBox(width: 8),
                  Expanded(
                    child: _MetricBox(
                      label: 'Percobaan',
                      value: '${_myAttempts.length}/$maxAttempts',
                    ),
                  ),
                ],
              ),
              const SizedBox(height: 12),
              Text(
                'Jadwal: ${_shortDateTime(jStr(_exam['opens_at']))} — ${_shortDateTime(jStr(_exam['closes_at']))}',
                style: const TextStyle(
                  fontSize: 12,
                  color: AppColors.slate600,
                  fontFeatures: [FontFeature.tabularFigures()],
                ),
              ),
              if (instructions.isNotEmpty) ...[
                const SizedBox(height: 14),
                Container(
                  width: double.infinity,
                  padding: const EdgeInsets.all(12),
                  decoration: BoxDecoration(
                    color: AppColors.slate50,
                    borderRadius: BorderRadius.circular(12),
                    border: Border.all(color: AppColors.slate200),
                  ),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      const Text(
                        'Petunjuk Pengerjaan',
                        style: TextStyle(
                          fontSize: 12,
                          fontWeight: FontWeight.w800,
                          color: AppColors.slate700,
                        ),
                      ),
                      const SizedBox(height: 6),
                      Text(
                        instructions,
                        style: const TextStyle(
                          fontSize: 13.5,
                          height: 1.45,
                          color: AppColors.slate700,
                        ),
                      ),
                    ],
                  ),
                ),
              ],
              const SizedBox(height: 14),
              const InfoBanner(
                message:
                    'Jawaban tersimpan otomatis. Jika sinyal terputus, jawaban diantrekan dan dikirim saat tersambung kembali.',
                icon: Icons.verified_user_outlined,
                tone: toneEmerald,
              ),
              if (needsToken) ...[
                const SizedBox(height: 10),
                const InfoBanner(
                  message:
                      'Ujian ini mewajibkan masuk dengan Token Sesi CBT khusus dari guru.',
                  icon: Icons.key_rounded,
                  tone: toneAmber,
                ),
              ],
              const SizedBox(height: 16),
              if (canStart)
                SizedBox(
                  width: double.infinity,
                  child: FilledButton.icon(
                    style: FilledButton.styleFrom(
                      minimumSize: const Size(double.infinity, 52),
                      backgroundColor: AppColors.emeraldDark,
                    ),
                    onPressed: _starting ? null : _startOrResumeAttempt,
                    icon: _starting
                        ? const SizedBox(
                            width: 18,
                            height: 18,
                            child: CircularProgressIndicator(
                              strokeWidth: 2,
                              color: Colors.white,
                            ),
                          )
                        : const Icon(Icons.play_arrow_rounded, size: 22),
                    label: Text(
                      inProgress != null
                          ? 'Lanjutkan Ujian'
                          : 'Mulai Ujian Sekarang',
                      style: const TextStyle(
                        fontSize: 15,
                        fontWeight: FontWeight.w800,
                      ),
                    ),
                  ),
                ),
              if (latestFinished != null) ...[
                const SizedBox(height: 10),
                SizedBox(
                  width: double.infinity,
                  child: OutlinedButton.icon(
                    style: OutlinedButton.styleFrom(
                      minimumSize: const Size(double.infinity, 48),
                    ),
                    onPressed: () =>
                        _loadAttemptResult(entityId(latestFinished!)),
                    icon: const Icon(Icons.fact_check_outlined, size: 18),
                    label: Text(
                      'Lihat Hasil Percobaan #${jInt(latestFinished['attempt_no'], 1)}',
                    ),
                  ),
                ),
              ],
            ],
          ),
        ),
      ],
    );
  }

  Widget _buildRunnerBody() {
    if (_questions.isEmpty) {
      return const EmptyState(
        title: 'Tidak ada soal',
        message: 'Ujian ini tidak memiliki daftar soal.',
        icon: Icons.quiz_outlined,
      );
    }

    final q = _questions[_currentIndex];
    final eqId = jStr(q['exam_question_id']);
    final qType = jStr(q['question_type']);
    final order = jInt(q['order'], _currentIndex + 1);
    final points = jDouble(q['points']) ?? 1;
    final stemText = _cleanHtmlText(jStr(q['stem_html']));
    final mediaId = jStr(q['media_object_id']);
    final entry = _answers[eqId];
    final currentAns = entry?.answer;
    final isFlagged = entry?.isFlagged ?? false;
    final answeredCount = _countAnswered();

    return Column(
      children: [
        // Compact Question Progress Strip + Navigator Trigger
        Container(
          color: Colors.white,
          padding: const EdgeInsets.fromLTRB(14, 8, 14, 10),
          child: Row(
            children: [
              Container(
                padding:
                    const EdgeInsets.symmetric(horizontal: 10, vertical: 5),
                decoration: BoxDecoration(
                  color: AppColors.indigo,
                  borderRadius: BorderRadius.circular(8),
                ),
                child: Text(
                  'No. $order / ${_questions.length}',
                  style: const TextStyle(
                    fontSize: 12,
                    fontWeight: FontWeight.w800,
                    color: Colors.white,
                    fontFeatures: [FontFeature.tabularFigures()],
                  ),
                ),
              ),
              const SizedBox(width: 8),
              Expanded(
                child: Text(
                  '${_questionTypeLabel(qType)} · ${formatNumber(points)} pt',
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: const TextStyle(
                    fontSize: 12,
                    fontWeight: FontWeight.w700,
                    color: AppColors.slate600,
                    fontFeatures: [FontFeature.tabularFigures()],
                  ),
                ),
              ),
              OutlinedButton.icon(
                style: OutlinedButton.styleFrom(
                  minimumSize: const Size(48, 40),
                  padding: const EdgeInsets.symmetric(horizontal: 10),
                ),
                onPressed: _openNavigatorSheet,
                icon: const Icon(Icons.grid_view_rounded, size: 16),
                label: Text(
                  '$answeredCount/${_questions.length}',
                  style: const TextStyle(
                    fontSize: 12,
                    fontWeight: FontWeight.w800,
                    fontFeatures: [FontFeature.tabularFigures()],
                  ),
                ),
              ),
            ],
          ),
        ),
        const Divider(height: 1, color: AppColors.slate200),

        // Scrollable Question Content
        Expanded(
          child: ListView(
            padding: const EdgeInsets.fromLTRB(14, 14, 14, 24),
            children: [
              SoftCard(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Row(
                      children: [
                        const Expanded(
                          child: Text(
                            'Pertanyaan',
                            style: TextStyle(
                              fontSize: 11.5,
                              fontWeight: FontWeight.w800,
                              color: AppColors.slate500,
                            ),
                          ),
                        ),
                        InkWell(
                          borderRadius: BorderRadius.circular(10),
                          onTap: () => _updateLocalAnswer(
                            eqId,
                            isFlagged: !isFlagged,
                          ),
                          child: Container(
                            constraints: const BoxConstraints(minHeight: 40),
                            padding: const EdgeInsets.symmetric(
                              horizontal: 10,
                              vertical: 6,
                            ),
                            decoration: BoxDecoration(
                              color: isFlagged
                                  ? const Color(0xFFFEF3C7)
                                  : AppColors.slate50,
                              borderRadius: BorderRadius.circular(10),
                              border: Border.all(
                                color: isFlagged
                                    ? const Color(0xFFF59E0B)
                                    : AppColors.slate200,
                              ),
                            ),
                            child: Row(
                              mainAxisSize: MainAxisSize.min,
                              children: [
                                Icon(
                                  isFlagged
                                      ? Icons.flag_rounded
                                      : Icons.flag_outlined,
                                  size: 16,
                                  color: isFlagged
                                      ? const Color(0xFFB45309)
                                      : AppColors.slate600,
                                ),
                                const SizedBox(width: 5),
                                Text(
                                  isFlagged ? 'Ragu-ragu' : 'Tandai Ragu',
                                  style: TextStyle(
                                    fontSize: 12,
                                    fontWeight: FontWeight.w800,
                                    color: isFlagged
                                        ? const Color(0xFF92400E)
                                        : AppColors.slate600,
                                  ),
                                ),
                              ],
                            ),
                          ),
                        ),
                      ],
                    ),
                    const SizedBox(height: 10),
                    Text(
                      stemText,
                      style: const TextStyle(
                        fontSize: 15.5,
                        height: 1.55,
                        fontWeight: FontWeight.w600,
                        color: AppColors.slate900,
                      ),
                    ),
                    if (mediaId.isNotEmpty) _buildMediaPreview(mediaId),
                  ],
                ),
              ),
              const SizedBox(height: 12),
              _buildAnswerInputs(q, eqId, qType, currentAns),
            ],
          ),
        ),

        // Bottom Prev / Next Bar
        Container(
          decoration: const BoxDecoration(
            color: Colors.white,
            border: Border(top: BorderSide(color: AppColors.slate200)),
          ),
          padding: const EdgeInsets.fromLTRB(14, 10, 14, 12),
          child: Row(
            children: [
              Expanded(
                child: OutlinedButton.icon(
                  style: OutlinedButton.styleFrom(
                    minimumSize: const Size(48, 48),
                  ),
                  onPressed: _currentIndex > 0
                      ? () => _navigateToQuestion(_currentIndex - 1)
                      : null,
                  icon: const Icon(Icons.arrow_back_rounded, size: 18),
                  label: const Text('Sebelumnya'),
                ),
              ),
              const SizedBox(width: 10),
              Expanded(
                child: _currentIndex < _questions.length - 1
                    ? FilledButton.icon(
                        style: FilledButton.styleFrom(
                          minimumSize: const Size(48, 48),
                          backgroundColor: AppColors.indigo,
                        ),
                        onPressed: () =>
                            _navigateToQuestion(_currentIndex + 1),
                        icon: const Icon(Icons.arrow_forward_rounded, size: 18),
                        label: const Text('Berikutnya'),
                      )
                    : FilledButton.icon(
                        style: FilledButton.styleFrom(
                          minimumSize: const Size(48, 48),
                          backgroundColor: AppColors.emeraldDark,
                        ),
                        onPressed: _submitting ? null : _confirmAndSubmit,
                        icon: const Icon(Icons.send_rounded, size: 18),
                        label: const Text('Kumpulkan'),
                      ),
              ),
            ],
          ),
        ),
      ],
    );
  }

  Widget _buildAnswerInputs(
    JsonMap q,
    String eqId,
    String qType,
    Map<String, dynamic>? currentAns,
  ) {
    if (qType == 'mcq_single') {
      final options = jList(q['options']);
      final selectedKey = jStr(currentAns?['selected_key']);
      return Column(
        children: [
          for (final opt in options)
            _OptionCard(
              keyLabel: jStr(opt['key']),
              text: _cleanHtmlText(jStr(opt['text_html'])),
              selected: selectedKey == jStr(opt['key']),
              isMulti: false,
              mediaWidget: jStr(opt['media_object_id']).isNotEmpty
                  ? _buildMediaPreview(jStr(opt['media_object_id']))
                  : null,
              onTap: () => _updateLocalAnswer(
                eqId,
                answer: {'selected_key': jStr(opt['key'])},
              ),
            ),
        ],
      );
    }

    if (qType == 'mcq_multi') {
      final options = jList(q['options']);
      final rawKeys = currentAns?['selected_keys'];
      final selectedKeys = rawKeys is List
          ? rawKeys.map((e) => e.toString()).toSet()
          : <String>{};
      return Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          const Padding(
            padding: EdgeInsets.only(bottom: 8, left: 2),
            child: Text(
              'Pilih satu atau lebih jawaban:',
              style: TextStyle(
                fontSize: 12,
                fontWeight: FontWeight.w700,
                color: AppColors.slate600,
              ),
            ),
          ),
          for (final opt in options)
            _OptionCard(
              keyLabel: jStr(opt['key']),
              text: _cleanHtmlText(jStr(opt['text_html'])),
              selected: selectedKeys.contains(jStr(opt['key'])),
              isMulti: true,
              mediaWidget: jStr(opt['media_object_id']).isNotEmpty
                  ? _buildMediaPreview(jStr(opt['media_object_id']))
                  : null,
              onTap: () {
                final k = jStr(opt['key']);
                final next = Set<String>.from(selectedKeys);
                if (next.contains(k)) {
                  next.remove(k);
                } else {
                  next.add(k);
                }
                if (next.isEmpty) {
                  _updateLocalAnswer(eqId, clearAnswer: true);
                } else {
                  _updateLocalAnswer(
                    eqId,
                    answer: {'selected_keys': next.toList()},
                  );
                }
              },
            ),
        ],
      );
    }

    if (qType == 'true_false') {
      final val = currentAns?['value'];
      return Row(
        children: [
          Expanded(
            child: _TrueFalseButton(
              label: 'Benar',
              selected: val == true,
              onTap: () => _updateLocalAnswer(eqId, answer: {'value': true}),
            ),
          ),
          const SizedBox(width: 10),
          Expanded(
            child: _TrueFalseButton(
              label: 'Salah',
              selected: val == false,
              onTap: () => _updateLocalAnswer(eqId, answer: {'value': false}),
            ),
          ),
        ],
      );
    }

    if (qType == 'short_answer') {
      return SoftCard(
        child: TextField(
          key: ValueKey('short-$eqId'),
          controller: _textAnswerCtrl,
          onChanged: (text) {
            if (text.isEmpty) {
              _updateLocalAnswer(eqId, clearAnswer: true);
            } else {
              _updateLocalAnswer(eqId, answer: {'text': text});
            }
          },
          decoration: const InputDecoration(
            labelText: 'Jawaban Singkat',
            hintText: 'Ketik jawaban Anda di sini...',
          ),
        ),
      );
    }

    // essay
    return SoftCard(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          TextField(
            key: ValueKey('essay-$eqId'),
            controller: _textAnswerCtrl,
            maxLines: 7,
            onChanged: (text) {
              if (text.isEmpty) {
                _updateLocalAnswer(eqId, clearAnswer: true);
              } else {
                _updateLocalAnswer(eqId, answer: {'text': text});
              }
            },
            decoration: const InputDecoration(
              labelText: 'Jawaban Esai / Uraian',
              hintText: 'Tulis jawaban lengkap Anda di sini...',
              alignLabelWithHint: true,
            ),
          ),
          const SizedBox(height: 6),
          Text(
            '${_textAnswerCtrl.text.length} karakter',
            textAlign: TextAlign.right,
            style: const TextStyle(
              fontSize: 11.5,
              color: AppColors.slate500,
              fontFeatures: [FontFeature.tabularFigures()],
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildResultBody() {
    final resultHidden = jBool(_result['result_hidden']);
    final finalScore = jDouble(_result['final_score']);
    final autoScore = jDouble(_result['auto_score']) ?? 0;
    final manualScore = jDouble(_result['manual_score']) ?? 0;
    final maxScore = jDouble(_result['max_score']) ?? 0;
    final needsEssay = jBool(_result['needs_essay_grading']);
    final availableAt = jStr(_result['available_at']);
    final items = jList(_result['items']);

    return ListView(
      padding: const EdgeInsets.all(16),
      children: [
        if (_expiredNotice) ...[
          const InfoBanner(
            message:
                'Waktu Ujian Habis — Jawaban Otomatis Dikumpulkan oleh sistem.',
            icon: Icons.timer_off_outlined,
            tone: toneAmber,
          ),
          const SizedBox(height: 12),
        ],
        SoftCard(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              const Pill(
                'Ujian Dikumpulkan',
                tone: toneEmerald,
                icon: Icons.check_circle_rounded,
              ),
              const SizedBox(height: 10),
              Text(
                jStr(_result['exam_title'], jStr(_exam['title'], 'Hasil Ujian')),
                style: const TextStyle(
                  fontSize: 18,
                  fontWeight: FontWeight.w800,
                  color: AppColors.slate900,
                ),
              ),
              if (jStr(_result['submitted_at']).isNotEmpty) ...[
                const SizedBox(height: 4),
                Text(
                  'Dikumpulkan: ${_shortDateTime(jStr(_result['submitted_at']))}',
                  style: const TextStyle(
                    fontSize: 12,
                    color: AppColors.slate500,
                    fontFeatures: [FontFeature.tabularFigures()],
                  ),
                ),
              ],
              const SizedBox(height: 14),
              if (resultHidden)
                InfoBanner(
                  message: availableAt.isNotEmpty
                      ? 'Nilai disembunyikan sementara. Dapat dilihat setelah ${_shortDateTime(availableAt)}.'
                      : 'Terima kasih telah menyelesaikan ujian. Nilai akan diumumkan oleh guru.',
                  icon: Icons.visibility_off_outlined,
                  tone: toneIndigo,
                )
              else ...[
                Row(
                  children: [
                    Expanded(
                      child: _MetricBox(
                        label: 'Nilai Akhir',
                        value: finalScore != null
                            ? finalScore.toStringAsFixed(1)
                            : '-',
                        highlight: true,
                      ),
                    ),
                    const SizedBox(width: 8),
                    Expanded(
                      child: _MetricBox(
                        label: 'Objektif',
                        value: formatNumber(autoScore),
                      ),
                    ),
                    const SizedBox(width: 8),
                    Expanded(
                      child: _MetricBox(
                        label: 'Maks',
                        value: formatNumber(maxScore),
                      ),
                    ),
                  ],
                ),
                if (manualScore > 0) ...[
                  const SizedBox(height: 8),
                  Text(
                    'Poin Esai Dinilai: ${formatNumber(manualScore)}',
                    style: const TextStyle(
                      fontSize: 12,
                      fontWeight: FontWeight.w700,
                      color: AppColors.slate600,
                      fontFeatures: [FontFeature.tabularFigures()],
                    ),
                  ),
                ],
                if (needsEssay) ...[
                  const SizedBox(height: 10),
                  const InfoBanner(
                    message:
                        'Soal esai sedang menunggu koreksi guru. Nilai akhir akan diperbarui setelah dinilai.',
                    icon: Icons.pending_actions_rounded,
                    tone: toneAmber,
                  ),
                ],
              ],
              const SizedBox(height: 16),
              if (widget.isStandaloneSession)
                SizedBox(
                  width: double.infinity,
                  child: FilledButton.icon(
                    style: FilledButton.styleFrom(
                      minimumSize: const Size(double.infinity, 48),
                      backgroundColor: AppColors.slate900,
                    ),
                    onPressed: _confirmExitStandaloneSession,
                    icon: const Icon(Icons.logout_rounded, size: 18),
                    label: const Text('Selesai & Keluar Sesi'),
                  ),
                )
              else
                SizedBox(
                  width: double.infinity,
                  child: OutlinedButton.icon(
                    style: OutlinedButton.styleFrom(
                      minimumSize: const Size(double.infinity, 48),
                    ),
                    onPressed: () => Navigator.of(context).pop(),
                    icon: const Icon(Icons.arrow_back_rounded, size: 18),
                    label: const Text('Kembali ke Kelas'),
                  ),
                ),
            ],
          ),
        ),
        if (!resultHidden && items.isNotEmpty) ...[
          const SizedBox(height: 14),
          const Text(
            'Rincian Jawaban',
            style: TextStyle(
              fontSize: 14,
              fontWeight: FontWeight.w800,
              color: AppColors.slate900,
            ),
          ),
          const SizedBox(height: 8),
          for (final item in items)
            SoftCard(
              margin: const EdgeInsets.only(bottom: 10),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    children: [
                      Text(
                        'Soal #${jInt(item['order'], 1)}',
                        style: const TextStyle(
                          fontSize: 12.5,
                          fontWeight: FontWeight.w800,
                          color: AppColors.slate700,
                          fontFeatures: [FontFeature.tabularFigures()],
                        ),
                      ),
                      const Spacer(),
                      Pill(
                        '${formatNumber(jDouble(item['points_awarded']) ?? 0)} / ${formatNumber(jDouble(item['points']) ?? 0)} pt',
                        tone: item['is_correct'] == true
                            ? toneEmerald
                            : item['is_correct'] == false
                                ? toneRose
                                : toneNeutral,
                      ),
                    ],
                  ),
                  const SizedBox(height: 6),
                  Text(
                    _cleanHtmlText(jStr(item['stem_html'])),
                    style: const TextStyle(
                      fontSize: 13.5,
                      color: AppColors.slate900,
                    ),
                  ),
                  const SizedBox(height: 8),
                  Text(
                    'Jawaban Anda: ${_formatAnswerText(item['student_answer'])}',
                    style: const TextStyle(
                      fontSize: 12.5,
                      fontWeight: FontWeight.w700,
                      color: AppColors.slate700,
                    ),
                  ),
                  if (item['correct_answer'] != null) ...[
                    const SizedBox(height: 4),
                    Text(
                      'Kunci: ${_formatAnswerText(item['correct_answer'])}',
                      style: const TextStyle(
                        fontSize: 12.5,
                        fontWeight: FontWeight.w700,
                        color: AppColors.emeraldDark,
                      ),
                    ),
                  ],
                  if (jStr(item['grader_feedback']).isNotEmpty) ...[
                    const SizedBox(height: 4),
                    Text(
                      'Catatan Guru: ${_cleanHtmlText(jStr(item['grader_feedback']))}',
                      style: const TextStyle(
                        fontSize: 12,
                        color: AppColors.indigo,
                      ),
                    ),
                  ],
                ],
              ),
            ),
        ],
      ],
    );
  }
}

class _MetricBox extends StatelessWidget {
  const _MetricBox({
    required this.label,
    required this.value,
    this.highlight = false,
  });

  final String label;
  final String value;
  final bool highlight;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 10),
      decoration: BoxDecoration(
        color: highlight ? AppColors.terracottaSoft : AppColors.slate50,
        borderRadius: BorderRadius.circular(12),
        border: Border.all(
          color: highlight ? AppColors.terracottaBorder : AppColors.slate200,
        ),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            label,
            style: TextStyle(
              fontSize: 11,
              fontWeight: FontWeight.w700,
              color: highlight ? AppColors.emeraldDark : AppColors.slate500,
            ),
          ),
          const SizedBox(height: 3),
          Text(
            value,
            style: TextStyle(
              fontSize: 16,
              fontWeight: FontWeight.w800,
              color: highlight ? AppColors.emeraldDeep : AppColors.slate900,
              fontFeatures: const [FontFeature.tabularFigures()],
            ),
          ),
        ],
      ),
    );
  }
}

class _OptionCard extends StatelessWidget {
  const _OptionCard({
    required this.keyLabel,
    required this.text,
    required this.selected,
    required this.isMulti,
    required this.onTap,
    this.mediaWidget,
  });

  final String keyLabel;
  final String text;
  final bool selected;
  final bool isMulti;
  final VoidCallback onTap;
  final Widget? mediaWidget;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 10),
      child: Material(
        color: selected ? AppColors.terracottaSoft : Colors.white,
        borderRadius: BorderRadius.circular(16),
        child: InkWell(
          borderRadius: BorderRadius.circular(16),
          onTap: onTap,
          child: Container(
            constraints: const BoxConstraints(minHeight: 54),
            padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
            decoration: BoxDecoration(
              borderRadius: BorderRadius.circular(16),
              border: Border.all(
                color: selected ? AppColors.emeraldDark : AppColors.slate200,
                width: selected ? 1.8 : 1,
              ),
            ),
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Container(
                  width: 30,
                  height: 30,
                  alignment: Alignment.center,
                  decoration: BoxDecoration(
                    color: selected ? AppColors.emeraldDark : AppColors.slate100,
                    borderRadius: BorderRadius.circular(isMulti ? 8 : 15),
                    border: Border.all(
                      color:
                          selected ? AppColors.emeraldDark : AppColors.slate200,
                    ),
                  ),
                  child: selected && isMulti
                      ? const Icon(Icons.check_rounded,
                          size: 16, color: Colors.white)
                      : Text(
                          keyLabel,
                          style: TextStyle(
                            fontSize: 12.5,
                            fontWeight: FontWeight.w800,
                            color: selected ? Colors.white : AppColors.slate700,
                          ),
                        ),
                ),
                const SizedBox(width: 12),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      if (text.isNotEmpty)
                        Text(
                          text,
                          style: TextStyle(
                            fontSize: 14.5,
                            height: 1.45,
                            fontWeight:
                                selected ? FontWeight.w700 : FontWeight.w500,
                            color: AppColors.slate900,
                          ),
                        ),
                      if (mediaWidget != null) mediaWidget!,
                    ],
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _TrueFalseButton extends StatelessWidget {
  const _TrueFalseButton({
    required this.label,
    required this.selected,
    required this.onTap,
  });

  final String label;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return Material(
      color: selected ? AppColors.terracottaSoft : Colors.white,
      borderRadius: BorderRadius.circular(16),
      child: InkWell(
        borderRadius: BorderRadius.circular(16),
        onTap: onTap,
        child: Container(
          constraints: const BoxConstraints(minHeight: 56),
          alignment: Alignment.center,
          decoration: BoxDecoration(
            borderRadius: BorderRadius.circular(16),
            border: Border.all(
              color: selected ? AppColors.emeraldDark : AppColors.slate200,
              width: selected ? 2 : 1,
            ),
          ),
          child: Text(
            label,
            style: TextStyle(
              fontSize: 15,
              fontWeight: FontWeight.w800,
              color: selected ? AppColors.emeraldDeep : AppColors.slate700,
            ),
          ),
        ),
      ),
    );
  }
}
