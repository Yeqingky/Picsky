import { isValidElement } from 'react';
import type { ComponentProps, ReactNode } from 'react';
import { Dialog as KumoDialog } from '@cloudflare/kumo/components/dialog';
import { XIcon } from '@phosphor-icons/react';
import { cn } from '@/lib/utils';
import { Button } from './button';

type SheetProps = ComponentProps<typeof KumoDialog.Root>;

export function Sheet(props: SheetProps) {
  return <KumoDialog.Root {...props} />;
}

interface SheetContentProps {
  className?: string;
  children?: ReactNode;
  side?: 'top' | 'right' | 'bottom' | 'left';
  showCloseButton?: boolean;
  'aria-describedby'?: string;
}

const SIDE_CLASS: Record<NonNullable<SheetContentProps['side']>, string> = {
  right:
    '!top-0 !right-0 !bottom-0 !left-auto !h-dvh !max-h-dvh w-[min(100vw,28rem)] max-w-[calc(100vw-2rem)] !translate-x-0 rounded-none border-l border-kumo-line',
  left: '!top-0 !left-0 !bottom-0 !right-auto !h-dvh !max-h-dvh w-[min(100vw,28rem)] max-w-[calc(100vw-2rem)] !translate-x-0 rounded-none border-r border-kumo-line',
  top: '!top-0 !right-0 !left-0 !bottom-auto !w-auto !max-w-none !translate-x-0 rounded-none border-b border-kumo-line',
  bottom:
    '!bottom-0 !right-0 !left-0 !top-auto !w-auto !max-w-none !translate-x-0 rounded-none border-t border-kumo-line',
};

export function SheetContent({
  className,
  children,
  side = 'right',
  showCloseButton = true,
}: SheetContentProps) {
  return (
    <KumoDialog className={cn('flex flex-col gap-0 p-0', SIDE_CLASS[side], className)}>
      {children}
      {showCloseButton && (
        <KumoDialog.Close
          render={(props) => (
            <Button
              {...props}
              type="button"
              variant="ghost"
              size="icon-sm"
              aria-label="Close"
              className="absolute top-3 right-3"
            >
              <XIcon className="size-4" />
            </Button>
          )}
        />
      )}
    </KumoDialog>
  );
}

export function SheetHeader({ className, ...props }: ComponentProps<'div'>) {
  return <div className={cn('flex flex-col gap-1 p-4', className)} {...props} />;
}

export function SheetFooter({ className, ...props }: ComponentProps<'div'>) {
  return <div className={cn('mt-auto flex flex-col gap-2 p-4', className)} {...props} />;
}

export function SheetTitle({ className, ...props }: ComponentProps<typeof KumoDialog.Title>) {
  return <KumoDialog.Title className={cn('font-heading text-base font-medium', className)} {...props} />;
}

export function SheetDescription({
  className,
  ...props
}: ComponentProps<typeof KumoDialog.Description>) {
  return <KumoDialog.Description className={cn('text-sm text-kumo-subtle', className)} {...props} />;
}

export function SheetTrigger({
  asChild,
  children,
  ...props
}: ComponentProps<typeof KumoDialog.Trigger> & { asChild?: boolean }) {
  if (asChild && isValidElement(children)) return <KumoDialog.Trigger {...props} render={children} />;
  return <KumoDialog.Trigger {...props}>{children}</KumoDialog.Trigger>;
}

export function SheetClose({
  asChild,
  children,
  ...props
}: ComponentProps<typeof KumoDialog.Close> & { asChild?: boolean }) {
  if (asChild && isValidElement(children)) return <KumoDialog.Close {...props} render={children} />;
  return <KumoDialog.Close {...props}>{children}</KumoDialog.Close>;
}
