package config

import (
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
)

// GameManageSettings 是「设置 → 管理」页的配置：源策略、下载行为与社区设置。
type GameManageSettings struct {
	// VersionSource 是版本列表来源（official / mirror-cn）。
	VersionSource string `json:"versionSource"`
	// HTTPProtocol 是文件下载协议：auto / http1.1 / http2。
	HTTPProtocol string `json:"httpProtocol"`
	// AutoSelectInstance 表示安装新实例后自动选中它。
	AutoSelectInstance bool `json:"autoSelectInstance"`
	// GameRoot 是游戏目录；空表示使用数据目录下的 game。
	GameRoot string `json:"gameRoot,omitempty"`
	// AutoInstallDeps 表示下载模组时自动检查并安装必需前置。
	AutoInstallDeps bool `json:"autoInstallDeps"`
	// ModManageStyle 是模组列表标题展示：filename / title。
	ModManageStyle string `json:"modManageStyle"`
}

// NetworkSettings 是代理与 DNS 配置。代理密码只进 secrets/，不在配置里。
type NetworkSettings struct {
	// ProxyMode 是代理模式：system / none / custom。
	ProxyMode string `json:"proxyMode"`
	// ProxyURL 是自定义代理地址（custom 模式必填）。
	ProxyURL string `json:"proxyURL,omitempty"`
	// ProxyUsername 是自定义代理账号。
	ProxyUsername string `json:"proxyUsername,omitempty"`
	// DoH 表示尝试用 DNS over HTTPS 解析域名。
	DoH bool `json:"doh"`
}

// HomepageSettings 是启动页右侧主页的配置。
type HomepageSettings struct {
	// Preset 是主页预设：standard / news / minimal / custom。
	Preset string `json:"preset"`
	// CustomPath 是自定义主页 Markdown 文件路径（custom 预设使用）。
	CustomPath string `json:"customPath,omitempty"`
	// ShowContinue 表示显示「继续游戏」卡片。
	ShowContinue bool `json:"showContinue"`
	// ShowRecent 表示显示「最近实例」卡片。
	ShowRecent bool `json:"showRecent"`
	// ShowAnnouncement 表示显示「公告」卡片。
	ShowAnnouncement bool `json:"showAnnouncement"`
	// ShowUpdate 表示显示更新提示卡片。
	ShowUpdate bool `json:"showUpdate"`
	// ShowTips 表示显示提示卡片。
	ShowTips bool `json:"showTips"`
	// ShowLogs 表示显示最近启动日志卡片。
	ShowLogs bool `json:"showLogs"`
}

// UISettings 是界面与体验配置。
type UISettings struct {
	// MaxLogLines 是实时日志最大保留行数；0 表示不限。
	MaxLogLines int `json:"maxLogLines"`
	// LanguageAuto 表示界面语言跟随系统。
	LanguageAuto bool `json:"languageAuto"`
	// RegionFormat 是区域格式：空=跟随系统，language=同步界面语言，或显式区域码（如 zh-CN）。
	RegionFormat string `json:"regionFormat,omitempty"`
	// Homepage 是启动页主页配置。
	Homepage HomepageSettings `json:"homepage"`
	// HiddenPages 是隐藏的页面标识列表。
	HiddenPages []string `json:"hiddenPages,omitempty"`
	// ShowTrivia 表示启动时显示小提示。
	ShowTrivia bool `json:"showTrivia"`
	// LockWindowSize 表示锁定启动器窗口大小。
	LockWindowSize bool `json:"lockWindowSize"`
	// FontFamily 是界面字体族；空表示内置思源黑体。
	FontFamily string `json:"fontFamily,omitempty"`
}

// DefaultGameManageSettings 返回管理页默认值。
func DefaultGameManageSettings() GameManageSettings {
	return GameManageSettings{
		VersionSource:      SourceOfficial,
		HTTPProtocol:       "auto",
		AutoSelectInstance: true,
		AutoInstallDeps:    true,
		ModManageStyle:     "filename",
	}
}

