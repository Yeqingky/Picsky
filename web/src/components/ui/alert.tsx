import { Banner } from '@cloudflare/kumo/components/banner';
import type { ComponentProps } from 'react';
import { cn } from '@/lib/utils';

interface AlertProps extends Omit<ComponentProps<'div'>, 'title'> {
  variant?: 'default' | 'destructive';
}

export function Alert({ className, variant = 'default', children, ...props }: AlertProps) {
  return (
    <Banner
      {...props}
      variant={variant === 'destructive' ? 'error' : 'secondary'}
      className={cn('w-full', className)}
    >
      <div className="flex w-full min-w-0 items-center gap-2">{children}</div>
    </Banner>
  );
}

export function AlertTitle({ className, ...props }: ComponentProps<'div'>) {
  return <div className={cn('font-medium leading-snug', className)} {...props} />;
}

export function AlertDescription({ className, ...props }: ComponentProps<'div'>) {
  return <div className={cn('text-sm leading-snug text-inherit', className)} {...props} />;
}
