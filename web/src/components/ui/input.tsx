import { Input as KumoInput } from '@cloudflare/kumo/components/input';
import type { ComponentProps } from 'react';
import { cn } from '@/lib/utils';

type InputProps = ComponentProps<typeof KumoInput>;

export function Input({ className, ...props }: InputProps) {
  return <KumoInput className={cn('w-full', className)} {...props} />;
}
