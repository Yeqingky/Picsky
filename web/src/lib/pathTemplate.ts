/** 魔法路径中除 {ext} 外的变量, 模板至少需要包含一个. */
export const PATH_TEMPLATE_VARIABLE_RE = /\{(?:md5|sha256|sha512)(?::\d+)?\}|\{(?:seq|uuid)\}/;

/** 魔法路径模板必须以扩展名变量结尾. */
export const PATH_TEMPLATE_EXT_SUFFIX = '.{ext}';
