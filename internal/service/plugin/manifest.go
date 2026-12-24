// internal/service/plugin/manifest.go
//
// 插件 manifest（schemaVersion 1）的数据结构与校验：id 规则、权限全集、引擎版本兼容、
// 贡献项字段与文件路径安全。契约以 doc/plugin-interface.md 为准，未知字段与未知贡献键忽略。

package plugin

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Manifest 是 manifest.json 的完整结构。
type Manifest struct {
	SchemaVersion int         `json:"schemaVersion"`
	ID            string      `json:"id"`
	Name          string      `json:"name"`
	Version       string      `json:"version"`
	Description   string      `json:"description"`
	Author        string      `json:"author"`
	Icon          string      `json:"icon"`
	Entry         string      `json:"entry"`
	Style         string      `json:"style"`
	Engines       Engines     `json:"engines"`
	Permissions   []string    `json:"permissions"`
	Network       NetworkSpec `json:"network"`
	Contributes   Contributes `json:"contributes"`
}

// Engines 声明插件兼容的宿主版本范围（语义化版本范围）。
type Engines struct {
	SilverRoom string `json:"silverroom"`
}

// NetworkSpec 是 network 权限的域名白名单；支持 *.example.com 形式（允许子域）。
type NetworkSpec struct {
	Hosts []string `json:"hosts"`
}

// Contributes 是插件声明的全部扩展点贡献项。
type Contributes struct {
	Pages            []PageContribution            `json:"pages"`
	HomeWidgets      []HomeWidgetContribution      `json:"homeWidgets"`
	WorkTabs         []WorkTabContribution         `json:"workTabs"`
	SettingsSections []SettingsSectionContribution `json:"settingsSections"`
	Themes           []ThemeContribution           `json:"themes"`
}

// PageContribution 是一个插件页面（路由 + 侧栏条目）。
type PageContribution struct {
	ID        string `json:"id"`
	Path      string `json:"path"`
	Title     string `json:"title"`
	Icon      string `json:"icon"`
	Nav       string `json:"nav"`
	Order     int    `json:"order"`
	Component string `json:"component"`
	FullBleed bool   `json:"fullBleed,omitempty"`
}

// WidgetSize 是首页组件的默认尺寸：w 占 1 或 2 列，h 占 1–4 行。
type WidgetSize struct {
	W int `json:"w"`
	H int `json:"h"`
}

// HomeWidgetContribution 是一个首页组件卡片。
type HomeWidgetContribution struct {
	ID          string     `json:"id"`
	Title       string     `json:"title"`
	Icon        string     `json:"icon"`
	Description string     `json:"description"`
	Order       int        `json:"order"`
	Component   string     `json:"component"`
	DefaultSize WidgetSize `json:"defaultSize"`
}

// WorkTabContribution 是作品详情页的一个 tab。
type WorkTabContribution struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	Order     int    `json:"order"`
	Component string `json:"component"`
}

// SettingsSectionContribution 是设置页的一个分组。
type SettingsSectionContribution struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Icon      string `json:"icon"`
	Order     int    `json:"order"`
	Component string `json:"component"`
}

// ThemeContribution 是插件贡献的四色主题（明暗各一套）。
type ThemeContribution struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Description string       `json:"description"`
	Light       ThemePalette `json:"light"`
	Dark        ThemePalette `json:"dark"`
}

// ThemePalette 是四色主题的四个基准色。
type ThemePalette struct {
	BgPrimary   string `json:"bgPrimary"`
	BgSecondary string `json:"bgSecondary"`
	BgTertiary  string `json:"bgTertiary"`
	Brand       string `json:"brand"`
}

// PermissionStorage 等是 v1 权限全集（与 doc/plugin-interface.md §7 一致）。
const (
	PermissionStorage     = "storage"
	PermissionEvents      = "events"
	PermissionLibraryRead = "host.library.read"
	PermissionTodoRead    = "host.todo.read"
	PermissionTodoWrite   = "host.todo.write"
	PermissionStatsRead   = "host.stats.read"
	PermissionNetwork     = "network"
)

// allowedPermissions 是插件可声明的权限全集；未知权限名会拒绝加载插件。
var allowedPermissions = map[string]bool{
	PermissionStorage:     true,
	PermissionEvents:      true,
	PermissionLibraryRead: true,
	PermissionTodoRead:    true,
	PermissionTodoWrite:   true,
	PermissionStatsRead:   true,
	PermissionNetwork:     true,
}

