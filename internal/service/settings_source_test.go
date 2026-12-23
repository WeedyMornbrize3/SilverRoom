// internal/service/settings_source_test.go
//
// 数据源配置的默认值、保存与读取合并测试。

package service

import (
	"context"
	"testing"
)

func TestSourceSettingsDefaultsAndSave(t *testing.T) {
	db := newTestDB(t)
	svc := &SettingsService{DB: db}
	ctx := context.Background()

	got, err := svc.GetSourceSettings(ctx)
	if err != nil {
		t.Fatalf("读取默认数据源配置失败: %v", err)
	}
	if len(got) != 5 || got[0].ID != "dlsite" || got[1].ID != "steam" || got[2].ID != "vndb" ||
		got[3].ID != "bangumi" || got[4].ID != "hikarinagi" {
		t.Fatalf("默认数据源顺序不对: %+v", got)
	}
	for _, item := range got {
		if !item.Enabled || !item.Supplement {
			t.Errorf("默认应全部启用且作为补源: %+v", item)
		}
		if item.AuthNote == "" {
			t.Errorf("%s 缺少登录说明", item.ID)
		}
	}
	if got[2].DocsURL == "" {
		t.Error("VNDB 应带 API 文档链接")
	}
	if got[3].AuthKind != "oauth" || got[4].AuthKind != "oauth" {
		t.Errorf("新数据源授权类型不对: bangumi=%s hikarinagi=%s", got[3].AuthKind, got[4].AuthKind)
	}

	// 调整：Steam 排第一、VNDB 禁用且不作补源、DLsite 不作自动补源
	next := []SourceSetting{
		{ID: "steam", Enabled: true, Supplement: true, Order: 0},
		{ID: "dlsite", Enabled: true, Supplement: false, Order: 1},
		{ID: "vndb", Enabled: false, Supplement: false, Order: 2},
	}
	if err := svc.SetSourceSettings(ctx, next); err != nil {
		t.Fatalf("保存数据源配置失败: %v", err)
	}
	saved, err := svc.GetSourceSettings(ctx)
	if err != nil {
		t.Fatalf("重读数据源配置失败: %v", err)
	}
	if saved[0].ID != "steam" || saved[0].Order != 0 {
		t.Errorf("顺序未保存: %+v", saved)
	}
	if saved[1].ID != "dlsite" || saved[1].Supplement {
		t.Errorf("DLsite 补源开关未保存: %+v", saved[1])
	}
	if saved[2].ID != "vndb" || saved[2].Enabled || saved[2].Supplement {
		t.Errorf("VNDB 禁用状态未保存: %+v", saved[2])
	}
	// 不可变元数据仍来自注册表
	if saved[0].Label != "Steam" {
		t.Errorf("Label 应来自注册表: %+v", saved[0])
	}
}

func TestSettingsGetSetRoundTrip(t *testing.T) {
	db := newTestDB(t)
	svc := &SettingsService{DB: db}
	ctx := context.Background()
	if err := svc.Set(ctx, "ui.theme", `{"mode":"dark"}`); err != nil {
		t.Fatalf("写入设置失败: %v", err)
	}
	got, err := svc.Get(ctx, "ui.theme")
	if err != nil || got != `{"mode":"dark"}` {
		t.Fatalf("读取设置 = %q, %v", got, err)
	}
	all, err := svc.GetAll(ctx)
	if err != nil || all["ui.theme"] != `{"mode":"dark"}` {
		t.Fatalf("GetAll = %v, %v", all, err)
	}
	missing, err := svc.Get(ctx, "no.such.key")
	if err != nil || missing != "" {
		t.Fatalf("不存在的键应返回空串: %q, %v", missing, err)
	}
}
