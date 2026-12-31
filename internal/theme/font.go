package theme

import (
	_ "embed"
	"sync"

	"github.com/egoist/mygo/ui"
)

// UIFontFamily 是界面正文的字体栈：内置思源黑体优先，缺失字形回退系统 UI 字体。
const UIFontFamily = "Noto Sans SC, system-ui"

// embeddedUIFont 是子集化后的思源黑体（可变字重），随二进制内嵌，避免依赖系统字体。
// 字符集、来源与许可见 fonts/README.md 与 fonts/OFL.txt。
//
//go:embed fonts/NotoSansSC.ttf
var embeddedUIFont []byte

var registerUIFontOnce sync.Once
var registerUIFontErr error

// RegisterUIFont 把内置界面字体注册到 MyGo 文本引擎；重复或并发调用只注册一次。
func RegisterUIFont() error {
	registerUIFontOnce.Do(func() {
		registerUIFontErr = ui.RegisterFont(embeddedUIFont, "Noto Sans SC")
	})
	return registerUIFontErr
}
