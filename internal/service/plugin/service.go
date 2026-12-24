// internal/service/plugin/service.go
//
// PluginService：插件目录扫描与校验、启停状态与权限撤销（存 app_settings 的 plugins.state）、
// 入口/样式读取、卸载与 plugin-data 目录管理。契约见 doc/plugin-interface.md。
//
// 数据目录口径与 SilverRoomDB.db / covers/ 一致：进程当前工作目录（相对路径解析）。
// 插件包目录：<数据目录>/plugins/<plugin-id>/；插件数据：<数据目录>/plugin-data/<plugin-id>.json。

package plugin

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"SilverRoom/internal/applog"
	"SilverRoom/internal/database"
)

const (
	// stateSettingKey 是插件启停与权限撤销状态在 app_settings 里的键。
	stateSettingKey = "plugins.state"
	// maxBundleEntryBytes 是入口脚本 / 样式文件的大小上限（防止误把巨大文件打进插件包）。
	maxBundleEntryBytes = 8 << 20
	maxBundleStyleBytes = 1 << 20
	maxIconBytes        = 512 << 10
	// settingsTimeout 是读写 app_settings 的超时。
	settingsTimeout = 5 * time.Second
)

// PluginService 是暴露给前端的插件服务。
type PluginService struct {
	DB *database.SQLiteService
	// BaseDir 是数据目录；空 = 当前工作目录（与 SilverRoomDB.db / covers/ 同级）。测试可注入临时目录。
	BaseDir string

	stateMu   sync.Mutex
	storageMu sync.Mutex
}

// HostInfo 是宿主版本与插件目录信息（host.info 动作与设置页展示用）。
type HostInfo struct {
	APIVersion    string `json:"apiVersion"`
	AppVersion    string `json:"appVersion"`
	PluginsDir    string `json:"pluginsDir"`
	PluginDataDir string `json:"pluginDataDir"`
}

// Bundle 是插件入口脚本与样式文件内容（前端用 Blob URL / 动态 import 加载）。
type Bundle struct {
	Entry string `json:"entry"`
	Style string `json:"style"`
}

// Descriptor 是一个插件的发现结果：校验失败时 Error 非空，Manifest 可能为空。
type Descriptor struct {
	ID                 string    `json:"id"`
	Dir                string    `json:"dir"`
	Manifest           *Manifest `json:"manifest,omitempty"`
	IconDataURL        string    `json:"iconDataUrl,omitempty"`
	Enabled            bool      `json:"enabled"`
	RevokedPermissions []string  `json:"revokedPermissions"`
	Error              string    `json:"error,omitempty"`
}

// pluginStateEntry 是持久化的单个插件状态。
type pluginStateEntry struct {
	Enabled            bool     `json:"enabled"`
	RevokedPermissions []string `json:"revokedPermissions,omitempty"`
}

// pluginState 是 app_settings 里 plugins.state 的整体形状。
type pluginState map[string]pluginStateEntry

// ===== 目录 =====

// dataDir 返回数据目录（BaseDir 为空时用当前工作目录）。
func (s *PluginService) dataDir() (string, error) {
	if s != nil && strings.TrimSpace(s.BaseDir) != "" {
		return filepath.Abs(s.BaseDir)
	}
	wd, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("读取当前目录失败: %w", err)
	}
	return wd, nil
}

// pluginsDir 返回插件包目录。
func (s *PluginService) pluginsDir() (string, error) {
	base, err := s.dataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "plugins"), nil
}

// pluginDataDir 返回插件数据目录。
func (s *PluginService) pluginDataDir() (string, error) {
	base, err := s.dataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "plugin-data"), nil
}

// HostInfo 返回宿主版本与插件目录信息（无需权限）。
func (s *PluginService) HostInfo() (HostInfo, error) {
	pluginsDir, err := s.pluginsDir()
	if err != nil {
		return HostInfo{}, err
	}
	pluginDataDir, err := s.pluginDataDir()
	if err != nil {
		return HostInfo{}, err
	}
	return HostInfo{
		APIVersion:    APIVersion,
		AppVersion:    AppVersion,
		PluginsDir:    pluginsDir,
		PluginDataDir: pluginDataDir,
	}, nil
}

// OpenPluginsDir 在系统文件管理器里打开插件目录（不存在时自动创建）。
func (s *PluginService) OpenPluginsDir() error {
	pluginsDir, err := s.pluginsDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(pluginsDir, 0o755); err != nil {
		return fmt.Errorf("创建插件目录失败: %w", err)
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("explorer", pluginsDir)
	case "darwin":
		cmd = exec.Command("open", pluginsDir)
	default:
		cmd = exec.Command("xdg-open", pluginsDir)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("打开插件目录失败: %w", err)
	}
	// 不等待子进程（资源管理器/文件管理器会自行退出），回收子进程避免僵尸。
	go func() { _ = cmd.Wait() }()
	return nil
}

// ===== 状态读写 =====

