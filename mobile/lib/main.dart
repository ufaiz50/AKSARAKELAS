import 'package:flutter/material.dart';

import 'core/api_client.dart';
import 'screens/home_shell.dart';
import 'screens/login_screen.dart';
import 'widgets/common.dart';

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  ErrorWidget.builder = (details) => Material(
        color: Colors.white,
        child: Padding(
          padding: const EdgeInsets.all(16),
          child: Center(
            child: SingleChildScrollView(
              child: Column(mainAxisSize: MainAxisSize.min, children: [
                const Icon(Icons.error_outline,
                    size: 40, color: Color(0xFFB45309)),
                const SizedBox(height: 8),
                const Text('Terjadi kesalahan tampilan',
                    textAlign: TextAlign.center,
                    style: TextStyle(
                        fontSize: 15,
                        fontWeight: FontWeight.w800,
                        color: Color(0xFF0F172A))),
                const SizedBox(height: 6),
                Text(details.exceptionAsString(),
                    textAlign: TextAlign.center,
                    maxLines: 8,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(
                        fontSize: 11, color: Color(0xFF64748B))),
              ]),
            ),
          ),
        ),
      );
  runApp(const EraporApp());
}

class EraporApp extends StatelessWidget {
  const EraporApp({super.key});

  ThemeData _theme() {
    final scheme = ColorScheme.fromSeed(
      seedColor: AppColors.terracotta,
      brightness: Brightness.light,
    ).copyWith(
      primary: AppColors.terracotta,
      onPrimary: Colors.white,
      primaryContainer: AppColors.terracottaContainer,
      onPrimaryContainer: AppColors.terracottaDeep,
      secondary: AppColors.ochre,
      onSecondary: Colors.white,
      secondaryContainer: AppColors.terracottaSoft,
      onSecondaryContainer: AppColors.terracottaDeep,
      surface: AppColors.ivory,
      surfaceContainerLowest: Colors.white,
      surfaceContainerLow: AppColors.ivory,
      surfaceContainer: AppColors.ivorySubtle,
      outline: AppColors.warmBorder,
      outlineVariant: AppColors.warmBorder,
      onSurface: AppColors.espresso,
      onSurfaceVariant: AppColors.charcoal,
    );
    return ThemeData(
      useMaterial3: true,
      colorScheme: scheme,
      scaffoldBackgroundColor: AppColors.ivory,
      cardTheme: CardThemeData(
        color: Colors.white,
        surfaceTintColor: Colors.transparent,
        elevation: 0,
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(18),
          side: const BorderSide(color: AppColors.warmBorder),
        ),
      ),
      appBarTheme: const AppBarTheme(
        backgroundColor: AppColors.ivory,
        foregroundColor: AppColors.espresso,
        surfaceTintColor: Colors.transparent,
        elevation: 0,
        scrolledUnderElevation: 0.5,
        centerTitle: false,
      ),
      inputDecorationTheme: InputDecorationTheme(
        filled: true,
        fillColor: Colors.white,
        contentPadding:
            const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
        border: OutlineInputBorder(
          borderRadius: BorderRadius.circular(12),
          borderSide: const BorderSide(color: AppColors.warmBorder),
        ),
        enabledBorder: OutlineInputBorder(
          borderRadius: BorderRadius.circular(12),
          borderSide: const BorderSide(color: AppColors.warmBorder),
        ),
        focusedBorder: OutlineInputBorder(
          borderRadius: BorderRadius.circular(12),
          borderSide: const BorderSide(color: AppColors.terracotta, width: 1.6),
        ),
      ),
      filledButtonTheme: FilledButtonThemeData(
        style: FilledButton.styleFrom(
          backgroundColor: AppColors.terracotta,
          foregroundColor: Colors.white,
          minimumSize: const Size(48, 46),
          shape:
              RoundedRectangleBorder(borderRadius: BorderRadius.circular(12)),
        ),
      ),
      outlinedButtonTheme: OutlinedButtonThemeData(
        style: OutlinedButton.styleFrom(
          foregroundColor: AppColors.terracottaDark,
          side: const BorderSide(color: AppColors.warmBorder),
          minimumSize: const Size(48, 44),
          shape:
              RoundedRectangleBorder(borderRadius: BorderRadius.circular(12)),
        ),
      ),
      navigationBarTheme: NavigationBarThemeData(
        backgroundColor: AppColors.ivory,
        surfaceTintColor: Colors.transparent,
        indicatorColor: AppColors.terracottaContainer,
        elevation: 4,
        shadowColor: const Color(0x221C1917),
        labelTextStyle: WidgetStateProperty.resolveWith((states) => TextStyle(
              fontSize: 11.5,
              fontWeight: states.contains(WidgetState.selected)
                  ? FontWeight.w800
                  : FontWeight.w600,
              color: states.contains(WidgetState.selected)
                  ? AppColors.terracottaDeep
                  : AppColors.charcoal,
            )),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      title: 'Aksara Kelas',
      debugShowCheckedModeBanner: false,
      theme: _theme(),
      home: const _AuthGate(),
    );
  }
}

/// Memulihkan sesi tersimpan lalu memilih layar login atau beranda.
class _AuthGate extends StatefulWidget {
  const _AuthGate();

  @override
  State<_AuthGate> createState() => _AuthGateState();
}

class _AuthGateState extends State<_AuthGate> {
  @override
  void initState() {
    super.initState();
    apiClient.init();
  }

  @override
  Widget build(BuildContext context) {
    return ListenableBuilder(
      listenable: apiClient,
      builder: (context, _) {
        switch (apiClient.status) {
          case AuthStatus.initializing:
            return const Scaffold(
              body: Center(
                child: Column(mainAxisSize: MainAxisSize.min, children: [
                  Icon(Icons.menu_book_rounded,
                      size: 56, color: AppColors.emerald),
                  SizedBox(height: 16),
                  CircularProgressIndicator(),
                ]),
              ),
            );
          case AuthStatus.loggedOut:
            return const LoginScreen();
          case AuthStatus.loggedIn:
            return const HomeShell();
        }
      },
    );
  }
}
