import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../core/api_client.dart';
import '../core/app_version.dart';
import '../widgets/common.dart';
import '../widgets/kai_widgets.dart';

class LoginScreen extends StatefulWidget {
  const LoginScreen({
    super.key,
    this.initialTokenMode = false,
    this.client,
  });

  final bool initialTokenMode;
  final ApiClient? client;

  @override
  State<LoginScreen> createState() => _LoginScreenState();
}

class _LoginScreenState extends State<LoginScreen> {
  final _formKey = GlobalKey<FormState>();
  final _username = TextEditingController();
  final _password = TextEditingController();
  final _tokenCode = TextEditingController();

  bool _isTokenMode = false;
  bool _expiredTokenNotice = false;
  bool _obscure = true;
  bool _busy = false;
  String? _error;

  ApiClient get _client => widget.client ?? apiClient;

  @override
  void initState() {
    super.initState();
    final expired = _client.consumeExpiredTokenSessionNotice();
    _isTokenMode = widget.initialTokenMode || expired;
    _expiredTokenNotice = expired;
  }

  @override
  void dispose() {
    _username.dispose();
    _password.dispose();
    _tokenCode.dispose();
    super.dispose();
  }

  Future<void> _submitStaff() async {
    if (!(_formKey.currentState?.validate() ?? false)) return;
    FocusScope.of(context).unfocus();
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await _client.login(
        _username.text,
        _password.text,
        rememberMe: true,
      );
    } on ApiException catch (e) {
      if (mounted) {
        setState(() => _error = e.statusCode == 401
            ? 'Username atau kata sandi salah.'
            : e.message);
      }
    } catch (_) {
      if (mounted) setState(() => _error = 'Gagal masuk. Coba lagi.');
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _submitToken() async {
    if (!(_formKey.currentState?.validate() ?? false)) return;
    FocusScope.of(context).unfocus();
    setState(() {
      _busy = true;
      _error = null;
      _expiredTokenNotice = false;
    });
    try {
      await _client.redeemStudentToken(_tokenCode.text);
    } on ApiException catch (e) {
      if (!mounted) return;
      String msg;
      switch (e.statusCode) {
        case 401:
          msg =
              'Kode akses tidak valid, sudah dicabut, atau sesi telah berakhir. Minta kode baru ke guru.';
        case 402:
          msg =
              'Masa aktif langganan sekolah sedang berakhir. Hubungi guru atau admin sekolah.';
        case 409:
          msg =
              'Kode akses sekali pakai ini sudah pernah digunakan. Minta guru merotasi token Anda.';
        default:
          msg = e.message;
      }
      setState(() => _error = msg);
    } catch (_) {
      if (mounted) {
        setState(() => _error = 'Gagal memverifikasi kode akses. Coba lagi.');
      }
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  InputDecoration _decoration(
    String label,
    IconData icon, {
    Widget? suffix,
    String? hint,
  }) {
    OutlineInputBorder border(Color color, [double width = 1]) =>
        OutlineInputBorder(
          borderRadius: BorderRadius.circular(16),
          borderSide: BorderSide(color: color, width: width),
        );
    return InputDecoration(
      labelText: label,
      hintText: hint,
      filled: true,
      fillColor: AppColors.slate50,
      prefixIcon: Icon(icon, color: AppColors.emeraldDark),
      suffixIcon: suffix,
      contentPadding: const EdgeInsets.symmetric(horizontal: 16, vertical: 16),
      border: border(AppColors.slate200),
      enabledBorder: border(AppColors.slate200),
      focusedBorder: border(AppColors.emerald, 1.8),
      errorBorder: border(const Color(0xFFFDA4AF)),
      focusedErrorBorder: border(const Color(0xFFE11D48), 1.8),
    );
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      backgroundColor: AppColors.slate50,
      body: SafeArea(
        child: Center(
          child: SingleChildScrollView(
            padding: const EdgeInsets.fromLTRB(20, 20, 20, 24),
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 440),
              child: Form(
                key: _formKey,
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    const _BrandHeader(),
                    const SizedBox(height: 22),
                    _loginCard(),
                    const SizedBox(height: 20),
                    const _Footer(),
                  ],
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }

  Widget _loginCard() {
    final canonicalLen = normalizeStudentTokenCode(_tokenCode.text).length;
    return Container(
      padding: const EdgeInsets.fromLTRB(20, 22, 20, 22),
      decoration: BoxDecoration(
        color: Colors.white,
        borderRadius: BorderRadius.circular(24),
        border: Border.all(color: AppColors.slate200),
        boxShadow: const [
          BoxShadow(
            color: Color(0x120F172A),
            blurRadius: 18,
            offset: Offset(0, 6),
          ),
        ],
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          // Mode Toggle: Akun Staf / Wali vs Token Siswa
          SegmentedButton<bool>(
            showSelectedIcon: false,
            segments: const [
              ButtonSegment<bool>(
                value: false,
                label: Text('Akun Staf / Wali'),
                icon: Icon(Icons.badge_outlined, size: 18),
              ),
              ButtonSegment<bool>(
                value: true,
                label: Text('Token Siswa'),
                icon: Icon(Icons.key_rounded, size: 18),
              ),
            ],
            selected: {_isTokenMode},
            onSelectionChanged: _busy
                ? null
                : (selection) {
                    setState(() {
                      _isTokenMode = selection.first;
                      _error = null;
                    });
                  },
            style: ButtonStyle(
              minimumSize: const WidgetStatePropertyAll(Size(48, 48)),
              textStyle: const WidgetStatePropertyAll(
                TextStyle(fontSize: 12.5, fontWeight: FontWeight.w700),
              ),
              backgroundColor: WidgetStateProperty.resolveWith((states) {
                if (states.contains(WidgetState.selected)) {
                  return AppColors.terracottaSoft;
                }
                return Colors.white;
              }),
              foregroundColor: WidgetStateProperty.resolveWith((states) {
                if (states.contains(WidgetState.selected)) {
                  return AppColors.terracottaDeep;
                }
                return AppColors.charcoal;
              }),
            ),
          ),
          const SizedBox(height: 18),
          if (!_isTokenMode) ...[
            const Text(
              'Masuk ke Aksara Kelas',
              style: TextStyle(
                fontSize: 20,
                height: 1.2,
                fontWeight: FontWeight.w800,
                color: AppColors.slate900,
              ),
            ),
            const SizedBox(height: 5),
            const Text(
              'Gunakan akun guru, wali kelas, admin, siswa, atau orang tua dari sekolah Anda.',
              style: TextStyle(
                fontSize: 13,
                height: 1.45,
                color: AppColors.slate600,
              ),
            ),
            const SizedBox(height: 18),
            TextFormField(
              controller: _username,
              enabled: !_busy,
              textInputAction: TextInputAction.next,
              autocorrect: false,
              enableSuggestions: false,
              autofillHints: const [AutofillHints.username],
              style: const TextStyle(fontWeight: FontWeight.w600),
              decoration: _decoration('Username', Icons.person_rounded),
              validator: (v) =>
                  (v == null || v.trim().isEmpty) ? 'Username wajib diisi' : null,
            ),
            const SizedBox(height: 14),
            TextFormField(
              controller: _password,
              enabled: !_busy,
              obscureText: _obscure,
              textInputAction: TextInputAction.done,
              autofillHints: const [AutofillHints.password],
              onFieldSubmitted: (_) => _submitStaff(),
              style: const TextStyle(fontWeight: FontWeight.w600),
              decoration: _decoration(
                'Kata sandi',
                Icons.lock_rounded,
                suffix: IconButton(
                  tooltip: _obscure ? 'Tampilkan' : 'Sembunyikan',
                  constraints:
                      const BoxConstraints(minWidth: 48, minHeight: 48),
                  icon: Icon(
                    _obscure
                        ? Icons.visibility_outlined
                        : Icons.visibility_off_outlined,
                    color: AppColors.slate500,
                  ),
                  onPressed: () => setState(() => _obscure = !_obscure),
                ),
              ),
              validator: (v) =>
                  (v == null || v.isEmpty) ? 'Kata sandi wajib diisi' : null,
            ),
          ] else ...[
            const Text(
              'Masuk Siswa dengan Token',
              style: TextStyle(
                fontSize: 20,
                height: 1.2,
                fontWeight: FontWeight.w800,
                color: AppColors.slate900,
              ),
            ),
            const SizedBox(height: 5),
            const Text(
              'Masukkan kode 10 karakter dari kartu akses sesi yang dibagikan guru.',
              style: TextStyle(
                fontSize: 13,
                height: 1.45,
                color: AppColors.slate600,
              ),
            ),
            if (_expiredTokenNotice) ...[
              const SizedBox(height: 12),
              const InfoBanner(
                message:
                    'Sesi token sebelumnya telah berakhir atau ditutup. Masukkan kode baru untuk masuk kembali.',
                icon: Icons.schedule_rounded,
                tone: toneAmber,
              ),
            ],
            const SizedBox(height: 16),
            Row(
              mainAxisAlignment: MainAxisAlignment.spaceBetween,
              children: [
                const Text(
                  'Kode Akses Sesi',
                  style: TextStyle(
                    fontSize: 12.5,
                    fontWeight: FontWeight.w700,
                    color: AppColors.slate700,
                  ),
                ),
                Text(
                  '$canonicalLen/10 karakter',
                  style: const TextStyle(
                    fontSize: 12,
                    fontWeight: FontWeight.w700,
                    color: AppColors.slate500,
                    fontFeatures: [FontFeature.tabularFigures()],
                  ),
                ),
              ],
            ),
            const SizedBox(height: 6),
            TextFormField(
              key: const Key('student-token-field'),
              controller: _tokenCode,
              enabled: !_busy,
              textCapitalization: TextCapitalization.characters,
              textInputAction: TextInputAction.done,
              autocorrect: false,
              enableSuggestions: false,
              inputFormatters: [_TokenMaskFormatter()],
              onChanged: (_) => setState(() {
                if (_error != null) _error = null;
              }),
              onFieldSubmitted: (_) => _submitToken(),
              textAlign: TextAlign.center,
              style: const TextStyle(
                fontSize: 20,
                fontWeight: FontWeight.w800,
                letterSpacing: 2.4,
                fontFamily: 'monospace',
                color: AppColors.slate900,
              ),
              decoration: _decoration(
                'Kode Sesi',
                Icons.key_rounded,
                hint: 'XXXXX-XXXXX',
              ),
              validator: (v) {
                final raw = v ?? '';
                if (normalizeStudentTokenCode(raw).length != 10) {
                  return 'Masukkan 10 karakter kode akses (XXXXX-XXXXX)';
                }
                if (!isValidStudentTokenCode(raw)) {
                  return 'Kode tidak boleh memuat angka 0, 1, huruf I, atau O';
                }
                return null;
              },
            ),
          ],
          if (_error != null) ...[
            const SizedBox(height: 14),
            InfoBanner(
              message: _error!,
              icon: Icons.error_outline,
              tone: toneRose,
            ),
          ],
          const SizedBox(height: 20),
          SizedBox(
            height: 52,
            child: FilledButton.icon(
              onPressed: _busy
                  ? null
                  : (_isTokenMode ? _submitToken : _submitStaff),
              style: FilledButton.styleFrom(
                backgroundColor:
                    _isTokenMode ? AppColors.ochre : AppColors.terracotta,
                shape: RoundedRectangleBorder(
                  borderRadius: BorderRadius.circular(16),
                ),
              ),
              icon: _busy
                  ? const SizedBox(
                      width: 20,
                      height: 20,
                      child: CircularProgressIndicator(
                        strokeWidth: 2.3,
                        color: Colors.white,
                      ),
                    )
                  : Icon(
                      _isTokenMode
                          ? Icons.login_rounded
                          : Icons.arrow_forward_rounded,
                      size: 20,
                    ),
              label: Text(
                _busy
                    ? 'Memproses...'
                    : (_isTokenMode
                        ? 'Masuk ke Kelas Virtual'
                        : 'Masuk ke Aplikasi'),
                style: const TextStyle(
                  fontSize: 15.5,
                  fontWeight: FontWeight.w800,
                ),
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _TokenMaskFormatter extends TextInputFormatter {
  @override
  TextEditingValue formatEditUpdate(
    TextEditingValue oldValue,
    TextEditingValue newValue,
  ) {
    final formatted = formatStudentTokenCode(newValue.text);
    return TextEditingValue(
      text: formatted,
      selection: TextSelection.collapsed(offset: formatted.length),
    );
  }
}

class _BrandHeader extends StatelessWidget {
  const _BrandHeader();

  @override
  Widget build(BuildContext context) {
    return Column(
      children: [
        Container(
          padding: const EdgeInsets.all(6),
          decoration: BoxDecoration(
            shape: BoxShape.circle,
            color: Colors.white,
            border: Border.all(color: AppColors.terracottaBorder, width: 2),
            boxShadow: const [
              BoxShadow(
                color: Color(0x1EC2410C),
                blurRadius: 18,
                offset: Offset(0, 6),
              ),
            ],
          ),
          child: const ClipOval(child: BrandLogo(size: 72, radius: 36)),
        ),
        const SizedBox(height: 14),
        const Text(
          'Aksara Kelas',
          textAlign: TextAlign.center,
          style: TextStyle(
            fontSize: 28,
            height: 1.1,
            fontWeight: FontWeight.w800,
            letterSpacing: -0.5,
            color: AppColors.espresso,
          ),
        ),
        const SizedBox(height: 8),
        Container(
          padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 5),
          decoration: BoxDecoration(
            color: AppColors.terracottaSoft,
            borderRadius: BorderRadius.circular(20),
            border: Border.all(color: AppColors.terracottaBorder),
          ),
          child: const Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              Icon(Icons.school_rounded,
                  size: 14, color: AppColors.terracotta),
              SizedBox(width: 6),
              Text(
                'LMS & E-Raport SD–SMA',
                style: TextStyle(
                  fontSize: 12,
                  fontWeight: FontWeight.w800,
                  color: AppColors.terracottaDeep,
                ),
              ),
            ],
          ),
        ),
      ],
    );
  }
}

class _Footer extends StatelessWidget {
  const _Footer();

  @override
  Widget build(BuildContext context) {
    return const Column(
      children: [
        Row(
          mainAxisAlignment: MainAxisAlignment.center,
          children: [
            Icon(Icons.verified_user_outlined,
                size: 14, color: AppColors.emeraldDark),
            SizedBox(width: 5),
            Flexible(
              child: Text(
                'Aman & Terisolasi Antar Satuan Pendidikan',
                textAlign: TextAlign.center,
                style: TextStyle(
                  fontSize: 12,
                  fontWeight: FontWeight.w700,
                  color: AppColors.slate600,
                ),
              ),
            ),
          ],
        ),
        SizedBox(height: 4),
        AppVersionText(
          textAlign: TextAlign.center,
          style: TextStyle(fontSize: 11, color: AppColors.slate400),
        ),
      ],
    );
  }
}
