import { Switch as KumoSwitch } from '@cloudflare/kumo/components/switch';
import type { ComponentProps } from 'react';
import { cn } from '@/lib/utils';

type KumoSwitchProps = ComponentProps<typeof KumoSwitch>;

interface SwitchProps extends Omit<KumoSwitchProps, 'size'> {
  size?: 'sm' | 'default';
}

export function Switch({ className, size = 'default', ...props }: SwitchProps) {
  return <KumoSwitch className={cn(className)} size={size === 'sm' ? 'sm' : 'base'} {...props} />;
}
