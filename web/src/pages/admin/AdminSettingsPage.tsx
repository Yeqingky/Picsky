import { useEffect, useMemo, useState } from 'react';
import type { ReactNode } from 'react';
import {
  Fingerprint,
  FlaskConical,
  Globe,
  HardDrive,
  EyeOff,
  LoaderCircle,
  Mail,
  ShieldCheck,
  SlidersHorizontal,
  UserPlus,
} from 'lucide-react';
import { useSearchParams } from 'react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { toast } from '../../lib/toast';
import { useTranslation } from 'react-i18next';
import type { TFunction } from 'i18next';
import { adminGroupsApi, adminSettingsApi } from '../../api';
import type { ClientIPSource, SettingsPayload } from '../../api';
import { OidcProvidersPanel } from '../../components/admin/OidcProvidersPanel';
import { HintTooltip } from '../../components/HintTooltip';
import { PageHeader } from '../../components/PageHeader';
import { SecretField } from '../../components/SecretField';
import { ErrorState } from '../../components/States';
import { SizeInput } from '../../components/SizeInput';
import { TagsInput } from '../../components/TagsInput';
import { SkeletonSurface } from '../../components/skeletons';
import { SITE_QUERY_KEY } from '../../hooks/useSite';
import { Alert, AlertDescription } from '../../components/ui/alert';
import { Button } from '../../components/ui/button';
import { Input } from '../../components/ui/input';
import { Label } from '../../components/ui/label';
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '../../components/ui/select';
import { Skeleton } from '../../components/ui/skeleton';
import { Switch } from '../../components/ui/switch';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '../../components/ui/tabs';
import { Textarea } from '../../components/ui/textarea';
import { cn } from '../../lib/utils';
import { PATH_TEMPLATE_EXT_SUFFIX, PATH_TEMPLATE_VARIABLE_RE } from '../../lib/pathTemplate';
import { normalizeReferrerDomain } from '../../utils/referrer';

const DEFAULT_CLIENT_IP_SOURCE = 'REMOTE_ADDR';
/** 系统设置项 (docs/database.md 第 7 节); 全部以字符串与后端交互 */
const SETTING_KEYS = [
  'site_name',
  'site_url',
  'client_ip_source',
  'timezone',
  'register_enabled',
  'email_verification_enabled',
  'registration_email_allowlist',
  'referrer_allowlist',
  'captcha_register_enabled',
  'captcha_login_enabled',
  'captcha_password_reset_enabled',
  'captcha_provider',
  'captcha_site_key',
  'captcha_endpoint',
  'captcha_secret',
  'default_group_id',
  'smtp_host',
  'smtp_port',
  'smtp_username',
  'smtp_password',
  'smtp_from',
  'smtp_encryption',
  'default_allowed_formats',
  'max_file_size_bytes',
  'default_conflict_policy',
  'default_path_template',
  'delete_object_on_last_reference',
  'gallery_page_size',
  'log_retention_days',
  'experimental_oidc_enabled',
  'experimental_api_keys_enabled',
] as const;

type SettingKey = (typeof SETTING_KEYS)[number];

/** 未在 SettingsPayload 中出现的键按数据库默认值展示 (docs/database.md 第 7 节) */
const DEFAULTS: Record<SettingKey, string> = {
  site_name: 'Picsky',
  site_url: '',
  client_ip_source: DEFAULT_CLIENT_IP_SOURCE,
  timezone: 'Asia/Shanghai',
  register_enabled: 'true',
  email_verification_enabled: 'false',
  registration_email_allowlist: '',
  referrer_allowlist: '',
  captcha_register_enabled: 'false',
  captcha_login_enabled: 'false',
  captcha_password_reset_enabled: 'false',
  captcha_provider: 'cap',
  captcha_site_key: '',
  captcha_endpoint: '',
  captcha_secret: '',
  default_group_id: '',
  smtp_host: '',
  smtp_port: '587',
  smtp_username: '',
  smtp_password: '',
  smtp_from: '',
  smtp_encryption: 'starttls',
  default_allowed_formats: 'png,jpg,jpeg,gif,webp,bmp,avif,tiff,ico,heic',
  max_file_size_bytes: '10485760',
  default_conflict_policy: 'rename',
  default_path_template: '{md5:2}/{md5}.{ext}',
  delete_object_on_last_reference: 'true',
  gallery_page_size: '40',
  log_retention_days: '90',
  experimental_oidc_enabled: 'false',
  experimental_api_keys_enabled: 'false',
};

/** 不回显的敏感项: 编辑过即视为改动 (清空输入 = 清除) */
const SECRET_KEYS: readonly SettingKey[] = ['captcha_secret', 'smtp_password'];

const TIMEZONES = [
  'Asia/Shanghai',
  'Asia/Hong_Kong',
  'Asia/Taipei',
  'Asia/Tokyo',
  'Asia/Seoul',
  'Asia/Singapore',
  'Asia/Kolkata',
  'Asia/Dubai',
  'UTC',
  'Europe/London',
  'Europe/Paris',
  'Europe/Berlin',
  'Europe/Moscow',
  'America/New_York',
  'America/Chicago',
  'America/Denver',
  'America/Los_Angeles',
  'America/Sao_Paulo',
  'Australia/Sydney',
  'Pacific/Auckland',
] as const;

