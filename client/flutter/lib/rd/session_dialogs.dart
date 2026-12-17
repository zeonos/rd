// Session dialogs in the RD look: connecting with steps, password needed,
// connection lost with automatic retry, and the Windows session picker.
// Upstream code calls these from thin hooks in models/model.dart and the
// remote pages; everything else about the session stays upstream's.
import 'dart:async';
import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_hbb/common.dart';
import 'package:flutter_hbb/models/platform_model.dart';

import 'theme.dart';

const _connectingTag = 'rd-connecting';

/// Where a connection attempt has got to, per session.
class RdConnectProgress {
  /// 0 = finding the device, 1 = signing in, 2 = connected.
  final ValueNotifier<int> step = ValueNotifier(0);
  final ValueNotifier<bool?> direct = ValueNotifier(null);

  /// The session was up at least once, so a later error is a lost connection.
  bool everConnected = false;

  static final Map<String, RdConnectProgress> _all = {};

  static RdConnectProgress of(SessionID sessionId) =>
      _all.putIfAbsent(sessionId.toString(), () => RdConnectProgress());

  static void remove(SessionID sessionId) => _all.remove(sessionId.toString());

  void reset() {
    step.value = 0;
    direct.value = null;
  }
}

/// Hook: the transport is up (upstream's `connection_ready` event).
void rdConnectionReady(SessionID sessionId, bool direct) {
  final p = RdConnectProgress.of(sessionId);
  p.direct.value = direct;
  if (p.step.value < 1) p.step.value = 1;
}

/// Hook: the peer accepted the login (upstream's `peer_info` event).
void rdSignedIn(SessionID sessionId) {
  final p = RdConnectProgress.of(sessionId);
  p.everConnected = true;
  p.step.value = 2;
}

/// The device's alias, or the computer name from the last connection, in
/// capitals like the rest of RD; the ID before either is known.
String _peerName(String peerId) {
  try {
    final alias = bind.mainGetPeerOptionSync(id: peerId, key: 'alias');
    if (alias.isNotEmpty) return alias.toUpperCase();
    final config = jsonDecode(bind.mainGetPeerSync(id: peerId));
    final host = config['info']['hostname'];
    if (host is String && host.isNotEmpty) return host.toUpperCase();
  } catch (_) {}
  return peerId;
}

// ---------- building blocks ----------

/// The dialog manager only takes CustomAlertDialog; this one draws the RD
/// card instead of upstream's AlertDialog. Escape cancels.
class _RdDialog extends CustomAlertDialog {
  final Widget card;
  final VoidCallback? cancel;
  const _RdDialog(this.card, {this.cancel}) : super(content: card);

  @override
  Widget build(BuildContext context) {
    return CallbackShortcuts(
      bindings: {
        const SingleActivator(LogicalKeyboardKey.escape): () => cancel?.call(),
      },
      child: Focus(autofocus: true, child: card),
    );
  }
}

Widget _card({
  required String title,
  required List<Widget> body,
  required List<Widget> actions,
}) {
  return Center(
    child: Material(
      color: Colors.white,
      elevation: 12,
      shadowColor: const Color(0x590E1A1D),
      borderRadius: BorderRadius.circular(14),
      child: Container(
        width: 420,
        padding: const EdgeInsets.fromLTRB(26, 24, 26, 20),
        child: DefaultTextStyle(
          style: const TextStyle(
              fontFamily: Rd.sans, fontSize: 14, color: Rd.body, height: 1.45),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Text(title,
                  style: const TextStyle(
                      fontFamily: Rd.sans,
                      fontSize: 19,
                      fontWeight: FontWeight.w600,
                      color: Rd.ink)),
              for (final w in body) ...[const SizedBox(height: 14), w],
              const SizedBox(height: 18),
              Row(mainAxisAlignment: MainAxisAlignment.end, children: [
                for (var i = 0; i < actions.length; i++) ...[
                  if (i > 0) const SizedBox(width: 8),
                  actions[i],
                ]
              ]),
            ],
          ),
        ),
      ),
    ),
  );
}

Widget _button(String label, VoidCallback onPressed, {bool primary = false}) {
  final size = const MaterialStatePropertyAll(Size(0, 38));
  return primary
      ? ElevatedButton(
          style: Rd.primary.copyWith(minimumSize: size),
          onPressed: onPressed,
          child: Text(label))
      : OutlinedButton(
          style: Rd.secondary.copyWith(minimumSize: size),
          onPressed: onPressed,
          child: Text(label));
}

Widget _spinner() => const SizedBox(
      width: 18,
      height: 18,
      child: CircularProgressIndicator(
          strokeWidth: 3,
          color: Rd.fjord,
          backgroundColor: Rd.line),
    );

Widget _muted(String text) => Text(text,
    style: const TextStyle(fontFamily: Rd.sans, fontSize: 13, color: Rd.muted));

