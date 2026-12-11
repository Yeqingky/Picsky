import { Separator as Kumo } from '@cloudflare/kumo/primitives/separator';
import type { ComponentProps } from 'react';
import { cn } from '@/lib/utils';

interface SeparatorProps extends ComponentProps<typeof Kumo> {
  orientation?: 'horizontal' | 'vertical';
}

export function Separator({ className, orientation = 'horizontal', ...props }: SeparatorProps) {
  return (
    <Kumo
      orientation={orientation}
      className={cn(
        'shrink-0 bg-kumo-line',
        orientation === 'vertical' ? 'w-px self-stretch' : 'h-px w-full',
        className,
      )}
      {...props}
    />
  );
}
