import { Badge as KumoBadge } from '@cloudflare/kumo/components/badge';
import type { ComponentProps } from 'react';
import { cn } from '@/lib/utils';

type KumoBadgeVariant = ComponentProps<typeof KumoBadge>['variant'];
type BadgeVariant = 'default' | 'secondary' | 'destructive' | 'outline' | 'ghost' | 'link';

const VARIANT_MAP: Record<BadgeVariant, KumoBadgeVariant> = {
  default: 'primary',
  secondary: 'secondary',
  destructive: 'error',
  outline: 'outline',
  ghost: 'neutral',
  link: 'primary',
};

interface BadgeProps extends Omit<ComponentProps<typeof KumoBadge>, 'variant'> {
  variant?: BadgeVariant;
}

export function Badge({ className, variant = 'default', ...props }: BadgeProps) {
  const kumoProps = {
    ...props,
    variant: VARIANT_MAP[variant],
    className: cn(variant === 'link' && 'underline underline-offset-4', className),
  } as ComponentProps<typeof KumoBadge>;
  return <KumoBadge {...kumoProps} />;
}
