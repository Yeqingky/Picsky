/**
 * 存储策略 JSON 导入导出: 导出结构与管理接口写请求一致, 导入兼容导出的 JSON
 * 与管理接口返回的策略对象 (多余字段忽略). 见 docs/webui.md 第 8 节.
 */
import type { ConflictPolicy, DistributionMode } from '../../api/types';

export interface PolicyTransferUrl {
  alias: string;
  url: string;
}

export interface PolicyTransferSource {
  name: string;
  hint: string;
  type: string;
  distribution: DistributionMode;
  enabled: boolean;
  endpoint: string;
  region: string;
  bucket: string;
  pathStyle: PolicyAddressingStyle;
  bucketId: string;
  directory: string;
  autoLogin: boolean;
  username: string;
  password: string;
  token: string;
  cookie: string;
  cookieExpires: string;
  cloudreveRefreshToken: string;
  cloudreveRefreshExpires: string;
  cloudreveAccessExpires: string;
  pathTemplate: string;
  distributionTemplate: string;
  conflictPolicy: ConflictPolicy;
  reuseReleasedSeq: boolean;
  /** 策略级单文件上限 (字节); '' 表示沿用驱动上限 */
  maxFileSize: string;
  /** 同一策略同时执行存储写入的最大上传数 */
  concurrencyLimit: string;
  urls: PolicyTransferUrl[];
}

export interface PolicyTransferPayload {
  name: string;
  hint: string;
  type: string;
  distribution: DistributionMode;
  enabled: boolean;
  path_template: string;
  distribution_template?: string;
  conflict_policy: ConflictPolicy;
  reuse_released_seq: boolean;
  max_file_size_bytes: number;
  concurrency_limit: number;
  config: {
    endpoint: string;
    region?: string;
    bucket?: string;
    path_style?: 'true' | 'false';
    bucket_id?: string;
    directory?: string;
    auto_login?: string;
  };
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
  urls: { alias: string; url: string; is_default: boolean; sort: number }[];
}

/** 导入结果只包含 JSON 中出现的字段, 其余字段保留表单当前值 */
export interface PolicyTransferResult {
  name?: string;
  hint?: string;
  type?: string;
  distribution?: DistributionMode;
  enabled?: boolean;
  endpoint?: string;
  region?: string;
  bucket?: string;
  pathStyle?: PolicyAddressingStyle;
  bucketId?: string;
  directory?: string;
  autoLogin?: boolean;
  username?: string;
  password?: string;
  token?: string;
  cookie?: string;
  cookieExpires?: string;
  cloudreveRefreshToken?: string;
  cloudreveRefreshExpires?: string;
  cloudreveAccessExpires?: string;
  pathTemplate?: string;
  distributionTemplate?: string;
  conflictPolicy?: ConflictPolicy;
  reuseReleasedSeq?: boolean;
  /** 策略级单文件上限 (字节); 0 表示沿用驱动上限 */
  maxFileSizeBytes?: number;
  concurrencyLimit?: number;
  urls?: PolicyTransferUrl[];
}

export type PolicyTransferErrorKey =
  'invalidJson' | 'notObject' | 'empty' | 'typeUnsupported' | 'field';

export type PolicyAddressingStyle = 'path' | 'virtual';

export class PolicyTransferError extends Error {
  constructor(
    readonly key: PolicyTransferErrorKey,
    readonly field?: string,
    readonly detail?: string,
  ) {
    super(key);
    this.name = 'PolicyTransferError';
  }
}

const CONFLICT_VALUES: readonly ConflictPolicy[] = ['rename', 'skip'];
const DISTRIBUTION_VALUES: readonly DistributionMode[] = ['local', 'remote'];

/** 边界解析: JSON 解析结果按字段路径转对象, 非对象直接报字段错误 */
function asObject(value: unknown, path: string): Record<string, unknown> {
  if (typeof value !== 'object' || value === null || Array.isArray(value)) {
    throw new PolicyTransferError('field', path);
  }
  return value as Record<string, unknown>;
}

function readString(
  record: Record<string, unknown>,
  key: string,
  path: string,
): string | undefined {
  const value = record[key];
  if (value === undefined || value === null) return undefined;
  if (typeof value !== 'string') throw new PolicyTransferError('field', path);
  return value;
}

