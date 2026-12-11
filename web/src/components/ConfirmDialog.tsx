import { createContext, useCallback, useContext, useMemo, useRef, useState } from 'react';
import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { Dialog } from '@cloudflare/kumo/components/dialog';
import { Button } from '@cloudflare/kumo/components/button';

export interface ConfirmOptions {
  title?: string;
  description?: ReactNode;
  confirmText?: string;
  cancelText?: string;
  /** 危险操作使用 error 配色 */
  danger?: boolean;
  /** 危险操作的补充说明 */
  hint?: ReactNode;
}

type ConfirmFn = (options: ConfirmOptions) => Promise<boolean>;

const ConfirmContext = createContext<ConfirmFn | null>(null);

/** 危险操作二次确认 (docs/webui.md 第 9 节) */
export function ConfirmProvider({ children }: { children: ReactNode }) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const [options, setOptions] = useState<ConfirmOptions>({});
  const resolverRef = useRef<((value: boolean) => void) | null>(null);

  const confirm = useCallback<ConfirmFn>((next) => {
    setOptions(next);
    setOpen(true);
    return new Promise<boolean>((resolve) => {
      resolverRef.current = resolve;
    });
  }, []);

  const settle = (result: boolean) => {
    setOpen(false);
    resolverRef.current?.(result);
    resolverRef.current = null;
  };

  const value = useMemo(() => confirm, [confirm]);

  return (
    <ConfirmContext.Provider value={value}>
      {children}
      <Dialog.Root
        role="alertdialog"
        open={open}
        onOpenChange={(next) => {
          if (!next) settle(false);
        }}
      >
        <Dialog className="p-4" size="sm">
          <Dialog.Title className="text-base font-medium">
            {options.title ??
              (options.danger ? t('common.confirm.dangerTitle') : t('common.confirm.title'))}
          </Dialog.Title>
          <Dialog.Description className="text-sm text-kumo-subtle">
            {options.description ?? t('common.confirm.irreversible')}
          </Dialog.Description>
          {options.hint && <div className="mt-1 text-[13px] text-kumo-subtle">{options.hint}</div>}
          <div className="mt-4 flex items-center justify-end gap-2">
            <Button variant="outline" onClick={() => settle(false)}>
              {options.cancelText ?? t('common.action.cancel')}
            </Button>
            <Button
              variant={options.danger ? 'destructive' : 'primary'}
              onClick={() => settle(true)}
            >
              {options.confirmText ?? t('common.action.confirm')}
            </Button>
          </div>
        </Dialog>
      </Dialog.Root>
    </ConfirmContext.Provider>
  );
}

export function useConfirm(): ConfirmFn {
  const context = useContext(ConfirmContext);
  if (!context) throw new Error('useConfirm 必须在 ConfirmProvider 内使用');
  return context;
}
