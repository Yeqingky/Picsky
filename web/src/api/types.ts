/**
 * Picsky REST API 类型定义 (/api/internal).
 * 事实来源: docs/api.md, docs/permissions.md, docs/database.md, docs/storage-policy.md.
 */

/** 失败响应体: {"code","message","details"} */
export interface ApiErrorBody {
  code: string;
  message: string;
  details?: Record<string, unknown> | null;
}

/** 分页响应 */
export interface Paginated<T> {
  total: number;
  page: number;
  page_size: number;
  items: T[];
}

/** GET /site 的站点公开信息 */
export interface SiteInfo {
  site_name: string;
  register_enabled: boolean;
  password_reset_enabled: boolean;
  captcha: CaptchaConfig;
  /** 注册邮箱域名白名单; 空数组表示不限制 */
  registration_email_domains: string[];
  /** Referrer 白名单; 命中域名后缀时发送 Referer, 空数组表示全部禁止 */
  referrer_allowlist: string[];
  /** 第三方登录实验开关 */
  oidc_enabled: boolean;
  /** API 密钥实验开关 */
  api_keys_enabled: boolean;
  /** 已启用的第三方登录提供方 */
  oidc_providers: OIDCPublicProvider[];
}

/** 登录页可见的第三方登录提供方 */
export interface OIDCPublicProvider {
  id: number;
  name: string;
  icon_url: string;
}

/* ------------------------------------------------------------------ 认证 */

export type QuotaMode = 'count' | 'bytes';

export interface QuotaInfo {
  /** null 表示未设置配额 */
  mode: QuotaMode | null;
  /** 单位由 mode 决定: count 为图片数量, bytes 为存储空间 */
  used: number;
  /** null 表示不限 */
  limit: number | null;
  /** 已占用存储空间 (字节), 与 mode 无关 */
  used_bytes: number;
}

export interface GroupRef {
  id: number;
  name: string;
}

export interface CurrentUser {
  id: number;
  username: string;
  nickname: string;
  avatar_url: string;
  email: string;
  email_verified: boolean;
  group: GroupRef;
  permissions: string[];
  quota: QuotaInfo;
  default_policy_id: number | null;
  totp_enabled: boolean;
}

/** 当前用户已绑定的第三方身份 */
export interface OIDCBinding {
  provider_id: number;
  provider_name: string;
  icon_url: string;
  subject: string;
}

export type LoginRequest =
  | {
      identifier: string;
      password: string;
      captcha_token?: string;
      login_challenge?: never;
    }
  | {
      login_challenge: string;
      totp: string;
    };

export interface RegisterRequest {
  username: string;
  email: string;
  password: string;
  captcha_token?: string;
}

export interface PasswordChangeRequest {
  old_password: string;
  new_password: string;
}

export interface PasswordResetRequest {
  email: string;
  captcha_token?: string;
}

export interface PasswordResetConfirmRequest {
  token: string;
  password: string;
}

export interface ProfileUpdateRequest {
  nickname: string;
}

export interface TotpSetupResponse {
  secret: string;
  otpauth_url: string;
}

export type CaptchaProvider = 'none' | 'cap' | 'turnstile';

export interface CaptchaConfig {
  provider: CaptchaProvider;
  /** turnstile 为 site key; cap 下为 key 片段 */
  site_key: string;
  /** 仅 provider 为 cap 时下发: Cap 实例的 API 前缀, 直接用于 widget 的 data-cap-api-endpoint */
  api_endpoint?: string;
  register_enabled: boolean;
  login_enabled: boolean;
  password_reset_enabled: boolean;
}

/* ------------------------------------------------------------------ 上传 */

export interface UploadUrlAlias {
  alias: string;
  url: string;
  is_default: boolean;
}

export interface UploadHashes {
  md5: string;
  sha256: string;
  sha512: string;
}

export interface UploadResult {
  id: number;
  policy_id: number;
  rel_path: string;
  /** 本地分发的对外路径; 远程分发为空 */
  dist_path: string;
  object_key: string;
  url: string;
  urls: UploadUrlAlias[];
  hashes: UploadHashes;
  size: number;
  width: number | null;
  height: number | null;
  format: string;
  ext: string;
  original_filename: string;
  /** true 表示命中服务端去重 */
  dedup: boolean;
  /** false 表示复用, 不占配额 */
  quota_charged: boolean;
  created_at: string;
}

export interface UploadRequest {
  file: File;
  policy_id?: number;
  original_filename?: string;
}

export interface Base64UploadRequest {
  filename: string;
  data: string;
  policy_id?: number;
}

/* ------------------------------------------------------------------ 图片 */

export type DeleteReason =
  'last_reference' | 'setting_disabled' | 'shared' | 'queued' | 'backend_error';

