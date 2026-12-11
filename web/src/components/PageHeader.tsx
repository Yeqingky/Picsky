import type { ReactNode } from 'react';

/** 页面标题区: 可选标题; 操作默认固定在右下角, 也可放在标题行右侧 */
export function PageHeader({
  title,
  actions,
  actionsPlacement = 'top',
  children,
}: {
  title?: string;
  actions?: ReactNode;
  actionsPlacement?: 'top' | 'bottom';
  children?: ReactNode;
}) {
  const topActions = actions && actionsPlacement === 'top';
  const hasHeaderRow = Boolean(title || children || topActions);

  return (
    <>
      {hasHeaderRow && (
        <div className="mb-6 flex flex-wrap items-center justify-between gap-3">
          <div className="min-w-0 flex-1">
            {title && <h1 className="font-heading text-xl font-semibold sm:text-2xl">{title}</h1>}
            {children}
          </div>
          {topActions && (
            <div className="flex shrink-0 flex-wrap items-center justify-end gap-2">{actions}</div>
          )}
        </div>
      )}
      {actions && !topActions && (
        <div className="page-action-bar fixed right-0 bottom-0 z-30 h-12 border-t border-kumo-line bg-kumo-base">
          <div className="mx-auto flex h-full w-full max-w-[1600px] items-center justify-end gap-2 overflow-x-auto px-4 md:px-6">
            {actions}
          </div>
        </div>
      )}
    </>
  );
}
