import { Children, isValidElement, useEffect, useRef, useState } from 'react';
import type { ReactElement, ReactNode } from 'react';
import { Tabs as Kumo } from '@cloudflare/kumo/components/tabs';
import { cn } from '@/lib/utils';

function isElementType(node: ReactNode, type: unknown): node is ReactElement<Record<string, unknown>> {
  return isValidElement(node) && node.type === type;
}

interface TabsProps {
  value?: string;
  defaultValue?: string;
  onValueChange?: (value: string) => void;
  className?: string;
  children?: ReactNode;
}

export function Tabs({ value, defaultValue, onValueChange, className, children }: TabsProps) {
  const elements = Children.toArray(children);
  const list = elements.find((element) => isElementType(element, TabsList));
  const triggers = list
    ? Children.toArray(list.props.children as ReactNode).filter((element) =>
        isElementType(element, TabsTrigger),
      )
    : [];
  const panels = elements.filter((element) => isElementType(element, TabsContent));
  const fallback = triggers[0]?.props.value as string | undefined;
  const [internal, setInternal] = useState<string | undefined>(defaultValue ?? fallback);
  const active = value ?? internal;
  const activePanel = panels.find((panel) => panel.props.value === active);
  const rootRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const root = rootRef.current;
    if (!root) return;

    const revealActive = () => {
      const list = root.querySelector<HTMLElement>('.kumo-tabs-list');
      const tab = root.querySelector<HTMLElement>('[data-kumo-part="tab"][aria-selected="true"]');
      if (!list || !tab || list.scrollWidth <= list.clientWidth) return;
      const listRect = list.getBoundingClientRect();
      const tabRect = tab.getBoundingClientRect();
      const fadeWidth = 48;
      let delta = 0;
      if (tabRect.left - listRect.left < fadeWidth) {
        delta = tabRect.left - listRect.left - fadeWidth;
      } else if (listRect.right - tabRect.right < fadeWidth) {
        delta = fadeWidth - (listRect.right - tabRect.right);
      }
      if (delta !== 0) list.scrollBy({ left: delta, behavior: 'smooth' });
    };

    revealActive();
    const observer = new ResizeObserver(revealActive);
    observer.observe(root);
    return () => observer.disconnect();
  }, [active, triggers.length]);

  const handleValueChange = (next: string) => {
    if (value === undefined) setInternal(next);
    onValueChange?.(next);
  };

  return (
    <div ref={rootRef} className={cn('flex flex-col gap-2', className)}>
      <Kumo
        className="w-fit max-w-full"
        tabs={triggers.map((trigger) => ({
          value: trigger.props.value as string,
          label: trigger.props.children as ReactNode,
          className: trigger.props.className as string | undefined,
        }))}
        value={active ?? ''}
        onValueChange={handleValueChange}
        variant="segmented"
        size="sm"
      />
      {activePanel && (
        <div className={activePanel.props.className as string | undefined}>
          {activePanel.props.children as ReactNode}
        </div>
      )}
    </div>
  );
}

export function TabsList({ children }: { children?: ReactNode }) {
  return <>{children}</>;
}

export function TabsTrigger({ children }: { value: string; children?: ReactNode }) {
  return <>{children}</>;
}

export function TabsContent({
  children,
}: {
  value: string;
  className?: string;
  children?: ReactNode;
}) {
  return <>{children}</>;
}
