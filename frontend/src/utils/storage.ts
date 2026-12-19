// frontend/src/utils/storage.ts
// localStorage 统一封装（2026-12-19 整理）：
//   · 所有读写都兜住异常（隐私模式 / 配额满 / DevTools 改坏的脏数据），坏数据一律回落到调用方给的 fallback；
//   · JSON 读写统一序列化/解析，调用方可用 validate 把 unknown 收敛成具体类型；
//   · 键名仍由调用方定义，本模块不维护全局键表 —— 各 store 的键与语义留在各自文件里更清楚。
//
// 约定：读取函数永远不抛错；写入函数返回是否成功，失败静默（持久化只是便利，不该打断功能）。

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