const CAPTCHA_PROVIDERS = ['cap', 'turnstile'] as const;
const FILE_SIZE_UNITS = ['B', 'KB', 'MB'] as const;
const SMTP_ENCRYPTIONS = ['starttls', 'ssl', 'none'] as const;
const CONFLICT_POLICIES = ['rename', 'skip'] as const;

/** Select 不接受空字符串值: 用哨兵表示"未设置", 提交前映射回空串 */
const GROUP_UNSET = 'unset';

const TAB_ICON_CLASS = 'size-4 shrink-0';
/** 控件按字段内容限宽, 小屏仍占满可用宽度 */
const SETTING_FIELD_WIDTH = {
  compact: 'w-full sm:max-w-[10rem]',
  short: 'w-full sm:max-w-xs',
  medium: 'w-full sm:max-w-sm',
  wide: 'w-full sm:max-w-lg',
} as const;

/** 面板容器: 单列窄栏 */
const TAB_PANEL_CLASS = 'mt-6 flex max-w-2xl flex-col gap-5';

/**
 * 顶部标签页: 每个标签对应一组设置项, 布局是单列窄栏;
 * 标签为纯展示分组, 不改变设置项含义与提交行为.
 */
const SETTING_TABS = [
  { id: 'site', labelKey: 'site', icon: <Globe className={TAB_ICON_CLASS} /> },
  { id: 'register', labelKey: 'register', icon: <UserPlus className={TAB_ICON_CLASS} /> },
  { id: 'captcha', labelKey: 'captcha', icon: <ShieldCheck className={TAB_ICON_CLASS} /> },
  { id: 'oidc', labelKey: 'oidc', icon: <Fingerprint className={TAB_ICON_CLASS} /> },
  { id: 'email', labelKey: 'email', icon: <Mail className={TAB_ICON_CLASS} /> },
  { id: 'privacy', labelKey: 'privacy', icon: <EyeOff className={TAB_ICON_CLASS} /> },
  { id: 'quota', labelKey: 'quota', icon: <HardDrive className={TAB_ICON_CLASS} /> },
  { id: 'other', labelKey: 'other', icon: <SlidersHorizontal className={TAB_ICON_CLASS} /> },
  {
    id: 'experimental',
    labelKey: 'experimental',
    icon: <FlaskConical className={TAB_ICON_CLASS} />,
  },
] as const;

type SettingTabId = (typeof SETTING_TABS)[number]['id'];

/** 第三方登录未启用时隐藏对应标签 */
function availableTabs(oidcEnabled: boolean) {
  return SETTING_TABS.filter((tab) => tab.id !== 'oidc' || oidcEnabled);
}

/** 无效或缺失的 ?tab= 回落到首个标签 */
function readTab(param: string | null, oidcEnabled: boolean): SettingTabId {
  const matched = availableTabs(oidcEnabled).find((tab) => tab.id === param);
  return matched ? matched.id : 'site';
}

type Draft = Record<SettingKey, string>;
type Errors = Partial<Record<SettingKey, string>>;

function normalize(payload: SettingsPayload): Draft {
  const draft: Draft = { ...DEFAULTS };
  for (const key of SETTING_KEYS) {
    const raw = payload[key];
    if (raw === undefined || raw === null) continue;
    draft[key] = typeof raw === 'boolean' ? (raw ? 'true' : 'false') : String(raw);
  }
  return draft;
}

function isInteger(value: string): boolean {
  return /^\d+$/.test(value.trim());
}

function splitTags(value: string): string[] {
  return value
    .split(',')
    .map((token) => token.trim())
    .filter((token) => token.length > 0);
}
function isEmailDomain(value: string): boolean {
  if (value.length === 0 || value.length > 253) return false;
  return value
    .split('.')
    .every(
      (label) =>
        label.length > 0 &&
        label.length <= 63 &&
        /^[A-Za-z0-9](?:[A-Za-z0-9-]*[A-Za-z0-9])?$/.test(label),
    );
}

