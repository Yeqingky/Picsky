import { Children, isValidElement } from 'react';
import type { ReactElement, ReactNode } from 'react';
import { Tooltip as KumoTooltip, TooltipProvider as KumoProvider } from '@cloudflare/kumo/components/tooltip';

function isElementType(node: ReactNode, type: unknown): node is ReactElement<Record<string, unknown>> {
  return isValidElement(node) && node.type === type;
}

export function TooltipProvider({
  children,
  delayDuration = 0,
}: {
  children?: ReactNode;
  delayDuration?: number;
  [key: string]: unknown;
}) {
  return <KumoProvider delay={delayDuration}>{children}</KumoProvider>;
}

export function Tooltip({
  children,
  ...props
}: {
  children?: ReactNode;
  [key: string]: unknown;
}) {
  const items = Children.toArray(children);
  const trigger = items.find((item) => isElementType(item, TooltipTrigger));
  const content = items.find((item) => isElementType(item, TooltipContent));

  if (!trigger || !content) return <>{children}</>;

  const triggerChild = trigger.props.children;
  if (!isValidElement(triggerChild)) return <>{children}</>;

  return (
    <KumoTooltip
      {...props}
      content={content.props.children as ReactNode}
      side={content.props.side as 'top' | 'bottom' | 'left' | 'right' | undefined}
      render={triggerChild}
    />
  );
}

export function TooltipTrigger({ children }: { children?: ReactNode; asChild?: boolean }) {
  return <>{children}</>;
}

export function TooltipContent({ children }: { children?: ReactNode; side?: string; [key: string]: unknown }) {
  return <>{children}</>;
}
