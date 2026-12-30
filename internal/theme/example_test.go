package theme

import (
	"path/filepath"
	"testing"
)

// TestExampleThemesAreValid 保证随仓发布的示例主题始终可用。
func TestExampleThemesAreValid(t *testing.T) {
	dir := filepath.Join("..", "..", "examples", "themes")

	themes, err := Loader{Dir: dir}.Load()
	if err != nil {
		// 示例里引用了 background.png，此处只校验结构，不含图片文件。
		t.Fatalf("示例主题校验失败: %v", err)
	}
	if len(themes) == 0 {
		t.Fatal("示例目录里应有至少一个主题")
	}
	for name, spec := range themes {
		if _, err := Build(spec); err != nil {
			t.Fatalf("示例主题 %q 无法构建: %v", name, err)
		}
	}
}
