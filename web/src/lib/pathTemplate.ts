/** 魔法路径中除 {ext} 外的变量, 模板至少需要包含一个. */
export const PATH_TEMPLATE_VARIABLE_RE = /\{(?:md5|sha256|sha512)(?::\d+)?\}|\{(?:seq|uuid)\}/;

/** 分发路径可用的生成变量 (新增 policy_id 与 storage_path). */
export const DISTRIBUTION_TEMPLATE_VARIABLE_RE =
  /\{(?:md5|sha256|sha512)(?::\d+)?\}|\{(?:seq|uuid|storage_path)\}/;

/** 魔法路径模板必须以扩展名变量结尾. */
export const PATH_TEMPLATE_EXT_SUFFIX = '.{ext}';
