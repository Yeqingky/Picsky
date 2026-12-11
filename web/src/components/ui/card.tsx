import { LayerCard } from '@cloudflare/kumo/components/layer-card';
import type { ComponentProps, ReactNode } from 'react';
import { cn } from '@/lib/utils';

interface CardProps {
  className?: string;
  size?: 'default' | 'sm';
  children?: ReactNode;
}

export function Card({ className, size = 'default', children }: CardProps) {
  return (
    <LayerCard
      className={cn(
        'flex flex-col gap-4 py-4 text-sm',
        size === 'sm' && 'gap-3 py-3 text-xs',
        className,
      )}
    >
      {children}
    </LayerCard>
  );
}

export function CardHeader({ className, ...props }: ComponentProps<'div'>) {
  return <div className={cn('flex flex-col gap-1.5 px-4', className)} {...props} />;
}

export function CardTitle({ className, ...props }: ComponentProps<'div'>) {
  return <div className={cn('font-heading text-base leading-snug font-medium', className)} {...props} />;
}

export function CardDescription({ className, ...props }: ComponentProps<'div'>) {
  return <div className={cn('text-sm text-kumo-subtle', className)} {...props} />;
}

export function CardAction({ className, ...props }: ComponentProps<'div'>) {
  return <div className={cn('col-start-2 row-span-2 row-start-1 self-start justify-self-end', className)} {...props} />;
}

export function CardContent({ className, ...props }: ComponentProps<'div'>) {
  return <div className={cn('px-4', className)} {...props} />;
}

export function CardFooter({ className, ...props }: ComponentProps<'div'>) {
  return (
    <div
      className={cn('flex items-center border-t border-kumo-line px-4 pt-4', className)}
      {...props}
    />
  );
}
