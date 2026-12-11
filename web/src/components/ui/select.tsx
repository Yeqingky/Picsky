import { Children, createElement, isValidElement } from 'react';
import type { ComponentProps, ReactElement, ReactNode } from 'react';
import { Select as KumoSelect } from '@cloudflare/kumo/components/select';

function isElementType(node: ReactNode, type: unknown): node is ReactElement<Record<string, unknown>> {
  return isValidElement(node) && node.type === type;
}

interface SelectProps {
  value?: unknown;
  defaultValue?: unknown;
  onValueChange?: (value: string) => void;
  onOpenChange?: (open: boolean) => void;
  disabled?: boolean;
  required?: boolean;
  name?: string;
  children?: ReactNode;
}

export function Select({ children, onValueChange, ...props }: SelectProps) {
  const { value: valueProp, ...restProps } = props;
  const controlled = Object.prototype.hasOwnProperty.call(props, 'value');
  const elements = Children.toArray(children);
  const trigger = elements.find((element) => isElementType(element, SelectTrigger));
  const content = elements.find((element) => isElementType(element, SelectContent));
  if (!trigger || !content) return null;

  const triggerProps = trigger.props;
  const valueElement = Children.toArray(triggerProps.children as ReactNode).find((element) =>
    isElementType(element, SelectValue),
  );
  const optionElements = Children.toArray(content.props.children as ReactNode).filter((element) =>
    isElementType(element, SelectItem),
  );
  const items = optionElements.map((item) => ({
    value: item.props.value,
    label: item.props.children as ReactNode,
  }));
  const options = optionElements.map((item) =>
    createElement(
      KumoSelect.Option,
      {
        key: item.key,
        value: item.props.value,
        disabled: item.props.disabled as boolean | undefined,
        children: item.props.children as ReactNode,
      },
      item.props.children as ReactNode,
    ),
  );

  const kumoProps = {
    ...restProps,
    ...(controlled ? { value: valueProp ?? null } : {}),
    id: triggerProps.id as string | undefined,
    className: triggerProps.className as string | undefined,
    size: triggerProps.size === 'sm' ? 'sm' : 'base',
    placeholder: valueElement?.props.placeholder as string | undefined,
    items,
    renderValue: (value: unknown) => {
      const selected = items.find((item) => String(item.value) === String(value));
      return selected?.label ?? null;
    },
    onValueChange: (value: unknown) => onValueChange?.(String(value)),
    children: options,
  };

  return <KumoSelect {...(kumoProps as unknown as ComponentProps<typeof KumoSelect>)} />;
}

export function SelectTrigger({
  children,
}: {
  id?: string;
  className?: string;
  'aria-label'?: string;
  'aria-invalid'?: boolean;
  size?: 'sm' | 'default';
  disabled?: boolean;
  children?: ReactNode;
}) {
  return <>{children}</>;
}

export function SelectValue({ placeholder }: { placeholder?: string; children?: ReactNode }) {
  return <>{placeholder}</>;
}

export function SelectContent({ children }: { children?: ReactNode }) {
  return <>{children}</>;
}

export function SelectItem({
  children,
}: {
  value: unknown;
  disabled?: boolean;
  textValue?: string;
  children?: ReactNode;
}) {
  return <>{children}</>;
}