// DefaultNetworkSettings 返回网络默认值：跟随系统代理。
func DefaultNetworkSettings() NetworkSettings {
	return NetworkSettings{ProxyMode: "system"}
}

// DefaultHomepageSettings 返回启动页主页默认值。
func DefaultHomepageSettings() HomepageSettings {
	return HomepageSettings{
		Preset:           "standard",
		ShowContinue:     true,
		ShowRecent:       true,
		ShowAnnouncement: true,
		ShowUpdate:       true,
		ShowTips:         true,
		ShowLogs:         true,
	}
}

// DefaultUISettings 返回界面默认值。
func DefaultUISettings() UISettings {
	return UISettings{
		MaxLogLines: 1000,
		Homepage:    DefaultHomepageSettings(),
		ShowTrivia:  true,
	}
}

// Validate 校验管理页配置。
func (m GameManageSettings) Validate() error {
	if !isKnown(m.VersionSource, downloadSources) {
		return fmt.Errorf("manage.versionSource %q 不是已知来源（可选：%s）", m.VersionSource, strings.Join(downloadSources, ", "))
	}
	if !isKnown(m.HTTPProtocol, []string{"auto", "http1.1", "http2"}) {
		return fmt.Errorf("manage.httpProtocol %q 非法", m.HTTPProtocol)
	}
	if !isKnown(m.ModManageStyle, []string{"filename", "title"}) {
		return fmt.Errorf("manage.modManageStyle %q 非法", m.ModManageStyle)
	}
	if m.GameRoot != "" && !filepath.IsAbs(m.GameRoot) {
		return fmt.Errorf("manage.gameRoot %q 必须是绝对路径", m.GameRoot)
	}
	return nil
}

// Validate 校验网络配置。
func (n NetworkSettings) Validate() error {
	if !isKnown(n.ProxyMode, []string{"system", "none", "custom"}) {
		return fmt.Errorf("network.proxyMode %q 非法（可选：system, none, custom）", n.ProxyMode)
	}
	if n.ProxyMode == "custom" {
		u, err := url.Parse(n.ProxyURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "socks5") || u.Host == "" {
			return fmt.Errorf("network.proxyURL %q 必须是带主机的 http/https/socks5 地址", n.ProxyURL)
		}
	}
	return nil
}

// Validate 校验界面与主页配置。
func (u UISettings) Validate() error {
	if u.MaxLogLines < 0 {
		return fmt.Errorf("ui.maxLogLines 不能为负数，当前 %d", u.MaxLogLines)
	}
	if u.RegionFormat != "" && u.RegionFormat != "language" && !isLocaleTag(u.RegionFormat) {
		return fmt.Errorf("ui.regionFormat %q 非法", u.RegionFormat)
	}
	if err := u.Homepage.Validate(); err != nil {
		return err
	}
	for _, p := range u.HiddenPages {
		if strings.TrimSpace(p) == "" {
			return fmt.Errorf("ui.hiddenPages 不能包含空项")
		}
	}
	return nil
}

// Validate 校验主页配置。
func (h HomepageSettings) Validate() error {
	if !isKnown(h.Preset, []string{"standard", "news", "minimal", "custom"}) {
		return fmt.Errorf("ui.homepage.preset %q 非法", h.Preset)
	}
	return nil
}

// isLocaleTag 判断形如 zh-CN / en / pt-BR 的区域标签。
func isLocaleTag(v string) bool {
	if len(v) < 2 || len(v) > 16 {
		return false
	}
	parts := strings.Split(v, "-")
	for _, part := range parts {
		if len(part) < 2 || len(part) > 8 {
			return false
		}
		for i := 0; i < len(part); i++ {
			c := part[i]
			if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') {
				return false
			}
		}
	}
	return true
}
