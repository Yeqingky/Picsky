import { useTranslation } from 'react-i18next';
import { Meter } from '@cloudflare/kumo/components/meter';
import type { QuotaInfo } from '../api/types';
import { formatBytes, formatNumber } from '../utils/format';

/** 配额展示: 数量或空间 (docs/permissions.md 第 4 节) */
export function QuotaBar({ quota, compact = false }: { quota: QuotaInfo; compact?: boolean }) {
  const { t } = useTranslation();

  if (quota.mode === null) {
    return <p className="text-sm text-kumo-subtle">{t('common.quota.empty')}</p>;
  }

  const isBytes = quota.mode === 'bytes';
  const formatValue = (value: number) => (isBytes ? formatBytes(value) : formatNumber(value));
  const limit = quota.limit;
  const percent = limit && limit > 0 ? Math.min(100, (quota.used / limit) * 100) : 0;
  const label = t(`common.quota.mode${isBytes ? 'Bytes' : 'Count'}`);
  const valueText = `${formatValue(quota.used)} / ${
    limit === null ? t('common.quota.unlimited') : formatValue(limit)
  }`;

  if (limit === null) {
    return (
      <div className="flex w-full items-baseline justify-between gap-2">
        <p className="text-sm text-kumo-subtle">{label}</p>
        <p className="text-sm">{valueText}</p>
      </div>
    );
  }

  return (
    <Meter
      label={label}
      value={percent}
      customValue={valueText}
      trackClassName={compact ? 'h-1' : 'h-1.5'}
    />
  );
}