export interface ImageRecord {
  id: number;
  policy_id: number;
  policy_name: string;
  /** 策略驱动的能力位 (如 delete / overwrite / stat) */
  policy_capabilities: string[];
  rel_path: string;
  /** 本地分发的对外路径; 远程分发为空 */
  dist_path: string;
  object_key: string;
  url: string;
  /** 驱动声明远端缩略图能力时提供的预览直链, 缺失时使用原图 */
  thumbnail_url?: string | null;
  urls: UploadUrlAlias[];
  md5: string;
  sha1: string;
  sha256: string;
  sha512: string;
  size: number;
  format: string;
  ext: string;
  mime: string;
  width: number | null;
  height: number | null;
  original_filename: string;
  /** 上传用户邮箱 (管理端可见) */
  user_email: string;
  /** web / api / scan */
  source: string;
  client_ip: string | null;
  quota_charged: boolean;
  created_at: string;
}

export interface ImageListParams {
  page?: number;
  page_size?: number;
  keyword?: string;
  format?: string;
  /** RFC3339 */
  from?: string;
  /** RFC3339 */
  to?: string;
  policy_id?: number;
  /** 逗号分隔的来源过滤: web, api, scan */
  source?: string;
  /** 上传用户邮箱模糊搜索 */
  user?: string;
}

export interface DeleteResult {
  id: number;
  deleted: boolean;
  object_deleted: boolean;
  reason: DeleteReason;
}

export interface BatchDeleteResult {
  items: DeleteResult[];
}

/* ------------------------------------------------------------ 可用策略 */

export interface PolicySummary {
  id: number;
  name: string;
  /** 策略提示文字; 空表示不显示提示 */
  hint: string;
  urls: UploadUrlAlias[];
  /** 驱动支持的图片格式; 空表示不额外限制 */
  formats: string[];
  /** 驱动单文件上限 (字节); 0 表示不额外限制 */
  max_file_size: number;
  is_default: boolean;
}

/** 全局单文件上限 (字节); 0 表示不限 */
export interface GlobalFileSizeLimit {
  max_file_size: number;
}

/** 当前用户组的单文件上限与并发上传上限 */
export interface GroupFileSizeLimit {
  id: number;
  name: string;
  max_file_size: number | null;
  concurrency_limit: number;
}

/** GET /policies: 上传限制与可用策略 */
export interface PolicyCatalog {
  global: GlobalFileSizeLimit;
  group: GroupFileSizeLimit;
  items: PolicySummary[];
}

/* ------------------------------------------------------------ API 密钥 */

export interface ApiKeyRecord {
  id: number;
  name: string;
  permissions: string[];
  last_used_at: string | null;
  created_at: string;
}

export type ApiKeyCreated = ApiKeyRecord & { key: string };

export interface ApiKeyCreateRequest {
  name: string;
  upload: boolean;
}

/* ------------------------------------------------------------------ 管理 */

/** 账号状态: 0 正常, 1 未验证, 2 封禁 */
export type UserStatus = 0 | 1 | 2;

export interface AdminUser {
  id: number;
  username: string;
  nickname: string;
  email: string;
  email_verified: boolean;
  group_id: number;
  group_name: string;
  status: UserStatus;
  restore_group_id: number | null;
  quota_mode: QuotaMode | null;
  quota_value: number | null;
  used_images: number;
  used_bytes: number;
  default_policy_id: number | null;
  last_login_at: string | null;
  created_at: string;
}

export interface AdminUserListParams {
  page?: number;
  page_size?: number;
  keyword?: string;
}

export interface AdminUserCreateRequest {
  username: string;
  email: string;
  password: string;
  nickname?: string;
  group_id: number;
}

export interface AdminUserUpdateRequest {
  group_id?: number;
  status?: UserStatus;
  /** '' 表示清除用户级覆盖 (继承组/系统默认); null/缺省表示不修改 */
  quota_mode?: QuotaMode | '' | null;
  quota_value?: number | null;
  /** 0 表示清除 (继承组内策略); null/缺省表示不修改 */
  default_policy_id?: number | null;
  password?: string;
}

export interface AdminGroup {
  id: number;
  name: string;
  description: string;
  is_default: boolean;
  is_system: boolean;
  permissions: string[];
  permission_bits: number;
  quota_mode: QuotaMode | null;
  quota_value: number | null;
  max_file_size_bytes: number | null;
  upload_rate_limit: number | null;
  concurrency_limit: number;
  sort: number;
  user_count: number;
  policy_ids: number[];
  /** 系统基线单文件上限 (字节); 用户组只能收紧, 0 表示不限 */
  max_file_size_limit: number;
}

export interface AdminGroupWriteRequest {
  name: string;
  description?: string;
  is_default?: boolean;
  permissions?: string[];
  quota_mode?: QuotaMode | null;
  quota_value?: number | null;
  max_file_size_bytes?: number | null;
  upload_rate_limit?: number | null;
  concurrency_limit?: number | null;
  sort?: number;
}