// loadState 读取插件状态；db 为空或内容损坏时返回空状态（不阻断插件列表）。
func (s *PluginService) loadState() pluginState {
	if s == nil || s.DB == nil {
		return pluginState{}
	}
	ctx, cancel := context.WithTimeout(context.Background(), settingsTimeout)
	defer cancel()
	raw, err := s.DB.GetSetting(ctx, stateSettingKey)
	if err != nil || strings.TrimSpace(raw) == "" {
		return pluginState{}
	}
	var state pluginState
	if err := json.Unmarshal([]byte(raw), &state); err != nil {
		return pluginState{}
	}
	if state == nil {
		state = pluginState{}
	}
	return state
}

// saveState 把插件状态写回 app_settings。
func (s *PluginService) saveState(state pluginState) error {
	if s == nil || s.DB == nil {
		return errors.New("数据库未就绪")
	}
	blob, err := json.Marshal(state)
	if err != nil {
		return fmt.Errorf("序列化插件状态失败: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), settingsTimeout)
	defer cancel()
	if err := s.DB.SetSetting(ctx, stateSettingKey, string(blob)); err != nil {
		return fmt.Errorf("保存插件状态失败: %w", err)
	}
	return nil
}

// ===== 发现与校验 =====

// List 扫描插件目录并返回全部插件（含校验失败项）；按 id 排序，不因单个插件损坏而失败。
func (s *PluginService) List() ([]Descriptor, error) {
	pluginsDir, err := s.pluginsDir()
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(pluginsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return []Descriptor{}, nil
		}
		return nil, fmt.Errorf("读取插件目录失败: %w", err)
	}
	state := s.loadState()
	out := make([]Descriptor, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		out = append(out, s.readDescriptor(name, filepath.Join(pluginsDir, name), state))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// readDescriptor 读取并校验一个插件目录。
func (s *PluginService) readDescriptor(dirName, pluginDir string, state pluginState) Descriptor {
	descriptor := Descriptor{ID: dirName, Dir: pluginDir}
	stored := state[dirName]
	descriptor.Enabled = stored.Enabled
	descriptor.RevokedPermissions = append([]string(nil), stored.RevokedPermissions...)

	manifestData, err := os.ReadFile(filepath.Join(pluginDir, "manifest.json"))
	if err != nil {
		if os.IsNotExist(err) {
			descriptor.Error = "缺少 manifest.json"
		} else {
			descriptor.Error = fmt.Sprintf("读取 manifest.json 失败: %v", err)
		}
		return descriptor
	}
	manifest, err := parseManifest(manifestData)
	if err != nil {
		descriptor.Error = err.Error()
		return descriptor
	}
	if err := validateManifest(manifest, pluginDir); err != nil {
		descriptor.Error = err.Error()
		descriptor.Manifest = manifest
		return descriptor
	}
	if manifest.ID != dirName {
		descriptor.Error = fmt.Sprintf("目录名 %q 与 manifest.id %q 不一致", dirName, manifest.ID)
		descriptor.Manifest = manifest
		return descriptor
	}
	descriptor.Manifest = manifest
	if manifest.Icon != "" {
		descriptor.IconDataURL = readIconDataURL(pluginDir, manifest.Icon)
	}
	return descriptor
}

// readIconDataURL 读取插件图标并转为 data URL；读取失败或过大返回空串（不阻断加载）。
func readIconDataURL(pluginDir, icon string) string {
	full, err := resolveInside(pluginDir, icon)
	if err != nil {
		return ""
	}
	info, err := os.Stat(full)
	if err != nil || info.IsDir() || info.Size() > maxIconBytes {
		return ""
	}
	data, err := os.ReadFile(full)
	if err != nil {
		return ""
	}
	mime := "application/octet-stream"
	switch strings.ToLower(filepath.Ext(full)) {
	case ".png":
		mime = "image/png"
	case ".jpg", ".jpeg":
		mime = "image/jpeg"
	case ".webp":
		mime = "image/webp"
	case ".gif":
		mime = "image/gif"
	case ".svg":
		mime = "image/svg+xml"
	case ".ico":
		mime = "image/x-icon"
	}
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data)
}

// readValidManifest 读取并校验指定 id 的插件，返回 manifest 与插件目录。
func (s *PluginService) readValidManifest(id string) (*Manifest, string, error) {
	if err := validatePluginID(id); err != nil {
		return nil, "", err
	}
	pluginsDir, err := s.pluginsDir()
	if err != nil {
		return nil, "", err
	}
	pluginDir := filepath.Join(pluginsDir, id)
	info, err := os.Stat(pluginDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, "", fmt.Errorf("插件 %q 不存在", id)
		}
		return nil, "", fmt.Errorf("读取插件目录失败: %w", err)
	}
	if !info.IsDir() {
		return nil, "", fmt.Errorf("插件 %q 不是目录", id)
	}
	manifestData, err := os.ReadFile(filepath.Join(pluginDir, "manifest.json"))
	if err != nil {
		return nil, "", fmt.Errorf("读取插件 %q 的 manifest.json 失败: %w", id, err)
	}
	manifest, err := parseManifest(manifestData)
	if err != nil {
		return nil, "", err
	}
	if err := validateManifest(manifest, pluginDir); err != nil {
		return nil, "", err
	}
	if manifest.ID != id {
		return nil, "", fmt.Errorf("目录名 %q 与 manifest.id %q 不一致", id, manifest.ID)
	}
	return manifest, pluginDir, nil
}

// ===== 入口读取 =====

// GetBundle 返回插件入口脚本与样式文件内容（前端加载时调用）。
func (s *PluginService) GetBundle(id string) (Bundle, error) {
	manifest, pluginDir, err := s.readValidManifest(id)
	if err != nil {
		return Bundle{}, err
	}
	entryPath, err := resolveInside(pluginDir, manifest.Entry)
	if err != nil {
		return Bundle{}, fmt.Errorf("entry 路径不合法: %w", err)
	}
	entry, err := readLimitedFile(entryPath, maxBundleEntryBytes, "entry")
	if err != nil {
		return Bundle{}, err
	}
	bundle := Bundle{Entry: string(entry)}
	if manifest.Style != "" {
		stylePath, err := resolveInside(pluginDir, manifest.Style)
		if err != nil {
			return Bundle{}, fmt.Errorf("style 路径不合法: %w", err)
		}
		style, err := readLimitedFile(stylePath, maxBundleStyleBytes, "style")
		if err != nil {
			return Bundle{}, err
		}
		bundle.Style = string(style)
	}
	return bundle, nil
}

// readLimitedFile 读取文件并检查大小上限。
func readLimitedFile(path string, maxBytes int64, label string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("读取 %s 文件失败: %w", label, err)
	}
	if info.IsDir() {
		return nil, fmt.Errorf("%s 路径是目录，不是文件", label)
	}
	if info.Size() > maxBytes {
		return nil, fmt.Errorf("%s 文件超过 %d 字节上限", label, maxBytes)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取 %s 文件失败: %w", label, err)
	}
	return data, nil
}

