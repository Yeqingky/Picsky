import type { ReactNode } from 'react';

/** 页面标题区: 标题 + 说明; 操作固定在右下角操作栏 */
export function PageHeader({
  title,
  description,
  actions,
  children,
}: {
  title: string;
  description?: ReactNode;
  actions?: ReactNode;
  children?: ReactNode;
}) {
  return (
    <>
      <div className="mb-6 min-w-0">
        <h1 className="font-heading text-xl font-semibold sm:text-2xl">{title}</h1>
        {description && <p className="text-muted-foreground mt-1 text-sm">{description}</p>}
        {children}
      </div>
      {actions && (
        <div className="page-action-bar fixed right-0 bottom-0 z-30 h-12 border-t border-kumo-line bg-kumo-base">
          <div className="mx-auto flex h-full w-full max-w-[1600px] items-center justify-end gap-2 overflow-x-auto px-4 md:px-6">
            {actions}
          </div>
        </div>
      )}
    </>
  );
}