Widget _stepRow(String label, int state) {
  // state: 0 = not yet, 1 = now, 2 = done
  final Widget lead = state == 2
      ? const Icon(Icons.check, size: 18, color: Rd.online)
      : state == 1
          ? _spinner()
          : SizedBox(
              width: 18,
              child: Center(
                child: Container(
                  width: 6,
                  height: 6,
                  decoration: const BoxDecoration(
                      color: Rd.lineStrong, shape: BoxShape.circle),
                ),
              ),
            );
  return Row(children: [
    lead,
    const SizedBox(width: 10),
    Text(label,
        style: TextStyle(
            fontFamily: Rd.sans,
            fontSize: 14,
            fontWeight: state == 1 ? FontWeight.w500 : FontWeight.w400,
            color: state == 1
                ? Rd.ink
                : state == 2
                    ? Rd.muted
                    : Rd.offline)),
  ]);
}

// ---------- connecting ----------

/// Shows the connecting card for a session (replaces upstream's spinner).
void rdShowConnecting(OverlayDialogManager dm, SessionID sessionId,
    String peerId, VoidCallback onCancel,
    {bool signingIn = false}) {
  final p = RdConnectProgress.of(sessionId);
  if (signingIn) {
    if (p.step.value < 1) p.step.value = 1;
  } else {
    p.reset();
  }
  dm.dismissByTag(_connectingTag);
  dm.show((setState, close, context) {
    void cancel() {
      dm.dismissAll();
      onCancel();
    }

    return _RdDialog(ValueListenableBuilder<int>(
      valueListenable: p.step,
      builder: (context, step, _) {
        if (step >= 2) {
          // Signed in: the session takes over.
          scheduleMicrotask(() => dm.dismissByTag(_connectingTag));
        }
        final relay = p.direct.value == false;
        return _card(
          title: 'Connecting to ${_peerName(peerId)}',
          body: [
            Column(children: [
              _stepRow(step >= 1 ? 'Found the device' : 'Finding the device',
                  step >= 1 ? 2 : 1),
              const SizedBox(height: 10),
              _stepRow('Securing the connection', step >= 1 ? 2 : 0),
              const SizedBox(height: 10),
              _stepRow('Signing in', step >= 2 ? 2 : (step == 1 ? 1 : 0)),
            ]),
            if (step >= 1)
              _muted(relay
                  ? 'Through the relay server'
                  : 'Direct connection to the device'),
          ],
          actions: [_button('Cancel', cancel)],
        );
      },
    ), cancel: cancel);
  }, tag: _connectingTag);
}

// ---------- password needed ----------

/// Asks for the device password when the unattended access was refused.
void rdPasswordDialog(
    OverlayDialogManager dm, SessionID sessionId, String peerId,
    {bool wrong = false}) {
  final controller = TextEditingController();
  dm.dismissAll();
  dm.show((setState, close, context) {
    void cancel() {
      close();
      closeConnection();
    }

    void submit() {
      final pw = controller.text.trim();
      if (pw.isEmpty) return;
      bind.sessionLogin(
          sessionId: sessionId,
          osUsername: '',
          osPassword: '',
          password: pw,
          remember: false);
      close();
      rdShowConnecting(dm, sessionId, peerId, closeConnection,
          signingIn: true);
    }

    final name = _peerName(peerId);
    return _RdDialog(_card(
      title: wrong ? 'Wrong password' : 'Password needed',
      body: [
        Text(wrong
            ? '$name did not accept that password. Try again.'
            : '$name did not accept the saved access. Type the device password to connect this once.'),
        Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
          const Text('Device password',
              style: TextStyle(
                  fontFamily: Rd.sans,
                  fontSize: 14,
                  fontWeight: FontWeight.w500,
                  color: Rd.ink)),
          const SizedBox(height: 6),
          TextField(
            controller: controller,
            obscureText: true,
            autofocus: true,
            onSubmitted: (_) => submit(),
            style: const TextStyle(fontFamily: Rd.sans, fontSize: 16),
            decoration: InputDecoration(
              isDense: true,
              contentPadding:
                  const EdgeInsets.symmetric(horizontal: 12, vertical: 12),
              enabledBorder: OutlineInputBorder(
                  borderRadius: BorderRadius.circular(8),
                  borderSide: const BorderSide(color: Rd.lineStrong)),
              focusedBorder: OutlineInputBorder(
                  borderRadius: BorderRadius.circular(8),
                  borderSide: const BorderSide(color: Rd.fjord, width: 2)),
            ),
          ),
        ]),
        _muted(
            'If this keeps happening, restart the RD service on the device so it reports its access again.'),
      ],
      actions: [_button('Cancel', cancel), _button('Connect', submit, primary: true)],
    ), cancel: cancel);
  });
}

// ---------- connection lost ----------

