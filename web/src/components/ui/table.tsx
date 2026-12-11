import { Table as KumoTable } from '@cloudflare/kumo/components/table';
import type { ComponentProps } from 'react';
import { cn } from '@/lib/utils';

export function Table({ className, ...props }: ComponentProps<typeof KumoTable>) {
  return (
    <div data-slot="table-container" className="relative w-full overflow-x-auto">
      <KumoTable className={className} {...props} />
    </div>
  );
}

export function TableHeader({ className, ...props }: ComponentProps<typeof KumoTable.Header>) {
  return <KumoTable.Header className={className} {...props} />;
}

export function TableBody({ className, ...props }: ComponentProps<typeof KumoTable.Body>) {
  return <KumoTable.Body className={className} {...props} />;
}

export function TableFooter({ className, ...props }: ComponentProps<typeof KumoTable.Footer>) {
  return <KumoTable.Footer className={className} {...props} />;
}

export function TableRow({ className, ...props }: ComponentProps<typeof KumoTable.Row>) {
  return <KumoTable.Row className={className} {...props} />;
}

export function TableHead({ className, ...props }: ComponentProps<typeof KumoTable.Head>) {
  return <KumoTable.Head className={cn('whitespace-nowrap', className)} {...props} />;
}

export function TableCell({ className, ...props }: ComponentProps<typeof KumoTable.Cell>) {
  return <KumoTable.Cell className={cn('whitespace-nowrap', className)} {...props} />;
}

export function TableCaption({ className, ...props }: ComponentProps<'caption'>) {
  return <caption className={cn('mt-4 text-sm text-kumo-subtle', className)} {...props} />;
}
