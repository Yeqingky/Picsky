import { Checkbox as KumoCheckbox } from '@cloudflare/kumo/components/checkbox';
import type { ComponentProps } from 'react';
import { cn } from '@/lib/utils';

interface CheckboxProps extends Omit<ComponentProps<typeof KumoCheckbox>, 'checked'> {
  checked?: boolean | 'indeterminate';
  id?: string;
  onClick?: ComponentProps<'button'>['onClick'];
}

export function Checkbox({ className, checked, ...props }: CheckboxProps) {
  const indeterminate = checked === 'indeterminate';
  const kumoProps = {
    className: cn(className),
    checked: indeterminate ? true : checked,
    indeterminate,
    ...props,
  } as ComponentProps<typeof KumoCheckbox>;
  return <KumoCheckbox {...kumoProps} />;
}