/// Connection lost, with upstream's automatic retry shown as a countdown.
/// [retryIn] is the delay upstream's timer will wait; [attempt] counts from 1.
void rdConnectionLost(
  OverlayDialogManager dm,
  SessionID sessionId,
  String peerId, {
  required String detail,
  required int retryIn,
  required int attempt,
  required VoidCallback reconnectNow,
}) {
  final lost = RdConnectProgress.of(sessionId).everConnected;
  dm.dismissAll();
  dm.show((setState, close, context) {
    void onClose() {
      close();
      closeConnection();
    }

    return _RdDialog(_ConnectionLost(
      lost: lost,
      name: _peerName(peerId),
      detail: detail,
      retryIn: retryIn,
      attempt: attempt,
      onClose: onClose,
      onReconnect: () {
        close();
        reconnectNow();
      },
    ), cancel: onClose);
  });
}

class _ConnectionLost extends StatefulWidget {
  final bool lost;
  final String name;
  final String detail;
  final int retryIn;
  final int attempt;
  final VoidCallback onClose;
  final VoidCallback onReconnect;
  const _ConnectionLost({
    required this.lost,
    required this.name,
    required this.detail,
    required this.retryIn,
    required this.attempt,
    required this.onClose,
    required this.onReconnect,
  });

  @override
  State<_ConnectionLost> createState() => _ConnectionLostState();
}

class _ConnectionLostState extends State<_ConnectionLost> {
  late int _left = widget.retryIn;
  Timer? _tick;

  @override
  void initState() {
    super.initState();
    _tick = Timer.periodic(const Duration(seconds: 1), (_) {
      if (!mounted) return;
      setState(() => _left = _left > 0 ? _left - 1 : 0);
    });
  }

  @override
  void dispose() {
    _tick?.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final retry = _left > 0
        ? 'Trying again in $_left s (attempt ${widget.attempt})'
        : 'Trying again (attempt ${widget.attempt})';
    return _card(
      title: widget.lost ? 'Connection lost' : 'Can\'t reach ${widget.name}',
      body: [
        Text(widget.lost
            ? '${widget.name} stopped answering. It may be restarting, or its network dropped.'
            : 'It may be switched off, asleep or without network.'),
        Container(
          padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
          decoration: BoxDecoration(
              color: Rd.mist, borderRadius: BorderRadius.circular(8)),
          child: Row(children: [
            _spinner(),
            const SizedBox(width: 10),
            Expanded(child: Text(retry)),
          ]),
        ),
        if (widget.detail.isNotEmpty) _muted(widget.detail),
      ],
      actions: [
        _button('Close', widget.onClose),
        _button('Reconnect now', widget.onReconnect, primary: true),
      ],
    );
  }
}

// ---------- Windows session picker ----------

/// Picks a Windows session when more than one user is signed in.
void rdWindowsSessionsDialog(OverlayDialogManager dm, SessionID sessionId,
    String peerId, String sessions) {
  List<dynamic> list = [];
  try {
    list = json.decode(sessions);
  } catch (_) {}
  if (list.isEmpty) return;
  var selected = list.first['sid'].toString();
  dm.dismissAll();
  dm.show((setState, close, context) {
    void submit() {
      bind.sessionSendSelectedSessionId(sessionId: sessionId, sid: selected);
      close();
      rdShowConnecting(dm, sessionId, peerId, closeConnection,
          signingIn: true);
    }

    void cancel() {
      close();
      closeConnection();
    }

    Widget row(dynamic s) {
      final sid = s['sid'].toString();
      final name = (s['name'] ?? '').toString();
      // Upstream names look like "user (Console)" or "user (RDP)".
      var user = name, kind = '';
      final m = RegExp(r'^(.*?)\s*\((.*)\)\s*$').firstMatch(name);
      if (m != null) {
        user = m.group(1)!;
        kind = m.group(2)!;
      }
      final on = sid == selected;
      return Padding(
        padding: const EdgeInsets.only(bottom: 8),
        child: Material(
          color: on ? Rd.selected : Colors.white,
          shape: RoundedRectangleBorder(
            borderRadius: BorderRadius.circular(10),
            side: BorderSide(color: on ? Rd.fjord : Rd.line),
          ),
          child: InkWell(
            borderRadius: BorderRadius.circular(10),
            onTap: () => setState(() => selected = sid),
            onDoubleTap: () {
              selected = sid;
              submit();
            },
            child: Padding(
              padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
              child: Row(children: [
                Icon(on ? Icons.radio_button_checked : Icons.radio_button_off,
                    size: 20, color: on ? Rd.fjord : Rd.muted),
                const SizedBox(width: 12),
                Expanded(
                  child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(user.isEmpty ? 'Session $sid' : user,
                            style: const TextStyle(
                                fontFamily: Rd.sans,
                                fontSize: 15,
                                fontWeight: FontWeight.w500,
                                color: Rd.ink)),
                        if (kind.isNotEmpty) _muted(kind),
                      ]),
                ),
              ]),
            ),
          ),
        ),
      );
    }

    return _RdDialog(_card(
      title: 'Which session?',
      body: [
        Text('${_peerName(peerId)} has more than one person signed in.'),
        Column(children: [for (final s in list) row(s)]),
      ],
      actions: [_button('Cancel', cancel), _button('Connect', submit, primary: true)],
    ), cancel: cancel);
  });
}
