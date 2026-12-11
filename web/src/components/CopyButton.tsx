import { useState } from 'react';
import type { ComponentProps } from 'react';
import { Check, Copy } from 'lucide-react';
import { toast } from '../lib/toast';
import { useTranslation } from 'react-i18next';
import { Button } from './ui/button';
import { Tooltip, TooltipContent, TooltipTrigger } from './ui/tooltip';
import { copyText } from '../utils/clipboard';

type ButtonProps = ComponentProps<typeof Button>;

interface CopyButtonProps extends Omit<ButtonProps, 'onClick' | 'children' | 'title'> {
  value: string;
  tooltip?: string;
  /** 复制成功后短暂切换为对勾 */
  feedbackMs?: number;
}

/** 单值复制按钮: 即时反馈 (图标切换 + toast) */
export function CopyButton({
  value,
  tooltip,
  feedbackMs = 1500,
  variant = 'ghost',
  size = 'icon-sm',
  ...rest
}: CopyButtonProps) {
  const { t } = useTranslation();
  const [copied, setCopied] = useState(false);
  const label = tooltip ?? t('common.action.copy');

  const handleCopy = async () => {
    const ok = await copyText(value);
    if (ok) {
      setCopied(true);
      toast.success(t('common.action.copied'));
      window.setTimeout(() => setCopied(false), feedbackMs);
    } else {
      toast.error(t('common.action.copyFailed'));
    }
  };

  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <Button
          type="button"
          variant={variant}
          size={size}
          aria-label={label}
          {...rest}
          onClick={() => {
            void handleCopy();
          }}
        >
          {copied ? <Check className="text-success size-4" /> : <Copy className="size-4" />}
        </Button>
      </TooltipTrigger>
      <TooltipContent>{label}</TooltipContent>
    </Tooltip>
  );
}
