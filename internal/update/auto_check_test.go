package update

import "testing"

func TestShouldAutoCheckCoversDefaultGitHubSource(t *testing.T) {
	c := NewChecker(nil, nil, t.TempDir(), "")
	c.CurrentVersion = "0.1.0"
	if c.Source != "" || c.DevSource != "" {
		t.Fatal("前置条件：未配置自定义更新源")
	}
	if !c.ShouldAutoCheck() {
		t.Fatal("默认 GitHub 源应参与启动自动检查")
	}
	c.CurrentVersion = ""
	if c.ShouldAutoCheck() {
		t.Fatal("无版本号时不应自动检查")
	}
}
