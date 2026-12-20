// internal/service/getMeta/steam_tag_filter.go
//
// #60（2026-12-20 用户口径）：Steam 源标签里有「完全支持控制器 / Steam 云 /
// Steam 成就 / 家庭共享」这类商店功能标签，与游戏本身的内容无关，入库前过滤掉。
// 同时屏蔽 GetItems 返回的 `#category_*` 内部标签。
package getmeta

import "strings"

// steamIrrelevantTags 是 Steam 平台功能 / 技术 / 无障碍类标签（中文 schinese 名 + 英文名）。
// 键统一为小写去空白后的形式。
var steamIrrelevantTags = map[string]struct{}{
	// 控制器 / 输入设备
	"控制器支持": {}, "完全支持控制器": {}, "部分支持控制器": {}, "不支持控制器": {},
	"dualshock 控制器支持": {}, "dualsense 控制器支持": {}, "xbox 控制器支持": {},
	"controller support": {}, "full controller support": {}, "partial controller support": {},
	"dualshock controller support": {}, "dualsense controller support": {}, "xbox controller support": {},
	// Steam 平台功能
	"steam 云": {}, "steam cloud": {},
	"steam 成就": {}, "steam achievements": {},
	"steam 集换式卡牌": {}, "steam trading cards": {},
	"steam 创意工坊": {}, "steam workshop": {},
	"steam 排行榜": {}, "steam leaderboards": {},
	"家庭共享": {}, "family sharing": {},
	"远程同乐": {}, "remote play together": {},
	"远程畅玩": {}, "remote play on phone": {}, "remote play on tablet": {}, "remote play on tv": {},
	"steamvr": {}, "steamvr 支持": {}, "vr 支持": {}, "vr supported": {}, "需要 vr": {}, "vr only": {},
	"steam deck 已验证": {}, "steam deck 可玩": {}, "steam deck playable": {}, "steam deck verified": {},
	// 无障碍 / 显示 / 音频等技术标签
	"视角舒适度": {}, "可选颜色": {}, "颜色替代": {}, "自定义音量控制": {}, "可以仅用键盘": {},
	"无需应对快速反应事件": {}, "立体声": {}, "环绕声": {}, "字幕": {}, "可调整文字大小": {},
	"旁白": {}, "可调节音量": {}, "自定义音量": {},
	// 商店状态 / 内购
	"抢先体验": {}, "early access": {}, "应用内购买": {}, "in-app purchases": {},
}

// IsIrrelevantSteamTag 判断一个 Steam 标签是否属于「与游戏本身无关」的商店/技术标签。
func IsIrrelevantSteamTag(raw string) bool {
	key := strings.ToLower(strings.TrimSpace(raw))
	if key == "" {
		return true
	}
	if strings.HasPrefix(key, "#category_") {
		return true
	}
	_, bad := steamIrrelevantTags[key]
	return bad
}

// isIrrelevantSteamTag 包内短名（getFromSteam / steam_browse 调用）。
func isIrrelevantSteamTag(raw string) bool {
	return IsIrrelevantSteamTag(raw)
}
