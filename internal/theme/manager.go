package theme

import (
	"fmt"
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// Manager 持有当前主题并在运行时切换。
//
// 主题切换涉及重新构建 Config 与背景图，这些都在切换时做一次，
// view 里只读 Manager 的当前结果，不重复计算。
type Manager struct {
	mu sync.RWMutex

	// baseDir 用于解析相对背景图路径。
	baseDir string
	// current 是当前已解析的主题。
	current *Resolved
	// forcedDark 是用户强制的明暗；为 nil 表示跟随系统。
	forcedDark *bool
	// fontFamily 是用户选择的界面字体族；空表示内置思源黑体。
	fontFamily string
}

// SetFontFamily 设置界面字体族（空恢复内置字体）；下一次应用主题生效。
func (m *Manager) SetFontFamily(family string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.fontFamily = family
}

// NewManager 构建并应用初始主题。
func NewManager(spec Theme, baseDir string) (*Manager, error) {
	m := &Manager{baseDir: baseDir}
	if err := m.Set(spec); err != nil {
		return nil, err
	}
	return m, nil
}

// Set 切换主题。
func (m *Manager) Set(spec Theme) error {
	resolved, err := Resolve(spec, m.baseDir)
	if err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	m.current = resolved
	// 主题自带的 mode 决定初始明暗；system 表示跟随。
	switch resolved.Theme.Mode {
	case ModeLight:
		m.forcedDark = boolPtr(false)
	case ModeDark:
		m.forcedDark = boolPtr(true)
	default:
		m.forcedDark = nil
	}
	return nil
}

// SetMode 只改明暗模式，不重建主题色。
func (m *Manager) SetMode(mode Mode) error {
	if !contains(modes, mode) {
		return fmt.Errorf("theme: 未知 mode %q", mode)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	switch mode {
	case ModeLight:
		m.forcedDark = boolPtr(false)
	case ModeDark:
		m.forcedDark = boolPtr(true)
	default:
		m.forcedDark = nil
	}
	return nil
}

// Mode 返回当前明暗模式。
func (m *Manager) Mode() Mode {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if m.forcedDark == nil {
		return ModeSystem
	}
	if *m.forcedDark {
		return ModeDark
	}
	return ModeLight
}

// Current 返回当前已解析的主题。
func (m *Manager) Current() *Resolved {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.current
}

// Apply 在当前帧应用主题。
//
// 直接使用主题 Config 持有的 ui.Theme 并覆写字体，保持 TokensOf 的主题色反查映射。
func (m *Manager) Apply(c *ui.Context) {
	m.mu.RLock()
	resolved := m.current
	forced := m.forcedDark
	font := m.fontFamily
	m.mu.RUnlock()

	if resolved == nil {
		return
	}
	dark := c.Theme().Dark
	if forced != nil {
		dark = *forced
	}
	t := resolved.Config.Theme(dark)
	switch {
	case font != "":
		t.Font = font + ", " + UIFontFamily
	case t.Font != UIFontFamily:
		t.Font = UIFontFamily
	}
	c.SetTheme(t)
}

// ApplyWindow 把外观写到窗口选项。
func (m *Manager) ApplyWindow(opts *mygo.WindowOptions) {
	m.mu.RLock()
	resolved := m.current
	m.mu.RUnlock()

	if resolved != nil {
		resolved.ApplyWindow(opts)
	}
}

func boolPtr(v bool) *bool { return &v }
