import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import 'api.dart';
import 'screens/connect_screen.dart';
import 'screens/home_screen.dart';
import 'shortcuts.dart';
import 'theme.dart';

void main() {
  WidgetsFlutterBinding.ensureInitialized();
  SystemChrome.setSystemUIOverlayStyle(const SystemUiOverlayStyle(
    statusBarColor: Colors.transparent,
    systemNavigationBarColor: Lz.bg,
    statusBarIconBrightness: Brightness.light,
  ));
  LzShortcuts.init();
  runApp(const LanzaderaApp());
}

class LanzaderaApp extends StatelessWidget {
  const LanzaderaApp({super.key});

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      title: 'Lanzadera',
      debugShowCheckedModeBanner: false,
      theme: buildTheme(),
      home: const StartGate(),
    );
  }
}

/// Abre directamente el último PC usado o, si no hay, la pantalla de conexión.
class StartGate extends StatefulWidget {
  const StartGate({super.key});

  @override
  State<StartGate> createState() => _StartGateState();
}

class _StartGateState extends State<StartGate> {
  @override
  void initState() {
    super.initState();
    PcStore.current().then((pc) {
      if (!mounted) return;
      Navigator.of(context).pushReplacement(PageRouteBuilder(
        transitionDuration: const Duration(milliseconds: 350),
        pageBuilder: (_, _, _) => pc == null ? const ConnectScreen() : HomeScreen(api: LanzaderaApi(pc)),
        transitionsBuilder: (_, a, _, child) => FadeTransition(opacity: a, child: child),
      ));
    });
  }

  @override
  Widget build(BuildContext context) => const AmbientBackground(
        child: Scaffold(body: Center(child: LzLogo(size: 112))),
      );
}
