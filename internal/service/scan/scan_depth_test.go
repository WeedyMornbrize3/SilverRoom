// internal/service/scan/scan_depth_test.go
// 子文件夹级数可控的扫描测试（2026-12-18）：严格第 N 层、无限递归、碰底报错。
package scan

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

// depthTree 建一棵三级树：
//
//	root/Alpha/game.exe              （一级有 exe）
//	root/Group/Inner/deep.exe        （二级有 exe）
//	root/Group/Sub/Deepest/final.exe （三级有 exe）
func depthTree(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "Alpha", "game.exe"), "alpha")
	writeFile(t, filepath.Join(root, "Group", "Inner", "deep.exe"), "deep")
	writeFile(t, filepath.Join(root, "Group", "Sub", "Deepest", "final.exe"), "final")
	mkdirAll(t, filepath.Join(root, "Group", "Empty"))
	return root
}

func TestScanExecutablesAtDepthStrict(t *testing.T) {
	root := depthTree(t)
	s := &ScanService{}

	one, err := s.ScanExecutablesAtDepth(context.Background(), root, 1)
	if err != nil {
		t.Fatalf("一级扫描失败: %v", err)
	}
	if len(one.Folders) != 1 || one.Folders[0].FolderName != "Alpha" {
		t.Fatalf("一级结果不对: %+v", one.Folders)
	}

	two, err := s.ScanExecutablesAtDepth(context.Background(), root, 2)
	if err != nil {
		t.Fatalf("二级扫描失败: %v", err)
	}
	if len(two.Folders) != 1 || two.Folders[0].FolderName != "Inner" {
		t.Fatalf("二级结果不对（应严格取第二层，Alpha 的 exe 不算）: %+v", two.Folders)
	}

	three, err := s.ScanExecutablesAtDepth(context.Background(), root, 3)
	if err != nil {
		t.Fatalf("三级扫描失败: %v", err)
	}
	if len(three.Folders) != 1 || three.Folders[0].FolderName != "Deepest" {
		t.Fatalf("三级结果不对: %+v", three.Folders)
	}
}

func TestScanExecutablesAtDepthRecursive(t *testing.T) {
	root := depthTree(t)
	result, err := (&ScanService{}).ScanExecutablesAtDepth(context.Background(), root, 0)
	if err != nil {
		t.Fatalf("无限递归扫描失败: %v", err)
	}
	if len(result.Folders) != 3 {
		t.Fatalf("递归结果应有 3 个含 exe 的文件夹，实际 %d：%+v", len(result.Folders), result.Folders)
	}
	names := make([]string, 0, len(result.Folders))
	for _, folder := range result.Folders {
		names = append(names, folder.FolderName)
	}
	want := []string{"Alpha", "Inner", "Deepest"}
	for i, name := range want {
		if names[i] != name {
			t.Fatalf("递归结果[%d] = %q，期望 %q（按路径排序）", i, names[i], name)
		}
	}
}

func TestScanAtDepthHitsBottom(t *testing.T) {
	root := depthTree(t)
	s := &ScanService{}
	if _, err := s.ScanExecutablesAtDepth(context.Background(), root, 9); err == nil ||
		!strings.Contains(err.Error(), "超过目录最大深度") {
		t.Fatalf("exe 层数碰底应报错，实际 %v", err)
	}
	if _, err := s.ScanSubfoldersAtDepth(context.Background(), root, 9); err == nil ||
		!strings.Contains(err.Error(), "超过目录最大深度") {
		t.Fatalf("文件夹层数碰底应报错，实际 %v", err)
	}
}

func TestScanSubfoldersAtDepth(t *testing.T) {
	root := depthTree(t)
	s := &ScanService{}
	two, err := s.ScanSubfoldersAtDepth(context.Background(), root, 2)
	if err != nil {
		t.Fatalf("二级文件夹扫描失败: %v", err)
	}
	// 第二层：Group/Inner、Group/Sub、Group/Empty（Alpha 在第一层，不算）
	if len(two) != 3 {
		t.Fatalf("第二层文件夹数 = %d，期望 3：%+v", len(two), two)
	}
	for _, folder := range two {
		if folder.Name == "Alpha" {
			t.Fatal("严格按层时不应返回第一层的 Alpha")
		}
	}
	all, err := s.ScanSubfoldersAtDepth(context.Background(), root, 0)
	if err != nil {
		t.Fatalf("递归文件夹扫描失败: %v", err)
	}
	if len(all) < 6 {
		t.Fatalf("递归文件夹数 = %d，期望至少 6：%+v", len(all), all)
	}
}