// ===== 启停 / 权限 / 卸载 =====

// SetEnabled 启用或禁用插件（启用前要求 manifest 校验通过）。
func (s *PluginService) SetEnabled(id string, enabled bool) error {
	if enabled {
		if _, _, err := s.readValidManifest(id); err != nil {
			return err
		}
	} else {
		if err := validatePluginID(id); err != nil {
			return err
		}
		if _, err := s.pluginsDir(); err != nil {
			return err
		}
	}
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	state := s.loadState()
	item := state[id]
	item.Enabled = enabled
	state[id] = item
	if err := s.saveState(state); err != nil {
		return err
	}
	if enabled {
		applog.Info("plugin", "启用插件: %s", id)
	} else {
		applog.Info("plugin", "禁用插件: %s", id)
	}
	return nil
}

// SetPermission 撤销 / 恢复插件已声明的某项权限（存 revoked 列表）。
func (s *PluginService) SetPermission(id, permission string, granted bool) error {
	manifest, _, err := s.readValidManifest(id)
	if err != nil {
		return err
	}
	permission = strings.TrimSpace(permission)
	if !validPermission(permission) {
		return fmt.Errorf("未知权限 %q", permission)
	}
	if !hasPermission(manifest, permission) {
		return fmt.Errorf("插件 %q 未声明权限 %q", id, permission)
	}
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	state := s.loadState()
	item := state[id]
	revoked := make([]string, 0, len(item.RevokedPermissions)+1)
	for _, existing := range item.RevokedPermissions {
		if existing != permission {
			revoked = append(revoked, existing)
		}
	}
	if !granted {
		revoked = append(revoked, permission)
	}
	item.RevokedPermissions = revoked
	state[id] = item
	if err := s.saveState(state); err != nil {
		return err
	}
	applog.Info("plugin", "插件权限变更: %s %s granted=%v", id, permission, granted)
	return nil
}

// Uninstall 卸载插件：删除插件目录、插件数据文件与状态记录。
func (s *PluginService) Uninstall(id string) error {
	if err := validatePluginID(id); err != nil {
		return err
	}
	pluginsDir, err := s.pluginsDir()
	if err != nil {
		return err
	}
	pluginDir := filepath.Join(pluginsDir, id)
	if _, err := os.Stat(pluginDir); err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("插件 %q 不存在", id)
		}
		return fmt.Errorf("读取插件目录失败: %w", err)
	}
	if err := os.RemoveAll(pluginDir); err != nil {
		return fmt.Errorf("删除插件目录失败: %w", err)
	}
	if err := s.removeDataFile(id); err != nil {
		return err
	}
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	state := s.loadState()
	if _, exists := state[id]; exists {
		delete(state, id)
		if err := s.saveState(state); err != nil {
			return err
		}
	}
	applog.Info("plugin", "卸载插件: %s", id)
	return nil
}

// permissionRevoked 判断权限是否被用户撤销（读 app_settings 状态）。
func (s *PluginService) permissionRevoked(id, permission string) bool {
	state := s.loadState()
	for _, item := range state[id].RevokedPermissions {
		if item == permission {
			return true
		}
	}
	return false
}