/** 当前表单 -> 可复制的 JSON (与管理接口写请求字段一致, 凭据为明文) */
export function buildPolicyTransferPayload(source: PolicyTransferSource): PolicyTransferPayload {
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
  if (source.type === 's3') {
    if (source.username.trim() !== '') secrets.access_key = source.username.trim();
    if (source.password !== '') secrets.secret_key = source.password;
  } else if (source.type === 'oneimg') {
    if (source.token.trim() !== '') secrets.token = source.token.trim();
  } else if (source.type === 'acgfaka') {
    if (source.autoLogin) {
      if (source.username.trim() !== '') secrets.username = source.username.trim();
      if (source.password !== '') secrets.password = source.password;
    }
    if (source.cookie.trim() !== '') secrets.cookie = source.cookie.trim();
    if (source.cookieExpires !== '') secrets.cookie_expires = source.cookieExpires;
  } else if (source.type !== 'cloudreve' || source.autoLogin) {
    if (source.username.trim() !== '') secrets.username = source.username.trim();
    if (source.password !== '') secrets.password = source.password;
  }
  if (source.type === 'cloudreve') {
    secrets.refresh_token = source.cloudreveRefreshToken;
    secrets.refresh_expires = source.cloudreveRefreshExpires;
    secrets.access_expires = source.cloudreveAccessExpires;
  }

  const payload: PolicyTransferPayload = {
    name: source.name,
    hint: source.hint,
    type: source.type,
    distribution: source.distribution,
    enabled: source.enabled,
    path_template: source.pathTemplate,
    distribution_template:
      source.distribution === 'local' ? source.distributionTemplate : undefined,
    conflict_policy: source.conflictPolicy,
    reuse_released_seq: source.reuseReleasedSeq,
    max_file_size_bytes: source.maxFileSize.trim() === '' ? 0 : Number(source.maxFileSize.trim()),
    concurrency_limit:
      source.concurrencyLimit.trim() === '' ? 5 : Number(source.concurrencyLimit.trim()),
    config: { endpoint: source.endpoint },
    urls: source.urls.map((row, index) => ({
      alias: row.alias,
      url: row.url,
      is_default: index === 0,
      sort: index + 1,
    })),
  };
  if (source.type === 'cloudreve') {
    payload.config.directory = source.directory;
    payload.config.auto_login = source.autoLogin ? 'true' : 'false';
  }
  if (source.type === 's3') {
    payload.config.region = source.region;
    payload.config.bucket = source.bucket;
    payload.config.path_style = source.pathStyle === 'path' ? 'true' : 'false';
  }
  if (source.type === 'acgfaka') {
    payload.config.auto_login = source.autoLogin ? 'true' : 'false';
  }
  if (source.type === 'oneimg' && source.bucketId.trim() !== '') {
    payload.config.bucket_id = source.bucketId.trim();
  }
  if (Object.keys(secrets).length > 0) payload.secrets = secrets;
  return payload;
}

/**
 * JSON 文本 -> 表单补丁. 顶层支持 config.endpoint 与 secrets.{username,password};
 * 也接受扁平 endpoint / username / password 便于手写. 仅出现未知字段时视为空.
 */
