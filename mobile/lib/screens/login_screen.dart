import 'package:flutter/material.dart';

import '../core/api_client.dart';
import '../core/app_version.dart';
import '../widgets/common.dart';
import '../widgets/kai_widgets.dart';

class LoginScreen extends StatefulWidget {
  const LoginScreen({super.key});

  @override
  State<LoginScreen> createState() => _LoginScreenState();
}

class _LoginScreenState extends State<LoginScreen> {
  final _formKey = GlobalKey<FormState>();
  final _username = TextEditingController();
  final _password = TextEditingController();
  bool _obscure = true;
  bool _busy = false;
  String? _error;

  @override
  void dispose() {
    _username.dispose();
    _password.dispose();
    super.dispose();
  }

  Future<void> _submit() async {
    if (!(_formKey.currentState?.validate() ?? false)) return;
    FocusScope.of(context).unfocus();
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await apiClient.login(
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

  InputDecoration _decoration(String label, IconData icon, {Widget? suffix}) {
    OutlineInputBorder border(Color color, [double width = 1]) =>
        OutlineInputBorder(
          borderRadius: BorderRadius.circular(18),
          borderSide: BorderSide(color: color, width: width),
        );
    return InputDecoration(
      labelText: label,
      filled: true,
      fillColor: AppColors.slate50,
      prefixIcon: Icon(icon, color: AppColors.emeraldDark),
      suffixIcon: suffix,
      contentPadding: const EdgeInsets.symmetric(horizontal: 16, vertical: 17),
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
      body: Stack(children: [
        // Latar: gradien lembut + cahaya emerald organik di atas.
        const Positioned.fill(
          child: DecoratedBox(
            decoration: BoxDecoration(
              gradient: LinearGradient(
                begin: Alignment.topCenter,
                end: Alignment.bottomCenter,
                colors: [Color(0xFFF0FDF4), Color(0xFFECFDF5), Color(0xFFF8FAFC)],
                stops: [0.0, 0.45, 1.0],
              ),
            ),
          ),
        ),
        Positioned(
          top: -120,
          left: -60,
          child: _Glow(size: 320, color: AppColors.emeraldLight.withValues(alpha: 0.22)),
        ),
        Positioned(
          top: 40,
          right: -90,
          child: _Glow(size: 260, color: AppColors.emerald.withValues(alpha: 0.14)),
        ),
        Positioned(
          bottom: -100,
          right: -40,
          child: _Glow(size: 240, color: AppColors.coral.withValues(alpha: 0.10)),
        ),
        SafeArea(
          child: Center(
            child: SingleChildScrollView(
              padding: const EdgeInsets.fromLTRB(22, 20, 22, 20),
              child: ConstrainedBox(
                constraints: const BoxConstraints(maxWidth: 440),
                child: Form(
                  key: _formKey,
                  child: Column(
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      children: [
                        const _BrandHeader(),
                        const SizedBox(height: 26),
                        _loginCard(),
                        const SizedBox(height: 22),
                        const _Footer(),
                      ]),
                ),
              ),
            ),
          ),
        ),
      ]),
    );
  }

  Widget _loginCard() {
    return Container(
      padding: const EdgeInsets.fromLTRB(22, 24, 22, 22),
      decoration: BoxDecoration(
        color: Colors.white,
        borderRadius: BorderRadius.circular(28),
        border: Border.all(color: AppColors.slate100),
        boxShadow: const [
          BoxShadow(
              color: Color(0x14059669), blurRadius: 40, offset: Offset(0, 18)),
          BoxShadow(
              color: Color(0x140F172A), blurRadius: 14, offset: Offset(0, 4)),
        ],
      ),
      child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
        const Text('Selamat Datang, Pendidik 👋',
            style: TextStyle(
                fontSize: 21,
                height: 1.2,
                fontWeight: FontWeight.w800,
                color: AppColors.slate900)),
        const SizedBox(height: 6),
        const Text('Masuk untuk mengelola penilaian perkembangan ananda.',
            style: TextStyle(
                fontSize: 13.5, height: 1.4, color: AppColors.slate500)),
        const SizedBox(height: 22),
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
          onFieldSubmitted: (_) => _submit(),
          style: const TextStyle(fontWeight: FontWeight.w600),
          decoration: _decoration(
            'Kata sandi',
            Icons.lock_rounded,
            suffix: IconButton(
              tooltip: _obscure ? 'Tampilkan' : 'Sembunyikan',
              icon: Icon(
                  _obscure
                      ? Icons.visibility_outlined
                      : Icons.visibility_off_outlined,
                  color: AppColors.slate500),
              onPressed: () => setState(() => _obscure = !_obscure),
            ),
          ),
          validator: (v) =>
              (v == null || v.isEmpty) ? 'Kata sandi wajib diisi' : null,
        ),
        if (_error != null) ...[
          const SizedBox(height: 14),
          InfoBanner(
              message: _error!, icon: Icons.error_outline, tone: toneRose),
        ],
        const SizedBox(height: 20),
        _GradientButton(busy: _busy, onPressed: _busy ? null : _submit),
      ]),
    );
  }
}