export type ConflictPolicy = 'rename' | 'skip';

export type DistributionMode = 'local' | 'remote';

export interface AdminPolicyUrl {
  alias: string;
  url: string;
  is_default: boolean;
  sort?: number;
}

export interface AdminPolicy {
  id: number;
  name: string;
  /** 上传页存储策略选择器旁的提示文字 */
  hint: string;
  type: string;
  /** local 由 Picsky 分发, remote 使用后端直链 */
  distribution: DistributionMode;
  enabled: boolean;
  path_template: string;
  /** 本地分发路径模板; 远程分发为空 */
  distribution_template: string;
  conflict_policy: ConflictPolicy;
  /** 是否复用已删除图片释放的 {seq}; 默认 false */
  reuse_released_seq: boolean;
  /** 策略级单对象上限 (字节); 0 表示沿用驱动上限 */
  max_file_size_bytes: number;
  /** 同一策略同时执行存储写入的最大上传数 */
  concurrency_limit: number;
  config: {
    endpoint?: string;
    region?: string;
    bucket?: string;
    path_style?: 'true' | 'false';
    [key: string]: unknown;
  };
  secrets_present: boolean;
  /** 读: 解密后的凭据 (仅管理接口返回) */
  secrets?: {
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
  };
  /** true 表示该策略已完成登录; Cloudreve 未登录时不能启用 */
  login_ready: boolean;
  urls: AdminPolicyUrl[];
  sort: number;
  /** 该策略下的图片数量 */
  image_count: number;
  /** 驱动声明的单对象上限; 0 表示不限 */
  driver_max_file_size: number;
  /** 策略级上限可设置的最大值 (驱动上限与系统基线取较小者); 0 表示不限 */
  max_file_size_limit: number;
  capabilities: string[];
  /** 驱动支持的分发模式 */
  distribution_modes: DistributionMode[];
  /** true 表示驱动上传后由后端分配直链, 不配置分发域名 */
  url_from_backend: boolean;
  /** true 表示分发域名可覆盖后端直链前缀 */
  url_prefix_override: boolean;
  created_at: string;
  updated_at: string;
}

export interface AdminPolicyWriteRequest {
  name: string;
  hint?: string;
  type: string;
  distribution: DistributionMode;
  enabled: boolean;
  path_template: string;
  /** 仅本地分发: 分发路径模板 */
  distribution_template?: string;
  conflict_policy: ConflictPolicy;
  reuse_released_seq?: boolean;
  /** 策略级单对象上限 (字节); 0 表示沿用驱动上限, 不能超过驱动声明与系统基线 */
  max_file_size_bytes?: number;
  /** 同一策略同时执行存储写入的最大上传数; 默认 5 */
  concurrency_limit?: number;
  config: Record<string, unknown>;
  /** 仅写: {"username","password","token","cookie","cookie_expires","refresh_token","refresh_expires","access_expires"} */
  secrets?: {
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
  };
  urls: AdminPolicyUrl[];
  sort?: number;
}

/** 已注册存储驱动声明 (管理接口只读) */
export interface PolicyDriver {
  type: string;
  label: string;
  capabilities: string[];
  distribution_modes: DistributionMode[];
  url_from_backend: boolean;
  url_prefix_override: boolean;
  /** 驱动单对象上限 (字节); 0 表示不限 */
  max_file_size_bytes: number;
  formats: string[];
}

export interface PolicyDriversPayload {
  /** 系统基线单文件上限 (字节); 0 表示不限 */
  global_max_file_size: number;
  drivers: PolicyDriver[];
}

export interface PolicyBucket {
  id: number;
  name: string;
  type: string;
}

export interface PolicyBucketListRequest {
  type: string;
  config: Record<string, string>;
  secrets: Record<string, string>;
}

export interface PolicyTestResult {
  ok: boolean;
  elapsed_ms: number;
  error: string | null;
}

export interface CloudreveLoginRequest {
  endpoint: string;
  email?: string;
  password?: string;
}

export interface CloudreveLoginResult {
  status: 'ok' | '2fa';
  session_id?: string;
  refresh_token?: string;
  refresh_expires?: string;
  access_expires?: string;
}

export interface AcgFakaLoginRequest {
  endpoint: string;
  username: string;
  password: string;
}

export interface AcgFakaLoginResult {
  status: 'ok' | '2fa';
  session_cookie?: string;
  cookie?: string;
  cookie_expires?: string;
}

export interface AcgFakaTwoFactorRequest {
  endpoint: string;
  session_cookie: string;
  otp: string;
}

export interface CloudreveRefreshRequest {
  endpoint: string;
  refresh_token: string;
}

