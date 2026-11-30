import 'package:fl_clash/providers/providers.dart';
import 'package:fl_clash/ui/icons/icons.dart';
import 'package:fl_clash/views/dashboard/widgets/card.dart';
import 'package:flutter/widgets.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:prism_ui/prism_ui.dart'
    show AppShape, AppTextStyle, BuildContextExtension, SurfaceLevel;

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

class DashboardListenerStatusHeader extends ConsumerWidget {
  const DashboardListenerStatusHeader({
    super.key,
    required this.title,
    required this.statusLabel,
    required this.statusTone,
    required this.running,
  });

  final String title;
  final String statusLabel;
  final DashboardChipTone statusTone;
  final bool running;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final issue = running ? ref.watch(_listenerIssueProvider).value : null;
    Widget? warning;
    if (issue != null) {
      final chinese = Localizations.localeOf(context).languageCode == 'zh';
      final endpoint =
          '${issue.protocol ?? (chinese ? '端口' : 'Port')} ${issue.port}';
      warning = _ListenerIssueTooltip(
        message: chinese ? '$endpoint 未能监听' : '$endpoint is not listening',
        child: DashboardChip(
          label: chinese ? '端口异常' : 'Port issue',
          tone: DashboardChipTone.warn,
        ),
      );
    }
    return DashboardCardHeader(
      glyph: AppGlyphs.status,
      title: title,
      leading: [
        DashboardChip(
          label: statusLabel,
          tone: statusTone,
          dot: running,
          horizontalPadding: issue != null ? 5 : null,
        ),
        ?warning,
      ],
    );
  }
}

class _ListenerIssueTooltip extends StatelessWidget {
  const _ListenerIssueTooltip({required this.message, required this.child});

  final String message;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    final scheme = context.colorScheme;
    final direction = Directionality.of(context);
    return RawTooltip(
      semanticsTooltip: message,
      triggerMode: TooltipTriggerMode.longPress,
      ignorePointer: true,
      positionDelegate: (position) {
        const gap = 6.0;
        final right = position.target.dx + position.targetSize.width / 2 + gap;
        final maxTop =
            position.overlaySize.height - position.tooltipSize.height - gap;
        if (right + position.tooltipSize.width + gap <=
                position.overlaySize.width &&
            maxTop >= gap) {
          final top = position.target.dy - position.tooltipSize.height / 2;
          return Offset(right, top.clamp(gap, maxTop).toDouble());
        }
        final alignment = direction == TextDirection.ltr ? 1 : -1;
        final inset =
            (position.tooltipSize.width - position.targetSize.width) / 2;
        return positionDependentBox(
          size: position.overlaySize,
          childSize: position.tooltipSize,
          target: position.target.translate(alignment * inset, 0),
          verticalOffset: position.targetSize.height / 2 + 5,
          preferBelow: true,
        );
      },
      tooltipBuilder: (context, animation) => FadeTransition(
        opacity: animation,
        child: DecoratedBox(
          decoration: ShapeDecoration(
            color: SurfaceLevel.floatingOf(scheme).colorOf(scheme),
            shape: AppShape.sm.copyWith(
              side: BorderSide(
                color: scheme.outlineVariant.withValues(alpha: 0.55),
              ),
            ),
            shadows: [
              BoxShadow(
                color: scheme.shadow.withValues(alpha: 0.13),
                blurRadius: 12,
                offset: const Offset(0, 3),
              ),
            ],
          ),
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 7),
            child: Text(
              message,
              style: AppTextStyle.caption1
                  .of(context)
                  .copyWith(color: scheme.onSurface),
            ),
          ),
        ),
      ),
      child: child,
    );
  }
}
