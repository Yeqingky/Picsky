import { Label as KumoLabel } from '@cloudflare/kumo/components/label';
import type { ComponentProps } from 'react';
import { cn } from '@/lib/utils';

type LabelProps = ComponentProps<typeof KumoLabel>;

export function Label({ className, ...props }: LabelProps) {
  return <KumoLabel className={cn('w-fit', className)} {...props} />;
}
