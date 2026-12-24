// internal/service/plugin/storage.go
//
// 插件数据存储：<数据目录>/plugin-data/<plugin-id>.json，单个 JSON 对象。
// ctx.storage.get/set/remove 经前端转发到这里；按插件 id 隔离，写入走临时文件 + rename 原子落盘。

package plugin

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ensureStoragePlugin 校验插件 id 并确认插件目录存在（防止对不存在的 id 任意落盘）。
func (s *PluginService) ensureStoragePlugin(id string) error {
	if err := validatePluginID(id); err != nil {
		return err
	}
	pluginsDir, err := s.pluginsDir()
	if err != nil {
		return err
	}
	info, err := os.Stat(filepath.Join(pluginsDir, id))
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("插件 %q 不存在", id)
		}
		return fmt.Errorf("读取插件目录失败: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("插件 %q 不是目录", id)
	}
	return nil
}

// dataFilePath 返回某插件的数据文件路径。
func (s *PluginService) dataFilePath(id string) (string, error) {
	dataDir, err := s.pluginDataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dataDir, id+".json"), nil
}

// readPluginData 读取插件数据对象；文件不存在返回空对象。
func (s *PluginService) readPluginData(id string) (map[string]json.RawMessage, error) {
	path, err := s.dataFilePath(id)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]json.RawMessage{}, nil
		}
		return nil, fmt.Errorf("读取插件数据失败: %w", err)
	}
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" {
		return map[string]json.RawMessage{}, nil
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(data, &object); err != nil {
		return nil, fmt.Errorf("插件数据文件不是合法 JSON 对象: %w", err)
	}
	if object == nil {
		object = map[string]json.RawMessage{}
	}
	return object, nil
}

// writePluginData 把插件数据对象原子写入文件（临时文件 + rename）。
func (s *PluginService) writePluginData(id string, object map[string]json.RawMessage) error {
	path, err := s.dataFilePath(id)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("创建插件数据目录失败: %w", err)
	}
	blob, err := json.MarshalIndent(object, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化插件数据失败: %w", err)
	}
	temp, err := os.CreateTemp(dir, fmt.Sprintf(".%s-*.tmp", id))
	if err != nil {
		return fmt.Errorf("创建临时文件失败: %w", err)
	}
	tempName := temp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tempName)
		}
	}()
	if _, err := temp.Write(blob); err != nil {
		_ = temp.Close()
		return fmt.Errorf("写入插件数据失败: %w", err)
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return fmt.Errorf("同步插件数据失败: %w", err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("关闭插件数据文件失败: %w", err)
	}
	if err := os.Rename(tempName, path); err != nil {
		return fmt.Errorf("替换插件数据文件失败: %w", err)
	}
	cleanup = false
	return nil
}

// removeDataFile 删除插件数据文件（不存在时忽略）。
func (s *PluginService) removeDataFile(id string) error {
	path, err := s.dataFilePath(id)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("删除插件数据失败: %w", err)
	}
	return nil
}

// StorageGet 读取插件数据里的一个键，返回原始 JSON 文本；不存在返回空串。
func (s *PluginService) StorageGet(id, key string) (string, error) {
	if err := s.ensureStoragePlugin(id); err != nil {
		return "", err
	}
	if strings.TrimSpace(key) == "" {
		return "", errors.New("storage key 不能为空")
	}
	s.storageMu.Lock()
	defer s.storageMu.Unlock()
	object, err := s.readPluginData(id)
	if err != nil {
		return "", err
	}
	raw, ok := object[key]
	if !ok {
		return "", nil
	}
	return string(raw), nil
}

// StorageSet 写入插件数据里的一个键；valueJSON 必须是合法 JSON 文本。
func (s *PluginService) StorageSet(id, key, valueJSON string) error {
	if err := s.ensureStoragePlugin(id); err != nil {
		return err
	}
	if strings.TrimSpace(key) == "" {
		return errors.New("storage key 不能为空")
	}
	if !json.Valid([]byte(valueJSON)) {
		return errors.New("storage 值必须是合法 JSON")
	}
	s.storageMu.Lock()
	defer s.storageMu.Unlock()
	object, err := s.readPluginData(id)
	if err != nil {
		return err
	}
	object[key] = json.RawMessage(append([]byte(nil), []byte(valueJSON)...))
	return s.writePluginData(id, object)
}

// StorageRemove 删除插件数据里的一个键（不存在时什么也不做）。
func (s *PluginService) StorageRemove(id, key string) error {
	if err := s.ensureStoragePlugin(id); err != nil {
		return err
	}
	if strings.TrimSpace(key) == "" {
		return errors.New("storage key 不能为空")
	}
	s.storageMu.Lock()
	defer s.storageMu.Unlock()
	object, err := s.readPluginData(id)
	if err != nil {
		return err
	}
	if _, exists := object[key]; !exists {
		return nil
	}
	delete(object, key)
	return s.writePluginData(id, object)
}