function validateSettings(values: Draft, t: TFunction): Errors {
  const errors: Errors = {};
  const integer = (key: SettingKey, min: number, max?: number, message?: string) => {
    const raw = values[key].trim();
    if (!isInteger(raw)) {
      errors[key] = message ?? t('common.form.invalidNumber');
      return;
    }
    const parsed = Number(raw);
    if (parsed < min || (max !== undefined && parsed > max)) {
      errors[key] = message ?? t('common.form.invalidNumber');
    }
  };

  const siteUrl = values.site_url.trim();
  if (siteUrl.length > 0 && !/^https?:\/\//i.test(siteUrl)) {
    errors.site_url = t('common.form.invalidUrl');
  }

  if (values.default_group_id.trim().length > 0 && !isInteger(values.default_group_id)) {
    errors.default_group_id = t('adminSystem.settings.validation.groupId');
  }

  integer('smtp_port', 1, 65535, t('adminSystem.settings.validation.port'));

  integer('max_file_size_bytes', 1, undefined, t('adminSystem.settings.validation.positive'));
  integer('gallery_page_size', 1, undefined, t('adminSystem.settings.validation.positive'));
  integer('log_retention_days', 0, undefined, t('adminSystem.settings.validation.nonNegative'));

  const formats = splitTags(values.default_allowed_formats);
  if (formats.length === 0) {
    errors.default_allowed_formats = t('adminSystem.settings.validation.formatsRequired');
  } else if (formats.some((token) => token.toLowerCase() === 'svg')) {
    errors.default_allowed_formats = t('adminSystem.settings.validation.formatsSvg');
  } else if (formats.some((token) => !/^[A-Za-z0-9]+$/.test(token))) {
    errors.default_allowed_formats = t('adminSystem.settings.validation.formatsToken');
  }

  const emailDomains = splitTags(values.registration_email_allowlist);
  if (emailDomains.some((domain) => !isEmailDomain(domain))) {
    errors.registration_email_allowlist = t('adminSystem.settings.validation.emailDomains');
  }

  const referrerDomains = values.referrer_allowlist
    .split(/\r?\n/)
    .map(normalizeReferrerDomain)
    .filter((domain) => domain.length > 0);
  if (referrerDomains.some((domain) => !isEmailDomain(domain))) {
    errors.referrer_allowlist = t('adminSystem.settings.validation.referrerDomains');
  }

  const pathTemplate = values.default_path_template.trim();
  if (!PATH_TEMPLATE_VARIABLE_RE.test(pathTemplate)) {
    errors.default_path_template = t('adminSystem.settings.validation.pathVariable');
  } else if (!pathTemplate.endsWith(PATH_TEMPLATE_EXT_SUFFIX)) {
    errors.default_path_template = t('adminSystem.settings.validation.pathExt');
  }

  return errors;
}

/** 表单字段: 标签与提示 + 控件 + 错误文案 */
function Field({
  id,
  label,
  hint,
  error,
  className,
  children,
}: {
  id: string;
  label: string;
  hint?: ReactNode;
  error?: string;
  children: ReactNode;
  className?: string;
}) {
  return (
    <div className={cn('flex flex-col gap-1.5', className)}>
      <div className="flex items-center gap-1.5">
        <Label htmlFor={id}>{label}</Label>
        {hint !== undefined && <HintTooltip hint={hint} />}
      </div>
      {children}
      {error !== undefined && <p className="text-destructive text-xs">{error}</p>}
    </div>
  );
}

/** 布尔开关字段: 开关 + 标签与提示 */
function SwitchField({
  id,
  label,
  hint,
  checked,
  onChange,
}: {
  id: string;
  label: string;
  hint?: string;
  checked: boolean;
  onChange: (next: boolean) => void;
}) {
  return (
    <div className="flex flex-col gap-1.5">
      <div className="flex items-center gap-2">
        <Switch id={id} checked={checked} onCheckedChange={onChange} />
        <div className="flex min-w-0 items-center gap-1.5">
          <Label htmlFor={id} className="font-normal">
            {label}
          </Label>
          {hint !== undefined && <HintTooltip hint={hint} />}
        </div>
      </div>
    </div>
  );
}

/** 首屏骨架: 标签栏与表单行, 与真实内容同尺寸 */
function SettingsSkeleton({ tab, oidcEnabled }: { tab: SettingTabId; oidcEnabled: boolean }) {
  const { t } = useTranslation();
  const rowCounts: Record<SettingTabId, number> = {
    site: 4,
    register: 4,
    captcha: 3,
    oidc: 3,
    email: 6,
    privacy: 1,
    quota: 2,
    other: 5,
    experimental: 2,
  };
  const widths: Record<SettingTabId, readonly string[]> = {
    site: ['sm:max-w-[220px]', 'sm:max-w-lg', 'sm:max-w-lg', 'sm:max-w-[220px]'],
    register: ['', '', 'sm:max-w-lg', 'sm:max-w-sm'],
    captcha: [],
    oidc: [],
    email: [
      'sm:max-w-sm',
      'sm:max-w-40',
      'sm:max-w-sm',
      'sm:max-w-sm',
      'sm:max-w-sm',
      'sm:max-w-[220px]',
    ],
    privacy: ['sm:max-w-lg'],
    quota: ['sm:max-w-lg', 'sm:max-w-40'],
    other: ['sm:max-w-[220px]', 'sm:max-w-lg', '', 'sm:max-w-40', 'sm:max-w-40'],
    experimental: [],
  };
  return (
    <SkeletonSurface label={t('common.skeleton.settings')}>
      <div className="border-border flex flex-wrap gap-1 border-b pb-[5px]">
        {availableTabs(oidcEnabled).map((item) => (
          <div
            key={item.id}
            className={cn(
              'relative flex h-9 items-center gap-2 px-3',
              item.id === tab &&
                'after:absolute after:inset-x-3 after:bottom-[-6px] after:h-0.5 after:bg-primary',
            )}
          >
            <Skeleton className="size-4 rounded-sm" />
            <Skeleton className="h-4 w-12 rounded-sm" />
          </div>
        ))}
      </div>
      <div className="mt-6 flex max-w-2xl flex-col gap-5">
        {Array.from({ length: rowCounts[tab] }, (_, index) => {
          if (tab === 'oidc') {
            return (
              <div
                key={index}
                className="border-border flex items-center gap-3 rounded-xl border p-4"
              >
                <Skeleton className="size-8 rounded-lg" />
                <div className="flex flex-1 flex-col gap-2">
                  <Skeleton className="h-4 w-32 rounded-sm" />
                  <Skeleton className="h-3 w-24 rounded-sm" />
                </div>
                <Skeleton className="h-5 w-9 rounded-full" />
                <Skeleton className="size-7 rounded-lg" />
              </div>
            );
          }
          const switchField =
            (tab === 'register' && index < 2) ||
            (tab === 'captcha' && index < 3) ||
            tab === 'experimental' ||
            (tab === 'other' && index === 2);
          const hasHint =
            (tab === 'site' && index > 0) ||
            tab === 'register' ||
            (tab === 'captcha' && index > 3) ||
            (tab === 'email' && (index === 3 || index === 4)) ||
            tab === 'privacy' ||
            tab === 'quota' ||
            tab === 'experimental' ||
            (tab === 'other' && (index === 1 || index === 2));

          if (switchField) {
            return (
              <div key={index} className="flex items-start gap-2">
                <Skeleton className="mt-0.5 h-5 w-9 shrink-0 rounded-full" />
                <div className="flex flex-col gap-2">
                  <Skeleton className="h-4 w-32 rounded-sm" />
                  {hasHint && <Skeleton className="h-3 w-64 max-w-full rounded-sm" />}
                </div>
              </div>
            );
          }

          return (
            <div key={index} className={cn('flex w-full flex-col gap-1.5', widths[tab][index])}>
              <Skeleton className="h-4 w-28 rounded-sm" />
              <Skeleton className="h-10 w-full rounded-lg" />
              {hasHint && <Skeleton className="h-3 w-64 max-w-full rounded-sm" />}
            </div>
          );
        })}
      </div>
    </SkeletonSurface>
  );
}

