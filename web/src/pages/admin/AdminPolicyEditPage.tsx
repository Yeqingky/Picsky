import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import type { FormEvent, ReactNode } from 'react';
import { useNavigate, useParams, useSearchParams } from 'react-router';
import {
  Check,
  Download,
  Eye,
  EyeOff,
  FolderTree,
  GripVertical,
  Globe,
  Info,
  Play,
  Plus,
  RotateCcw,
  Route,
  Save,
  ScanSearch,
  Server,
  Shuffle,
  Trash2,
  Upload,
} from 'lucide-react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { toast } from '../../lib/toast';
import { useTranslation } from 'react-i18next';
import { adminPoliciesApi, adminSettingsApi } from '../../api';
import type {
  AdminPolicy,
  AdminPolicyWriteRequest,
  AcgFakaLoginResult,
  CloudreveLoginResult,
  ConflictPolicy,
  DistributionMode,
  PolicyScanRequest,
  PolicyScanResult,
} from '../../api/types';
import { CopyButton } from '../../components/CopyButton';
import { SizeInput } from '../../components/SizeInput';
import type { SizeUnit } from '../../components/SizeInput';
import { ExternalLink } from '../../components/ExternalLink';
import { HintTooltip } from '../../components/HintTooltip';
import { PageHeader } from '../../components/PageHeader';
import { ErrorState } from '../../components/States';
import {
  PolicyEditorSkeleton,
  TextLineSkeleton,
  TextLinesSkeleton,
} from '../../components/skeletons';
import { Alert, AlertDescription } from '../../components/ui/alert';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '../../components/ui/dialog';
import { Input } from '../../components/ui/input';
import { Label } from '../../components/ui/label';
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '../../components/ui/select';
import { Separator } from '../../components/ui/separator';
import { Skeleton } from '../../components/ui/skeleton';
import { Switch } from '../../components/ui/switch';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '../../components/ui/tabs';
import { Textarea } from '../../components/ui/textarea';
import { Tooltip, TooltipContent, TooltipTrigger } from '../../components/ui/tooltip';
import { useDebouncedValue } from '../../hooks/useDebouncedValue';
import { useDelayedLoading } from '../../hooks/useDelayedLoading';
import { cn } from '../../lib/utils';
import {
  DISTRIBUTION_TEMPLATE_VARIABLE_RE,
  PATH_TEMPLATE_EXT_SUFFIX,
  PATH_TEMPLATE_VARIABLE_RE,
} from '../../lib/pathTemplate';
import { copyText } from '../../utils/clipboard';
import { formatDateTime, formatDuration } from '../../utils/format';
import {
  buildPolicyTransferPayload,
  parsePolicyTransfer,
  PolicyTransferError,
} from './policyTransfer';
import type { PolicyTransferResult } from './policyTransfer';

/**
 * 可选存储驱动: 只列出已注册且管理界面支持的驱动 (docs/storage-policy.md 第 3 节),
 * 未注册的类型提交会被后端以 400 拒绝.
 */
const TYPE_OPTIONS = [
  'webdav',
  's3',
  'ftp',
  'sobot',
  'celine',
  'metaso',
  'oneimg',
  'nodeimage',
  'cloudreve',
  'acgfaka',
  'colorful',
  'littlepan',
  'telegraph',
] as const;

const CONFLICT_OPTIONS: readonly ConflictPolicy[] = ['rename', 'skip'];

/** 策略单文件上限单位: 默认 MB, 驱动上限不能被 1024 整除时可切到 B */
const POLICY_FILE_SIZE_UNITS: readonly SizeUnit[] = ['B', 'KB', 'MB'];

/** 策略上限允许的最大值: 驱动声明与系统基线取较小者; 0 表示都不限 */
function driverLimitFor(driver: number, global: number | undefined): number {
  const systemLimit = global ?? 0;
  if (driver <= 0) return systemLimit;
  if (systemLimit <= 0 || driver < systemLimit) return driver;
  return systemLimit;
}

/** 字节数展示: 不能被 1024 整除时按字节显示, 与后端 FormatBytes 一致 */
function formatSize(bytes: number): string {
  if (bytes <= 0) return '';
  if (bytes % 1024 !== 0) return `${bytes} B`;
  const units = ['KiB', 'MiB', 'GiB', 'TiB'];
  let value = bytes / 1024;
  let index = 0;
  while (value >= 1024 && index < units.length - 1) {
    value /= 1024;
    index += 1;
  }
  return `${Number(value.toFixed(2))} ${units[index]}`;
}

/** 新建时的驱动特征: 编辑模式以服务端返回的 capabilities / url_from_backend 为准 */
const NEW_TYPE_TRAITS: Record<
  string,
  {
    capabilities: string[];
    distributionModes: DistributionMode[];
    urlFromBackend: boolean;
    urlPrefixOverride?: boolean;
  }
> = {
  webdav: {
    capabilities: ['upload', 'list', 'read', 'delete', 'overwrite', 'stat', 'mkdir'],
    distributionModes: ['local', 'remote'],
    urlFromBackend: false,
  },
  s3: {
    capabilities: ['upload', 'list', 'read', 'delete', 'overwrite', 'stat'],
    distributionModes: ['local', 'remote'],
    urlFromBackend: false,
  },
  ftp: {
    capabilities: ['upload', 'list', 'read', 'delete', 'overwrite', 'stat', 'mkdir'],
    distributionModes: ['local', 'remote'],
    urlFromBackend: false,
  },
  sobot: { capabilities: ['upload'], distributionModes: ['remote'], urlFromBackend: true },
  celine: { capabilities: ['upload'], distributionModes: ['remote'], urlFromBackend: true },
  metaso: { capabilities: ['upload'], distributionModes: ['remote'], urlFromBackend: true },
  oneimg: {
    capabilities: ['upload', 'thumbnail'],
    distributionModes: ['remote'],
    urlFromBackend: true,
    urlPrefixOverride: true,
  },
  nodeimage: {
    capabilities: ['upload', 'delete'],
    distributionModes: ['remote'],
    urlFromBackend: true,
  },
  cloudreve: {
    capabilities: ['upload', 'stat', 'delete'],
    distributionModes: ['remote'],
    urlFromBackend: true,
  },
  acgfaka: { capabilities: ['upload'], distributionModes: ['remote'], urlFromBackend: true },
  colorful: { capabilities: ['upload'], distributionModes: ['remote'], urlFromBackend: true },
  littlepan: { capabilities: ['upload'], distributionModes: ['remote'], urlFromBackend: true },
  telegraph: { capabilities: ['upload'], distributionModes: ['remote'], urlFromBackend: true },
};

/** 新建策略选择后端后自动填入的提示文字 (普通用户可见的简单限制) */
const DEFAULT_HINT_KEYS: Record<string, string> = {
  sobot: 'adminPolicies.edit.defaultHint.sobot',
  celine: 'adminPolicies.edit.defaultHint.celine',
  metaso: 'adminPolicies.edit.defaultHint.metaso',
  oneimg: 'adminPolicies.edit.defaultHint.oneimg',
  nodeimage: 'adminPolicies.edit.defaultHint.nodeimage',
  colorful: 'adminPolicies.edit.defaultHint.colorful',
  littlepan: 'adminPolicies.edit.defaultHint.littlepan',
  telegraph: 'adminPolicies.edit.defaultHint.telegraph',
  acgfaka: 'adminPolicies.edit.defaultHint.acgfaka',
};

/** 由后端分配直链的驱动不显示路径, 域名, 冲突与扫描标签 */
const URL_BACKEND_HIDDEN_TABS: readonly string[] = ['path', 'urls', 'conflict', 'scan'];

/** Cloudreve 需要连接配置与魔法路径, 但仍由后端分配直链 */
const TYPE_HIDDEN_TABS: Record<string, readonly string[]> = {
  sobot: ['connection', ...URL_BACKEND_HIDDEN_TABS],
  celine: ['connection', ...URL_BACKEND_HIDDEN_TABS],
  metaso: ['connection', ...URL_BACKEND_HIDDEN_TABS],
  oneimg: ['path', 'conflict', 'scan'],
  nodeimage: [...URL_BACKEND_HIDDEN_TABS],
  cloudreve: ['urls', 'conflict', 'scan'],
  acgfaka: [...URL_BACKEND_HIDDEN_TABS],
  colorful: [...URL_BACKEND_HIDDEN_TABS],
  littlepan: [...URL_BACKEND_HIDDEN_TABS],
  telegraph: [...URL_BACKEND_HIDDEN_TABS],
};

const TAB_ICON_CLASS = 'size-4 shrink-0';

/** 面板容器: 与系统设置页一致, 字段单列且整体限宽 */
const TAB_PANEL_CLASS = 'mt-6 flex max-w-3xl flex-col gap-5';

/**
 * 顶部标签页: 每个标签对应一组策略配置;
 * 对象键与域名 URL 对照表是保存结果, 不占标签, 固定在标签下方.
 */
const POLICY_TABS = [
  { id: 'basic', labelKey: 'basic', icon: <Info className={TAB_ICON_CLASS} /> },
  { id: 'connection', labelKey: 'connection', icon: <Server className={TAB_ICON_CLASS} /> },
  { id: 'path', labelKey: 'path', icon: <FolderTree className={TAB_ICON_CLASS} /> },
  { id: 'urls', labelKey: 'urls', icon: <Globe className={TAB_ICON_CLASS} /> },
  {
    id: 'distributionPath',
    labelKey: 'distributionPath',
    icon: <Route className={TAB_ICON_CLASS} />,
  },
  { id: 'conflict', labelKey: 'conflict', icon: <Shuffle className={TAB_ICON_CLASS} /> },
  {
    id: 'scan',
    labelKey: 'scan',
    icon: <ScanSearch className={TAB_ICON_CLASS} />,
    editOnly: true,
  },
] as const;

type PolicyTabId = (typeof POLICY_TABS)[number]['id'];

/** 对象键与域名 URL 对照表只在基本信息与分发域名标签下显示; 魔法路径已有实时预览 */
const REFERENCE_TABS: readonly PolicyTabId[] = ['basic', 'urls'];

/** 魔法路径变量快捷按钮: 哈希, 随机与语法说明/实例三组 */
const TEMPLATE_VARIABLE_GROUPS = [
  {
    id: 'hash',
    label: 'adminPolicies.edit.variable.group.hash',
    variables: ['{md5}', '{sha256}', '{sha512}'],
  },
  {
    id: 'random',
    label: 'adminPolicies.edit.variable.group.random',
    variables: ['{uuid}'],
  },
  {
    id: 'syntax',
    label: 'adminPolicies.edit.variable.group.syntax',
    variables: ['{ext}', '{seq}', '{md5:2}', '{sha256:16}'],
  },
] as const;

const DISTRIBUTION_VARIABLE_GROUPS = [
  {
    id: 'distribution',
    label: 'adminPolicies.edit.variable.group.distribution',
    variables: ['{policy_id}', '{storage_path}'],
  },
  ...TEMPLATE_VARIABLE_GROUPS,
] as const;

const SEQ_RE = /\{seq\}/;
const URL_RE = /^https?:\/\//i;

const DEFAULT_PATH_TEMPLATE = '{md5:2}/{md5}.{ext}';
const DEFAULT_DISTRIBUTION_TEMPLATE = '/{policy_id}/{storage_path}';
const CLOUDREVE_DEFAULT_PATH_TEMPLATE = '{md5:2}/{md5}.{ext}';
const CLOUDREVE_DEFAULT_DIRECTORY = '/picsky';
/** FTP 远程目录留空表示服务器根目录, 不套用 Cloudreve 的默认目录 */
const FTP_DEFAULT_DIRECTORY = '';

/** 各驱动新建策略时的默认远程目录 */
function defaultDirectoryFor(type: string): string {
  return type === 'ftp' ? FTP_DEFAULT_DIRECTORY : CLOUDREVE_DEFAULT_DIRECTORY;
}
const DEFAULT_CONFLICT_POLICY: ConflictPolicy = 'rename';

const PREVIEW_MD5 = '0f1e2d3c4b5a69788796a5b4c3d2e1f0';
const PREVIEW_SHA256 = `${PREVIEW_MD5}0f1e2d3c4b5a69788796a5b4c3d2e1f0`;
const PREVIEW_SHA512 = PREVIEW_MD5.repeat(4);

interface UrlRow {
  key: string;
  alias: string;
  url: string;
}

type S3AddressingStyle = 'path' | 'virtual';

interface FormState {
  name: string;
  hint: string;
  type: string;
  distribution: DistributionMode;
  enabled: boolean;
  endpoint: string;
  region: string;
  bucket: string;
  pathStyle: S3AddressingStyle;
  token: string;
  bucketId: string;
  directory: string;
  autoLogin: boolean;
  username: string;
  password: string;
  cloudreveLoggedIn: boolean;
  cloudreveRefreshToken: string;
  cloudreveRefreshExpires: string;
  cloudreveAccessExpires: string;
  acgfakaCookie: string;
  acgfakaCookieExpires: string;
  acgfakaLoggedIn: boolean;
  pathTemplate: string;
  distributionTemplate: string;
  conflictPolicy: ConflictPolicy;
  reuseReleasedSeq: boolean;
  /** 策略级单对象上限 (字节); '' 表示沿用驱动上限 */
  maxFileSize: string;
  /** 同一策略同时执行存储写入的最大上传数 */
  concurrencyLimit: string;
  urls: UrlRow[];
}

let urlKeySeed = 0;

function nextUrlKey(): string {
  urlKeySeed += 1;
  return `url-${urlKeySeed}`;
}
function moveUrlRow(urls: UrlRow[], sourceKey: string, targetKey: string): UrlRow[] {
  const sourceIndex = urls.findIndex((row) => row.key === sourceKey);
  const targetIndex = urls.findIndex((row) => row.key === targetKey);
  if (sourceIndex < 0 || targetIndex < 0 || sourceIndex === targetIndex) return urls;

  const next = [...urls];
  const [moved] = next.splice(sourceIndex, 1);
  if (moved === undefined) return urls;
  next.splice(targetIndex, 0, moved);
  return next;
}

function distributionModesFor(
  type: string,
  declared?: readonly DistributionMode[],
): DistributionMode[] {
  if (declared !== undefined && declared.length > 0) return [...declared];
  return [...(NEW_TYPE_TRAITS[type]?.distributionModes ?? ['remote'])];
}

function defaultLocalDistributionURL(siteURL: string): string {
  const site = siteURL.trim().replace(/\/+$/, '');
  if (site === '') return '';
  return `${site}/i`;
}

/** 分发模式变化时补齐或清理本地默认域名; 已填写的自定义域名保持不变. */
function reconcileDistributionURLs(
  urls: UrlRow[],
  distribution: DistributionMode,
  localDefaultURL: string,
  key: string,
  defaultAlias: string,
): UrlRow[] {
  const allEmpty =
    urls.length === 0 || urls.every((row) => row.alias.trim() === '' && row.url.trim() === '');
  const normalizedDefault = localDefaultURL.trim().replace(/\/+$/, '');
  if (distribution === 'local') {
    if (normalizedDefault === '') {
      return allEmpty ? [{ key, alias: defaultAlias, url: '' }] : urls;
    }
    const hasDefault = urls.some((row) => row.url.trim().replace(/\/+$/, '') === normalizedDefault);
    if (hasDefault) return urls;
    const defaultRow: UrlRow = { key, alias: defaultAlias, url: localDefaultURL };
    if (allEmpty) return [defaultRow];
    return [defaultRow, ...urls];
  }
  const remaining =
    normalizedDefault === ''
      ? urls
      : urls.filter((row) => row.url.trim().replace(/\/+$/, '') !== normalizedDefault);
  if (remaining.length === 0) {
    return [{ key, alias: '', url: '' }];
  }
  return remaining;
}

