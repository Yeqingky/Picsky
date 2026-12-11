import { InputArea } from '@cloudflare/kumo/components/input';
import type { ComponentProps } from 'react';
import { cn } from '@/lib/utils';

type TextareaProps = ComponentProps<typeof InputArea>;

export function Textarea({ className, ...props }: TextareaProps) {
  return <InputArea className={cn('min-h-16 w-full', className)} {...props} />;
}