export interface CloudreveTwoFactorRequest {
  endpoint: string;
  session_id: string;
  otp: string;
}

export interface PolicyScanRequest {
  path?: string;
  dry_run?: boolean;
}

export interface PolicyScanEnqueued {
  task_id: number;
  status: MaintenanceTaskStatus;
}

export interface PolicyScanResult {
  images: number;
  files: number;
  skipped: number;
  failed: { path: string; error: string }[];
}

export interface PolicyPreviewRequest {
  path_template: string;
  distribution_template?: string;
  md5?: string;
  sha256?: string;
  sha512?: string;
  ext?: string;
  policy_id?: number;
}

export interface PolicyPreviewResult {
  rel_path: string;
  dist_path: string;
  object_key: string;
  conflict_rel_path: string;
  conflict_dist_path: string;
  urls: { alias: string; url: string }[];
}

/** GET /admin/settings/client-ip-sources */
export interface ClientIPSource {
  source: string;
  ip: string;
}

/** 系统设置: key -> value; 加密项始终返回空串并附带 *_set 布尔 */
export type SettingsPayload = Record<string, string | boolean | undefined> & {
  captcha_secret_set?: boolean;
  smtp_password_set?: boolean;
};

export type MaintenanceTaskType = 'object_delete' | 'log_purge' | 'policy_scan' | 'quota_reconcile';
export type MaintenanceTaskStatus = 'pending' | 'running' | 'done' | 'failed';

export interface MaintenanceTask {
  id: number;
  type: MaintenanceTaskType | string;
  payload: string | null;
  result?: string;
  status: MaintenanceTaskStatus | string;
  attempts: number;
  last_error: string | null;
  created_at: string;
  finished_at: string | null;
}

export interface TaskListParams {
  type?: string;
  status?: string;
  page?: number;
  page_size?: number;
}

export interface AuditLog {
  id: number;
  user_id: number | null;
  username: string | null;
  action: string;
  target_type: string | null;
  target_id: number | null;
  detail: string | null;
  ip: string | null;
  user_agent: string | null;
  created_at: string;
}

export interface LogListParams {
  action?: string;
  user_id?: number;
  from?: string;
  to?: string;
  page?: number;
  page_size?: number;
}

export interface StatsByFormat {
  format: string;
  count: number;
  size: number;
}

export interface StatsByPolicy {
  policy_id: number;
  policy_name: string;
  count: number;
  size: number;
}

export interface AdminStats {
  image_count: number;
  used_bytes: number;
  user_count: number;
  today_uploads: number;
  by_format: StatsByFormat[];
  by_policy: StatsByPolicy[];
}

/* ---------------------------------------------------------- 第三方登录 */

export interface OIDCGroupMapping {
  value: string;
  group_id: number;
}

/** 新建应用的一次性 ID 分配; 保存前不会出现在提供方列表 */
export interface AdminOIDCProviderAllocation {
  provider_id: number;
  allocation_token: string;
  redirect_uri: string;
  expires_at: string;
}

/** 从 URL 导入的发现文档 JSON */
export interface AdminOIDCDiscoveryImport {
  discovery_document: string;
  discovery_url: string;
}

/** 管理端第三方登录提供方; 客户端密钥只返回是否已设置 */
export interface AdminOIDCProvider {
  id: number;
  name: string;
  icon_url: string;
  discovery_url: string;
  discovery_document: string;
  client_id: string;
  scopes: string;
  enabled: boolean;
  allow_unbound: boolean;
  client_secret_set: boolean;
  sub_path: string;
  email_path: string;
  name_path: string;
  picture_path: string;
  group_claim: string;
  group_mappings: OIDCGroupMapping[];
  redirect_uri: string;
  created_at: string;
  updated_at: string;
}

export interface AdminOIDCProviderWriteRequest {
  /** 仅创建时提交: 一次性分配的应用 ID 与令牌 */
  id?: number;
  allocation_token?: string;
  name: string;
  icon_url: string;
  discovery_url: string;
  discovery_document: string;
  client_id: string;
  client_secret?: string;
  clear_client_secret?: boolean;
  scopes: string;
  enabled: boolean;
  allow_unbound: boolean;
  sub_path: string;
  email_path: string;
  name_path: string;
  picture_path: string;
  group_claim: string;
  group_mappings: OIDCGroupMapping[];
}

/* ---------------------------------------------------------------- 权限位 */

/** docs/permissions.md 第 2 节的权限位名称 */
export const PERMISSION_NAMES = [
  'upload',
  'delete_own',
  'view_all',
  'delete_all',
  'manage_policies',
  'manage_users',
  'manage_groups',
  'manage_settings',
  'view_logs',
] as const;

export type PermissionName = (typeof PERMISSION_NAMES)[number];

export type PermissionBits = Record<PermissionName, number>;