function formStateFromPolicy(policy: AdminPolicy): FormState {
  const urls = [...policy.urls]
    .sort((left, right) => Number(right.is_default) - Number(left.is_default))
    .map((item) => ({
      key: nextUrlKey(),
      alias: item.alias,
      url: item.url,
    }));

  return {
    name: policy.name,
    hint: policy.hint,
    type: policy.type,
    distribution: policy.distribution,
    enabled: policy.enabled,
    endpoint: typeof policy.config.endpoint === 'string' ? policy.config.endpoint : '',
    region: typeof policy.config.region === 'string' ? policy.config.region : '',
    bucket: typeof policy.config.bucket === 'string' ? policy.config.bucket : '',
    pathStyle: policy.config.path_style === 'false' ? 'virtual' : 'path',
    token: policy.secrets?.token ?? '',
    bucketId: typeof policy.config.bucket_id === 'string' ? policy.config.bucket_id : '',
    directory:
      typeof policy.config.directory === 'string' && policy.config.directory.trim() !== ''
        ? policy.config.directory
        : defaultDirectoryFor(policy.type),
    autoLogin: policy.config.auto_login === 'true',
    username:
      policy.type === 's3' ? (policy.secrets?.access_key ?? '') : (policy.secrets?.username ?? ''),
    password:
      policy.type === 's3' ? (policy.secrets?.secret_key ?? '') : (policy.secrets?.password ?? ''),
    cloudreveLoggedIn: policy.login_ready === true,
    cloudreveRefreshToken: policy.secrets?.refresh_token ?? '',
    cloudreveRefreshExpires: policy.secrets?.refresh_expires ?? '',
    cloudreveAccessExpires: policy.secrets?.access_expires ?? '',
    acgfakaCookie: policy.secrets?.cookie ?? '',
    acgfakaCookieExpires: policy.secrets?.cookie_expires ?? '',
    acgfakaLoggedIn: (policy.secrets?.cookie ?? '') !== '',
    pathTemplate: policy.path_template,
    distributionTemplate: policy.distribution_template,
    conflictPolicy: policy.conflict_policy,
    reuseReleasedSeq: policy.reuse_released_seq,
    maxFileSize: policy.max_file_size_bytes > 0 ? String(policy.max_file_size_bytes) : '',
    concurrencyLimit: String(policy.concurrency_limit > 0 ? policy.concurrency_limit : 5),
    urls,
  };
}

/** 后端错误 -> 可展示文本 (ApiError 由 axios 拦截器转换) */
function errorText(error: unknown, fallback: string): string {
  if (error instanceof Error && error.message !== '') return error.message;
  return fallback;
}

function scanResultFromTask(raw: string | undefined): PolicyScanResult | null {
  if (!raw) return null;
  try {
    const parsed: unknown = JSON.parse(raw);
    if (typeof parsed !== 'object' || parsed === null) return null;
    const result = parsed as Partial<PolicyScanResult>;
    if (
      typeof result.images !== 'number' ||
      typeof result.files !== 'number' ||
      typeof result.skipped !== 'number' ||
      !Array.isArray(result.failed)
    ) {
      return null;
    }
    return result as PolicyScanResult;
  } catch {
    return null;
  }
}

/** 面板内分组: 标题与右侧操作 + 表单内容 (无卡片边框, 与设置页的标签面板一致) */
function PolicySection({
  title,
  hint,
  actions,
  className,
  children,
}: {
  title?: string;
  hint?: string;
  actions?: ReactNode;
  className?: string;
  children: ReactNode;
}) {
  const hasHeader = title !== undefined || hint !== undefined || actions !== undefined;
  return (
    <section className={cn('flex flex-col gap-5', className)}>
      {hasHeader && (
        <div
          className={cn(
            'flex flex-wrap items-start justify-between gap-3',
            title === undefined && hint === undefined && 'justify-end',
          )}
        >
          {title !== undefined ? (
            <div className="flex min-w-0 items-center gap-1.5">
              <h2 className="font-heading text-base font-semibold">{title}</h2>
              {hint !== undefined && <HintTooltip hint={hint} />}
            </div>
          ) : (
            hint !== undefined && <p className="text-muted-foreground text-sm">{hint}</p>
          )}
          {actions !== undefined && (
            <div className="flex shrink-0 flex-wrap items-center gap-2">{actions}</div>
          )}
        </div>
      )}
      {children}
    </section>
  );
}

/** 带标签的表单字段: 提示位于标签右侧, 错误展示在字段下方 */
function FormField({
  id,
  label,
  labelAction,
  error,
  hint,
  className,
  children,
}: {
  id: string;
  label: string;
  labelAction?: ReactNode;
  error?: string;
  hint?: ReactNode;
  className?: string;
  children: ReactNode;
}) {
  return (
    <div className={cn('flex min-w-0 flex-col gap-2', className)}>
      <div className="flex items-center justify-between gap-2">
        <div className="flex min-w-0 items-center gap-1.5">
          <Label htmlFor={id}>{label}</Label>
          {hint !== undefined && <HintTooltip hint={hint} />}
        </div>
        {labelAction}
      </div>
      {children}
      {error !== undefined && <p className="text-destructive text-sm">{error}</p>}
    </div>
  );
}

/** 开关字段: 标签与提示在左, 开关固定右侧 */
function SwitchRow({
  id,
  label,
  hint,
  checked,
  onCheckedChange,
}: {
  id: string;
  label: string;
  hint: string;
  checked: boolean;
  onCheckedChange: (checked: boolean) => void;
}) {
  return (
    <div className="flex items-start justify-between gap-4">
      <div className="flex min-w-0 items-center gap-1.5">
        <Label htmlFor={id} className="font-normal">
          {label}
        </Label>
        <HintTooltip hint={hint} />
      </div>
      <Switch id={id} checked={checked} onCheckedChange={onCheckedChange} className="shrink-0" />
    </div>
  );
}

interface UrlReferenceItem {
  key: string;
  alias: string;
  url: string;
  is_default: boolean;
}

/** 相对路径与对象键 (预览区与对照表共用) */
function PathReferenceRows({ relPath, objectKey }: { relPath: string; objectKey: string }) {
  const { t } = useTranslation();
  const rows = [
    { label: t('adminPolicies.edit.reference.relPath'), value: relPath },
    { label: t('adminPolicies.edit.reference.objectKey'), value: objectKey },
  ];
  return (
    <div className="flex flex-col gap-2">
      {rows.map((row) => (
        <div key={row.label} className="flex items-center gap-2">
          <p className="text-muted-foreground w-[150px] shrink-0 text-sm">{row.label}</p>
          <p className="font-mono text-sm break-all">{row.value}</p>
          <CopyButton value={row.value} />
        </div>
      ))}
    </div>
  );
}

/** 各别名域名与 rel_path 拼接出的完整直链 */
function UrlReferenceList({
  title,
  items,
  emptyText,
}: {
  title: string;
  items: readonly UrlReferenceItem[];
  emptyText: string;
}) {
  return (
    <div className="flex flex-col gap-2">
      <p className="text-muted-foreground text-sm">{title}</p>
      {items.length === 0 ? (
        <p className="text-muted-foreground text-sm">{emptyText}</p>
      ) : (
        <div className="flex flex-col gap-3">
          {items.map((item) => (
            <div key={item.key} className="flex items-center gap-2">
              <Badge variant={item.is_default ? 'default' : 'outline'} className="shrink-0">
                {item.alias}
              </Badge>
              <p className="min-w-0 flex-1 truncate font-mono text-xs">{item.url}</p>
              <CopyButton value={item.url} />
            </div>
          ))}
        </div>
      )}
    </div>
  );
}