export function parsePolicyTransfer(
  raw: string,
  allowedTypes: readonly string[],
): PolicyTransferResult {
  let parsed: unknown;
  try {
    parsed = JSON.parse(raw);
  } catch (error) {
    throw new PolicyTransferError(
      'invalidJson',
      undefined,
      error instanceof Error ? error.message : undefined,
    );
  }
  if (typeof parsed !== 'object' || parsed === null || Array.isArray(parsed)) {
    throw new PolicyTransferError('notObject');
  }
  const root = parsed as Record<string, unknown>;

  const result: PolicyTransferResult = {};
  let recognized = 0;

  const name = readString(root, 'name', 'name');
  if (name !== undefined) {
    result.name = name;
    recognized += 1;
  }

  const hint = readString(root, 'hint', 'hint');
  if (hint !== undefined) {
    result.hint = hint;
    recognized += 1;
  }

  const type = readString(root, 'type', 'type');
  if (type !== undefined) {
    if (!allowedTypes.includes(type)) {
      throw new PolicyTransferError('typeUnsupported', undefined, type);
    }
    result.type = type;
    recognized += 1;
  }

  const distribution = readString(root, 'distribution', 'distribution');
  if (distribution !== undefined) {
    const matched = DISTRIBUTION_VALUES.find((value) => value === distribution);
    if (matched === undefined) throw new PolicyTransferError('field', 'distribution');
    result.distribution = matched;
    recognized += 1;
  }

  if (root.enabled !== undefined) {
    if (typeof root.enabled !== 'boolean') throw new PolicyTransferError('field', 'enabled');
    result.enabled = root.enabled;
    recognized += 1;
  }

  if (root.sort !== undefined) {
    // 历史导出可能包含顶层排序; 管理界面已改为拖拽排序, 导入时忽略.
    recognized += 1;
  }

  const pathTemplate = readString(root, 'path_template', 'path_template');
  if (pathTemplate !== undefined) {
    result.pathTemplate = pathTemplate;
    recognized += 1;
  }

  const distributionTemplate = readString(root, 'distribution_template', 'distribution_template');
  if (distributionTemplate !== undefined) {
    result.distributionTemplate = distributionTemplate;
    recognized += 1;
  }

  const conflictPolicy = readString(root, 'conflict_policy', 'conflict_policy');
  if (conflictPolicy !== undefined) {
    const matched = CONFLICT_VALUES.find((value) => value === conflictPolicy);
    if (matched === undefined) throw new PolicyTransferError('field', 'conflict_policy');
    result.conflictPolicy = matched;
    recognized += 1;
  }

  if (root.reuse_released_seq !== undefined) {
    if (typeof root.reuse_released_seq !== 'boolean') {
      throw new PolicyTransferError('field', 'reuse_released_seq');
    }
    result.reuseReleasedSeq = root.reuse_released_seq;
    recognized += 1;
  }

  if (root.max_file_size_bytes !== undefined) {
    const value = root.max_file_size_bytes;
    if (typeof value !== 'number' || !Number.isFinite(value) || value < 0) {
      throw new PolicyTransferError('field', 'max_file_size_bytes');
    }
    result.maxFileSizeBytes = Math.floor(value);
    recognized += 1;
  }

  if (root.concurrency_limit !== undefined) {
    const value = root.concurrency_limit;
    if (typeof value !== 'number' || !Number.isInteger(value) || value < 1 || value > 64) {
      throw new PolicyTransferError('field', 'concurrency_limit');
    }
    result.concurrencyLimit = value;
    recognized += 1;
  }

  let endpoint = readString(root, 'endpoint', 'endpoint');
  let region = readString(root, 'region', 'region');
  let bucket = readString(root, 'bucket', 'bucket');
  let pathStyleRaw = readString(root, 'path_style', 'path_style');
  let bucketId = readString(root, 'bucket_id', 'bucket_id');
  let directory = readString(root, 'directory', 'directory');
  let autoLogin = readString(root, 'auto_login', 'auto_login');
  const config = root.config;
  if (config !== undefined) {
    const configRecord = asObject(config, 'config');
    const configEndpoint = readString(configRecord, 'endpoint', 'config.endpoint');
    const configRegion = readString(configRecord, 'region', 'config.region');
    const configBucket = readString(configRecord, 'bucket', 'config.bucket');
    const configPathStyle = readString(configRecord, 'path_style', 'config.path_style');
    const configBucketId = readString(configRecord, 'bucket_id', 'config.bucket_id');
    const configDirectory = readString(configRecord, 'directory', 'config.directory');
    const configAutoLogin = readString(configRecord, 'auto_login', 'config.auto_login');
    if (configEndpoint !== undefined) endpoint = configEndpoint;
    if (configRegion !== undefined) region = configRegion;
    if (configBucket !== undefined) bucket = configBucket;
    if (configPathStyle !== undefined) pathStyleRaw = configPathStyle;
    if (configBucketId !== undefined) bucketId = configBucketId;
    if (configDirectory !== undefined) directory = configDirectory;
    if (configAutoLogin !== undefined) autoLogin = configAutoLogin;
  }
  if (endpoint !== undefined) {
    result.endpoint = endpoint;
    recognized += 1;
  }
  if (region !== undefined) {
    result.region = region;
    recognized += 1;
  }
  if (bucket !== undefined) {
    result.bucket = bucket;
    recognized += 1;
  }
  if (pathStyleRaw !== undefined) {
    if (pathStyleRaw !== 'true' && pathStyleRaw !== 'false') {
      throw new PolicyTransferError('field', 'config.path_style');
    }
    result.pathStyle = pathStyleRaw === 'true' ? 'path' : 'virtual';
    recognized += 1;
  }
  if (bucketId !== undefined) {
    result.bucketId = bucketId;
    recognized += 1;
  }
  if (directory !== undefined) {
    result.directory = directory;
    recognized += 1;
  }
  if (autoLogin !== undefined) {
    if (autoLogin !== 'true' && autoLogin !== 'false') {
      throw new PolicyTransferError('field', 'config.auto_login');
    }
    result.autoLogin = autoLogin === 'true';
    recognized += 1;
  }

  let username = readString(root, 'username', 'username');
  let password = readString(root, 'password', 'password');
  let token = readString(root, 'token', 'token');
  let cookie = readString(root, 'cookie', 'cookie');
  let cookieExpires = readString(root, 'cookie_expires', 'cookie_expires');
  let refreshToken = readString(root, 'refresh_token', 'refresh_token');
  let refreshExpires = readString(root, 'refresh_expires', 'refresh_expires');
  let accessExpires = readString(root, 'access_expires', 'access_expires');
  const secrets = root.secrets;
  if (secrets !== undefined) {
    const secretRecord = asObject(secrets, 'secrets');
    const secretUsername = readString(secretRecord, 'username', 'secrets.username');
    const secretPassword = readString(secretRecord, 'password', 'secrets.password');
    const secretAccessKey = readString(secretRecord, 'access_key', 'secrets.access_key');
    const secretSecretKey = readString(secretRecord, 'secret_key', 'secrets.secret_key');
    const secretToken = readString(secretRecord, 'token', 'secrets.token');
    const secretCookie = readString(secretRecord, 'cookie', 'secrets.cookie');
    const secretCookieExpires = readString(
      secretRecord,
      'cookie_expires',
      'secrets.cookie_expires',
    );
    const secretRefreshToken = readString(secretRecord, 'refresh_token', 'secrets.refresh_token');
    const secretRefreshExpires = readString(
      secretRecord,
      'refresh_expires',
      'secrets.refresh_expires',
    );
    const secretAccessExpires = readString(
      secretRecord,
      'access_expires',
      'secrets.access_expires',
    );
    if (secretUsername !== undefined) username = secretUsername;
    if (secretPassword !== undefined) password = secretPassword;
    if (secretAccessKey !== undefined) username = secretAccessKey;
    if (secretSecretKey !== undefined) password = secretSecretKey;
    if (secretToken !== undefined) token = secretToken;
    if (secretCookie !== undefined) cookie = secretCookie;
    if (secretCookieExpires !== undefined) cookieExpires = secretCookieExpires;
    if (secretRefreshToken !== undefined) refreshToken = secretRefreshToken;
    if (secretRefreshExpires !== undefined) refreshExpires = secretRefreshExpires;
    if (secretAccessExpires !== undefined) accessExpires = secretAccessExpires;
  }
  if (username !== undefined) {
    result.username = username;
    recognized += 1;
  }
  if (password !== undefined) {
    result.password = password;
    recognized += 1;
  }
  if (token !== undefined) {
    result.token = token;
    recognized += 1;
  }
  if (cookie !== undefined) {
    result.cookie = cookie;
    recognized += 1;
  }
  if (cookieExpires !== undefined) {
    result.cookieExpires = cookieExpires;
    recognized += 1;
  }
  if (refreshToken !== undefined) {
    result.cloudreveRefreshToken = refreshToken;
    recognized += 1;
  }
  if (refreshExpires !== undefined) {
    result.cloudreveRefreshExpires = refreshExpires;
    recognized += 1;
  }
  if (accessExpires !== undefined) {
    result.cloudreveAccessExpires = accessExpires;
    recognized += 1;
  }

  const urls = root.urls;
  if (urls !== undefined) {
    if (!Array.isArray(urls)) throw new PolicyTransferError('field', 'urls');
    const items = urls.map((item, index) => {
      if (typeof item === 'string') {
        return { alias: '', url: item, isDefault: false, sort: undefined, index };
      }
      const record = asObject(item, `urls[${index}]`);
      const alias = readString(record, 'alias', `urls[${index}].alias`) ?? '';
      const url = readString(record, 'url', `urls[${index}].url`);
      if (url === undefined) throw new PolicyTransferError('field', `urls[${index}].url`);
      let sort: number | undefined;
      if (record.sort !== undefined) {
        if (typeof record.sort !== 'number' || !Number.isFinite(record.sort)) {
          throw new PolicyTransferError('field', `urls[${index}].sort`);
        }
        sort = record.sort;
      }
      return { alias, url, isDefault: record.is_default === true, sort, index };
    });
    items.sort((left, right) => {
      if (left.isDefault !== right.isDefault) return left.isDefault ? -1 : 1;
      if (left.sort !== undefined && right.sort !== undefined && left.sort !== right.sort) {
        return left.sort - right.sort;
      }
      return left.index - right.index;
    });
    result.urls = items.map(({ alias, url }) => ({ alias, url }));
    recognized += 1;
  }

  if (recognized === 0) throw new PolicyTransferError('empty');
  return result;
}
