// internal/service/scan/steam_resolve.go
//
// 「按 appid 找本机 Steam 游戏的安装文件夹」与「按英文游戏名匹配 common 下的文件夹」。
//
// Steam 没有 Web API 能给出本机安装目录：Steamworks SDK 的
// ISteamApps::GetAppInstallDir 只能在自己的 Steam 游戏进程里调，不适合本应用。
// 通用做法与 scan 包已有扫描逻辑一致：
//  1. 注册表找 Steam 安装目录（steam_windows.go）；
//  2. 顺着 libraryfolders.vdf 拿到所有库根；
//  3. 读 `<库>\steamapps\appmanifest_<appid>.acf` 里的 `installdir`，
//     拼成 `<库>\steamapps\common\<installdir>`。
//
// 兜底：有些条目 manifest 读不到/目录名与商店名不同，调用方可以先用 Steam 商店
// 接口拿英文名，再用 FindSteamCommonFolderByName 在所有 common 目录里匹配。
package scan

import (
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

// ResolveSteamAppFolder 按 appid 找本机已安装的 Steam 游戏安装目录（绝对路径）。
//
// 只返回**真实存在**的目录；appid 非法 / 没装 Steam / 找不到 manifest / 目录不在都
// 返回 false（不是错误 —— 调用方据此走英文名匹配或提示用户）。
func ResolveSteamAppFolder(appID string) (string, bool) {
	appID = strings.TrimSpace(appID)
	if appID == "" || !isDigits(appID) {
		return "", false
	}
	for _, steamRoot := range steamInstallRoots() {
		for _, libraryRoot := range steamLibraryRoots(steamRoot) {
			manifestPath := filepath.Join(libraryRoot, "steamapps", "appmanifest_"+appID+".acf")
			app, ok := readSteamAppManifest(manifestPath, steamRoot, libraryRoot)
			if !ok {
				continue
			}
			if info, err := os.Stat(app.FolderPath); err == nil && info.IsDir() {
				return filepath.Clean(app.FolderPath), true
			}
		}
	}
	return "", false
}

// FindSteamCommonFolderByName 按游戏名（通常是 Steam 商店接口拿到的英文名）
// 在全部 Steam 库的 `steamapps\common` 下匹配一级文件夹。
//
// 匹配顺序：
//  1. 去空白后完全相等（忽略大小写）；
//  2. 归一化后相等（只保留字母/数字并转小写）——例如商店英文名 "R.E.P.O." 对应
//     common 下的 "REPO"，或带标点的名字与文件夹名对不上符号。
//
// 只匹配真实存在的目录；没有命中返回 false。
func FindSteamCommonFolderByName(name string) (string, bool) {
	want := strings.TrimSpace(name)
	if want == "" {
		return "", false
	}
	wantLower := strings.ToLower(want)
	wantNorm := normalizeFolderToken(want)

	for _, steamRoot := range steamInstallRoots() {
		for _, commonDir := range steamCommonDirs(steamRoot) {
			entries, err := os.ReadDir(commonDir)
			if err != nil {
				continue
			}
			// 先精确忽略大小写；同一层里如果存在归一化匹配，也记下作为第二优先候选。
			normalizedHit := ""
			for _, entry := range entries {
				if !entry.IsDir() {
					continue
				}
				entryName := entry.Name()
				if strings.ToLower(strings.TrimSpace(entryName)) == wantLower {
					full := filepath.Join(commonDir, entryName)
					if info, err := os.Stat(full); err == nil && info.IsDir() {
						return filepath.Clean(full), true
					}
				}
				if normalizedHit == "" && wantNorm != "" && normalizeFolderToken(entryName) == wantNorm {
					full := filepath.Join(commonDir, entryName)
					if info, err := os.Stat(full); err == nil && info.IsDir() {
						normalizedHit = filepath.Clean(full)
					}
				}
			}
			if normalizedHit != "" {
				return normalizedHit, true
			}
		}
	}
	return "", false
}

// normalizeFolderToken 只保留字母与数字并转小写，用来兜底匹配带符号/空格的文件夹名。
func normalizeFolderToken(value string) string {
	var b strings.Builder
	for _, r := range value {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}