class _Glow extends StatelessWidget {
  const _Glow({required this.size, required this.color});

  final double size;
  final Color color;

  @override
  Widget build(BuildContext context) {
    return IgnorePointer(
      child: Container(
        width: size,
        height: size,
        decoration: BoxDecoration(
          shape: BoxShape.circle,
          gradient: RadialGradient(colors: [color, color.withValues(alpha: 0)]),
        ),
      ),
    );
  }
}

class _BrandHeader extends StatelessWidget {
  const _BrandHeader();

  @override
  Widget build(BuildContext context) {
    return Column(children: [
      // Cincin emerald bercahaya + logo.
      Container(
        padding: const EdgeInsets.all(7),
        decoration: BoxDecoration(
          shape: BoxShape.circle,
          gradient: const LinearGradient(
            begin: Alignment.topLeft,
            end: Alignment.bottomRight,
            colors: [AppColors.emeraldLight, AppColors.emeraldDeep],
          ),
          boxShadow: [
            BoxShadow(
                color: AppColors.emerald.withValues(alpha: 0.35),
                blurRadius: 30,
                spreadRadius: 2,
                offset: const Offset(0, 10)),
          ],
        ),
        child: Container(
          padding: const EdgeInsets.all(3),
          decoration: const BoxDecoration(
              color: Colors.white, shape: BoxShape.circle),
          child: const ClipOval(child: BrandLogo(size: 76, radius: 38)),
        ),
      ),
      const SizedBox(height: 18),
      const Text('Aksara Kelas',
          textAlign: TextAlign.center,
          style: TextStyle(
              fontSize: 31,
              height: 1.1,
              fontWeight: FontWeight.w800,
              letterSpacing: -0.5,
              color: AppColors.slate900)),
      const SizedBox(height: 10),
      Container(
        padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 6),
        decoration: BoxDecoration(
          color: const Color(0xFFD1FAE5),
          borderRadius: BorderRadius.circular(20),
          border: Border.all(color: const Color(0xFFA7F3D0)),
        ),
        child: const Row(mainAxisSize: MainAxisSize.min, children: [
          Icon(Icons.eco_rounded, size: 15, color: AppColors.emeraldDark),
          SizedBox(width: 6),
          Text('LMS & E-Raport SD–SMA',
              style: TextStyle(
                  fontSize: 12,
                  fontWeight: FontWeight.w800,
                  color: AppColors.emeraldDeep)),
        ]),
      ),
    ]);
  }
}

class _GradientButton extends StatelessWidget {
  const _GradientButton({required this.busy, required this.onPressed});

  final bool busy;
  final VoidCallback? onPressed;

  @override
  Widget build(BuildContext context) {
    final disabled = onPressed == null;
    return AnimatedOpacity(
      duration: const Duration(milliseconds: 150),
      opacity: disabled ? 0.75 : 1,
      child: Container(
        height: 52,
        decoration: BoxDecoration(
          gradient: heroGradient,
          borderRadius: BorderRadius.circular(18),
          boxShadow: const [
            BoxShadow(
                color: Color(0x59059669),
                blurRadius: 20,
                offset: Offset(0, 8)),
          ],
        ),
        child: Material(
          color: Colors.transparent,
          child: InkWell(
            borderRadius: BorderRadius.circular(18),
            onTap: onPressed,
            child: Center(
              child: busy
                  ? const SizedBox(
                      width: 22,
                      height: 22,
                      child: CircularProgressIndicator(
                          strokeWidth: 2.4, color: Colors.white))
                  : const Row(
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        Text('Masuk ke Aplikasi',
                            style: TextStyle(
                                fontSize: 16.5,
                                fontWeight: FontWeight.w800,
                                color: Colors.white)),
                        SizedBox(width: 8),
                        Icon(Icons.arrow_forward_rounded,
                            color: Colors.white, size: 21),
                      ],
                    ),
            ),
          ),
        ),
      ),
    );
  }
}

class _Footer extends StatelessWidget {
  const _Footer();

  @override
  Widget build(BuildContext context) {
    return const Column(children: [
      Text('🔒 Aman & Terisolasi Antar Satuan PAUD',
          textAlign: TextAlign.center,
          style: TextStyle(
              fontSize: 12,
              fontWeight: FontWeight.w700,
              color: AppColors.slate600)),
      SizedBox(height: 4),
      AppVersionText(
          textAlign: TextAlign.center,
          style: TextStyle(fontSize: 11, color: AppColors.slate400)),
    ]);
  }
}
