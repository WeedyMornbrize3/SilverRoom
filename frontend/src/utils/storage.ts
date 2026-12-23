// frontend/src/utils/storage.ts
// localStorage 统一封装：读写兜住异常（坏数据回落 fallback），JSON 统一序列化/解析，键名由调用方定义。
// 约定：读取永不抛错；写入返回是否成功（失败静默）；关联：frontend/src/components/todo/TodoInput.vue 草稿、frontend/src/stores/App.ts 设置。

/** 读原始字符串；键不存在或读取异常时返回 fallback（默认 ''） */
export function readStorageString(key: string, fallback = ''): string {
  try {
    const value = localStorage.getItem(key)
    return value === null ? fallback : value
  } catch {
    return fallback
  }
}

/** 写字符串；返回是否写入成功 */
export function writeStorageString(key: string, value: string): boolean {
  try {
    localStorage.setItem(key, value)
    return true
  } catch {
    return false
  }
}

/** 读布尔（约定存 'true' / 'false'）；键不存在时返回 fallback */
export function readStorageBool(key: string, fallback: boolean): boolean {
  const raw = readStorageString(key, '')
  if (raw === '') return fallback
  return raw === 'true'
}

/** 写布尔 */
export function writeStorageBool(key: string, value: boolean): boolean {
  return writeStorageString(key, String(value))
}

/** 读 JSON；解析失败 / validate 返回 undefined / 读取异常时返回 fallback */
export function readStorageJson<T>(
  key: string,
  fallback: T,
  validate?: (value: unknown) => T | undefined,
): T {
  const raw = readStorageString(key, '')
  if (raw === '') return fallback
  let parsed: unknown
  try {
    parsed = JSON.parse(raw)
  } catch {
    return fallback
  }
  if (!validate) return parsed as T
  try {
    const valid = validate(parsed)
    return valid === undefined ? fallback : valid
  } catch {
    return fallback
  }
}

/** 写 JSON；返回是否写入成功 */
export function writeStorageJson(key: string, value: unknown): boolean {
  try {
    localStorage.setItem(key, JSON.stringify(value))
    return true
  } catch {
    return false
  }
}

/** 删除键（键不存在也不报错） */
export function removeStorage(key: string): void {
  try {
    localStorage.removeItem(key)
  } catch {
    // 忽略：删除失败不影响内存中的状态
  }
}
