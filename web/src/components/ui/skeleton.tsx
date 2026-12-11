import type { ComponentProps } from 'react';
import { cn } from '@/lib/utils';

/** 骨架屏基元: 使用 Kumo 的 skeleton-line 扫光样式 */
export function Skeleton({ className, ...props }: ComponentProps<'div'>) {
  return <div className={cn('skeleton-line', className)} {...props} />;
}
