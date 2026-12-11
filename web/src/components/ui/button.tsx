import { cloneElement, forwardRef, isValidElement } from 'react';
import type { ComponentProps, ReactElement, ReactNode } from 'react';
import { Button as KumoButton, buttonVariants as kumoButtonVariants } from '@cloudflare/kumo/components/button';
import type { ButtonProps as KumoButtonProps } from '@cloudflare/kumo/components/button';
import { cn } from '@/lib/utils';

type ButtonVariant = 'default' | 'outline' | 'secondary' | 'ghost' | 'destructive' | 'link';
type ButtonSize =
  | 'default'
  | 'xs'
  | 'sm'
  | 'lg'
  | 'icon'
  | 'icon-xs'
  | 'icon-sm'
  | 'icon-lg';

interface ButtonProps extends Omit<ComponentProps<'button'>, 'children'> {
  variant?: ButtonVariant;
  size?: ButtonSize;
  asChild?: boolean;
  children?: ReactNode;
}

const VARIANT_MAP: Record<
  ButtonVariant,
  { variant: 'primary' | 'outline' | 'secondary' | 'ghost' | 'secondary-destructive'; extra?: string }
> = {
  default: { variant: 'primary' },
  outline: { variant: 'outline' },
  secondary: { variant: 'secondary' },
  ghost: { variant: 'ghost' },
  destructive: { variant: 'secondary-destructive' },
  link: {
    variant: 'ghost',
    extra: 'h-auto border-0 bg-transparent p-0 text-kumo-link hover:bg-transparent hover:underline',
  },
};

const SIZE_MAP: Record<
  ButtonSize,
  { size: 'xs' | 'sm' | 'base' | 'lg'; shape?: 'square' }
> = {
  default: { size: 'base' },
  xs: { size: 'xs' },
  sm: { size: 'sm' },
  lg: { size: 'lg' },
  icon: { size: 'base', shape: 'square' },
  'icon-xs': { size: 'xs', shape: 'square' },
  'icon-sm': { size: 'sm', shape: 'square' },
  'icon-lg': { size: 'lg', shape: 'square' },
};

export function buttonVariants({
  variant = 'default',
  size = 'default',
  className,
}: {
  variant?: ButtonVariant;
  size?: ButtonSize;
  className?: string;
} = {}): string {
  const mapped = VARIANT_MAP[variant];
  const dimensions = SIZE_MAP[size];
  return cn(
    kumoButtonVariants({ variant: mapped.variant, size: dimensions.size, shape: dimensions.shape }),
    mapped.extra,
    className,
  );
}

export const Button = forwardRef<HTMLButtonElement, ButtonProps>(function Button(
  { variant = 'default', size = 'default', asChild = false, className, children, ...props },
  ref,
) {
  if (asChild && isValidElement(children)) {
    const child = children as ReactElement<{ className?: string }>;
    return cloneElement(child, {
      className: cn(buttonVariants({ variant, size }), child.props.className),
    });
  }

  const mapped = VARIANT_MAP[variant];
  const dimensions = SIZE_MAP[size];
  const kumoProps = {
    ...props,
    variant: mapped.variant,
    size: dimensions.size,
    shape: dimensions.shape,
    className: cn(mapped.extra, className),
    children,
  } as KumoButtonProps;

  return <KumoButton ref={ref} {...kumoProps} />;
});
Button.displayName = 'Button';