// pluginIDPattern 是插件 id 的合法格式：3–48 位小写字母/数字/._-，以字母或数字开头。
var pluginIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{2,47}$`)

// hexColorPattern 是主题四色的合法格式（6 位十六进制）。
var hexColorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// hostPattern 校验 network.hosts 的单项：域名或 *.域名（允许 localhost/IP 省略，这里用宽松规则）。
var hostPattern = regexp.MustCompile(`^(\*\.)?([a-zA-Z0-9]([a-zA-Z0-9_-]{0,61}[a-zA-Z0-9])?)(\.[a-zA-Z0-9]([a-zA-Z0-9_-]{0,61}[a-zA-Z0-9])?)*$`)

// validPermission 判断权限名是否在 v1 权限全集内。
func validPermission(name string) bool {
	return allowedPermissions[name]
}

// validatePluginID 校验插件 id 格式。
func validatePluginID(id string) error {
	if !pluginIDPattern.MatchString(id) {
		return fmt.Errorf("插件 id %q 不合法（需匹配 ^[a-z0-9][a-z0-9._-]{2,47}$）", id)
	}
	return nil
}

// parseManifest 解析 manifest.json 文本（未知字段忽略）。
func parseManifest(data []byte) (*Manifest, error) {
	var manifest Manifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, fmt.Errorf("解析 manifest.json 失败: %w", err)
	}
	return &manifest, nil
}

// validateManifest 校验 manifest 契约与插件目录内的文件存在性；返回首个错误。
func validateManifest(manifest *Manifest, pluginDir string) error {
	if manifest == nil {
		return fmt.Errorf("manifest 为空")
	}
	if manifest.SchemaVersion == 0 {
		return fmt.Errorf("缺少 schemaVersion")
	}
	if manifest.SchemaVersion > ManifestSchemaVersion {
		return fmt.Errorf("schemaVersion %d 高于宿主支持的版本 %d", manifest.SchemaVersion, ManifestSchemaVersion)
	}
	if manifest.SchemaVersion < 1 {
		return fmt.Errorf("schemaVersion %d 不合法", manifest.SchemaVersion)
	}
	if err := validatePluginID(manifest.ID); err != nil {
		return err
	}
	if strings.TrimSpace(manifest.Name) == "" {
		return fmt.Errorf("缺少 name")
	}
	if strings.TrimSpace(manifest.Version) == "" {
		return fmt.Errorf("缺少 version")
	}
	if strings.TrimSpace(manifest.Engines.SilverRoom) == "" {
		return fmt.Errorf("缺少 engines.silverroom")
	}
	ok, err := versionSatisfies(AppVersion, manifest.Engines.SilverRoom)
	if err != nil {
		return fmt.Errorf("engines.silverroom %q 无法解析: %w", manifest.Engines.SilverRoom, err)
	}
	if !ok {
		return fmt.Errorf("engines.silverroom %q 不满足当前宿主版本 %s", manifest.Engines.SilverRoom, AppVersion)
	}

	// 权限：去重并校验全集；network 必须同时声明域名白名单。
	seenPermissions := make(map[string]bool, len(manifest.Permissions))
	normalized := make([]string, 0, len(manifest.Permissions))
	for _, permission := range manifest.Permissions {
		name := strings.TrimSpace(permission)
		if name == "" {
			continue
		}
		if !validPermission(name) {
			return fmt.Errorf("未知权限 %q", name)
		}
		if seenPermissions[name] {
			continue
		}
		seenPermissions[name] = true
		normalized = append(normalized, name)
	}
	manifest.Permissions = normalized
	if seenPermissions[PermissionNetwork] {
		if len(manifest.Network.Hosts) == 0 {
			return fmt.Errorf("声明 network 权限时必须同时声明 network.hosts 域名白名单")
		}
	}
	hosts := make([]string, 0, len(manifest.Network.Hosts))
	for _, host := range manifest.Network.Hosts {
		host = strings.TrimSpace(host)
		if host == "" {
			continue
		}
		if !hostPattern.MatchString(host) {
			return fmt.Errorf("network.hosts 项 %q 不合法（只写域名，如 api.example.com 或 *.example.com）", host)
		}
		hosts = append(hosts, strings.ToLower(host))
	}
	manifest.Network.Hosts = hosts

	// 入口与样式文件：必须在插件目录内且存在。
	if strings.TrimSpace(manifest.Entry) == "" {
		return fmt.Errorf("缺少 entry")
	}
	if _, err := resolveInside(pluginDir, manifest.Entry); err != nil {
		return fmt.Errorf("entry %q 不合法: %w", manifest.Entry, err)
	}
	if err := requireRegularFile(pluginDir, manifest.Entry, "entry"); err != nil {
		return err
	}
	if manifest.Style != "" {
		if _, err := resolveInside(pluginDir, manifest.Style); err != nil {
			return fmt.Errorf("style %q 不合法: %w", manifest.Style, err)
		}
		if err := requireRegularFile(pluginDir, manifest.Style, "style"); err != nil {
			return err
		}
	}
	if manifest.Icon != "" {
		if _, err := resolveInside(pluginDir, manifest.Icon); err != nil {
			return fmt.Errorf("icon %q 不合法: %w", manifest.Icon, err)
		}
	}

	// 贡献项校验。
	if err := validatePages(manifest.Contributes.Pages); err != nil {
		return err
	}
	if err := validateHomeWidgets(manifest.Contributes.HomeWidgets); err != nil {
		return err
	}
	if err := validateWorkTabs(manifest.Contributes.WorkTabs); err != nil {
		return err
	}
	if err := validateSettingsSections(manifest.Contributes.SettingsSections); err != nil {
		return err
	}
	if err := validateThemes(manifest.Contributes.Themes); err != nil {
		return err
	}
	return nil
}

// validateLocalID 校验扩展点局部 id（不能为空、不能包含冒号/空白，避免宿主前缀冲突）。
func validateLocalID(kind, id string) error {
	if strings.TrimSpace(id) == "" {
		return fmt.Errorf("%s 缺少 id", kind)
	}
	if strings.ContainsAny(id, ": \t\r\n") {
		return fmt.Errorf("%s id %q 不能包含冒号或空白", kind, id)
	}
	return nil
}

// assertUniqueIDs 检查同一类贡献项里的局部 id 是否重复。
func assertUniqueIDs(kind string, ids []string) error {
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		if seen[id] {
			return fmt.Errorf("%s id %q 重复", kind, id)
		}
		seen[id] = true
	}
	return nil
}

func validatePages(pages []PageContribution) error {
	ids := make([]string, 0, len(pages))
	paths := make(map[string]bool, len(pages))
	for i := range pages {
		page := &pages[i]
		if err := validateLocalID("页面", page.ID); err != nil {
			return err
		}
		if strings.TrimSpace(page.Title) == "" {
			return fmt.Errorf("页面 %q 缺少 title", page.ID)
		}
		if !strings.HasPrefix(page.Path, "/plugins/") {
			return fmt.Errorf("页面 %q 的 path %q 必须以 /plugins/ 开头", page.ID, page.Path)
		}
		if paths[page.Path] {
			return fmt.Errorf("页面 path %q 重复", page.Path)
		}
		paths[page.Path] = true
		if page.Nav != "main" && page.Nav != "bottom" && page.Nav != "hidden" {
			return fmt.Errorf("页面 %q 的 nav %q 只能是 main / bottom / hidden", page.ID, page.Nav)
		}
		if strings.TrimSpace(page.Component) == "" {
			return fmt.Errorf("页面 %q 缺少 component", page.ID)
		}
		ids = append(ids, page.ID)
	}
	return assertUniqueIDs("页面", ids)
}

func validateHomeWidgets(widgets []HomeWidgetContribution) error {
	ids := make([]string, 0, len(widgets))
	for i := range widgets {
		widget := &widgets[i]
		if err := validateLocalID("首页组件", widget.ID); err != nil {
			return err
		}
		if strings.TrimSpace(widget.Title) == "" {
			return fmt.Errorf("首页组件 %q 缺少 title", widget.ID)
		}
		if strings.TrimSpace(widget.Component) == "" {
			return fmt.Errorf("首页组件 %q 缺少 component", widget.ID)
		}
		// 未填写 defaultSize 时用 1×2 的默认值；只填一半或超范围都视为错误。
		if widget.DefaultSize.W == 0 && widget.DefaultSize.H == 0 {
			widget.DefaultSize = WidgetSize{W: 1, H: 2}
		}
		if widget.DefaultSize.W != 1 && widget.DefaultSize.W != 2 {
			return fmt.Errorf("首页组件 %q 的 defaultSize.w 只能是 1 或 2", widget.ID)
		}
		if widget.DefaultSize.H < 1 || widget.DefaultSize.H > 4 {
			return fmt.Errorf("首页组件 %q 的 defaultSize.h 必须在 1–4 之间", widget.ID)
		}
		ids = append(ids, widget.ID)
	}
	return assertUniqueIDs("首页组件", ids)
}

func validateWorkTabs(tabs []WorkTabContribution) error {
	ids := make([]string, 0, len(tabs))
	for i := range tabs {
		tab := &tabs[i]
		if err := validateLocalID("作品 tab", tab.ID); err != nil {
			return err
		}
		if strings.TrimSpace(tab.Label) == "" {
			return fmt.Errorf("作品 tab %q 缺少 label", tab.ID)
		}
		if strings.TrimSpace(tab.Component) == "" {
			return fmt.Errorf("作品 tab %q 缺少 component", tab.ID)
		}
		ids = append(ids, tab.ID)
	}
	return assertUniqueIDs("作品 tab", ids)
}

func validateSettingsSections(sections []SettingsSectionContribution) error {
	ids := make([]string, 0, len(sections))
	for i := range sections {
		section := &sections[i]
		if err := validateLocalID("设置分组", section.ID); err != nil {
			return err
		}
		if strings.TrimSpace(section.Title) == "" {
			return fmt.Errorf("设置分组 %q 缺少 title", section.ID)
		}
		if strings.TrimSpace(section.Component) == "" {
			return fmt.Errorf("设置分组 %q 缺少 component", section.ID)
		}
		ids = append(ids, section.ID)
	}
	return assertUniqueIDs("设置分组", ids)
}

func validateThemes(themes []ThemeContribution) error {
	ids := make([]string, 0, len(themes))
	for i := range themes {
		theme := &themes[i]
		if strings.TrimSpace(theme.ID) == "" {
			return fmt.Errorf("主题缺少 id")
		}
		if strings.TrimSpace(theme.Name) == "" {
			return fmt.Errorf("主题 %q 缺少 name", theme.ID)
		}
		if err := validatePalette(theme.ID, "light", theme.Light); err != nil {
			return err
		}
		if err := validatePalette(theme.ID, "dark", theme.Dark); err != nil {
			return err
		}
		ids = append(ids, theme.ID)
	}
	return assertUniqueIDs("主题", ids)
}

func validatePalette(themeID, mode string, palette ThemePalette) error {
	colors := []struct {
		name  string
		value string
	}{
		{"bgPrimary", palette.BgPrimary},
		{"bgSecondary", palette.BgSecondary},
		{"bgTertiary", palette.BgTertiary},
		{"brand", palette.Brand},
	}
	for _, color := range colors {
		if !hexColorPattern.MatchString(color.value) {
			return fmt.Errorf("主题 %q 的 %s.%s 不是合法的 6 位十六进制颜色", themeID, mode, color.name)
		}
	}
	return nil
}

// resolveInside 把 manifest 里的相对路径解析到插件目录内；拒绝绝对路径与越界路径。
func resolveInside(pluginDir, relative string) (string, error) {
	relative = strings.TrimSpace(relative)
	if relative == "" {
		return "", fmt.Errorf("路径为空")
	}
	if filepath.IsAbs(relative) || strings.HasPrefix(relative, "/") || strings.HasPrefix(relative, "\\") {
		return "", fmt.Errorf("必须是相对插件目录的路径")
	}
	cleaned := filepath.Clean(filepath.FromSlash(relative))
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("不能指向插件目录之外")
	}
	full := filepath.Join(pluginDir, cleaned)
	rel, err := filepath.Rel(pluginDir, full)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("不能指向插件目录之外")
	}
	return full, nil
}

// requireRegularFile 确认路径存在且是普通文件（不接受目录）。
func requireRegularFile(pluginDir, relative, label string) error {
	full, err := resolveInside(pluginDir, relative)
	if err != nil {
		return fmt.Errorf("%s %q 不合法: %w", label, relative, err)
	}
	info, err := os.Stat(full)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("%s 文件不存在: %s", label, relative)
		}
		return fmt.Errorf("读取 %s 文件 %q 失败: %w", label, relative, err)
	}
	if info.IsDir() {
		return fmt.Errorf("%s %q 是目录，不是文件", label, relative)
	}
	return nil
}

// ===== 语义化版本：引擎匹配 =====

// semver 是去掉预发布与构建元数据后的三段版本号。
type semver struct {
	major int
	minor int
	patch int
}

// parseSemver 解析 "x.y.z"（允许 v 前缀与 -prerelease/+build 后缀，后缀直接忽略）。
func parseSemver(raw string) (semver, error) {
	text := strings.TrimSpace(raw)
	text = strings.TrimPrefix(text, "v")
	text = strings.TrimPrefix(text, "V")
	if index := strings.IndexAny(text, "-+"); index >= 0 {
		text = text[:index]
	}
	parts := strings.Split(text, ".")
	if len(parts) != 3 {
		return semver{}, fmt.Errorf("版本号 %q 需要 x.y.z 格式", raw)
	}
	numbers := make([]int, 3)
	for i, part := range parts {
		value, err := strconv.Atoi(part)
		if err != nil || value < 0 {
			return semver{}, fmt.Errorf("版本号 %q 含非法段 %q", raw, part)
		}
		numbers[i] = value
	}
	return semver{major: numbers[0], minor: numbers[1], patch: numbers[2]}, nil
}

// compareSemver 比较两个版本：返回 -1 / 0 / 1。
func compareSemver(a, b semver) int {
	if a.major != b.major {
		if a.major < b.major {
			return -1
		}
		return 1
	}
	if a.minor != b.minor {
		if a.minor < b.minor {
			return -1
		}
		return 1
	}
	if a.patch != b.patch {
		if a.patch < b.patch {
			return -1
		}
		return 1
	}
	return 0
}

// versionSatisfies 判断宿主版本是否满足语义化范围；忽略版本号里的 -beta 等预发布后缀。
// 支持 ^ ~ >= <= > < = 以及空格/逗号分隔的 AND 组合与 *。
func versionSatisfies(version, constraint string) (bool, error) {
	current, err := parseSemver(version)
	if err != nil {
		return false, err
	}
	constraint = strings.TrimSpace(constraint)
	if constraint == "" {
		return false, fmt.Errorf("版本范围为「」")
	}
	tokens := strings.FieldsFunc(constraint, func(r rune) bool {
		return r == ' ' || r == '\t' || r == ',' || r == '\n'
	})
	if len(tokens) == 0 {
		return false, fmt.Errorf("版本范围为空")
	}
	for _, token := range tokens {
		ok, err := matchConstraintToken(current, token)
		if err != nil {
			return false, err
		}
		if !ok {
			return false, nil
		}
	}
	return true, nil
}

// matchConstraintToken 匹配单个版本范围项。
func matchConstraintToken(current semver, token string) (bool, error) {
	token = strings.TrimSpace(token)
	if token == "" || token == "*" || token == "x" {
		return true, nil
	}
	operator := "="
	rest := token
	for _, prefix := range []string{">=", "<=", "^", "~", ">", "<", "="} {
		if strings.HasPrefix(token, prefix) {
			operator = prefix
			rest = strings.TrimSpace(strings.TrimPrefix(token, prefix))
			break
		}
	}
	target, err := parseSemver(rest)
	if err != nil {
		return false, err
	}
	switch operator {
	case ">=":
		return compareSemver(current, target) >= 0, nil
	case "<=":
		return compareSemver(current, target) <= 0, nil
	case ">":
		return compareSemver(current, target) > 0, nil
	case "<":
		return compareSemver(current, target) < 0, nil
	case "=":
		return compareSemver(current, target) == 0, nil
	case "^":
		if compareSemver(current, target) < 0 {
			return false, nil
		}
		upper := semver{major: target.major + 1}
		switch {
		case target.major == 0 && target.minor > 0:
			upper = semver{major: 0, minor: target.minor + 1}
		case target.major == 0 && target.minor == 0:
			upper = semver{major: 0, minor: 0, patch: target.patch + 1}
		}
		return compareSemver(current, upper) < 0, nil
	case "~":
		if compareSemver(current, target) < 0 {
			return false, nil
		}
		upper := semver{major: target.major, minor: target.minor + 1}
		return compareSemver(current, upper) < 0, nil
	default:
		return false, fmt.Errorf("不支持的版本运算符 %q", operator)
	}
}

// hasPermission 判断 manifest 是否声明了某权限。
func hasPermission(manifest *Manifest, permission string) bool {
	if manifest == nil {
		return false
	}
	for _, item := range manifest.Permissions {
		if item == permission {
			return true
		}
	}
	return false
}

// hostAllowed 判断目标主机是否命中 network.hosts 白名单。
// 精确项匹配主机本身；*.example.com 匹配任意子域（含多级），不匹配 example.com 本身。
func hostAllowed(host string, allowList []string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" {
		return false
	}
	for _, item := range allowList {
		allowed := strings.ToLower(strings.TrimSpace(item))
		if allowed == "" {
			continue
		}
		if strings.HasPrefix(allowed, "*.") {
			suffix := allowed[1:] // ".example.com"
			if strings.HasSuffix(host, suffix) && len(host) > len(suffix) {
				return true
			}
			continue
		}
		if host == allowed {
			return true
		}
	}
	return false
}
