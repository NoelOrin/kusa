package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	mygo "github.com/egoist/mygo/ui"

	"github.com/NoelOrin/kusa/internal/ui"
	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

// TestE2ERound4InstanceManageUI 走查实例管理优化：列表行快捷启动与版本/Mod 信息、实例概览、
// 实例设置页的版本展示与快捷操作、Mod 搜索。
func TestE2ERound4InstanceManageUI(t *testing.T) {
	x := newE2EAudit(t)
	tr := x.tr
	ctx := context.Background()
	for _, name := range []string{"生存一号", "工业服"} {
		if err := x.a.cmdCreateInstance(ctx, name, "1.20.4"); err != nil {
			t.Fatalf("cmdCreateInstance(%s): %v", name, err)
		}
	}
	layout, err := x.a.instances.Layout("工业服")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(layout.ModsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"alpha.jar", "beta.jar"} {
		if err := os.WriteFile(filepath.Join(layout.ModsDir, name), []byte("not a zip"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := x.a.cmdRefreshInstances(ctx); err != nil {
		t.Fatalf("cmdRefreshInstances: %v", err)
	}
	x.a.UI.SelectedInstance = "生存一号"
	x.a.UI.Select(ui.PageInstances)
	x.settle(1*time.Second, func() bool { return strings.Contains(x.textsJoined(), "工业服") })
	x.snap("r4-instances-page")

	page := x.textsJoined()
	// 行副标题：版本 · Mod 数
	if !strings.Contains(page, "1.20.4 · 2 个 Mod") {
		t.Errorf("实例行未显示版本与 Mod 数量（期望「1.20.4 · 2 个 Mod」）")
	}
	// 实例概览：加载器 / Mod 数量 / 版本隔离
	for _, want := range []string{tr.T(i18n.InstancesLoader), "Vanilla", tr.T(i18n.InstancesModCountLabel), tr.T(i18n.InstancesIsolatedOn)} {
		if !strings.Contains(page, want) {
			t.Errorf("实例概览缺少 %q", want)
		}
	}
	// 每行都有快捷启动按钮
	quickCount := 0
	for _, a := range x.tt.AccessAll() {
		if a.Role == mygo.RoleButton && a.Name == tr.T(i18n.InstancesQuickLaunch) {
			quickCount++
		}
	}
	if quickCount < 2 {
		t.Errorf("实例行快捷启动按钮数量 = %d，期望至少 2", quickCount)
	}
	// 点「工业服」行的快捷启动：选中该实例并调用 Launch("工业服")
	launched := make(chan string, 1)
	origLaunch := x.a.UI.Commands.Launch
	x.a.UI.Commands.Launch = func(_ context.Context, name string) error {
		launched <- name
		return nil
	}
	defer func() { x.a.UI.Commands.Launch = origLaunch }()
	row, ok := x.tt.Find("工业服")
	if !ok {
		t.Fatalf("未找到「工业服」行")
	}
	found := false
	for _, a := range x.tt.AccessAll() {
		if a.Role == mygo.RoleButton && a.Name == tr.T(i18n.InstancesQuickLaunch) &&
			a.Bounds.Y < row.Y+row.H && a.Bounds.Y+a.Bounds.H > row.Y {
			x.tt.ClickAt(a.Bounds.X+a.Bounds.W/2, a.Bounds.Y+a.Bounds.H/2)
			x.tt.Frame()
			x.tt.Advance(120 * time.Millisecond)
			x.tt.Frame()
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("未找到「工业服」行的快捷启动按钮")
	}
	select {
	case got := <-launched:
		if got != "工业服" {
			t.Errorf("快捷启动实例 = %q，期望 工业服", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("快捷启动未调用 Launch")
	}
	if x.a.UI.SelectedInstance != "工业服" {
		t.Errorf("快捷启动后选中实例 = %q，期望 工业服", x.a.UI.SelectedInstance)
	}
	x.settle(200*time.Millisecond, nil)
	x.snap("r4-instances-after-quick-launch")

	// 进入实例设置页
	x.a.UI.Select(ui.PageInstanceSettings)
	x.settle(2*time.Second, func() bool {
		return len(x.a.UI.InstanceMods) >= 2 && strings.Contains(x.textsJoined(), tr.T(i18n.InstanceMods))
	})
	settingsTop := x.textsJoined()
	if !strings.Contains(settingsTop, "1.20.4") {
		t.Errorf("实例设置页顶部未显示游戏版本 1.20.4")
	}
	if !strings.Contains(settingsTop, "Vanilla") && !strings.Contains(settingsTop, "1.20.4 ·") {
		t.Errorf("实例设置页顶部未显示版本/加载器信息")
	}
	snapTop := false
	for _, a := range x.tt.AccessAll() {
		if a.Role == mygo.RoleButton && (a.Name == tr.T(i18n.ActionLaunch) || a.Name == tr.T(i18n.ActionOpenFolder)) {
			snapTop = true
		}
	}
	if !snapTop {
		t.Errorf("实例设置页缺少「启动游戏」/「打开文件夹」快捷按钮")
	}
	x.snap("r4-instance-settings-top")

	// 滚到 Mod 卡：确认搜索框与过滤
	if !x.scrollToLabel(tr.T(i18n.InstanceMods)) {
		t.Errorf("未滚动到 Mod 管理卡片")
	}
	x.settle(300*time.Millisecond, nil)
	hasSearch := false
	for _, a := range x.tt.AccessAll() {
		if a.Placeholder == tr.T(i18n.InstanceModsSearchPlaceholder) {
			hasSearch = true
			break
		}
	}
	if !hasSearch {
		t.Errorf("Mod 卡缺少搜索框（占位 %q）", tr.T(i18n.InstanceModsSearchPlaceholder))
	}
	x.snap("r4-instance-settings-mods")

	x.a.UI.ModSearch = "zzz-nomatch"
	x.settle(300*time.Millisecond, nil)
	if !strings.Contains(x.textsJoined(), tr.T(i18n.InstanceModsSearchEmpty)) {
		t.Errorf("Mod 搜索无结果时应提示 %q", tr.T(i18n.InstanceModsSearchEmpty))
	}
	x.scrollBy(260)
	x.settle(200*time.Millisecond, nil)
	x.snap("r4-instance-settings-mods-noresult")
	x.a.UI.ModSearch = "alpha"
	x.settle(300*time.Millisecond, nil)
	modPage := x.textsJoined()
	if !strings.Contains(modPage, "alpha.jar") {
		t.Errorf("Mod 搜索 alpha 应命中 alpha.jar")
	}
	if strings.Contains(modPage, "beta.jar") {
		// beta.jar 在行里可能被过滤掉；若存在说明过滤失效
		t.Errorf("Mod 搜索 alpha 不应显示 beta.jar")
	}
	x.a.UI.ModSearch = ""
	x.settle(200*time.Millisecond, nil)

	// 滚回顶部并确认管理卡标题（重命名/复制/删除）
	x.scrollTop()
	x.settle(200*time.Millisecond, nil)
	if !x.scrollToLabel(tr.T(i18n.InstanceManageTitle)) {
		t.Errorf("未找到实例管理卡 %q", tr.T(i18n.InstanceManageTitle))
	}
	x.snap("r4-instance-settings-manage-card")
	if x.a.UI.LastError != "" {
		t.Errorf("实例管理页出现错误: %q", x.a.UI.LastError)
	}
}