export default function AdminPolicyEditPage() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { id } = useParams<{ id: string }>();

  const rawId = id ?? '';
  const isNew = rawId === 'new' || rawId === '';
  const numericId = Number(rawId);
  const isEdit = !isNew && Number.isInteger(numericId) && numericId > 0;
  const invalidId = !isNew && !isEdit;

  const [form, setForm] = useState<FormState | null>(null);
  const [submitted, setSubmitted] = useState(false);
  const [bucketMenuOpened, setBucketMenuOpened] = useState(false);
  const [urlTouched, setUrlTouched] = useState(false);
  const [draggedUrlKey, setDraggedUrlKey] = useState<string | null>(null);
  const [savedOnce, setSavedOnce] = useState(false);
  const [scanPath, setScanPath] = useState('');
  const [dryRun, setDryRun] = useState(false);
  const [showPassword, setShowPassword] = useState(false);
  const [showRefreshToken, setShowRefreshToken] = useState(false);
  const [showCookie, setShowCookie] = useState(false);
  const [acgfakaTwoFactorOpen, setAcgfakaTwoFactorOpen] = useState(false);
  const [acgfakaSessionCookie, setAcgfakaSessionCookie] = useState('');
  const [acgfakaTwoFactorCode, setAcgfakaTwoFactorCode] = useState('');
  const [acgfakaTwoFactorError, setAcgfakaTwoFactorError] = useState<string | null>(null);
  const [exportOpen, setExportOpen] = useState(false);
  const [importOpen, setImportOpen] = useState(false);
  const [twoFactorOpen, setTwoFactorOpen] = useState(false);
  const [twoFactorSessionID, setTwoFactorSessionID] = useState('');
  const [twoFactorCode, setTwoFactorCode] = useState('');
  const [twoFactorError, setTwoFactorError] = useState<string | null>(null);

  // 标签写入 ?tab=: 刷新与深链保持当前分组; 默认标签不落 URL, 扫描补录仅编辑模式可见
  const [searchParams, setSearchParams] = useSearchParams();
  const formURLFromBackend = NEW_TYPE_TRAITS[form?.type ?? '']?.urlFromBackend ?? false;
  const formURLPrefixOverride = NEW_TYPE_TRAITS[form?.type ?? '']?.urlPrefixOverride ?? false;
  const urlBackendHint = formURLFromBackend
    ? t(`adminPolicies.edit.field.urlBackendHint.${form?.type ?? ''}`, { defaultValue: '' })
    : '';
  const localDistribution = form?.distribution === 'local';
  const availableTabs = (
    isEdit ? POLICY_TABS : POLICY_TABS.filter((item) => item.id !== 'scan')
  ).filter(
    (item) =>
      !(localDistribution && item.id === 'scan') &&
      !(!localDistribution && item.id === 'distributionPath'),
  );
  const hiddenTabs = formURLFromBackend
    ? (TYPE_HIDDEN_TABS[form?.type ?? ''] ?? URL_BACKEND_HIDDEN_TABS)
    : [];
  const visibleTabs = availableTabs.filter((item) => !hiddenTabs.includes(item.id));
  const requestedTab = searchParams.get('tab');
  const tab: PolicyTabId = visibleTabs.find((item) => item.id === requestedTab)?.id ?? 'basic';

  const handleTabChange = (value: string) => {
    const next = new URLSearchParams(searchParams);
    if (value === 'basic') next.delete('tab');
    else next.set('tab', value);
    setSearchParams(next, { replace: true });
  };

  const pathInputRef = useRef<HTMLInputElement | null>(null);
  const distributionInputRef = useRef<HTMLInputElement | null>(null);
  const syncedPolicyRef = useRef<number | null>(null);
  const presetAppliedRef = useRef(false);

  const policyQuery = useQuery({
    queryKey: ['admin', 'policy', numericId],
    queryFn: () => adminPoliciesApi.get(numericId),
    enabled: isEdit,
  });

  const settingsQuery = useQuery({
    queryKey: ['admin', 'settings', 'policy-presets'],
    queryFn: () => adminSettingsApi.get(),
    enabled: isNew,
    retry: false,
  });

  // 驱动上限清单: 新建策略时用于限制单文件上限输入, 编辑时以策略响应为准
  const driversQuery = useQuery({
    queryKey: ['admin', 'policy-drivers'],
    queryFn: () => adminPoliciesApi.drivers(),
    enabled: isNew,
    retry: false,
    staleTime: 5 * 60_000,
  });

  const distributionModesForType = useCallback(
    (type: string): DistributionMode[] => {
      const declared =
        isEdit && policyQuery.data?.type === type
          ? policyQuery.data.distribution_modes
          : driversQuery.data?.drivers.find((driver) => driver.type === type)?.distribution_modes;
      return distributionModesFor(type, declared);
    },
    [isEdit, policyQuery.data, driversQuery.data],
  );

  const localDefaultURLValue = useCallback(
    () => defaultLocalDistributionURL(String(settingsQuery.data?.site_url ?? '')),
    [settingsQuery.data],
  );

  const bucketCredentialsReady =
    form?.type === 'oneimg' && form.endpoint.trim() !== '' && form.token.trim() !== '';
  const bucketsQuery = useQuery({
    queryKey: ['admin', 'policy-buckets', form?.endpoint ?? '', form?.token ?? ''],
    queryFn: () =>
      adminPoliciesApi.buckets({
        type: 'oneimg',
        config: { endpoint: form?.endpoint.trim() ?? '' },
        secrets: { token: form?.token.trim() ?? '' },
      }),
    enabled: bucketCredentialsReady && (isEdit || bucketMenuOpened),
    retry: false,
    staleTime: 5 * 60_000,
  });

  /* ---------------------------------------------------------------- 初始化 */

  useEffect(() => {
    const policy = policyQuery.data;
    if (!policy || syncedPolicyRef.current === policy.id) return;
    syncedPolicyRef.current = policy.id;
    setForm(formStateFromPolicy(policy));
    setSavedOnce(true);
  }, [policyQuery.data]);

  useEffect(() => {
    if (!isNew || presetAppliedRef.current || settingsQuery.isPending) return;
    presetAppliedRef.current = true;
    const payload = settingsQuery.data;
    const rawTemplate = payload?.default_path_template;
    const rawConflict = payload?.default_conflict_policy;
    setForm({
      name: '',
      hint: '',
      type: TYPE_OPTIONS[0],
      distribution: 'remote',
      enabled: true,
      endpoint: '',
      region: '',
      bucket: '',
      pathStyle: 'path',
      token: '',
      bucketId: '',
      directory: CLOUDREVE_DEFAULT_DIRECTORY,
      autoLogin: false,
      username: '',
      password: '',
      cloudreveLoggedIn: false,
      cloudreveRefreshToken: '',
      cloudreveRefreshExpires: '',
      cloudreveAccessExpires: '',
      acgfakaCookie: '',
      acgfakaCookieExpires: '',
      acgfakaLoggedIn: false,
      pathTemplate:
        typeof rawTemplate === 'string' && rawTemplate.trim() !== ''
          ? rawTemplate
          : DEFAULT_PATH_TEMPLATE,
      distributionTemplate: DEFAULT_DISTRIBUTION_TEMPLATE,
      conflictPolicy:
        CONFLICT_OPTIONS.find((option) => option === rawConflict) ?? DEFAULT_CONFLICT_POLICY,
      reuseReleasedSeq: false,
      maxFileSize: '',
      concurrencyLimit: '5',
      urls: [{ key: nextUrlKey(), alias: '', url: '' }],
    });
  }, [isNew, settingsQuery.data, settingsQuery.isPending]);

  /* ------------------------------------------------------------ 实时预览 */

  const {
    mutate: runPreview,
    data: preview,
    error: previewError,
    isPending: previewPending,
    reset: resetPreview,
  } = useMutation({ mutationFn: adminPoliciesApi.preview });

  const debouncedTemplate = useDebouncedValue(form?.pathTemplate ?? '', 400);
  const debouncedDistributionTemplate = useDebouncedValue(form?.distributionTemplate ?? '', 400);
  const previewSkeleton = useDelayedLoading(previewPending);
  const usesPathTemplate = !formURLFromBackend || form?.type === 'cloudreve';

  useEffect(() => {
    const template = debouncedTemplate.trim();
    if (!usesPathTemplate || template === '' || !PATH_TEMPLATE_VARIABLE_RE.test(template)) {
      // 模板非法时清空上一次结果, 避免对照表展示过期路径
      resetPreview();
      return;
    }
    runPreview({
      path_template: template,
      distribution_template:
        form?.distribution === 'local' ? debouncedDistributionTemplate.trim() : undefined,
      policy_id: isEdit ? numericId : undefined,
      md5: PREVIEW_MD5,
      sha256: PREVIEW_SHA256,
      sha512: PREVIEW_SHA512,
      ext: 'png',
    });
  }, [
    debouncedTemplate,
    debouncedDistributionTemplate,
    form?.distribution,
    isEdit,
    numericId,
    usesPathTemplate,
    runPreview,
    resetPreview,
  ]);

  /* ---------------------------------------------------------------- 校验 */

  const errors = useMemo(() => {
    const next: Record<string, string> = {};
    if (form === null) return next;

    if (!formURLFromBackend || form.type === 'cloudreve') {
      const template = form.pathTemplate.trim();
      if (template === '') next.pathTemplate = t('adminPolicies.edit.error.templateRequired');
      else if (!PATH_TEMPLATE_VARIABLE_RE.test(template))
        next.pathTemplate = t('adminPolicies.edit.error.templateVariable');
      else if (template.startsWith('/') || template.includes('//') || template.includes('..')) {
        next.pathTemplate = t('adminPolicies.edit.error.templateInvalid');
      } else if (!template.endsWith(PATH_TEMPLATE_EXT_SUFFIX)) {
        next.pathTemplate = t('adminPolicies.edit.error.templateExtSuffix');
      }

      if (SEQ_RE.test(template) && form.conflictPolicy !== 'rename') {
        next.conflictPolicy = t('adminPolicies.edit.error.seqRequiresRename');
      }
    }

    if (form.distribution === 'local') {
      const template = form.distributionTemplate.trim().replace(/^\//, '');
      if (template === '') {
        next.distributionTemplate = t('adminPolicies.edit.error.distributionTemplateRequired');
      } else if (!DISTRIBUTION_TEMPLATE_VARIABLE_RE.test(template)) {
        next.distributionTemplate = t('adminPolicies.edit.error.distributionTemplateVariable');
      } else if (
        template.startsWith('/') ||
        template.includes('//') ||
        template.includes('..') ||
        template.endsWith('/')
      ) {
        next.distributionTemplate = t('adminPolicies.edit.error.distributionTemplateInvalid');
      } else if (SEQ_RE.test(template) && !SEQ_RE.test(form.pathTemplate)) {
        next.distributionTemplate = t('adminPolicies.edit.error.distributionTemplateSeq');
      }
    }

    if (
      form.type !== 's3' &&
      (!formURLFromBackend ||
        form.type === 'cloudreve' ||
        form.type === 'oneimg' ||
        form.type === 'acgfaka' ||
        form.type === 'telegraph') &&
      form.endpoint.trim() === ''
    ) {
      next.endpoint = t('adminPolicies.edit.error.endpointRequired');
    }

    if (form.type === 's3') {
      if (form.bucket.trim() === '') {
        next.bucket = t('adminPolicies.edit.error.s3BucketRequired');
      }
    }

    if ((form.type === 'oneimg' || form.type === 'nodeimage') && form.token.trim() === '') {
      next.token = t('adminPolicies.edit.error.tokenRequired');
    }

    if (form.type === 'acgfaka') {
      if (form.autoLogin) {
        if (!form.acgfakaLoggedIn) {
          next.acgfakaCookie = t('adminPolicies.edit.error.acgfakaCookieRequired');
        }
        if (form.username.trim() === '') {
          next.username = t('adminPolicies.edit.error.acgfakaUsernameRequired');
        }
        if (form.password === '') {
          next.password = t('adminPolicies.edit.error.acgfakaPasswordRequired');
        }
      } else if (form.acgfakaCookie.trim() === '') {
        next.acgfakaCookie = t('adminPolicies.edit.error.acgfakaCookieRequired');
      }
    }

    if (form.type === 'cloudreve' && form.autoLogin && !form.cloudreveLoggedIn) {
      if (form.username.trim() === '') {
        next.username = t('adminPolicies.edit.error.cloudreveEmailRequired');
      }
      if (form.password === '') {
        next.password = t('adminPolicies.edit.error.cloudrevePasswordRequired');
      }
    }

    if (form.name.trim() === '') next.name = t('adminPolicies.edit.error.nameRequired');
    if ([...form.hint.trim()].length > 500) {
      next.hint = t('adminPolicies.edit.error.hintTooLong');
    }

    // 策略级上限不能超过驱动声明与系统基线, 与后端校验保持一致
    if (form.maxFileSize.trim() !== '') {
      const bytes = Number(form.maxFileSize.trim());
      const limit = isEdit
        ? (policyQuery.data?.max_file_size_limit ?? 0)
        : driverLimitFor(
            driversQuery.data?.drivers.find((item) => item.type === form.type)
              ?.max_file_size_bytes ?? 0,
            driversQuery.data?.global_max_file_size,
          );
      if (!Number.isFinite(bytes) || bytes <= 0) {
        next.maxFileSize = t('adminPolicies.edit.error.maxFileSizeInvalid');
      } else if (limit > 0 && bytes > limit) {
        next.maxFileSize = t('adminPolicies.edit.error.maxFileSizeExceeds', {
          limit: formatSize(limit),
        });
      }
    }

    if (form.concurrencyLimit.trim() === '') {
      next.concurrencyLimit = t('adminPolicies.edit.error.concurrencyLimitInvalid');
    } else {
      const limit = Number(form.concurrencyLimit.trim());
      if (!Number.isInteger(limit) || limit < 1 || limit > 64) {
        next.concurrencyLimit = t('adminPolicies.edit.error.concurrencyLimitInvalid');
      }
    }

    if (!formURLFromBackend || formURLPrefixOverride) {
      form.urls.forEach((row, index) => {
        if (formURLPrefixOverride && row.alias.trim() === '' && row.url.trim() === '') return;
        if (row.alias.trim() === '')
          next[`urls.${index}.alias`] = t('adminPolicies.edit.error.urlAliasRequired');
        if (row.url.trim() === '')
          next[`urls.${index}.url`] = t('adminPolicies.edit.error.urlRequired');
        else if (!URL_RE.test(row.url.trim()))
          next[`urls.${index}.url`] = t('adminPolicies.edit.error.urlInvalid');
      });
    }

    if (!formURLFromBackend && form.urls.length === 0) {
      next.urls = t('adminPolicies.edit.error.urlsRequired');
    }

    return next;
  }, [
    form,
    formURLFromBackend,
    formURLPrefixOverride,
    isEdit,
    policyQuery.data,
    driversQuery.data,
    t,
  ]);

  const sequenceTemplate = form !== null && SEQ_RE.test(form.pathTemplate.trim());

  const errorFor = (key: string) => {
    const message = errors[key];
    if (message === undefined) return undefined;
    if (key === 'pathTemplate' || key === 'conflictPolicy') return message;
    if (key.startsWith('urls.') && urlTouched) return message;
    return submitted ? message : undefined;
  };

  /* ---------------------------------------------------------------- 保存 */

  const saveMutation = useMutation({
    mutationFn: (body: AdminPolicyWriteRequest) =>
      isEdit ? adminPoliciesApi.update(numericId, body) : adminPoliciesApi.create(body),
    onSuccess: async (saved) => {
      syncedPolicyRef.current = saved.id;
      setSavedOnce(true);
      setSubmitted(false);
      setForm(formStateFromPolicy(saved));
      await queryClient.invalidateQueries({ queryKey: ['admin', 'policies'] });
      await queryClient.invalidateQueries({ queryKey: ['admin', 'policy', saved.id] });
      toast.success(
        isNew
          ? t('adminPolicies.edit.created', { name: saved.name })
          : t('adminPolicies.edit.updated', { name: saved.name }),
      );
      if (isNew) navigate(`/admin/policies/${saved.id}`, { replace: true });
    },
  });

  const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (form === null) return;
    setSubmitted(true);
    if (Object.keys(errors).length > 0) return;

    const isCloudreve = form.type === 'cloudreve';
    const isS3 = form.type === 's3';
    const isOneImg = form.type === 'oneimg';
    const isAcgFaka = form.type === 'acgfaka';
    const isFtp = form.type === 'ftp';
    const isNodeimage = form.type === 'nodeimage';

    const secrets: {
      username?: string;
      password?: string;
      access_key?: string;
      secret_key?: string;
      token?: string;
      cookie?: string;
      cookie_expires?: string;
      refresh_token?: string;
      refresh_expires?: string;
      access_expires?: string;
    } = {};
    if (isS3) {
      if (form.username.trim() !== '') secrets.access_key = form.username.trim();
      if (form.password !== '') secrets.secret_key = form.password;
    } else if (isOneImg || isNodeimage) {
      if (form.token.trim() !== '') secrets.token = form.token.trim();
    } else if (isAcgFaka) {
      secrets.cookie = form.acgfakaCookie.trim();
      secrets.cookie_expires = form.acgfakaCookieExpires;
      if (form.autoLogin) {
        secrets.username = form.username.trim();
        secrets.password = form.password;
      } else {
        // 手动 Cookie 模式不保存账号密码.
        secrets.username = '';
        secrets.password = '';
      }
    } else if (!isCloudreve && form.type !== 'colorful' && !isLittlePan) {
      if (form.username.trim() !== '') secrets.username = form.username.trim();
      if (form.password !== '') secrets.password = form.password;
    } else if (form.autoLogin) {
      if (form.username.trim() !== '') secrets.username = form.username.trim();
      if (form.password !== '') secrets.password = form.password;
    } else if (isEdit) {
      // 手动令牌模式不保存账号凭据; 空串通知后端删除旧凭据.
      secrets.username = '';
      secrets.password = '';
    }
    if (isCloudreve) {
      // 空串表示清除旧令牌: 修改地址或凭据后必须让后端删除已失效的 RefreshToken.
      secrets.refresh_token = form.cloudreveRefreshToken;
      secrets.refresh_expires = form.cloudreveRefreshExpires;
      secrets.access_expires = form.cloudreveAccessExpires;
    }

    const urlRows = form.urls
      .filter((row) => row.alias.trim() !== '' || row.url.trim() !== '')
      .map((row, index) => ({
        alias: row.alias.trim(),
        url: row.url.trim(),
        is_default: index === 0,
        sort: index + 1,
      }));

    const maxFileSizeBytes = form.maxFileSize.trim() === '' ? 0 : Number(form.maxFileSize.trim());
    const concurrencyLimit = Number(form.concurrencyLimit.trim());
    const body: AdminPolicyWriteRequest = formURLFromBackend
      ? {
          name: form.name.trim(),
          hint: form.hint.trim(),
          type: form.type,
          distribution: form.distribution,
          enabled: isCloudreve ? form.cloudreveLoggedIn : form.enabled,
          max_file_size_bytes: maxFileSizeBytes,
          concurrency_limit: concurrencyLimit,
          path_template: isCloudreve ? form.pathTemplate.trim() : DEFAULT_PATH_TEMPLATE,
          distribution_template: '',
          conflict_policy: DEFAULT_CONFLICT_POLICY,
          reuse_released_seq: isCloudreve ? form.reuseReleasedSeq : false,
          config: isCloudreve
            ? {
                endpoint: form.endpoint.trim(),
                directory: form.directory.trim() || CLOUDREVE_DEFAULT_DIRECTORY,
                auto_login: form.autoLogin ? 'true' : 'false',
              }
            : isOneImg
              ? {
                  endpoint: form.endpoint.trim(),
                  ...(form.bucketId !== '' ? { bucket_id: form.bucketId } : {}),
                }
              : isAcgFaka
                ? {
                    endpoint: form.endpoint.trim(),
                    auto_login: form.autoLogin ? 'true' : 'false',
                  }
                : form.type === 'colorful' || form.type === 'littlepan' || form.type === 'telegraph'
                  ? { endpoint: form.endpoint.trim() }
                  : {},
          urls: formURLPrefixOverride ? urlRows : [],
        }
      : {
          name: form.name.trim(),
          hint: form.hint.trim(),
          type: form.type,
          distribution: form.distribution,
          enabled: form.enabled,
          max_file_size_bytes: maxFileSizeBytes,
          concurrency_limit: concurrencyLimit,
          path_template: form.pathTemplate.trim(),
          distribution_template:
            form.distribution === 'local' ? form.distributionTemplate.trim() : '',
          conflict_policy: form.conflictPolicy,
          reuse_released_seq: form.reuseReleasedSeq,
          config: isFtp
            ? { endpoint: form.endpoint.trim(), directory: form.directory.trim() }
            : isS3
              ? {
                  endpoint: form.endpoint.trim(),
                  region: form.region.trim(),
                  bucket: form.bucket.trim(),
                  path_style: form.pathStyle === 'path' ? 'true' : 'false',
                }
              : { endpoint: form.endpoint.trim() },
          urls: urlRows,
        };
    if (
      (!formURLFromBackend || isCloudreve || isOneImg || isAcgFaka || isNodeimage) &&
      Object.keys(secrets).length > 0
    ) {
      body.secrets = secrets;
    }
    saveMutation.mutate(body);
  };

  /* -------------------------------------------------- 连接测试 / 扫描补录 */

  const testMutation = useMutation({
    mutationFn: (targetId: number) => adminPoliciesApi.test(targetId),
    onSuccess: (result) => {
      // 连接测试结果走顶部通知, 不在表单里留常驻提示
      if (result.ok) {
        toast.success(
          t('adminPolicies.edit.test.ok', { duration: formatDuration(result.elapsed_ms) }),
        );
        return;
      }
      toast.error(result.error ?? t('adminPolicies.edit.test.failed'));
    },
    onError: (error) => {
      toast.error(errorText(error, t('adminPolicies.edit.test.failed')));
    },
  });

  const applyCloudreveLogin = (result: CloudreveLoginResult): boolean => {
    if (
      result.status !== 'ok' ||
      result.refresh_token === undefined ||
      result.refresh_token === ''
    ) {
      toast.error(t('adminPolicies.edit.login.failed'));
      return false;
    }
    setForm((current) =>
      current === null
        ? current
        : {
            ...current,
            cloudreveLoggedIn: true,
            cloudreveRefreshToken: result.refresh_token ?? '',
            cloudreveRefreshExpires: result.refresh_expires ?? '',
            cloudreveAccessExpires: result.access_expires ?? '',
          },
    );
    return true;
  };

  const loginMutation = useMutation({
    mutationFn: () => {
      if (form === null) throw new Error(t('adminPolicies.edit.login.formNotReady'));
      return adminPoliciesApi.cloudreveLogin({
        endpoint: form.endpoint.trim(),
        email: form.username.trim(),
        password: form.password,
      });
    },
    onSuccess: (result) => {
      if (result.status === '2fa') {
        if (result.session_id === undefined || result.session_id === '') {
          toast.error(t('adminPolicies.edit.login.failed'));
          return;
        }
        setTwoFactorSessionID(result.session_id);
        setTwoFactorCode('');
        setTwoFactorError(null);
        setTwoFactorOpen(true);
        return;
      }
      if (applyCloudreveLogin(result)) {
        toast.success(t('adminPolicies.edit.login.success'));
      }
    },
  });

  const twoFactorMutation = useMutation({
    mutationFn: (vars: { sessionID: string; otp: string }) =>
      adminPoliciesApi.cloudreveTwoFactor({
        endpoint: form?.endpoint.trim() ?? '',
        session_id: vars.sessionID,
        otp: vars.otp,
      }),
    onSuccess: (result) => {
      if (!applyCloudreveLogin(result)) return;
      setTwoFactorOpen(false);
      setTwoFactorCode('');
      setTwoFactorError(null);
      toast.success(t('adminPolicies.edit.login.success'));
    },
    onError: (error) => {
      setTwoFactorError(errorText(error, t('adminPolicies.edit.login.twoFactorFailed')));
    },
  });

  const refreshTokenMutation = useMutation({
    mutationFn: () => {
      if (form === null) throw new Error(t('adminPolicies.edit.login.formNotReady'));
      return adminPoliciesApi.cloudreveRefresh({
        endpoint: form.endpoint.trim(),
        refresh_token: form.cloudreveRefreshToken.trim(),
      });
    },
    onSuccess: (result) => {
      if (!applyCloudreveLogin(result)) return;
      toast.success(t('adminPolicies.edit.login.refreshSuccess'));
    },
  });

  const validateRefreshToken = () => {
    if (form === null || form.autoLogin) return;
    if (form.endpoint.trim() === '' || form.cloudreveRefreshToken.trim() === '') return;
    refreshTokenMutation.mutate();
  };

  const updateRefreshToken = (value: string) => {
    refreshTokenMutation.reset();
    setForm((current) =>
      current === null
        ? current
        : {
            ...current,
            cloudreveLoggedIn: false,
            cloudreveRefreshToken: value,
            cloudreveRefreshExpires: '',
            cloudreveAccessExpires: '',
          },
    );
  };

  const applyAcgFakaLogin = (result: AcgFakaLoginResult): boolean => {
    if (result.status !== 'ok' || result.cookie === undefined || result.cookie === '') {
      toast.error(t('adminPolicies.edit.login.failed'));
      return false;
    }
    setForm((current) =>
      current === null
        ? current
        : {
            ...current,
            acgfakaLoggedIn: true,
            acgfakaCookie: result.cookie ?? '',
            acgfakaCookieExpires: result.cookie_expires ?? '',
          },
    );
    return true;
  };

  const acgfakaLoginMutation = useMutation({
    mutationFn: () => {
      if (form === null) throw new Error(t('adminPolicies.edit.login.formNotReady'));
      return adminPoliciesApi.acgfakaLogin({
        endpoint: form.endpoint.trim(),
        username: form.username.trim(),
        password: form.password,
      });
    },
    onSuccess: (result) => {
      if (result.status === '2fa') {
        if (result.session_cookie === undefined || result.session_cookie === '') {
          toast.error(t('adminPolicies.edit.login.failed'));
          return;
        }
        setAcgfakaSessionCookie(result.session_cookie);
        setAcgfakaTwoFactorCode('');
        setAcgfakaTwoFactorError(null);
        setAcgfakaTwoFactorOpen(true);
        return;
      }
      if (applyAcgFakaLogin(result)) {
        toast.success(t('adminPolicies.edit.login.success'));
      }
    },
  });

  const acgfakaTwoFactorMutation = useMutation({
    mutationFn: (vars: { sessionCookie: string; otp: string }) =>
      adminPoliciesApi.acgfakaTwoFactor({
        endpoint: form?.endpoint.trim() ?? '',
        session_cookie: vars.sessionCookie,
        otp: vars.otp,
      }),
    onSuccess: (result) => {
      if (!applyAcgFakaLogin(result)) return;
      setAcgfakaTwoFactorOpen(false);
      setAcgfakaTwoFactorCode('');
      setAcgfakaTwoFactorError(null);
      toast.success(t('adminPolicies.edit.login.success'));
    },
    onError: (error) => {
      setAcgfakaTwoFactorError(errorText(error, t('adminPolicies.edit.login.twoFactorFailed')));
    },
  });

  const acgfakaSessionMutation = useMutation({
    mutationFn: () => {
      if (form === null) throw new Error(t('adminPolicies.edit.login.formNotReady'));
      if (form.endpoint.trim() === '' || form.acgfakaCookie.trim() === '') {
        throw new Error(t('adminPolicies.edit.error.acgfakaCookieRequired'));
      }
      return adminPoliciesApi.acgfakaSession({
        endpoint: form.endpoint.trim(),
        cookie: form.acgfakaCookie.trim(),
      });
    },
    onSuccess: (result) => {
      setForm((current) =>
        current === null ? current : { ...current, acgfakaCookieExpires: result.cookie_expires },
      );
      toast.success(t('adminPolicies.edit.login.acgfakaCookieValid'));
    },
    onError: (error) => {
      toast.error(errorText(error, t('adminPolicies.edit.login.acgfakaCookieFailed')));
    },
  });

  const scanMutation = useMutation({
    mutationFn: (vars: { targetId: number; body: PolicyScanRequest }) =>
      adminPoliciesApi.scan(vars.targetId, vars.body),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['admin', 'tasks'] });
    },
  });
  const scanTaskId = scanMutation.data?.task_id;
  const scanTaskQuery = useQuery({
    queryKey: ['admin', 'policy-scan-task', numericId, scanTaskId],
    queryFn: () => adminPoliciesApi.scanStatus(numericId, scanTaskId!),
    enabled: isEdit && scanTaskId !== undefined,
    refetchInterval: (query) => {
      const status = query.state.data?.status;
      return status === 'pending' || status === 'running' ? 2000 : false;
    },
  });
  const scanTask = scanTaskQuery.data;
  const scanTaskStatus = scanTask?.status;
  const scanTaskActive =
    scanMutation.data !== undefined &&
    (scanTaskStatus === 'pending' ||
      scanTaskStatus === 'running' ||
      (scanTaskStatus === undefined && !scanTaskQuery.isError));
  const scanResult = scanResultFromTask(scanTask?.result);

  /* ------------------------------------------------------------ 派生数据 */

  const policy = policyQuery.data ?? null;
  const capabilities =
    policy?.capabilities ?? NEW_TYPE_TRAITS[form?.type ?? '']?.capabilities ?? [];
  // 策略级上限不能超过驱动声明与系统基线; 新建时从驱动清单取该驱动的上限.
  const driverSpec = driversQuery.data?.drivers.find((item) => item.type === form?.type);
  const policyMaxFileSizeLimit = isEdit
    ? (policy?.max_file_size_limit ?? 0)
    : driverLimitFor(driverSpec?.max_file_size_bytes ?? 0, driversQuery.data?.global_max_file_size);

  const canStat = capabilities.includes('stat');

  const updateForm = useCallback((patch: Partial<FormState>) => {
    setForm((current) => (current === null ? current : { ...current, ...patch }));
  }, []);
  const updateCloudreveCredentials = useCallback((patch: Partial<FormState>) => {
    setForm((current) =>
      current === null
        ? current
        : {
            ...current,
            ...patch,
            cloudreveLoggedIn: false,
            cloudreveRefreshToken: '',
            cloudreveRefreshExpires: '',
            cloudreveAccessExpires: '',
          },
    );
  }, []);
  const updateAcgFakaCredentials = useCallback((patch: Partial<FormState>) => {
    setForm((current) =>
      current === null
        ? current
        : {
            ...current,
            ...patch,
            acgfakaLoggedIn: false,
            acgfakaCookie: '',
            acgfakaCookieExpires: '',
          },
    );
  }, []);
  const driverDefaultHint = (type: string) => {
    const key = DEFAULT_HINT_KEYS[type];
    return key === undefined ? '' : t(key);
  };
  const resetHint = () => {
    setForm((current) =>
      current === null ? current : { ...current, hint: driverDefaultHint(current.type) },
    );
  };
  /** 新建策略切换驱动: 仅在提示为空或仍是已知默认值时替换, 不覆盖自定义内容 */
  const handleTypeChange = (nextType: string) => {
    const supportedModes = distributionModesForType(nextType);
    const localDefaultURL = localDefaultURLValue();
    const defaultUrlKey = nextUrlKey();
    const defaultAlias = t('common.defaultAlias');
    setForm((current) => {
      if (current === null) return current;
      const hint = current.hint.trim();
      const defaultHints = Object.keys(DEFAULT_HINT_KEYS).map((key) => driverDefaultHint(key));
      const replaceHint = hint === '' || defaultHints.includes(hint);
      let pathTemplate = current.pathTemplate;
      if (nextType === 'cloudreve') {
        pathTemplate = CLOUDREVE_DEFAULT_PATH_TEMPLATE;
      } else if (pathTemplate === CLOUDREVE_DEFAULT_PATH_TEMPLATE) {
        pathTemplate = DEFAULT_PATH_TEMPLATE;
      }
      const nextDistribution = supportedModes.includes(current.distribution)
        ? current.distribution
        : supportedModes.includes('remote')
          ? 'remote'
          : (supportedModes[0] ?? 'remote');
      const urls =
        nextDistribution === current.distribution
          ? current.urls
          : reconcileDistributionURLs(
              current.urls,
              nextDistribution,
              localDefaultURL,
              defaultUrlKey,
              defaultAlias,
            );
      return {
        ...current,
        type: nextType,
        distribution: nextDistribution,
        urls,
        hint: replaceHint ? driverDefaultHint(nextType) : current.hint,
        pathTemplate,
        // 切换后端后清空策略级上限: 新驱动的上限可能更低, 交由用户重新填写
        maxFileSize: '',
        directory: defaultDirectoryFor(nextType),
        autoLogin: false,
        cloudreveLoggedIn: false,
        cloudreveRefreshToken: '',
        cloudreveRefreshExpires: '',
        cloudreveAccessExpires: '',
        acgfakaCookie: '',
        acgfakaCookieExpires: '',
        acgfakaLoggedIn: false,
      };
    });
  };
  const handleDistributionChange = (next: DistributionMode) => {
    if (isEdit) return;
    const localDefaultURL = localDefaultURLValue();
    const defaultUrlKey = nextUrlKey();
    const defaultAlias = t('common.defaultAlias');
    setForm((current) =>
      current === null
        ? current
        : {
            ...current,
            distribution: next,
            urls: reconcileDistributionURLs(
              current.urls,
              next,
              localDefaultURL,
              defaultUrlKey,
              defaultAlias,
            ),
          },
    );
  };
  const moveUrl = useCallback((sourceKey: string, targetKey: string) => {
    setForm((current) =>
      current === null
        ? current
        : { ...current, urls: moveUrlRow(current.urls, sourceKey, targetKey) },
    );
  }, []);

  const exportJson = useMemo(
    () =>
      form === null
        ? ''
        : JSON.stringify(
            buildPolicyTransferPayload({
              name: form.name,
              hint: form.hint,
              type: form.type,
              distribution: form.distribution,
              enabled: form.enabled,
              endpoint: form.endpoint,
              region: form.region,
              bucket: form.bucket,
              pathStyle: form.pathStyle,
              token: form.token,
              bucketId: form.bucketId,
              directory: form.directory,
              autoLogin: form.autoLogin,
              username: form.username,
              password: form.password,
              cookie: form.acgfakaCookie,
              cookieExpires: form.acgfakaCookieExpires,
              cloudreveRefreshToken: form.cloudreveRefreshToken,
              cloudreveRefreshExpires: form.cloudreveRefreshExpires,
              cloudreveAccessExpires: form.cloudreveAccessExpires,
              pathTemplate: form.pathTemplate,
              distributionTemplate: form.distributionTemplate,
              conflictPolicy: form.conflictPolicy,
              reuseReleasedSeq: form.reuseReleasedSeq,
              maxFileSize: form.maxFileSize,
              concurrencyLimit: form.concurrencyLimit,
              urls: form.urls,
            }),
            null,
            2,
          ),
    [form],
  );

  const transferErrorText = (error: PolicyTransferError): string =>
    t(`adminPolicies.edit.transfer.error.${error.key}`, {
      detail: error.detail ?? '',
      type: error.detail ?? '',
      field: error.field ?? '',
    });

  /** 导入为表单补丁: 只覆盖 JSON 中出现的字段; 编辑模式存储驱动不可修改 */
  const applyImport = (raw: string): string | null => {
    let patch: PolicyTransferResult;
    try {
      patch = parsePolicyTransfer(raw, TYPE_OPTIONS);
    } catch (error) {
      if (error instanceof PolicyTransferError) return transferErrorText(error);
      return transferErrorText(new PolicyTransferError('invalidJson'));
    }

    // URL 行在渲染时需要稳定的 key, 不能在 setState 更新函数里生成
    const urls =
      patch.urls === undefined
        ? undefined
        : patch.urls.map((row) => ({ key: nextUrlKey(), alias: row.alias, url: row.url }));
    const nextType = isNew ? patch.type : undefined;
    const importedDistributionKey = nextUrlKey();
    const importedDefaultAlias = t('common.defaultAlias');
    const importedLocalDefaultURL = localDefaultURLValue();

    setForm((current) => {
      if (current === null) return current;
      const next: FormState = { ...current };
      if (patch.name !== undefined) next.name = patch.name;
      if (patch.hint !== undefined) next.hint = patch.hint;
      if (nextType !== undefined) next.type = nextType;
      if (patch.enabled !== undefined) next.enabled = patch.enabled;
      if (patch.maxFileSizeBytes !== undefined) {
        next.maxFileSize = patch.maxFileSizeBytes > 0 ? String(patch.maxFileSizeBytes) : '';
      }
      if (patch.concurrencyLimit !== undefined) {
        next.concurrencyLimit = String(patch.concurrencyLimit);
      }
      if (patch.directory !== undefined) next.directory = patch.directory;
      if (patch.endpoint !== undefined) {
        next.endpoint = patch.endpoint;
        next.cloudreveLoggedIn = false;
        next.cloudreveRefreshToken = '';
        next.cloudreveRefreshExpires = '';
        next.cloudreveAccessExpires = '';
        next.acgfakaLoggedIn = false;
        next.acgfakaCookie = '';
        next.acgfakaCookieExpires = '';
      }
      if (patch.region !== undefined) next.region = patch.region;
      if (patch.bucket !== undefined) next.bucket = patch.bucket;
      if (patch.pathStyle !== undefined) next.pathStyle = patch.pathStyle;
      if (patch.token !== undefined) next.token = patch.token;
      if (patch.cookie !== undefined) {
        next.acgfakaCookie = patch.cookie;
        next.acgfakaLoggedIn = patch.cookie.trim() !== '';
        next.acgfakaCookieExpires = patch.cookieExpires ?? '';
      } else if (patch.cookieExpires !== undefined) {
        next.acgfakaCookieExpires = patch.cookieExpires;
      }
      if (patch.bucketId !== undefined) next.bucketId = patch.bucketId;
      if (patch.directory !== undefined) next.directory = patch.directory;
      if (patch.autoLogin !== undefined) next.autoLogin = patch.autoLogin;
      if (patch.username !== undefined) {
        next.username = patch.username;
        next.cloudreveLoggedIn = false;
        next.cloudreveRefreshToken = '';
        next.cloudreveRefreshExpires = '';
        next.cloudreveAccessExpires = '';
      }
      if (patch.password !== undefined) {
        next.password = patch.password;
        next.cloudreveLoggedIn = false;
        next.cloudreveRefreshToken = '';
        next.cloudreveRefreshExpires = '';
        next.cloudreveAccessExpires = '';
      }
      if (patch.cloudreveRefreshToken !== undefined) {
        next.cloudreveRefreshToken = patch.cloudreveRefreshToken;
        next.cloudreveLoggedIn = patch.cloudreveRefreshToken !== '';
      }
      if (patch.cloudreveRefreshExpires !== undefined) {
        next.cloudreveRefreshExpires = patch.cloudreveRefreshExpires;
      }
      if (patch.cloudreveAccessExpires !== undefined) {
        next.cloudreveAccessExpires = patch.cloudreveAccessExpires;
      }
      if (patch.pathTemplate !== undefined) next.pathTemplate = patch.pathTemplate;
      if (patch.distributionTemplate !== undefined) {
        next.distributionTemplate = patch.distributionTemplate;
      }
      if (patch.conflictPolicy !== undefined) next.conflictPolicy = patch.conflictPolicy;
      if (patch.reuseReleasedSeq !== undefined) next.reuseReleasedSeq = patch.reuseReleasedSeq;
      if (urls !== undefined) next.urls = urls;
      if (isNew) {
        const modes = distributionModesForType(next.type);
        const desired =
          patch.distribution !== undefined && modes.includes(patch.distribution)
            ? patch.distribution
            : next.distribution;
        const applied = modes.includes(desired)
          ? desired
          : modes.includes('remote')
            ? 'remote'
            : (modes[0] ?? 'remote');
        if (applied !== current.distribution) {
          next.distribution = applied;
          next.urls = reconcileDistributionURLs(
            next.urls,
            applied,
            importedLocalDefaultURL,
            importedDistributionKey,
            importedDefaultAlias,
          );
        }
      }
      return next;
    });
    setSubmitted(false);
    setUrlTouched(false);
    toast.success(t('adminPolicies.edit.transfer.importDone'));
    return null;
  };

  const insertVariable = (variable: string, target: 'path' | 'distributionPath' = 'path') => {
    if (form === null) return;
    const isDistribution = target === 'distributionPath';
    const element = isDistribution ? distributionInputRef.current : pathInputRef.current;
    const current = isDistribution ? form.distributionTemplate : form.pathTemplate;
    if (element === null) {
      updateForm(
        isDistribution
          ? { distributionTemplate: current + variable }
          : { pathTemplate: current + variable },
      );
      return;
    }
    const start = element.selectionStart ?? current.length;
    const end = element.selectionEnd ?? start;
    const nextTemplate = current.slice(0, start) + variable + current.slice(end);
    updateForm(
      isDistribution ? { distributionTemplate: nextTemplate } : { pathTemplate: nextTemplate },
    );
    const caret = start + variable.length;
    window.requestAnimationFrame(() => {
      element.focus();
      element.setSelectionRange(caret, caret);
    });
  };

  const renderTemplateVariable = (
    variable: string,
    target: 'path' | 'distributionPath' = 'path',
  ) => {
    const token = variable.slice(1, -1);
    const separator = token.indexOf(':');
    const name = separator >= 0 ? token.slice(0, separator) : token;
    const length = separator >= 0 ? token.slice(separator + 1) : '';

    let label = variable;
    switch (name) {
      case 'policy_id':
        label = t('adminPolicies.edit.variable.policyId');
        break;
      case 'storage_path':
        label = t('adminPolicies.edit.variable.storagePath');
        break;
      case 'md5':
        label =
          length === ''
            ? t('adminPolicies.edit.variable.md5')
            : t('adminPolicies.edit.variable.md5Short', { length });
        break;
      case 'sha256':
        label =
          length === ''
            ? t('adminPolicies.edit.variable.sha256')
            : t('adminPolicies.edit.variable.sha256Short', { length });
        break;
      case 'sha512':
        label = t('adminPolicies.edit.variable.sha512');
        break;
      case 'ext':
        label = t('adminPolicies.edit.variable.ext');
        break;
      case 'seq':
        label = t('adminPolicies.edit.variable.seq');
        break;
      case 'uuid':
        label = t('adminPolicies.edit.variable.uuid');
        break;
    }
    return (
      <Tooltip key={variable}>
        <TooltipTrigger asChild>
          <Button
            type="button"
            variant="outline"
            size="sm"
            className="font-mono"
            onClick={() => insertVariable(variable, target)}
          >
            {variable}
          </Button>
        </TooltipTrigger>
        <TooltipContent>
          {`${label} - ${t('adminPolicies.edit.variable.insert', { variable })}`}
        </TooltipContent>
      </Tooltip>
    );
  };

  const referenceUrls = useMemo(() => {
    const relPath = preview?.dist_path || preview?.rel_path;
    if (relPath === undefined || relPath === '') return [];
    return (
      form?.urls.map((row, index) => ({
        key: row.key,
        alias: row.alias.trim() === '' ? t('common.defaultAlias') : row.alias.trim(),
        url: `${row.url.trim().replace(/\/+$/, '')}/${relPath}`,
        is_default: index === 0,
      })) ?? []
    );
  }, [form?.urls, preview?.dist_path, preview?.rel_path, t]);

  // 冲突策略示例只使用列表首项 (默认域名)
  const defaultDomainUrl = form?.urls[0]?.url.trim().replace(/\/+$/, '') ?? '';
  const previewURLPath = preview?.dist_path || preview?.rel_path || '';
  const previewConflictURLPath = preview?.conflict_dist_path || preview?.conflict_rel_path || '';

  /* ---------------------------------------------------------------- 渲染 */

  if (invalidId) {
    return (
      <div>
        <PageHeader title={t('adminPolicies.list.title')} />
        <ErrorState
          message={t('adminPolicies.edit.invalidId')}
          onRetry={() => navigate('/admin/policies')}
        />
      </div>
    );
  }

  if (isEdit && policyQuery.isError) {
    return (
      <div>
        <PageHeader title={t('adminPolicies.list.title')} />
        <ErrorState
          message={errorText(policyQuery.error, t('adminPolicies.edit.loadFailed'))}
          onRetry={() => {
            void policyQuery.refetch();
          }}
        />
      </div>
    );
  }

  if (form === null) {
    return (
      <div>
        <PageHeader
          title={isNew ? t('adminPolicies.edit.titleNew') : t('adminPolicies.list.title')}
        />
        <PolicyEditorSkeleton tabs={visibleTabs.length} />
        <div className="mt-8 flex justify-end gap-2">
          <Skeleton className="h-9 w-20 rounded-lg" />
          <Skeleton className="h-9 w-16 rounded-lg" />
          <Skeleton className="h-9 w-16 rounded-lg" />
        </div>
      </div>
    );
  }

  const isCloudreve = form.type === 'cloudreve';
  const isS3 = form.type === 's3';
  const isOneImg = form.type === 'oneimg';
  const isAcgFaka = form.type === 'acgfaka';
  const isColorful = form.type === 'colorful';
  const isLittlePan = form.type === 'littlepan';
  const isFtp = form.type === 'ftp';
  const isNodeimage = form.type === 'nodeimage';
  const isTelegraph = form.type === 'telegraph';
  const supportedDistributionModes = distributionModesForType(form.type);

  const credentialFields = (
    <>
      <FormField
        id="policy-username"
        label={
          isCloudreve
            ? t('adminPolicies.edit.field.cloudreveEmail')
            : isS3
              ? t('adminPolicies.edit.field.s3AccessKey')
              : t('adminPolicies.edit.field.username')
        }
        error={errorFor('username')}
        hint={
          isCloudreve
            ? t('adminPolicies.edit.field.cloudreveEmailHint')
            : isS3
              ? t('adminPolicies.edit.field.s3AccessKeyHint')
              : undefined
        }
      >
        <Input
          id="policy-username"
          value={form.username}
          onChange={(event) =>
            isCloudreve
              ? updateCloudreveCredentials({ username: event.target.value })
              : updateForm({ username: event.target.value })
          }
          autoComplete={isCloudreve ? 'username' : 'off'}
        />
      </FormField>
      <FormField
        id="policy-password"
        label={
          isS3 ? t('adminPolicies.edit.field.s3SecretKey') : t('adminPolicies.edit.field.password')
        }
        error={errorFor('password')}
        hint={
          isCloudreve
            ? t('adminPolicies.edit.field.cloudrevePasswordHint')
            : isS3
              ? t('adminPolicies.edit.field.s3SecretKeyHint')
              : t('adminPolicies.edit.field.passwordHint')
        }
      >
        <div className="relative">
          <Input
            id="policy-password"
            type={showPassword ? 'text' : 'password'}
            value={form.password}
            onChange={(event) =>
              isCloudreve
                ? updateCloudreveCredentials({ password: event.target.value })
                : updateForm({ password: event.target.value })
            }
            autoComplete="new-password"
            className="pr-9"
          />
          <button
            type="button"
            aria-label={t(
              showPassword
                ? 'adminPolicies.edit.field.passwordHide'
                : 'adminPolicies.edit.field.passwordShow',
            )}
            className="text-muted-foreground hover:text-foreground absolute top-1/2 right-2 -translate-y-1/2 transition-colors"
            onClick={() => setShowPassword((current) => !current)}
          >
            {showPassword ? <EyeOff className="size-4" /> : <Eye className="size-4" />}
          </button>
        </div>
      </FormField>
    </>
  );

  return (
    <form onSubmit={handleSubmit} noValidate>
      <PageHeader
        title={
          isNew
            ? t('adminPolicies.edit.titleNew')
            : t('adminPolicies.edit.titleEdit', { name: form.name })
        }
      />

      {saveMutation.isError && (
        <Alert variant="destructive" className="mb-4">
          <AlertDescription>
            {errorText(saveMutation.error, t('adminPolicies.edit.error.saveFailed'))}
          </AlertDescription>
        </Alert>
      )}

      {isNew && settingsQuery.isError && (
        <Alert className="border-transparent bg-warning/10 text-warning mb-4">
          <AlertDescription>
            {t('adminPolicies.edit.presetFailed', {
              template: DEFAULT_PATH_TEMPLATE,
              conflict: t('adminPolicies.conflict.rename'),
            })}
          </AlertDescription>
        </Alert>
      )}

      <Tabs value={tab} onValueChange={handleTabChange} className="flex-col gap-0">
        <TabsList>
          {visibleTabs.map((item) => (
            <TabsTrigger key={item.id} value={item.id}>
              {item.icon}
              {item.id === 'path' && localDistribution
                ? t('adminPolicies.edit.section.storagePath')
                : t(`adminPolicies.edit.section.${item.labelKey}`)}
            </TabsTrigger>
          ))}
        </TabsList>

        <TabsContent value="basic" className={TAB_PANEL_CLASS}>
          <PolicySection>
            <div className="flex flex-col gap-5">
              <FormField
                id="policy-name"
                label={t('adminPolicies.edit.field.name')}
                error={errorFor('name')}
                className="sm:w-80"
              >
                <Input
                  id="policy-name"
                  value={form.name}
                  onChange={(event) => updateForm({ name: event.target.value })}
                  placeholder={t('adminPolicies.edit.field.namePlaceholder')}
                  aria-invalid={errorFor('name') !== undefined}
                  required
                />
              </FormField>
              <div className="flex flex-col gap-2">
                <FormField
                  id="policy-type"
                  label={
                    isEdit
                      ? t('adminPolicies.edit.field.typeEdit')
                      : t('adminPolicies.edit.field.type')
                  }
                  className="sm:w-[320px]"
                >
                  <Select value={form.type} onValueChange={handleTypeChange} disabled={isEdit}>
                    <SelectTrigger id="policy-type" className="w-full">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      {TYPE_OPTIONS.map((option) => {
                        const label = t(`adminPolicies.type.${option}`);
                        return (
                          <SelectItem key={option} value={option} textValue={label}>
                            <span className="flex w-full items-center justify-between gap-3">
                              <span>{label}</span>
                              <span className="flex shrink-0 items-center gap-1">
                                {distributionModesForType(option).map((mode) => (
                                  <Badge
                                    key={mode}
                                    variant="outline"
                                    className="px-1.5 py-0 text-[10px]"
                                  >
                                    {t(`adminPolicies.distribution.${mode}`)}
                                  </Badge>
                                ))}
                              </span>
                            </span>
                          </SelectItem>
                        );
                      })}
                    </SelectContent>
                  </Select>
                </FormField>
                {urlBackendHint !== '' && (
                  <p className="text-muted-foreground text-sm">{urlBackendHint}</p>
                )}
              </div>
              <FormField
                id="policy-distribution"
                label={t('adminPolicies.edit.field.distribution')}
                hint={isEdit ? undefined : t('adminPolicies.edit.field.distributionHint')}
                className="sm:w-80"
              >
                {isEdit || supportedDistributionModes.length < 2 ? (
                  <div className="flex flex-wrap items-center gap-2">
                    <Badge variant="outline">
                      {t(`adminPolicies.distribution.${form.distribution}`)}
                    </Badge>
                    {isEdit && (
                      <span className="text-muted-foreground text-xs">
                        {t('adminPolicies.edit.field.distributionLocked')}
                      </span>
                    )}
                  </div>
                ) : (
                  <Select
                    value={form.distribution}
                    onValueChange={(value) => handleDistributionChange(value as DistributionMode)}
                  >
                    <SelectTrigger id="policy-distribution" className="w-full">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      {supportedDistributionModes.map((mode) => (
                        <SelectItem key={mode} value={mode}>
                          {t(`adminPolicies.distribution.${mode}`)}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                )}
              </FormField>
              <FormField
                id="policy-max-file-size"
                label={t('adminPolicies.edit.field.maxFileSize')}
                error={errorFor('maxFileSize')}
                hint={
                  policyMaxFileSizeLimit > 0
                    ? t('adminPolicies.edit.field.maxFileSizeHint', {
                        limit: formatSize(policyMaxFileSizeLimit),
                      })
                    : undefined
                }
                className="sm:w-80"
              >
                <SizeInput
                  key={`${form.type}-${policyMaxFileSizeLimit}`}
                  id="policy-max-file-size"
                  value={form.maxFileSize.trim() === '' ? null : Number(form.maxFileSize)}
                  units={POLICY_FILE_SIZE_UNITS}
                  defaultUnit={
                    policyMaxFileSizeLimit > 0 && policyMaxFileSizeLimit % 1024 !== 0 ? 'B' : 'MB'
                  }
                  invalid={errorFor('maxFileSize') !== undefined}
                  onChange={(bytes) =>
                    updateForm({ maxFileSize: bytes === null ? '' : String(bytes) })
                  }
                />
              </FormField>
              <FormField
                id="policy-concurrency-limit"
                label={t('adminPolicies.edit.field.concurrencyLimit')}
                error={errorFor('concurrencyLimit')}
                className="sm:w-40"
              >
                <Input
                  id="policy-concurrency-limit"
                  type="number"
                  min={1}
                  max={64}
                  step={1}
                  value={form.concurrencyLimit}
                  onChange={(event) => updateForm({ concurrencyLimit: event.target.value })}
                  aria-invalid={errorFor('concurrencyLimit') !== undefined}
                />
              </FormField>
              <FormField
                id="policy-hint"
                label={t('adminPolicies.edit.field.hint')}
                labelAction={
                  DEFAULT_HINT_KEYS[form.type] === undefined ? undefined : (
                    <Button
                      type="button"
                      variant="ghost"
                      size="sm"
                      className="h-7 px-2 text-xs"
                      onClick={resetHint}
                      disabled={form.hint.trim() === driverDefaultHint(form.type)}
                      title={t('adminPolicies.edit.field.hintResetHint')}
                    >
                      <RotateCcw className="size-3.5" />
                      {t('adminPolicies.edit.field.hintReset')}
                    </Button>
                  )
                }
                hint={t('adminPolicies.edit.field.hintHint')}
                error={errorFor('hint')}
                className="sm:max-w-xl"
              >
                <Textarea
                  id="policy-hint"
                  value={form.hint}
                  onChange={(event) => updateForm({ hint: event.target.value })}
                  rows={3}
                  maxLength={500}
                  aria-invalid={errorFor('hint') !== undefined}
                />
              </FormField>
              <Separator />
              <div className="flex flex-wrap items-center gap-1">
                <p className="text-muted-foreground mr-2 text-sm">
                  {t('adminPolicies.edit.field.capabilities')}
                </p>
                {capabilities.map((capability) => (
                  <Badge key={capability} variant="outline">
                    {t(`adminPolicies.capability.${capability}`, { defaultValue: capability })}
                  </Badge>
                ))}
              </div>
            </div>
          </PolicySection>
        </TabsContent>

        <TabsContent value="connection" className={TAB_PANEL_CLASS}>
          <PolicySection>
            <div className="flex flex-col gap-5">
              {!isNodeimage && (
                <FormField
                  id="policy-endpoint"
                  label={
                    isFtp
                      ? t('adminPolicies.edit.field.ftpEndpoint')
                      : isS3
                        ? t('adminPolicies.edit.field.s3Endpoint')
                        : isTelegraph
                          ? t('adminPolicies.edit.field.telegraphEndpoint')
                          : t('adminPolicies.edit.field.endpoint')
                  }
                  error={errorFor('endpoint')}
                  hint={
                    isFtp ? (
                      t('adminPolicies.edit.field.ftpEndpointHint')
                    ) : isS3 ? (
                      t('adminPolicies.edit.field.s3EndpointHint')
                    ) : isCloudreve ? (
                      <>
                        <ExternalLink href="https://github.com/netcccyun/pan">
                          {t('adminPolicies.type.cloudreve')}
                        </ExternalLink>{' '}
                        {t('adminPolicies.edit.field.cloudreveEndpointHintSuffix')}
                      </>
                    ) : isOneImg ? (
                      t('adminPolicies.edit.field.oneimgEndpointHint')
                    ) : isAcgFaka ? (
                      <>
                        <ExternalLink href="https://github.com/lizhipay/acg-faka">
                          {t('adminPolicies.type.acgfaka')}
                        </ExternalLink>{' '}
                        {t('adminPolicies.edit.field.acgfakaEndpointHintSuffix')}
                      </>
                    ) : isColorful ? (
                      <>
                        <ExternalLink href="https://github.com/netcccyun/pan">
                          {t('adminPolicies.type.colorful')}
                        </ExternalLink>{' '}
                        {t('adminPolicies.edit.field.colorfulEndpointHintSuffix')}
                      </>
                    ) : isLittlePan ? (
                      <>
                        <ExternalLink href="https://github.com/FirgtZhong/LittlePan_v2">
                          {t('adminPolicies.type.littlepan')}
                        </ExternalLink>{' '}
                        {t('adminPolicies.edit.field.littlepanEndpointHintSuffix')}
                      </>
                    ) : isTelegraph ? (
                      t('adminPolicies.edit.field.telegraphEndpointHint')
                    ) : (
                      t('adminPolicies.edit.field.endpointHint')
                    )
                  }
                >
                  <Input
                    id="policy-endpoint"
                    value={form.endpoint}
                    onChange={(event) =>
                      isCloudreve
                        ? updateCloudreveCredentials({ endpoint: event.target.value })
                        : isAcgFaka
                          ? updateAcgFakaCredentials({ endpoint: event.target.value })
                          : updateForm({
                              endpoint: event.target.value,
                              ...(isOneImg ? { bucketId: '' } : {}),
                            })
                    }
                    placeholder={
                      isFtp
                        ? t('adminPolicies.edit.field.ftpEndpointPlaceholder')
                        : isS3
                          ? t('adminPolicies.edit.field.s3EndpointPlaceholder')
                          : isCloudreve
                            ? t('adminPolicies.edit.field.cloudreveEndpointPlaceholder')
                            : isOneImg
                              ? t('adminPolicies.edit.field.oneimgEndpointPlaceholder')
                              : isAcgFaka
                                ? t('adminPolicies.edit.field.acgfakaEndpointPlaceholder')
                                : isColorful
                                  ? t('adminPolicies.edit.field.colorfulEndpointPlaceholder')
                                  : isLittlePan
                                    ? t('adminPolicies.edit.field.littlepanEndpointPlaceholder')
                                    : isTelegraph
                                      ? t('adminPolicies.edit.field.telegraphEndpointPlaceholder')
                                      : t('adminPolicies.edit.field.endpointPlaceholder')
                    }
                    aria-invalid={errorFor('endpoint') !== undefined}
                    required={!isS3}
                  />
                </FormField>
              )}
              {isNodeimage && (
                <FormField
                  id="policy-nodeimage-token"
                  label={t('adminPolicies.edit.field.nodeimageToken')}
                  error={errorFor('token')}
                  hint={t('adminPolicies.edit.field.nodeimageTokenHint')}
                >
                  <Input
                    id="policy-nodeimage-token"
                    type="password"
                    value={form.token}
                    onChange={(event) => updateForm({ token: event.target.value })}
                    autoComplete="off"
                    spellCheck={false}
                  />
                </FormField>
              )}
              {isS3 && (
                <>
                  <FormField
                    id="policy-s3-region"
                    label={t('adminPolicies.edit.field.s3Region')}
                    hint={t('adminPolicies.edit.field.s3RegionHint')}
                    error={errorFor('region')}
                    className="sm:w-80"
                  >
                    <Input
                      id="policy-s3-region"
                      value={form.region}
                      onChange={(event) => updateForm({ region: event.target.value })}
                      placeholder="us-east-1"
                      className="font-mono"
                      autoComplete="off"
                      aria-invalid={errorFor('region') !== undefined}
                    />
                  </FormField>
                  <FormField
                    id="policy-s3-bucket"
                    label={t('adminPolicies.edit.field.s3Bucket')}
                    hint={t('adminPolicies.edit.field.s3BucketHint')}
                    error={errorFor('bucket')}
                    className="sm:w-80"
                  >
                    <Input
                      id="policy-s3-bucket"
                      value={form.bucket}
                      onChange={(event) => updateForm({ bucket: event.target.value })}
                      placeholder="my-bucket"
                      className="font-mono"
                      autoComplete="off"
                      aria-invalid={errorFor('bucket') !== undefined}
                    />
                  </FormField>
                  <FormField
                    id="policy-s3-path-style"
                    label={t('adminPolicies.edit.field.s3AddressingStyle')}
                    hint={t('adminPolicies.edit.field.s3AddressingStyleHint')}
                    className="sm:w-80"
                  >
                    <Select
                      value={form.pathStyle}
                      onValueChange={(value) =>
                        updateForm({ pathStyle: value as S3AddressingStyle })
                      }
                    >
                      <SelectTrigger id="policy-s3-path-style" className="w-full">
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        <SelectItem value="path">
                          {t('adminPolicies.edit.field.s3PathStyle')}
                        </SelectItem>
                        <SelectItem value="virtual">
                          {t('adminPolicies.edit.field.s3VirtualHostedStyle')}
                        </SelectItem>
                      </SelectContent>
                    </Select>
                  </FormField>
                </>
              )}
              {isFtp && (
                <FormField
                  id="policy-ftp-directory"
                  label={t('adminPolicies.edit.field.ftpDirectory')}
                  hint={t('adminPolicies.edit.field.ftpDirectoryHint')}
                  className="sm:w-80"
                >
                  <Input
                    id="policy-ftp-directory"
                    value={form.directory}
                    onChange={(event) => updateForm({ directory: event.target.value })}
                    placeholder="/htdocs"
                    className="font-mono"
                  />
                </FormField>
              )}
              {isCloudreve && (
                <>
                  <FormField
                    id="policy-directory"
                    label={t('adminPolicies.edit.field.directory')}
                    hint={t('adminPolicies.edit.field.directoryHint')}
                  >
                    <Input
                      id="policy-directory"
                      value={form.directory}
                      onChange={(event) => updateForm({ directory: event.target.value })}
                      placeholder={CLOUDREVE_DEFAULT_DIRECTORY}
                      className="font-mono"
                      required
                    />
                  </FormField>
                  <div className="flex flex-col rounded-lg border p-4">
                    <SwitchRow
                      id="policy-auto-login"
                      label={t('adminPolicies.edit.field.autoLogin')}
                      hint={t('adminPolicies.edit.field.autoLoginHint')}
                      checked={form.autoLogin}
                      onCheckedChange={(checked) => {
                        refreshTokenMutation.reset();
                        updateForm(
                          checked
                            ? {
                                autoLogin: true,
                                cloudreveLoggedIn: false,
                                cloudreveRefreshToken: '',
                                cloudreveRefreshExpires: '',
                                cloudreveAccessExpires: '',
                              }
                            : { autoLogin: false },
                        );
                      }}
                    />
                    <div
                      className={cn(
                        'grid transition-[grid-template-rows,opacity] duration-300 ease-out',
                        form.autoLogin
                          ? 'grid-rows-[1fr] opacity-100'
                          : 'grid-rows-[0fr] opacity-0',
                      )}
                      aria-hidden={!form.autoLogin}
                      inert={!form.autoLogin}
                    >
                      <div className="min-h-0 overflow-hidden">
                        <div className="flex flex-col gap-4 pt-4">
                          <Alert className="border-transparent bg-warning/10 text-warning">
                            <AlertDescription>
                              {t('adminPolicies.edit.field.cloudreveCaptchaHint')}
                            </AlertDescription>
                          </Alert>
                          {loginMutation.isError && (
                            <Alert variant="destructive">
                              <AlertDescription>
                                {errorText(
                                  loginMutation.error,
                                  t('adminPolicies.edit.login.failed'),
                                )}
                              </AlertDescription>
                            </Alert>
                          )}
                          {credentialFields}
                          <div className="flex justify-end">
                            <Button
                              type="button"
                              variant="outline"
                              size="sm"
                              disabled={loginMutation.isPending}
                              onClick={() => loginMutation.mutate()}
                            >
                              {loginMutation.isPending
                                ? t('adminPolicies.edit.login.running')
                                : form.cloudreveLoggedIn
                                  ? t('adminPolicies.edit.login.relogin')
                                  : t('adminPolicies.edit.login.button')}
                            </Button>
                          </div>
                        </div>
                      </div>
                    </div>
                  </div>
                </>
              )}
              {isAcgFaka && (
                <>
                  <div className="flex flex-col rounded-lg border p-4">
                    <SwitchRow
                      id="policy-acgfaka-auto-login"
                      label={t('adminPolicies.edit.field.autoLogin')}
                      hint={t('adminPolicies.edit.field.acgfakaAutoLoginHint')}
                      checked={form.autoLogin}
                      onCheckedChange={(checked) => {
                        acgfakaLoginMutation.reset();
                        acgfakaSessionMutation.reset();
                        updateForm(
                          checked
                            ? {
                                autoLogin: true,
                                acgfakaLoggedIn: false,
                                acgfakaCookie: '',
                                acgfakaCookieExpires: '',
                              }
                            : { autoLogin: false },
                        );
                      }}
                    />
                    <div
                      className={cn(
                        'grid transition-[grid-template-rows,opacity] duration-300 ease-out',
                        form.autoLogin
                          ? 'grid-rows-[1fr] opacity-100'
                          : 'grid-rows-[0fr] opacity-0',
                      )}
                      aria-hidden={!form.autoLogin}
                      inert={!form.autoLogin}
                    >
                      <div className="min-h-0 overflow-hidden">
                        <div className="flex flex-col gap-4 pt-4">
                          <Alert className="border-transparent bg-warning/10 text-warning">
                            <AlertDescription>
                              {t('adminPolicies.edit.field.acgfakaCaptchaHint')}
                            </AlertDescription>
                          </Alert>
                          {acgfakaLoginMutation.isError && (
                            <Alert variant="destructive">
                              <AlertDescription>
                                {errorText(
                                  acgfakaLoginMutation.error,
                                  t('adminPolicies.edit.login.failed'),
                                )}
                              </AlertDescription>
                            </Alert>
                          )}
                          <FormField
                            id="policy-acgfaka-username"
                            label={t('adminPolicies.edit.field.acgfakaUsername')}
                            error={errorFor('username')}
                            hint={t('adminPolicies.edit.field.acgfakaUsernameHint')}
                          >
                            <Input
                              id="policy-acgfaka-username"
                              value={form.username}
                              onChange={(event) =>
                                updateAcgFakaCredentials({ username: event.target.value })
                              }
                              autoComplete="username"
                            />
                          </FormField>
                          <FormField
                            id="policy-acgfaka-password"
                            label={t('adminPolicies.edit.field.password')}
                            error={errorFor('password')}
                            hint={t('adminPolicies.edit.field.acgfakaPasswordHint')}
                          >
                            <div className="relative">
                              <Input
                                id="policy-acgfaka-password"
                                type={showPassword ? 'text' : 'password'}
                                value={form.password}
                                onChange={(event) =>
                                  updateAcgFakaCredentials({ password: event.target.value })
                                }
                                autoComplete="current-password"
                                className="pr-9"
                              />
                              <button
                                type="button"
                                aria-label={t(
                                  showPassword
                                    ? 'adminPolicies.edit.field.passwordHide'
                                    : 'adminPolicies.edit.field.passwordShow',
                                )}
                                className="text-muted-foreground hover:text-foreground absolute top-1/2 right-2 -translate-y-1/2 transition-colors"
                                onClick={() => setShowPassword((current) => !current)}
                              >
                                {showPassword ? (
                                  <EyeOff className="size-4" />
                                ) : (
                                  <Eye className="size-4" />
                                )}
                              </button>
                            </div>
                          </FormField>
                          <div className="flex justify-end">
                            <Button
                              type="button"
                              variant="outline"
                              size="sm"
                              disabled={
                                acgfakaLoginMutation.isPending ||
                                form.endpoint.trim() === '' ||
                                form.username.trim() === '' ||
                                form.password === ''
                              }
                              onClick={() => acgfakaLoginMutation.mutate()}
                            >
                              {acgfakaLoginMutation.isPending
                                ? t('adminPolicies.edit.login.running')
                                : form.acgfakaLoggedIn
                                  ? t('adminPolicies.edit.login.relogin')
                                  : t('adminPolicies.edit.login.button')}
                            </Button>
                          </div>
                        </div>
                      </div>
                    </div>
                  </div>
                  <FormField
                    id="policy-acgfaka-cookie"
                    label={t('adminPolicies.edit.field.acgfakaCookie')}
                    error={errorFor('acgfakaCookie')}
                    hint={t('adminPolicies.edit.field.acgfakaCookieHint')}
                  >
                    <div className="relative">
                      <Input
                        id="policy-acgfaka-cookie"
                        type={showCookie ? 'text' : 'password'}
                        value={form.acgfakaCookie}
                        readOnly={form.autoLogin}
                        onChange={(event) =>
                          updateForm({
                            acgfakaCookie: event.target.value,
                            acgfakaCookieExpires: '',
                          })
                        }
                        autoComplete="off"
                        spellCheck={false}
                        className={cn('pr-9', form.autoLogin && 'bg-muted')}
                      />
                      <button
                        type="button"
                        aria-label={t(
                          showCookie
                            ? 'adminPolicies.edit.field.acgfakaCookieHide'
                            : 'adminPolicies.edit.field.acgfakaCookieShow',
                        )}
                        className="text-muted-foreground hover:text-foreground absolute top-1/2 right-2 -translate-y-1/2 transition-colors"
                        onClick={() => setShowCookie((current) => !current)}
                      >
                        {showCookie ? <EyeOff className="size-4" /> : <Eye className="size-4" />}
                      </button>
                    </div>
                    {form.acgfakaCookieExpires !== '' && (
                      <p className="text-muted-foreground text-xs">
                        {t('adminPolicies.edit.field.acgfakaCookieExpires', {
                          time: form.acgfakaCookieExpires,
                        })}
                      </p>
                    )}
                    {!form.autoLogin && (
                      <div className="flex justify-end">
                        <Button
                          type="button"
                          variant="outline"
                          size="sm"
                          disabled={
                            acgfakaSessionMutation.isPending ||
                            form.endpoint.trim() === '' ||
                            form.acgfakaCookie.trim() === ''
                          }
                          onClick={() => acgfakaSessionMutation.mutate()}
                        >
                          {acgfakaSessionMutation.isPending
                            ? t('adminPolicies.edit.field.acgfakaValidating')
                            : t('adminPolicies.edit.field.acgfakaValidateCookie')}
                        </Button>
                      </div>
                    )}
                  </FormField>
                </>
              )}
              {isOneImg && (
                <FormField
                  id="policy-token"
                  label={t('adminPolicies.edit.field.oneimgToken')}
                  error={errorFor('token')}
                  hint={t('adminPolicies.edit.field.oneimgTokenHint')}
                >
                  <Input
                    id="policy-token"
                    type="password"
                    value={form.token}
                    onChange={(event) => updateForm({ token: event.target.value, bucketId: '' })}
                    autoComplete="off"
                    spellCheck={false}
                  />
                </FormField>
              )}
              {isOneImg && (
                <FormField
                  id="policy-bucket"
                  label={t('adminPolicies.edit.field.bucket')}
                  hint={
                    bucketsQuery.isError
                      ? errorText(
                          bucketsQuery.error,
                          t('adminPolicies.edit.field.bucketLoadFailed'),
                        )
                      : t('adminPolicies.edit.field.bucketHint')
                  }
                >
                  <Select
                    value={form.bucketId === '' ? 'default' : form.bucketId}
                    onOpenChange={(open) => {
                      if (!open) return;
                      setBucketMenuOpened(true);
                      if (bucketsQuery.isError) void bucketsQuery.refetch();
                    }}
                    onValueChange={(value) =>
                      updateForm({ bucketId: value === 'default' ? '' : value })
                    }
                  >
                    <SelectTrigger id="policy-bucket" className="w-full">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value="default">
                        {t('adminPolicies.edit.field.bucketDefault')}
                      </SelectItem>
                      {bucketsQuery.isFetching && (
                        <SelectItem value="__loading" disabled>
                          {t('adminPolicies.edit.field.bucketLoading')}
                        </SelectItem>
                      )}
                      {bucketsQuery.data?.map((bucket) => (
                        <SelectItem key={bucket.id} value={String(bucket.id)}>
                          {bucket.name}
                          {bucket.type !== '' ? ` (${bucket.type})` : ''}
                        </SelectItem>
                      ))}
                      {form.bucketId !== '' &&
                        bucketsQuery.data !== undefined &&
                        !bucketsQuery.data.some(
                          (bucket) => String(bucket.id) === form.bucketId,
                        ) && (
                          <SelectItem value={form.bucketId}>
                            {t('adminPolicies.edit.field.bucketMissing', { id: form.bucketId })}
                          </SelectItem>
                        )}
                    </SelectContent>
                  </Select>
                </FormField>
              )}
              {!isCloudreve &&
                !isOneImg &&
                !isAcgFaka &&
                !isNodeimage &&
                !isTelegraph &&
                form.type !== 'colorful' &&
                !isLittlePan &&
                credentialFields}
              {isCloudreve && (
                <FormField
                  id="policy-refresh-token"
                  label={t('adminPolicies.edit.field.refreshToken')}
                  error={
                    refreshTokenMutation.isError
                      ? errorText(
                          refreshTokenMutation.error,
                          t('adminPolicies.edit.login.refreshFailed'),
                        )
                      : undefined
                  }
                >
                  <div className="relative">
                    <Input
                      id="policy-refresh-token"
                      type={showRefreshToken ? 'text' : 'password'}
                      value={form.cloudreveRefreshToken}
                      readOnly={form.autoLogin}
                      onChange={(event) => {
                        if (!form.autoLogin) updateRefreshToken(event.target.value);
                      }}
                      onBlur={validateRefreshToken}
                      autoComplete="off"
                      spellCheck={false}
                      className={cn('pr-9', form.autoLogin && 'bg-muted')}
                    />
                    <button
                      type="button"
                      aria-label={t(
                        showRefreshToken
                          ? 'adminPolicies.edit.field.refreshTokenHide'
                          : 'adminPolicies.edit.field.refreshTokenShow',
                      )}
                      className="text-muted-foreground hover:text-foreground absolute top-1/2 right-2 -translate-y-1/2 transition-colors"
                      onClick={() => setShowRefreshToken((current) => !current)}
                    >
                      {showRefreshToken ? (
                        <EyeOff className="size-4" />
                      ) : (
                        <Eye className="size-4" />
                      )}
                    </button>
                  </div>
                  {(form.cloudreveAccessExpires !== '' || form.cloudreveRefreshExpires !== '') && (
                    <div className="text-muted-foreground flex flex-wrap gap-x-4 gap-y-1 text-xs">
                      {form.cloudreveAccessExpires !== '' && (
                        <span>
                          {t('adminPolicies.edit.field.accessTokenExpires', {
                            time: formatDateTime(form.cloudreveAccessExpires),
                          })}
                        </span>
                      )}
                      {form.cloudreveRefreshExpires !== '' && (
                        <span>
                          {t('adminPolicies.edit.field.refreshTokenExpires', {
                            time: formatDateTime(form.cloudreveRefreshExpires),
                          })}
                        </span>
                      )}
                    </div>
                  )}
                </FormField>
              )}
              {isEdit && (
                <div className="flex justify-end">
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    disabled={testMutation.isPending}
                    onClick={() => testMutation.mutate(numericId)}
                  >
                    {testMutation.isPending
                      ? t('adminPolicies.edit.test.running')
                      : t('adminPolicies.edit.test.button')}
                  </Button>
                </div>
              )}
            </div>
          </PolicySection>
        </TabsContent>

        <TabsContent value="path" className={TAB_PANEL_CLASS}>
          <PolicySection>
            <div className="flex flex-col gap-4">
              <FormField
                id="policy-path-template"
                label={
                  localDistribution
                    ? t('adminPolicies.edit.field.storagePath')
                    : t('adminPolicies.edit.field.pathTemplate')
                }
                hint={
                  localDistribution
                    ? t('adminPolicies.edit.section.storagePathHint')
                    : t('adminPolicies.edit.section.pathHint')
                }
                error={errorFor('pathTemplate')}
              >
                <Input
                  id="policy-path-template"
                  ref={pathInputRef}
                  value={form.pathTemplate}
                  onChange={(event) => updateForm({ pathTemplate: event.target.value })}
                  placeholder={t('adminPolicies.edit.field.pathTemplatePlaceholder')}
                  aria-invalid={errorFor('pathTemplate') !== undefined}
                  className="font-mono"
                />
              </FormField>
              <div>
                <p className="text-muted-foreground mb-1.5 text-sm">
                  {t('adminPolicies.edit.variable.label')}
                </p>
                <div className="flex flex-col gap-2">
                  {TEMPLATE_VARIABLE_GROUPS.map((group) => (
                    <div key={group.id} className="flex flex-wrap items-center gap-1">
                      <span className="text-muted-foreground mr-1 text-xs">{t(group.label)}</span>
                      {group.variables.map((variable) => renderTemplateVariable(variable))}
                    </div>
                  ))}
                  <p className="text-muted-foreground text-xs">
                    {t('adminPolicies.edit.variable.syntaxHint')}
                  </p>
                </div>
              </div>
              <p className="text-muted-foreground text-xs">
                {t('adminPolicies.edit.variable.note')}
              </p>

              <SwitchRow
                id="policy-reuse-released-seq"
                label={t('adminPolicies.edit.field.reuseReleasedSeq')}
                hint={t('adminPolicies.edit.field.reuseReleasedSeqHint')}
                checked={form.reuseReleasedSeq}
                onCheckedChange={(checked) => updateForm({ reuseReleasedSeq: checked })}
              />

              <Separator />
              <div className="flex items-center justify-between gap-2">
                <h3 className="font-heading text-sm font-semibold">
                  {t('adminPolicies.edit.preview.title')}
                </h3>
                <p className="text-muted-foreground text-xs">
                  {t('adminPolicies.edit.preview.sampleNote')}
                </p>
              </div>

              {previewSkeleton ? (
                <TextLinesSkeleton lines={3} />
              ) : errors.pathTemplate !== undefined ? (
                <p className="text-muted-foreground text-sm">
                  {t('adminPolicies.edit.preview.invalid')}
                </p>
              ) : previewError !== null ? (
                <Alert variant="destructive">
                  <AlertDescription>
                    {t('adminPolicies.edit.preview.failed')}:{' '}
                    {errorText(previewError, t('common.state.failed'))}
                  </AlertDescription>
                </Alert>
              ) : preview === undefined ? (
                <TextLineSkeleton width="60%" />
              ) : (
                <div className="flex flex-col gap-3">
                  <PathReferenceRows relPath={preview.rel_path} objectKey={preview.object_key} />
                  {!formURLFromBackend && !localDistribution && (
                    <>
                      <Separator />
                      <UrlReferenceList
                        title={t('adminPolicies.edit.preview.urls')}
                        items={referenceUrls}
                        emptyText={t('adminPolicies.edit.reference.emptyUrls')}
                      />
                    </>
                  )}
                </div>
              )}
            </div>
          </PolicySection>
        </TabsContent>

        <TabsContent value="urls" className={TAB_PANEL_CLASS}>
          <PolicySection>
            <div className="flex flex-col gap-4">
              <div className="grid w-full grid-cols-1 items-center gap-2 sm:grid-cols-[2rem_minmax(0,220px)_minmax(0,1fr)_auto]">
                {form.urls.length > 0 ? (
                  <>
                    <span className="hidden sm:block" aria-hidden="true" />
                    <Label
                      className="sm:col-start-2"
                      htmlFor={`url-alias-${form.urls[0]?.key ?? ''}`}
                    >
                      {t('adminPolicies.edit.url.aliasLabel')}
                    </Label>
                    <Label
                      className="sm:col-start-3"
                      htmlFor={`url-value-${form.urls[0]?.key ?? ''}`}
                    >
                      {t('adminPolicies.edit.url.urlLabel')}
                    </Label>
                  </>
                ) : (
                  <span className="hidden sm:col-span-3 sm:block" aria-hidden="true" />
                )}
                <Button
                  type="button"
                  size="sm"
                  className="w-fit justify-self-end sm:col-start-4"
                  onClick={() =>
                    updateForm({
                      urls: [...form.urls, { key: nextUrlKey(), alias: '', url: '' }],
                    })
                  }
                >
                  <Plus className="size-4" />
                  {t('adminPolicies.edit.url.add')}
                </Button>
              </div>
              {form.urls.every((row) => row.alias.trim() === '' && row.url.trim() === '') &&
                (formURLPrefixOverride ? (
                  <p className="text-muted-foreground text-xs">
                    {t('adminPolicies.edit.url.prefixOverrideHint')}
                  </p>
                ) : (
                  <Alert className="border-transparent bg-info/10 text-info">
                    <AlertDescription>{t('adminPolicies.edit.url.empty')}</AlertDescription>
                  </Alert>
                ))}

              {form.urls.length > 0 && (
                <div className="flex w-full flex-col gap-3">
                  {form.urls.map((row, index) => {
                    const aliasError = errorFor(`urls.${index}.alias`);
                    const urlError = errorFor(`urls.${index}.url`);

                    return (
                      <div
                        key={row.key}
                        className={cn(
                          'grid min-w-0 grid-cols-1 items-center gap-2 sm:grid-cols-[2rem_minmax(0,220px)_minmax(0,1fr)_auto]',
                          draggedUrlKey === row.key && 'opacity-50',
                        )}
                        onDragOver={(event) => {
                          if (draggedUrlKey === null || draggedUrlKey === row.key) return;
                          event.preventDefault();
                          event.dataTransfer.dropEffect = 'move';
                        }}
                        onDrop={(event) => {
                          event.preventDefault();
                          const sourceKey =
                            event.dataTransfer.getData('text/plain') || draggedUrlKey;
                          if (sourceKey !== null) moveUrl(sourceKey, row.key);
                          setDraggedUrlKey(null);
                        }}
                      >
                        <Tooltip>
                          <TooltipTrigger asChild>
                            <Button
                              type="button"
                              variant="ghost"
                              size="icon-sm"
                              className="cursor-grab active:cursor-grabbing"
                              aria-label={t('adminPolicies.edit.url.dragHandle')}
                              draggable
                              onDragStart={(event) => {
                                event.dataTransfer.effectAllowed = 'move';
                                event.dataTransfer.setData('text/plain', row.key);
                                setDraggedUrlKey(row.key);
                              }}
                              onDragEnd={() => setDraggedUrlKey(null)}
                              onKeyDown={(event) => {
                                if (event.key !== 'ArrowUp' && event.key !== 'ArrowDown') return;
                                event.preventDefault();
                                const targetIndex = index + (event.key === 'ArrowUp' ? -1 : 1);
                                const target = form.urls[targetIndex];
                                if (target !== undefined) moveUrl(row.key, target.key);
                              }}
                            >
                              <GripVertical className="size-4" />
                            </Button>
                          </TooltipTrigger>
                          <TooltipContent>{t('adminPolicies.edit.url.dragHandle')}</TooltipContent>
                        </Tooltip>
                        <Input
                          id={`url-alias-${row.key}`}
                          value={row.alias}
                          onChange={(event) => {
                            const alias = event.target.value;
                            updateForm({
                              urls: form.urls.map((item) =>
                                item.key === row.key ? { ...item, alias } : item,
                              ),
                            });
                          }}
                          onBlur={() => setUrlTouched(true)}
                          placeholder={t('adminPolicies.edit.url.aliasPlaceholder')}
                          aria-label={t('adminPolicies.edit.url.aliasLabel')}
                          aria-invalid={aliasError !== undefined}
                        />
                        <Input
                          id={`url-value-${row.key}`}
                          value={row.url}
                          onChange={(event) => {
                            const url = event.target.value;
                            updateForm({
                              urls: form.urls.map((item) =>
                                item.key === row.key ? { ...item, url } : item,
                              ),
                            });
                          }}
                          onBlur={() => setUrlTouched(true)}
                          placeholder={t('adminPolicies.edit.url.urlPlaceholder')}
                          aria-label={t('adminPolicies.edit.url.urlLabel')}
                          aria-invalid={urlError !== undefined}
                        />
                        <div className="flex shrink-0 items-center justify-end gap-1">
                          <Tooltip>
                            <TooltipTrigger asChild>
                              <Button
                                type="button"
                                variant="ghost"
                                size="icon-sm"
                                className="text-destructive"
                                aria-label={t('adminPolicies.edit.url.remove')}
                                onClick={() => {
                                  updateForm({
                                    urls: form.urls.filter((item) => item.key !== row.key),
                                  });
                                }}
                              >
                                <Trash2 className="size-4" />
                              </Button>
                            </TooltipTrigger>
                            <TooltipContent>{t('adminPolicies.edit.url.remove')}</TooltipContent>
                          </Tooltip>
                        </div>
                        {aliasError !== undefined && (
                          <p className="text-destructive text-sm sm:col-start-2">{aliasError}</p>
                        )}
                        {urlError !== undefined && (
                          <p className="text-destructive text-sm sm:col-start-3">{urlError}</p>
                        )}
                      </div>
                    );
                  })}
                </div>
              )}

              {submitted && errors.urls !== undefined && (
                <p className="text-destructive text-sm">{errors.urls}</p>
              )}
              {form.distribution === 'local' && (
                <p className="text-muted-foreground text-xs">
                  {t('adminPolicies.edit.url.localHint')}
                </p>
              )}
              <p className="text-muted-foreground text-xs">
                {t('adminPolicies.edit.url.defaultHint')}
              </p>
            </div>
          </PolicySection>
        </TabsContent>

        <TabsContent value="distributionPath" className={TAB_PANEL_CLASS}>
          <PolicySection>
            <div className="flex flex-col gap-4">
              <FormField
                id="policy-distribution-template"
                label={t('adminPolicies.edit.field.distributionTemplate')}
                hint={t('adminPolicies.edit.section.distributionPathHint')}
                error={errorFor('distributionTemplate')}
              >
                <Input
                  id="policy-distribution-template"
                  ref={distributionInputRef}
                  value={form.distributionTemplate}
                  onChange={(event) => updateForm({ distributionTemplate: event.target.value })}
                  placeholder={t('adminPolicies.edit.field.distributionTemplatePlaceholder')}
                  aria-invalid={errorFor('distributionTemplate') !== undefined}
                  className="font-mono"
                />
              </FormField>
              <div>
                <p className="text-muted-foreground mb-1.5 text-sm">
                  {t('adminPolicies.edit.variable.label')}
                </p>
                <div className="flex flex-col gap-2">
                  {DISTRIBUTION_VARIABLE_GROUPS.map((group) => (
                    <div key={group.id} className="flex flex-wrap items-center gap-1">
                      <span className="text-muted-foreground mr-1 text-xs">{t(group.label)}</span>
                      {group.variables.map((variable) =>
                        renderTemplateVariable(variable, 'distributionPath'),
                      )}
                    </div>
                  ))}
                  <p className="text-muted-foreground text-xs">
                    {t('adminPolicies.edit.variable.syntaxHint')}
                  </p>
                </div>
              </div>
              <p className="text-muted-foreground text-xs">
                {t('adminPolicies.edit.variable.distributionNote')}
              </p>

              <Separator />
              <div className="flex items-center justify-between gap-2">
                <h3 className="font-heading text-sm font-semibold">
                  {t('adminPolicies.edit.preview.title')}
                </h3>
                <p className="text-muted-foreground text-xs">
                  {t('adminPolicies.edit.preview.distributionSampleNote')}
                </p>
              </div>

              {previewSkeleton ? (
                <TextLinesSkeleton lines={3} />
              ) : errors.pathTemplate !== undefined || errors.distributionTemplate !== undefined ? (
                <p className="text-muted-foreground text-sm">
                  {t('adminPolicies.edit.preview.invalid')}
                </p>
              ) : previewError !== null ? (
                <Alert variant="destructive">
                  <AlertDescription>
                    {t('adminPolicies.edit.preview.failed')}:{' '}
                    {errorText(previewError, t('common.state.failed'))}
                  </AlertDescription>
                </Alert>
              ) : preview === undefined ? (
                <TextLineSkeleton width="60%" />
              ) : (
                <div className="flex flex-col gap-3">
                  <div className="grid grid-cols-[auto_minmax(0,1fr)] items-start gap-x-3 gap-y-1.5">
                    <span className="text-muted-foreground text-sm">
                      {t('adminPolicies.edit.preview.distributionPath')}
                    </span>
                    <span className="font-mono text-sm break-all">{preview.dist_path}</span>
                  </div>
                  <Separator />
                  <UrlReferenceList
                    title={t('adminPolicies.edit.preview.urls')}
                    items={referenceUrls}
                    emptyText={t('adminPolicies.edit.reference.emptyUrls')}
                  />
                </div>
              )}
            </div>
          </PolicySection>
        </TabsContent>

        <TabsContent value="conflict" className={TAB_PANEL_CLASS}>
          <PolicySection>
            <div className="flex flex-col gap-4">
              <div className="flex max-w-[320px] flex-col gap-2">
                <div className="flex items-center gap-1.5">
                  <Label htmlFor="policy-conflict-policy">
                    {t('adminPolicies.edit.field.conflictPolicy')}
                  </Label>
                  <HintTooltip hint={t('adminPolicies.edit.section.conflictHint')} />
                </div>
                <Select
                  value={form.conflictPolicy}
                  onValueChange={(value) => updateForm({ conflictPolicy: value as ConflictPolicy })}
                >
                  <SelectTrigger
                    id="policy-conflict-policy"
                    className="w-full"
                    aria-invalid={errorFor('conflictPolicy') !== undefined}
                  >
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {CONFLICT_OPTIONS.map((option) => (
                      <SelectItem
                        key={option}
                        value={option}
                        disabled={option === 'skip' && sequenceTemplate}
                      >
                        {t(`adminPolicies.conflict.${option}`)}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
                {errorFor('conflictPolicy') !== undefined && (
                  <p className="text-destructive text-sm">{errorFor('conflictPolicy')}</p>
                )}
              </div>
              <p className="text-muted-foreground text-sm">
                {t(`adminPolicies.conflict.${form.conflictPolicy}Hint`)}
              </p>
              {sequenceTemplate && errorFor('conflictPolicy') === undefined && (
                <p className="text-muted-foreground text-sm">
                  {t('adminPolicies.edit.conflictSeqHint')}
                </p>
              )}

              <Separator />
              <div className="flex flex-col gap-2">
                <p className="text-sm font-medium">
                  {t('adminPolicies.edit.conflictExample.title')}
                </p>
                {previewSkeleton ? (
                  <TextLinesSkeleton lines={2} />
                ) : preview === undefined ? (
                  <p className="text-muted-foreground text-sm">
                    {t('adminPolicies.edit.conflictExample.pending')}
                  </p>
                ) : defaultDomainUrl === '' ? (
                  <p className="text-muted-foreground text-sm">
                    {t('adminPolicies.edit.conflictExample.noDomain')}
                  </p>
                ) : (
                  <div className="flex flex-col gap-1.5 text-sm">
                    <div className="grid grid-cols-[auto_minmax(0,1fr)] items-start gap-x-3 gap-y-1.5">
                      <span className="text-muted-foreground text-center whitespace-nowrap">
                        {t('adminPolicies.edit.conflictExample.existing')}:
                      </span>
                      <span className="font-mono break-all">
                        {`${defaultDomainUrl}/${previewURLPath}`}
                      </span>
                      {form.conflictPolicy === 'rename' && (
                        <>
                          <span className="text-muted-foreground text-center whitespace-nowrap">
                            {t('adminPolicies.edit.conflictExample.rename')}:
                          </span>
                          <span className="font-mono break-all">
                            {`${defaultDomainUrl}/${previewConflictURLPath}`}
                          </span>
                        </>
                      )}
                    </div>
                    {form.conflictPolicy !== 'rename' && (
                      <p className="text-muted-foreground">
                        {t('adminPolicies.edit.conflictExample.skip')}
                      </p>
                    )}
                  </div>
                )}
              </div>

              {!canStat && (
                <p className="text-warning text-sm">
                  {t('adminPolicies.edit.conflictDisabled.stat')}
                </p>
              )}
            </div>
          </PolicySection>
        </TabsContent>

        {isEdit && (
          <TabsContent value="scan" className={TAB_PANEL_CLASS}>
            <PolicySection
              title={t('adminPolicies.edit.section.scan')}
              hint={t('adminPolicies.edit.section.scanHint')}
              actions={
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  disabled={scanMutation.isPending || scanTaskActive}
                  onClick={() => {
                    if (!isEdit) return;
                    const trimmed = scanPath.trim();
                    scanMutation.mutate({
                      targetId: numericId,
                      body: {
                        ...(trimmed === '' ? {} : { path: trimmed }),
                        dry_run: dryRun,
                      },
                    });
                  }}
                >
                  <Play className="size-4" />
                  {scanMutation.isPending
                    ? t('adminPolicies.edit.scan.running')
                    : scanTaskActive
                      ? t('adminPolicies.edit.scan.backgroundRunningButton')
                      : t('adminPolicies.edit.scan.button')}
                </Button>
              }
            >
              <div className="flex flex-col gap-4">
                <FormField
                  id="policy-scan-path"
                  label={t('adminPolicies.edit.field.scanPath')}
                  hint={t('adminPolicies.edit.field.scanPathOptional')}
                >
                  <Input
                    id="policy-scan-path"
                    value={scanPath}
                    onChange={(event) => setScanPath(event.target.value)}
                    className="font-mono"
                  />
                </FormField>
                <SwitchRow
                  id="policy-scan-dry-run"
                  label={t('adminPolicies.edit.field.dryRun')}
                  hint={t('adminPolicies.edit.field.dryRunHint')}
                  checked={dryRun}
                  onCheckedChange={setDryRun}
                />
                <p className="text-muted-foreground text-xs">{t('adminPolicies.edit.scan.q21')}</p>
                {scanMutation.isError && (
                  <Alert variant="destructive">
                    <AlertDescription>
                      {errorText(scanMutation.error, t('adminPolicies.edit.scan.failed'))}
                    </AlertDescription>
                  </Alert>
                )}
                {scanMutation.data !== undefined && (
                  <Alert
                    variant={scanTaskStatus === 'failed' ? 'destructive' : 'default'}
                    className={
                      scanTaskStatus === 'failed'
                        ? undefined
                        : 'border-transparent bg-info/10 text-info'
                    }
                  >
                    <AlertDescription>
                      {scanTask === undefined ? (
                        <p className="text-sm">
                          {t('adminPolicies.edit.scan.submitted', {
                            id: scanMutation.data.task_id,
                          })}
                        </p>
                      ) : scanTaskStatus === 'running' ? (
                        <p className="text-sm">
                          {t('adminPolicies.edit.scan.processing', { id: scanTask.id })}
                        </p>
                      ) : scanTaskStatus === 'pending' ? (
                        <p className="text-sm">
                          {t('adminPolicies.edit.scan.submitted', { id: scanTask.id })}
                        </p>
                      ) : scanTaskStatus === 'failed' ? (
                        <p className="text-sm">
                          {t('adminPolicies.edit.scan.taskFailed', {
                            id: scanTask.id,
                            error: scanTask.last_error || t('adminPolicies.edit.scan.failed'),
                          })}
                        </p>
                      ) : scanTaskStatus === 'done' ? (
                        <>
                          <p className="text-sm">
                            {t('adminPolicies.edit.scan.done', { id: scanTask.id })}
                          </p>
                          {scanResult !== null && scanResult.failed.length > 0 && (
                            <div className="mt-2 flex flex-col gap-1">
                              <p className="text-sm font-semibold">
                                {t('adminPolicies.edit.scan.failedTitle', {
                                  count: scanResult.failed.length,
                                })}
                              </p>
                              {scanResult.failed.map((item) => (
                                <p
                                  key={`${item.path}-${item.error}`}
                                  className="font-mono text-xs break-all"
                                >
                                  {item.path} - {item.error}
                                </p>
                              ))}
                            </div>
                          )}
                        </>
                      ) : (
                        <p className="text-sm">
                          {t('adminPolicies.edit.scan.done', { id: scanTask.id })}
                        </p>
                      )}
                      {scanTaskQuery.isError && (
                        <p className="mt-2 text-sm">
                          {errorText(scanTaskQuery.error, t('adminPolicies.edit.scan.failed'))}
                        </p>
                      )}
                    </AlertDescription>
                  </Alert>
                )}
              </div>
            </PolicySection>
          </TabsContent>
        )}
      </Tabs>

      {/* 对照表 (保存结果): 仅基本信息 / 分发域名显示; 魔法路径已有实时预览 */}
      {(isEdit || savedOnce) && REFERENCE_TABS.includes(tab) && !formURLFromBackend && (
        <PolicySection
          className="mt-8"
          title={t('adminPolicies.edit.section.reference')}
          hint={t('adminPolicies.edit.section.referenceHint')}
        >
          <div className="flex flex-col gap-4">
            {previewSkeleton ? (
              <TextLinesSkeleton lines={4} />
            ) : preview === undefined ? (
              <p className="text-muted-foreground text-sm">
                {t('adminPolicies.edit.reference.pending')}
              </p>
            ) : (
              <div className="flex flex-col gap-3">
                <PathReferenceRows relPath={preview.rel_path} objectKey={preview.object_key} />
                <Separator />
                <UrlReferenceList
                  title={t('adminPolicies.edit.reference.urls')}
                  items={referenceUrls}
                  emptyText={t('adminPolicies.edit.reference.emptyUrls')}
                />
              </div>
            )}
          </div>
        </PolicySection>
      )}

      <div className="mt-8 flex flex-wrap items-center justify-end gap-2">
        {tab === 'basic' && (
          <>
            <Button type="button" variant="outline" onClick={() => setImportOpen(true)}>
              <Upload className="size-4" />
              {t('adminPolicies.edit.transfer.import')}
            </Button>
            <Button type="button" variant="outline" onClick={() => setExportOpen(true)}>
              <Download className="size-4" />
              {t('adminPolicies.edit.transfer.export')}
            </Button>
          </>
        )}
        <Button type="submit" disabled={saveMutation.isPending}>
          <Save className="size-4" />
          {saveMutation.isPending ? t('common.action.saving') : t('adminPolicies.edit.save')}
        </Button>
      </div>

      <Dialog
        open={twoFactorOpen}
        onOpenChange={(open) => {
          setTwoFactorOpen(open);
          if (!open) {
            setTwoFactorCode('');
            setTwoFactorError(null);
          }
        }}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t('adminPolicies.edit.login.twoFactorTitle')}</DialogTitle>
          </DialogHeader>
          <div className="flex flex-col gap-3">
            <p className="text-muted-foreground text-sm">
              {t('adminPolicies.edit.login.twoFactorHint')}
            </p>
            <Input
              value={twoFactorCode}
              onChange={(event) => setTwoFactorCode(event.target.value)}
              inputMode="numeric"
              autoComplete="one-time-code"
              maxLength={6}
              autoFocus
              placeholder={t('adminPolicies.edit.login.twoFactorPlaceholder')}
              onKeyDown={(event) => {
                if (event.key === 'Enter' && !twoFactorMutation.isPending) {
                  event.preventDefault();
                  twoFactorMutation.mutate({
                    sessionID: twoFactorSessionID,
                    otp: twoFactorCode.trim(),
                  });
                }
              }}
            />
            {twoFactorError !== null && (
              <Alert variant="destructive">
                <AlertDescription>{twoFactorError}</AlertDescription>
              </Alert>
            )}
          </div>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => setTwoFactorOpen(false)}>
              {t('common.action.cancel')}
            </Button>
            <Button
              type="button"
              disabled={twoFactorMutation.isPending || twoFactorCode.trim() === ''}
              onClick={() =>
                twoFactorMutation.mutate({
                  sessionID: twoFactorSessionID,
                  otp: twoFactorCode.trim(),
                })
              }
            >
              {twoFactorMutation.isPending
                ? t('adminPolicies.edit.login.twoFactorRunning')
                : t('adminPolicies.edit.login.twoFactorSubmit')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog
        open={acgfakaTwoFactorOpen}
        onOpenChange={(open) => {
          setAcgfakaTwoFactorOpen(open);
          if (!open) {
            setAcgfakaTwoFactorCode('');
            setAcgfakaTwoFactorError(null);
          }
        }}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t('adminPolicies.edit.login.twoFactorTitle')}</DialogTitle>
          </DialogHeader>
          <div className="flex flex-col gap-3">
            <p className="text-muted-foreground text-sm">
              {t('adminPolicies.edit.login.acgfakaTwoFactorHint')}
            </p>
            <Input
              value={acgfakaTwoFactorCode}
              onChange={(event) => setAcgfakaTwoFactorCode(event.target.value)}
              inputMode="numeric"
              autoComplete="one-time-code"
              maxLength={10}
              autoFocus
              placeholder={t('adminPolicies.edit.login.twoFactorPlaceholder')}
              onKeyDown={(event) => {
                if (event.key === 'Enter' && !acgfakaTwoFactorMutation.isPending) {
                  event.preventDefault();
                  acgfakaTwoFactorMutation.mutate({
                    sessionCookie: acgfakaSessionCookie,
                    otp: acgfakaTwoFactorCode.trim(),
                  });
                }
              }}
            />
            {acgfakaTwoFactorError !== null && (
              <Alert variant="destructive">
                <AlertDescription>{acgfakaTwoFactorError}</AlertDescription>
              </Alert>
            )}
          </div>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => setAcgfakaTwoFactorOpen(false)}>
              {t('common.action.cancel')}
            </Button>
            <Button
              type="button"
              disabled={acgfakaTwoFactorMutation.isPending || acgfakaTwoFactorCode.trim() === ''}
              onClick={() =>
                acgfakaTwoFactorMutation.mutate({
                  sessionCookie: acgfakaSessionCookie,
                  otp: acgfakaTwoFactorCode.trim(),
                })
              }
            >
              {acgfakaTwoFactorMutation.isPending
                ? t('adminPolicies.edit.login.twoFactorRunning')
                : t('adminPolicies.edit.login.twoFactorSubmit')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {exportOpen && <PolicyExportDialog json={exportJson} onClose={() => setExportOpen(false)} />}
      {importOpen && (
        <PolicyImportDialog onImport={applyImport} onClose={() => setImportOpen(false)} />
      )}
    </form>
  );
}

function PolicyExportDialog({ json, onClose }: { json: string; onClose: () => void }) {
  const { t } = useTranslation();
  const [copied, setCopied] = useState(false);

  const handleCopy = async () => {
    if (!(await copyText(json))) {
      toast.error(t('common.action.copyFailed'));
      return;
    }
    setCopied(true);
    toast.success(t('common.action.copied'));
    window.setTimeout(() => setCopied(false), 1500);
  };

  return (
    <Dialog
      open
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
    >
      <DialogContent className="sm:max-w-2xl" aria-describedby={undefined}>
        <DialogHeader>
          <DialogTitle>{t('adminPolicies.edit.transfer.exportTitle')}</DialogTitle>
        </DialogHeader>
        <p className="text-muted-foreground text-sm">
          {t('adminPolicies.edit.transfer.exportHint')}
        </p>
        <Textarea
          readOnly
          value={json}
          rows={16}
          className="field-sizing-fixed h-80 resize-none overflow-auto font-mono text-xs"
        />
        <DialogFooter>
          <Button type="button" variant="outline" onClick={onClose}>
            {t('common.action.close')}
          </Button>
          <Button type="button" onClick={() => void handleCopy()}>
            {copied ? <Check className="size-4" /> : <Download className="size-4" />}
            {t('adminPolicies.edit.transfer.copyJson')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function PolicyImportDialog({
  onImport,
  onClose,
}: {
  onImport: (raw: string) => string | null;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const [text, setText] = useState('');
  const [error, setError] = useState<string | null>(null);

  const handleImport = () => {
    const message = onImport(text);
    if (message !== null) {
      setError(message);
      return;
    }
    onClose();
  };

  return (
    <Dialog
      open
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
    >
      <DialogContent className="sm:max-w-2xl" aria-describedby={undefined}>
        <DialogHeader>
          <DialogTitle>{t('adminPolicies.edit.transfer.importTitle')}</DialogTitle>
        </DialogHeader>
        <p className="text-muted-foreground text-sm">
          {t('adminPolicies.edit.transfer.importHint')}
        </p>
        <Textarea
          autoFocus
          value={text}
          rows={16}
          aria-label={t('adminPolicies.edit.transfer.placeholder')}
          placeholder={t('adminPolicies.edit.transfer.placeholder')}
          aria-invalid={error !== null}
          className="field-sizing-fixed h-80 resize-none overflow-auto font-mono text-xs"
          onChange={(event) => {
            setText(event.target.value);
            setError(null);
          }}
        />
        {error !== null && <p className="text-destructive text-sm">{error}</p>}
        <DialogFooter>
          <Button type="button" variant="outline" onClick={onClose}>
            {t('common.action.cancel')}
          </Button>
          <Button type="button" disabled={text.trim() === ''} onClick={handleImport}>
            <Upload className="size-4" />
            {t('adminPolicies.edit.transfer.apply')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
