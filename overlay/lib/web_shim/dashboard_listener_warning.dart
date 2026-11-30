import 'package:fl_clash/providers/providers.dart';
import 'package:fl_clash/views/dashboard/widgets/card.dart';
import 'package:flutter/widgets.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import 'js_bridge.dart';

final _listenerIssueProvider = FutureProvider.autoDispose((ref) async {
  if (!ref.watch(isStartProvider)) return null;
  ref.watch(routeTrackerProvider.select((route) => route.coreEpoch));
  final status = await JsBridge.asyncJsonRequest(
    'GET',
    '/api/core/listener-status',
  );
  final issue = status['issue'];
  if (issue case {'port': final int port}) {
    final protocol = switch (issue['protocol']) {
      'TCP' => 'TCP',
      'UDP' => 'UDP',
      _ => null,
    };
    return (port: port, protocol: protocol);
  }
  return null;
});

class DashboardListenerWarning extends ConsumerWidget {
  const DashboardListenerWarning({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final issue = ref.watch(_listenerIssueProvider).value;
    if (issue == null) return const SizedBox.shrink();

    final chinese = Localizations.localeOf(context).languageCode == 'zh';
    final endpoint =
        '${issue.protocol ?? (chinese ? '端口' : 'Port')} ${issue.port}';
    return FittedBox(
      fit: BoxFit.scaleDown,
      alignment: AlignmentDirectional.centerStart,
      child: DashboardChip(
        label: chinese ? '$endpoint 未能监听' : '$endpoint is not listening',
        tone: DashboardChipTone.warn,
      ),
    );
  }
}