export default function AdminSettingsPage() {
  const { t } = useTranslation();
  const queryClient = useQueryClient();

  // 标签写入 ?tab=: 刷新与深链保持当前分组; 默认标签不落 URL
  const [searchParams, setSearchParams] = useSearchParams();

  const settingsQuery = useQuery({
    queryKey: ['admin', 'settings'],
    queryFn: adminSettingsApi.get,
    staleTime: Infinity,
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
    retry: false,
  });

  const groupsQuery = useQuery({
    queryKey: ['admin', 'groups'],
    queryFn: adminGroupsApi.list,
    staleTime: Infinity,
    refetchOnWindowFocus: false,
    retry: false,
  });

  const [draft, setDraft] = useState<Draft | null>(null);
  const [secretTouched, setSecretTouched] = useState<Partial<Record<SettingKey, boolean>>>({});
  const [errors, setErrors] = useState<Errors>({});

  const serverData = settingsQuery.data;
  const oidcEnabled = draft
    ? draft.experimental_oidc_enabled === 'true'
    : serverData?.experimental_oidc_enabled === true ||
      serverData?.experimental_oidc_enabled === 'true';
  const tab = readTab(searchParams.get('tab'), oidcEnabled);

  const handleTabChange = (value: string) => {
    const next = new URLSearchParams(searchParams);
    if (value === 'site') next.delete('tab');
    else next.set('tab', value);
    setSearchParams(next, { replace: true });
  };

  const clientIPSourcesQuery = useQuery({
    queryKey: ['admin', 'settings', 'client-ip-sources'],
    queryFn: adminSettingsApi.clientIPSources,
    enabled: tab === 'site',
    staleTime: 60_000,
    refetchOnWindowFocus: false,
    retry: false,
  });

  useEffect(() => {
    if (!serverData) return;
    setDraft(normalize(serverData));
    setSecretTouched({});
    setErrors({});
  }, [serverData]);

  const baseline = useMemo<Draft | null>(
    () => (serverData ? normalize(serverData) : null),
    [serverData],
  );

  const changedKeys = useMemo<SettingKey[]>(() => {
    if (!draft || !baseline) return [];
    return SETTING_KEYS.filter(
      (key) =>
        draft[key] !== baseline[key] || (SECRET_KEYS.includes(key) && secretTouched[key] === true),
    );
  }, [draft, baseline, secretTouched]);

  const saveMutation = useMutation({
    mutationFn: (patch: Record<string, string>) => adminSettingsApi.update(patch),
    onSuccess: async (_result, patch) => {
      toast.success(t('adminSystem.settings.saved'));
      // 站点名称属于公开信息: 保存后让侧边栏品牌区立即刷新
      void queryClient.invalidateQueries({ queryKey: SITE_QUERY_KEY });
      const refreshed = await settingsQuery.refetch();
      if (!refreshed.data) {
        // 重新拉取失败时以提交值更新本地基线, 避免"已保存"仍显示为未保存
        setDraft((prev) => (prev ? { ...prev, ...patch } : prev));
        setSecretTouched({});
      }
    },
  });

  const setField = (key: SettingKey, value: string) => {
    setDraft((prev) => (prev ? { ...prev, [key]: value } : prev));
    setErrors((prev) => {
      if (!prev[key]) return prev;
      const next = { ...prev };
      delete next[key];
      return next;
    });
  };

  const setCaptchaSwitch = (key: SettingKey, next: boolean) => {
    setField(key, next ? 'true' : 'false');
    if (next && draft?.captcha_provider !== 'cap' && draft?.captcha_provider !== 'turnstile') {
      setField('captcha_provider', 'cap');
    }
  };

  const setSecretField = (key: SettingKey, value: string) => {
    setField(key, value);
    setSecretTouched((prev) => (prev[key] ? prev : { ...prev, [key]: true }));
  };

  const secretIsSet = (key: SettingKey): boolean => {
    if (secretTouched[key] === true && draft) return draft[key].length > 0;
    return serverData?.[`${key}_set`] === true;
  };

  const handleReset = () => {
    if (!baseline) return;
    setDraft({ ...baseline });
    setSecretTouched({});
    setErrors({});
    toast.info(t('adminSystem.settings.resetDone'));
  };

  const handleSave = () => {
    if (!draft) return;
    const nextErrors = validateSettings(draft, t);
    setErrors(nextErrors);
    if (Object.keys(nextErrors).length > 0) return;
    if (changedKeys.length === 0) return;

    const patch: Record<string, string> = {};
    for (const key of changedKeys) patch[key] = draft[key];
    saveMutation.mutate(patch);
  };

  const dirty = changedKeys.length > 0;
  const saving = saveMutation.isPending;

  const saveActions = (
    <>
      {dirty && (
        <span className="text-muted-foreground text-sm" aria-live="polite">
          {t('adminSystem.settings.unsaved', { count: changedKeys.length })}
        </span>
      )}
      <Button variant="outline" onClick={handleReset} disabled={!dirty || saving}>
        {t('common.action.reset')}
      </Button>
      <Button variant="default" onClick={handleSave} disabled={!dirty || saving}>
        {saving && <LoaderCircle className="size-4 animate-spin" />}
        {saving ? t('common.action.saving') : t('common.action.save')}
      </Button>
    </>
  );

  const header = (
    <PageHeader
      title={t('adminSystem.settings.title')}
      actionsPlacement="bottom"
      actions={
        tab === 'oidc' ? undefined : draft ? (
          saveActions
        ) : settingsQuery.isPending ? (
          <>
            <Skeleton className="h-9 w-20 rounded-lg" />
            <Skeleton className="h-9 w-24 rounded-lg" />
          </>
        ) : undefined
      }
    />
  );

  if (settingsQuery.isError) {
    return (
      <>
        {header}
        <ErrorState
          message={settingsQuery.error instanceof Error ? settingsQuery.error.message : undefined}
          onRetry={() => {
            void settingsQuery.refetch();
          }}
        />
      </>
    );
  }

  if (!draft || !baseline) {
    return (
      <>
        {header}
        <SettingsSkeleton tab={tab} oidcEnabled={oidcEnabled} />
      </>
    );
  }

  const zones: string[] =
    draft.timezone.length > 0 && !TIMEZONES.includes(draft.timezone as (typeof TIMEZONES)[number])
      ? [draft.timezone, ...TIMEZONES]
      : [...TIMEZONES];
  const groups = groupsQuery.data ?? [];
  const formatTokens = splitTags(draft.default_allowed_formats);
  const maxFileSize = isInteger(draft.max_file_size_bytes)
    ? Number(draft.max_file_size_bytes)
    : null;
  const captchaEnabled =
    draft.captcha_register_enabled === 'true' ||
    draft.captcha_login_enabled === 'true' ||
    draft.captcha_password_reset_enabled === 'true';
  const defaultGroupUnknown =
    !groupsQuery.isPending &&
    draft.default_group_id.length > 0 &&
    !groups.some((group) => String(group.id) === draft.default_group_id);

  const currentClientIPSource = draft.client_ip_source || DEFAULT_CLIENT_IP_SOURCE;
  const detectedClientIPSources = clientIPSourcesQuery.data ?? [];
  const clientIPSourceOptions: ClientIPSource[] = detectedClientIPSources.some(
    (source) => source.source === currentClientIPSource,
  )
    ? detectedClientIPSources
    : [{ source: currentClientIPSource, ip: '' }, ...detectedClientIPSources];

  return (
    <>
      {header}

      {saveMutation.isError && (
        <Alert variant="destructive" className="mb-4">
          <AlertDescription>
            {saveMutation.error instanceof Error
              ? saveMutation.error.message
              : t('common.state.failed')}
          </AlertDescription>
        </Alert>
      )}
      {Object.keys(errors).length > 0 && (
        <Alert className="border-warning/30 bg-warning/10 mb-4">
          <AlertDescription className="text-warning">
            {t('adminSystem.settings.invalidForm')}
          </AlertDescription>
        </Alert>
      )}

      <Tabs value={tab} onValueChange={handleTabChange} className="flex-col gap-0">
        <TabsList>
          {availableTabs(oidcEnabled).map((item) => (
            <TabsTrigger key={item.id} value={item.id}>
              {item.icon}
              {t(`adminSystem.settings.group.${item.labelKey}`)}
            </TabsTrigger>
          ))}
        </TabsList>

        <TabsContent value="site" className={TAB_PANEL_CLASS}>
          <Field
            id="setting-site-name"
            label={t('adminSystem.settings.field.siteName')}
            className={SETTING_FIELD_WIDTH.short}
          >
            <Input
              id="setting-site-name"
              value={draft.site_name}
              onChange={(event) => setField('site_name', event.target.value)}
            />
          </Field>
          <Field
            id="setting-site-url"
            label={t('adminSystem.settings.field.siteUrl')}
            className={SETTING_FIELD_WIDTH.wide}
            hint={t('adminSystem.settings.field.siteUrlHint')}
            error={errors.site_url}
          >
            <Input
              id="setting-site-url"
              value={draft.site_url}
              placeholder="https://picsky.example.com"
              aria-invalid={Boolean(errors.site_url)}
              onChange={(event) => setField('site_url', event.target.value)}
            />
          </Field>
          <Field
            id="setting-client-ip-source"
            label={t('adminSystem.settings.field.clientIPSource')}
            className={SETTING_FIELD_WIDTH.wide}
            hint={t('adminSystem.settings.field.clientIPSourceHint')}
          >
            <Select
              value={currentClientIPSource}
              onValueChange={(value) => setField('client_ip_source', value)}
            >
              <SelectTrigger id="setting-client-ip-source" className="w-full">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {clientIPSourceOptions.map((source) => (
                  <SelectItem key={source.source} value={source.source}>
                    {source.ip
                      ? `${source.source} - ${source.ip}`
                      : `${source.source} - ${t('adminSystem.settings.field.clientIPSourceMissing')}`}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </Field>

          <Field
            id="setting-timezone"
            label={t('adminSystem.settings.field.timezone')}
            className={SETTING_FIELD_WIDTH.short}
            hint={t('adminSystem.settings.field.timezoneHint')}
          >
            <Select value={draft.timezone} onValueChange={(value) => setField('timezone', value)}>
              <SelectTrigger id="setting-timezone" className="w-full">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {zones.map((zone) => (
                  <SelectItem key={zone} value={zone}>
                    {zone}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </Field>
        </TabsContent>

        <TabsContent value="register" className={TAB_PANEL_CLASS}>
          <SwitchField
            id="setting-register-enabled"
            label={t('adminSystem.settings.field.registerEnabled')}
            hint={t('adminSystem.settings.field.registerEnabledHint')}
            checked={draft.register_enabled === 'true'}
            onChange={(next) => setField('register_enabled', next ? 'true' : 'false')}
          />
          <SwitchField
            id="setting-email-verification"
            label={t('adminSystem.settings.field.emailVerificationEnabled')}
            hint={t('adminSystem.settings.field.emailVerificationHint')}
            checked={draft.email_verification_enabled === 'true'}
            onChange={(next) => setField('email_verification_enabled', next ? 'true' : 'false')}
          />
          <Field
            id="setting-registration-email-allowlist"
            label={t('adminSystem.settings.field.emailAllowlist')}
            className={SETTING_FIELD_WIDTH.wide}
            hint={t('adminSystem.settings.field.emailAllowlistHint')}
            error={errors.registration_email_allowlist}
          >
            <TagsInput
              id="setting-registration-email-allowlist"
              value={splitTags(draft.registration_email_allowlist)}
              onChange={(domains) => setField('registration_email_allowlist', domains.join(','))}
              placeholder={t('adminSystem.settings.field.emailAllowlistPlaceholder')}
              invalid={Boolean(errors.registration_email_allowlist)}
            />
          </Field>
          {groupsQuery.isError ? (
            <Field
              id="setting-default-group"
              label={t('adminSystem.settings.field.defaultGroup')}
              className={SETTING_FIELD_WIDTH.medium}
              hint={
                groupsQuery.error instanceof Error
                  ? groupsQuery.error.message
                  : t('adminSystem.settings.groupsLoadFailed')
              }
              error={errors.default_group_id}
            >
              <Input
                id="setting-default-group"
                value={draft.default_group_id}
                aria-invalid={Boolean(errors.default_group_id)}
                onChange={(event) => setField('default_group_id', event.target.value)}
              />
            </Field>
          ) : (
            <Field
              id="setting-default-group"
              label={t('adminSystem.settings.field.defaultGroup')}
              className={SETTING_FIELD_WIDTH.medium}
              hint={t('adminSystem.settings.field.defaultGroupHint')}
              error={errors.default_group_id}
            >
              <Select
                value={draft.default_group_id.length > 0 ? draft.default_group_id : GROUP_UNSET}
                onValueChange={(value) =>
                  setField('default_group_id', value === GROUP_UNSET ? '' : value)
                }
              >
                <SelectTrigger
                  id="setting-default-group"
                  className="w-full"
                  aria-invalid={Boolean(errors.default_group_id)}
                >
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value={GROUP_UNSET}>{t('common.quota.unset')}</SelectItem>
                  {groups.map((group) => (
                    <SelectItem key={group.id} value={String(group.id)} disabled={group.is_system}>
                      {group.name}
                    </SelectItem>
                  ))}
                  {defaultGroupUnknown && (
                    <SelectItem value={draft.default_group_id}>
                      {`#${draft.default_group_id}`}
                    </SelectItem>
                  )}
                </SelectContent>
              </Select>
            </Field>
          )}
        </TabsContent>

        <TabsContent value="captcha" className={TAB_PANEL_CLASS}>
          <SwitchField
            id="setting-captcha-register-enabled"
            label={t('adminSystem.settings.field.captchaRegister')}
            checked={draft.captcha_register_enabled === 'true'}
            onChange={(next) => setCaptchaSwitch('captcha_register_enabled', next)}
          />
          <SwitchField
            id="setting-captcha-login-enabled"
            label={t('adminSystem.settings.field.captchaLogin')}
            checked={draft.captcha_login_enabled === 'true'}
            onChange={(next) => setCaptchaSwitch('captcha_login_enabled', next)}
          />
          <SwitchField
            id="setting-captcha-password-reset-enabled"
            label={t('adminSystem.settings.field.captchaPasswordReset')}
            checked={draft.captcha_password_reset_enabled === 'true'}
            onChange={(next) => setCaptchaSwitch('captcha_password_reset_enabled', next)}
          />
          {captchaEnabled && (
            <>
              <Field
                id="setting-captcha-provider"
                label={t('adminSystem.settings.field.captchaProvider')}
                className={SETTING_FIELD_WIDTH.short}
              >
                <Select
                  value={draft.captcha_provider === 'turnstile' ? 'turnstile' : 'cap'}
                  onValueChange={(value) => setField('captcha_provider', value)}
                >
                  <SelectTrigger id="setting-captcha-provider" className="w-full">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {CAPTCHA_PROVIDERS.map((provider) => (
                      <SelectItem key={provider} value={provider}>
                        {t(`adminSystem.options.captcha.${provider}`)}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </Field>
              <Field
                id="setting-captcha-site-key"
                label={t('adminSystem.settings.field.captchaSiteKey')}
                className={SETTING_FIELD_WIDTH.wide}
                hint={t('adminSystem.settings.field.captchaSiteKeyHint')}
              >
                <Input
                  id="setting-captcha-site-key"
                  value={draft.captcha_site_key}
                  onChange={(event) => setField('captcha_site_key', event.target.value)}
                />
              </Field>
              {draft.captcha_provider !== 'turnstile' && (
                <Field
                  id="setting-captcha-endpoint"
                  label={t('adminSystem.settings.field.captchaEndpoint')}
                  className={SETTING_FIELD_WIDTH.wide}
                  hint={t('adminSystem.settings.field.captchaEndpointHint')}
                >
                  <Input
                    id="setting-captcha-endpoint"
                    value={draft.captcha_endpoint}
                    onChange={(event) => setField('captcha_endpoint', event.target.value)}
                  />
                </Field>
              )}
              <SecretField
                id="setting-captcha-secret"
                label={t('adminSystem.settings.field.captchaSecret')}
                hint={t('adminSystem.settings.field.captchaSecretHint')}
                value={draft.captcha_secret}
                isSet={secretIsSet('captcha_secret')}
                onChange={(next) => setSecretField('captcha_secret', next)}
                onClear={() => setSecretField('captcha_secret', '')}
                className={SETTING_FIELD_WIDTH.medium}
              />
            </>
          )}
        </TabsContent>

        {oidcEnabled && (
          <TabsContent value="oidc" className={TAB_PANEL_CLASS}>
            <OidcProvidersPanel groups={groups} groupsError={groupsQuery.isError} />
          </TabsContent>
        )}

        <TabsContent value="email" className={TAB_PANEL_CLASS}>
          <Field
            id="setting-smtp-host"
            label={t('adminSystem.settings.field.smtpHost')}
            className={SETTING_FIELD_WIDTH.medium}
          >
            <Input
              id="setting-smtp-host"
              value={draft.smtp_host}
              onChange={(event) => setField('smtp_host', event.target.value)}
            />
          </Field>
          <Field
            id="setting-smtp-port"
            label={t('adminSystem.settings.field.smtpPort')}
            className={SETTING_FIELD_WIDTH.compact}
            error={errors.smtp_port}
          >
            <Input
              id="setting-smtp-port"
              value={draft.smtp_port}
              aria-invalid={Boolean(errors.smtp_port)}
              onChange={(event) => setField('smtp_port', event.target.value)}
            />
          </Field>
          <Field
            id="setting-smtp-username"
            label={t('adminSystem.settings.field.smtpUsername')}
            className={SETTING_FIELD_WIDTH.medium}
          >
            <Input
              id="setting-smtp-username"
              value={draft.smtp_username}
              onChange={(event) => setField('smtp_username', event.target.value)}
            />
          </Field>
          <SecretField
            id="setting-smtp-password"
            label={t('adminSystem.settings.field.smtpPassword')}
            className={SETTING_FIELD_WIDTH.medium}
            hint={t('adminSystem.settings.field.smtpPasswordHint')}
            value={draft.smtp_password}
            isSet={secretIsSet('smtp_password')}
            onChange={(next) => setSecretField('smtp_password', next)}
            onClear={() => setSecretField('smtp_password', '')}
          />
          <Field
            id="setting-smtp-from"
            label={t('adminSystem.settings.field.smtpFrom')}
            className={SETTING_FIELD_WIDTH.medium}
            hint={t('adminSystem.settings.field.smtpFromHint')}
          >
            <Input
              id="setting-smtp-from"
              value={draft.smtp_from}
              onChange={(event) => setField('smtp_from', event.target.value)}
            />
          </Field>
          <Field
            id="setting-smtp-encryption"
            label={t('adminSystem.settings.field.smtpEncryption')}
            className={SETTING_FIELD_WIDTH.short}
          >
            <Select
              value={draft.smtp_encryption}
              onValueChange={(value) => setField('smtp_encryption', value)}
            >
              <SelectTrigger id="setting-smtp-encryption" className="w-full">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {SMTP_ENCRYPTIONS.map((encryption) => (
                  <SelectItem key={encryption} value={encryption}>
                    {t(`adminSystem.options.encryption.${encryption}`)}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </Field>
        </TabsContent>

        <TabsContent value="privacy" className={TAB_PANEL_CLASS}>
          <Field
            id="setting-referrer-allowlist"
            label={t('adminSystem.settings.field.referrerAllowlist')}
            className={SETTING_FIELD_WIDTH.wide}
            hint={t('adminSystem.settings.field.referrerAllowlistHint')}
            error={errors.referrer_allowlist}
          >
            <Textarea
              id="setting-referrer-allowlist"
              rows={6}
              value={draft.referrer_allowlist}
              placeholder={'example.com\ncdn.example.com'}
              aria-invalid={Boolean(errors.referrer_allowlist)}
              onChange={(event) => setField('referrer_allowlist', event.target.value)}
            />
          </Field>
        </TabsContent>

        <TabsContent value="quota" className={TAB_PANEL_CLASS}>
          <Field
            id="setting-allowed-formats"
            label={t('adminSystem.settings.field.allowedFormats')}
            className={SETTING_FIELD_WIDTH.wide}
            hint={
              formatTokens.length > 0
                ? undefined
                : t('adminSystem.settings.field.allowedFormatsHint')
            }
            error={errors.default_allowed_formats}
          >
            <TagsInput
              id="setting-allowed-formats"
              value={formatTokens}
              onChange={(formats) => setField('default_allowed_formats', formats.join(','))}
              placeholder=""
              invalid={Boolean(errors.default_allowed_formats)}
            />
          </Field>
          <Field
            id="setting-max-file-size"
            label={t('adminSystem.settings.field.maxFileSize')}
            className={SETTING_FIELD_WIDTH.compact}
            error={errors.max_file_size_bytes}
          >
            <SizeInput
              id="setting-max-file-size"
              value={maxFileSize}
              units={FILE_SIZE_UNITS}
              defaultUnit="MB"
              invalid={Boolean(errors.max_file_size_bytes)}
              onChange={(bytes) =>
                setField('max_file_size_bytes', bytes === null ? '' : String(bytes))
              }
            />
          </Field>
        </TabsContent>

        <TabsContent value="other" className={TAB_PANEL_CLASS}>
          <Field
            id="setting-conflict-policy"
            label={t('adminSystem.settings.field.conflictPolicy')}
            className={SETTING_FIELD_WIDTH.short}
          >
            <Select
              value={draft.default_conflict_policy}
              onValueChange={(value) => setField('default_conflict_policy', value)}
            >
              <SelectTrigger id="setting-conflict-policy" className="w-full">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {CONFLICT_POLICIES.map((policy) => (
                  <SelectItem key={policy} value={policy}>
                    {t(`adminSystem.options.conflict.${policy}`)}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </Field>
          <Field
            id="setting-path-template"
            label={t('adminSystem.settings.field.pathTemplate')}
            className={SETTING_FIELD_WIDTH.wide}
            hint={t('adminSystem.settings.field.pathTemplateHint')}
            error={errors.default_path_template}
          >
            <Input
              id="setting-path-template"
              value={draft.default_path_template}
              aria-invalid={Boolean(errors.default_path_template)}
              onChange={(event) => setField('default_path_template', event.target.value)}
            />
          </Field>
          <SwitchField
            id="setting-delete-object"
            label={t('adminSystem.settings.field.deleteObject')}
            hint={t('adminSystem.settings.field.deleteObjectHint')}
            checked={draft.delete_object_on_last_reference === 'true'}
            onChange={(next) =>
              setField('delete_object_on_last_reference', next ? 'true' : 'false')
            }
          />
          <Field
            id="setting-gallery-page-size"
            label={t('adminSystem.settings.field.galleryPageSize')}
            className={SETTING_FIELD_WIDTH.compact}
            error={errors.gallery_page_size}
          >
            <Input
              id="setting-gallery-page-size"
              value={draft.gallery_page_size}
              aria-invalid={Boolean(errors.gallery_page_size)}
              onChange={(event) => setField('gallery_page_size', event.target.value)}
            />
          </Field>
          <Field
            id="setting-log-retention"
            label={t('adminSystem.settings.field.logRetention')}
            className={SETTING_FIELD_WIDTH.compact}
            error={errors.log_retention_days}
          >
            <Input
              id="setting-log-retention"
              value={draft.log_retention_days}
              aria-invalid={Boolean(errors.log_retention_days)}
              onChange={(event) => setField('log_retention_days', event.target.value)}
            />
          </Field>
        </TabsContent>

        <TabsContent value="experimental" className={TAB_PANEL_CLASS}>
          <SwitchField
            id="setting-experimental-oidc"
            label={t('adminSystem.settings.field.experimentalOIDC')}
            hint={t('adminSystem.settings.field.experimentalOIDCHint')}
            checked={draft.experimental_oidc_enabled === 'true'}
            onChange={(next) => setField('experimental_oidc_enabled', next ? 'true' : 'false')}
          />
          <SwitchField
            id="setting-experimental-api-keys"
            label={t('adminSystem.settings.field.experimentalAPIKeys')}
            hint={t('adminSystem.settings.field.experimentalAPIKeysHint')}
            checked={draft.experimental_api_keys_enabled === 'true'}
            onChange={(next) => setField('experimental_api_keys_enabled', next ? 'true' : 'false')}
          />
        </TabsContent>
      </Tabs>
    </>
  );
}
