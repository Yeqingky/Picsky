import { isValidElement } from 'react';
import type { ComponentProps, ReactNode } from 'react';
import { Dialog as KumoDialog } from '@cloudflare/kumo/components/dialog';
import { XIcon } from '@phosphor-icons/react';
import { cn } from '@/lib/utils';
import { Button } from './button';

type DialogProps = ComponentProps<typeof KumoDialog.Root>;

export function Dialog(props: DialogProps) {
  return <KumoDialog.Root {...props} />;
}

interface DialogContentProps {
  className?: string;
  children?: ReactNode;
  showCloseButton?: boolean;
  'aria-describedby'?: string;
}

export function DialogContent({ className, children, showCloseButton = true }: DialogContentProps) {
  return (
    <KumoDialog className={cn('p-4', className)}>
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
              className="absolute top-2 right-2"
            >
              <XIcon className="size-4" />
            </Button>
          )}
        />
      )}
    </KumoDialog>
  );
}

export function DialogHeader({ className, ...props }: ComponentProps<'div'>) {
  return <div className={cn('flex flex-col gap-2', className)} {...props} />;
}

export function DialogFooter({
  className,
  showCloseButton = false,
  children,
  ...props
}: ComponentProps<'div'> & { showCloseButton?: boolean }) {
  return (
    <div
      className={cn('mt-2 flex flex-col-reverse gap-2 sm:flex-row sm:justify-end', className)}
      {...props}
    >
      {children}
      {showCloseButton && (
        <KumoDialog.Close render={(closeProps) => <Button {...closeProps} variant="outline" />} />
      )}
    </div>
  );
}

export function DialogTitle({ className, ...props }: ComponentProps<typeof KumoDialog.Title>) {
  return <KumoDialog.Title className={cn('font-heading text-base font-medium', className)} {...props} />;
}

export function DialogDescription({
  className,
  ...props
}: ComponentProps<typeof KumoDialog.Description>) {
  return <KumoDialog.Description className={cn('text-sm text-kumo-subtle', className)} {...props} />;
}

export function DialogTrigger({
  asChild,
  children,
  ...props
}: ComponentProps<typeof KumoDialog.Trigger> & { asChild?: boolean }) {
  if (asChild && isValidElement(children)) return <KumoDialog.Trigger {...props} render={children} />;
  return <KumoDialog.Trigger {...props}>{children}</KumoDialog.Trigger>;
}

export function DialogClose({
  asChild,
  children,
  ...props
}: ComponentProps<typeof KumoDialog.Close> & { asChild?: boolean }) {
  if (asChild && isValidElement(children)) return <KumoDialog.Close {...props} render={children} />;
  return <KumoDialog.Close {...props}>{children}</KumoDialog.Close>;
}
