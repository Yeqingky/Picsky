import { MonitorIcon, MoonIcon, SunIcon } from '@phosphor-icons/react';
import { Button } from '@cloudflare/kumo/components/button';
import { Tooltip } from '@cloudflare/kumo/components/tooltip';
import { useTranslation } from 'react-i18next';
import { useThemeMode } from '../theme/ThemeModeProvider';
import type { ThemeMode } from '../theme';

const MODE_LABEL_KEY: Record<ThemeMode, string> = {
  light: 'common.theme.light',
  dark: 'common.theme.dark',
  system: 'common.theme.system',
};

/** 点击循环顺序: 亮色 -> 暗色 -> 跟随系统 */
const NEXT_MODE: Record<ThemeMode, ThemeMode> = {
  light: 'dark',
  dark: 'system',
  system: 'light',
};

/** 主题切换 (点击循环 亮色 / 暗色 / 跟随系统), 登录页与顶栏共用 */
export function ThemeModeToggleButton() {
  const { t } = useTranslation();
  const { mode, setMode } = useThemeMode();

  const icon =
    mode === 'light' ? (
      <SunIcon className="size-4" />
    ) : mode === 'dark' ? (
      <MoonIcon className="size-4" />
    ) : (
      <MonitorIcon className="size-4" />
    );

  const label = `${t('common.theme.label')}: ${t(MODE_LABEL_KEY[mode])}`;

  return (
    <Tooltip
      content={label}
      render={
        <Button
          type="button"
          variant="ghost"
          shape="square"
          aria-label={label}
          icon={icon}
          onClick={() => setMode(NEXT_MODE[mode])}
        />
      }
    />
  );
}
