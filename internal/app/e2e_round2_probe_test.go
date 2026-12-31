package app

// 临时的第二轮 UI 深度 E2E 排查脚本（不提交）：针对工作树当前新增/改动的界面做逐条链路实测。
// 覆盖：联机大厅（服务器列表 + 组网）、实例分组、启动准备阶段。

import (
	"context"
	"strings"
	"testing"
	"time"

	mygo "github.com/egoist/mygo/ui"

	"github.com/NoelOrin/kusa/internal/ui"
	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

// 联机大厅：空态 → 添加服务器 → 列表 → Ping → 复制地址 → 编辑 → 删除 → 组网校验。
func TestE2EProbeMultiplayer(t *testing.T) {
	x := newE2EAudit(t)
	tr := x.tr
	if err := x.clickText(tr.T(i18n.TabMultiplayer)); err != nil {
		t.Fatalf("click 联机 tab: %v", err)
	}
	x.settle(400*time.Millisecond, func() bool { return x.a.UI.Page == ui.PageMultiplayer })
	x.logf("page=%v title=%v noServers=%v roomHint=%v tunnelHint=%v", x.a.UI.Page,
		x.tt.HasText(tr.T(i18n.ToolsLobbyTitle)), x.tt.HasText(tr.T(i18n.ToolsNoServers)),
		x.tt.HasText(tr.T(i18n.ToolsRoomHint)), x.tt.HasText(tr.T(i18n.ToolsTunnelHint)))
	x.snap("r2-mp-01-empty")

	// 空地址添加 → 应报错
	if err := x.clickText(tr.T(i18n.ActionAdd)); err != nil {
		x.logf("click add(empty): %v", err)
	}
	x.settle(200*time.Millisecond, func() bool { return x.a.UI.LastError != "" })
	x.logf("add empty: servers=%d lastErr=%q", len(x.a.UI.Servers), x.a.UI.LastError)

	// 正常添加
	if err := x.typeInto(tr.T(i18n.ToolsServerNamePlaceholder), "E2E 测试服"); err != nil {
		x.logf("type name: %v", err)
	}
	if err := x.typeInto(tr.T(i18n.ToolsServerAddrPlaceholder), "127.0.0.1:1"); err != nil {
		x.logf("type addr: %v", err)
	}
	x.logf("draft name=%q addr=%q", x.a.UI.ServerDraft.Name, x.a.UI.ServerDraft.Addr)
	x.a.UI.LastError = ""
	x.tt.Frame()
	clkErr := x.clickText(tr.T(i18n.ActionAdd))
	x.logf("click add: err=%v draft=%+v lastErr=%q servers=%d", clkErr, x.a.UI.ServerDraft, x.a.UI.LastError, len(x.a.UI.Servers))
	added := x.settle(2*time.Second, func() bool { return len(x.a.UI.Servers) > 0 })
	x.logf("add: ok=%v servers=%d lastErr=%q draftAfter=%+v", added, len(x.a.UI.Servers), x.a.UI.LastError, x.a.UI.ServerDraft)
	if len(x.a.UI.Servers) == 0 {
		x.dumpLog()
		return
	}
	x.logf("server[0]=%+v", x.a.UI.Servers[0])
	x.snap("r2-mp-02-added")

	// Ping 不可达地址：行内应显示错误
	if err := x.clickText(tr.T(i18n.ActionPing)); err != nil {
		x.logf("click ping: %v", err)
	}
	x.settle(8*time.Second, func() bool { return x.a.UI.Servers[0].Err != "" })
	x.logf("ping: err=%q online=%d max=%d", x.a.UI.Servers[0].Err, x.a.UI.Servers[0].Online, x.a.UI.Servers[0].Max)
	x.snap("r2-mp-03-ping")

	// 复制地址
	if err := x.clickText(tr.T(i18n.ToolsServerCopyAddr)); err != nil {
		x.logf("click copy: %v", err)
	}
	x.settle(300*time.Millisecond, func() bool { return false })
	x.logf("copy: clipboard=%q lastErr=%q", x.os.clipboard, x.a.UI.LastError)

	// 编辑：改成 127.0.0.1:2 并改名
	if err := x.clickText(tr.T(i18n.ToolsServerEdit)); err != nil {
		x.logf("click edit: %v", err)
	}
	x.settle(300*time.Millisecond, func() bool { return x.a.UI.ServerEditID != 0 })
	x.logf("edit mode id=%d draft=%+v", x.a.UI.ServerEditID, x.a.UI.ServerEditDraft)
	if x.a.UI.ServerEditID != 0 {
		x.a.UI.ServerEditDraft.Name = "E2E 改名服"
		x.a.UI.ServerEditDraft.Addr = "127.0.0.1:2"
		x.tt.Frame()
		if err := x.clickText(tr.T(i18n.ActionSave)); err != nil {
			x.logf("click save edit: %v", err)
		}
		x.settle(800*time.Millisecond, func() bool { return x.a.UI.ServerEditID == 0 })
		x.logf("after edit: servers=%+v editID=%d lastErr=%q", x.a.UI.Servers, x.a.UI.ServerEditID, x.a.UI.LastError)
		x.snap("r2-mp-04-edited")
	}

	// 删除
	if err := x.clickText(tr.T(i18n.ToolsServerDelete)); err != nil {
		x.logf("click delete: %v", err)
	}
	x.settle(800*time.Millisecond, func() bool { return len(x.a.UI.Servers) == 0 })
	x.logf("after delete: servers=%d lastErr=%q", len(x.a.UI.Servers), x.a.UI.LastError)

	// 组网：空网络名 → 报错；填名称 → 报未配置 EasyTier 密钥/二进制
	x.a.UI.LastError = ""
	if err := x.clickText(tr.T(i18n.ActionTunnel)); err != nil {
		x.logf("click tunnel(empty): %v", err)
	}
	x.settle(300*time.Millisecond, func() bool { return x.a.UI.LastError != "" })
	x.logf("tunnel empty: lastErr=%q", x.a.UI.LastError)
	if err := x.typeInto(tr.T(i18n.ToolsTunnelPlaceholder), "e2e-net"); err != nil {
		x.logf("type network: %v", err)
	}
	x.a.UI.LastError = ""
	x.tt.Frame()
	if err := x.clickText(tr.T(i18n.ActionTunnel)); err != nil {
		x.logf("click tunnel: %v", err)
	}
	x.settle(800*time.Millisecond, func() bool { return x.a.UI.LastError != "" })
	x.logf("tunnel named: lastErr=%q tunnel=%+v", x.a.UI.LastError, x.a.UI.Tunnel)

	// 组网设置：填密钥 + easytier-core 路径 → 保存 → 回显已配置
	if err := x.typeInto(tr.T(i18n.ToolsTunnelKeyPlaceholder), "e2e-secret"); err != nil {
		x.logf("type tunnel key: %v", err)
	}
	if err := x.typeInto(tr.T(i18n.ToolsTunnelBinaryPlaceholder), "/tmp/nonexistent-easytier-core"); err != nil {
		x.logf("type tunnel binary: %v", err)
	}
	x.logf("tunnel drafts: key=%q binary=%q", x.a.UI.TunnelKeyDraft, x.a.UI.TunnelBinaryDraft)
	x.a.UI.LastError = ""
	x.tt.Frame()
	if err := x.clickText(tr.T(i18n.ToolsTunnelSave)); err != nil {
		x.logf("click save tunnel settings: %v", err)
	}
	saved := x.settle(1*time.Second, func() bool { return x.a.UI.Tunnel.KeySet && x.a.UI.Tunnel.Binary != "" })
	x.logf("tunnel settings saved=%v tunnel=%+v drafts=%q/%q lastErr=%q", saved, x.a.UI.Tunnel, x.a.UI.TunnelKeyDraft, x.a.UI.TunnelBinaryDraft, x.a.UI.LastError)
	x.logf("configured hint shown=%v", strings.Contains(x.textsJoined(), tr.T(i18n.ToolsTunnelKeySet)))
	x.snap("r2-mp-06-tunnel-config")

	// 再点组网：此时应该有密钥和二进制路径，错误应转到启动 easytier-core 失败（路径不存在）
	x.a.UI.LastError = ""
	x.tt.Frame()
	if err := x.clickText(tr.T(i18n.ActionTunnel)); err != nil {
		x.logf("click tunnel after config: %v", err)
	}
	x.settle(1500*time.Millisecond, func() bool { return x.a.UI.LastError != "" })
	x.logf("tunnel after config: lastErr=%q tunnel=%+v", x.a.UI.LastError, x.a.UI.Tunnel)
	x.snap("r2-mp-07-tunnel-start")
	x.dumpLog()
}

// 实例页分组：新建分组 / 右键收藏 / 移入分组 / 隐藏 / 显示隐藏 / 搜索 / 排序 / 重命名 / 删除。
func TestE2EProbeInstanceGroups(t *testing.T) {
	x := newE2EAudit(t)
	tr := x.tr
	for _, name := range []string{"grp-a", "grp-b"} {
		if err := x.a.cmdCreateInstance(context.Background(), name, "1.20.4"); err != nil {
			t.Fatalf("cmdCreateInstance %s: %v", name, err)
		}
	}
	x.settle(1*time.Second, func() bool { return len(x.a.UI.Instances) >= 2 })
	x.logf("setup instances=%v", instNames(x.a.UI.Instances))

	x.a.UI.Select(ui.PageInstances)
	x.settle(500*time.Millisecond, func() bool { return x.a.UI.Page == ui.PageInstances })
	x.snap("r2-grp-01-initial")
	x.logf("initial: groups=%d cats=%v", countGroupTexts(x), x.a.UI.InstanceCategories)

	// 新建分组
	if err := x.typeInto(tr.T(i18n.InstancesNewCategoryPlaceholder), "生存"); err != nil {
		x.logf("type category: %v", err)
	}
	if err := x.clickText(tr.T(i18n.ActionCreateCategory)); err != nil {
		x.logf("click create category: %v", err)
	}
	x.settle(800*time.Millisecond, func() bool { return len(x.a.UI.InstanceCategories) > 0 })
	x.logf("after create category: cats=%v draft=%q lastErr=%q", x.a.UI.InstanceCategories, x.a.UI.NewInstanceCategory, x.a.UI.LastError)
	x.snap("r2-grp-02-category")

	// 右键 grp-a → 收藏
	if err := x.rightClickPageText("grp-a"); err != nil {
		x.logf("right click grp-a: %v", err)
	}
	x.tt.Advance(600 * time.Millisecond)
	x.tt.Frame()
	x.logf("tt.Menu()=%v", x.tt.Menu())
	menu := x.textsJoined()
	x.logf("menu texts=%s", menu)
	x.logf("menu: select=%v settings=%v open=%v launch=%v", strings.Contains(menu, tr.T(i18n.ActionSelect)), strings.Contains(menu, tr.T(i18n.ActionInstanceSettings)), strings.Contains(menu, tr.T(i18n.ActionOpenFolder)), strings.Contains(menu, tr.T(i18n.ActionLaunch)))
	x.logf("menu: fav=%v group=%v hide=%v copy=%v export=%v trash=%v",
		strings.Contains(menu, tr.T(i18n.InstancesFavorite)), strings.Contains(menu, tr.T(i18n.InstancesGroup)+": 生存"),
		strings.Contains(menu, tr.T(i18n.InstancesHide)), strings.Contains(menu, tr.T(i18n.InstanceCopyAction)),
		strings.Contains(menu, tr.T(i18n.ActionExport)), strings.Contains(menu, tr.T(i18n.InstanceDelete)))
	x.snap("r2-grp-03-menu")
	if err := x.clickText(tr.T(i18n.InstancesFavorite)); err != nil {
		x.logf("click fav: %v", err)
	}
	x.settle(800*time.Millisecond, func() bool { return findInstance(x).Favorite })
	x.logf("after fav: grp-a favorite=%v lastErr=%q", findInstance(x).Favorite, x.a.UI.LastError)

	// 右键 grp-a → 移入分组「生存」
	if err := x.rightClickPageText("grp-a"); err != nil {
		x.logf("right click grp-a(2): %v", err)
	}
	x.tt.Frame()
	if err := x.clickText(tr.T(i18n.InstancesGroup) + ": 生存"); err != nil {
		x.logf("click group item: %v", err)
	}
	x.settle(800*time.Millisecond, func() bool { return findInstance(x).Group == "生存" })
	x.logf("after group: grp-a group=%q lastErr=%q", findInstance(x).Group, x.a.UI.LastError)
	x.snap("r2-grp-04-grouped")

	// 分组内重命名
	if err := x.clickText(tr.T(i18n.InstanceRenameAction)); err != nil {
		x.logf("click rename category: %v", err)
	}
	x.settle(250*time.Millisecond, func() bool { return x.a.UI.RenamingCategory != "" })
	x.logf("rename state: editing=%q draft=%q", x.a.UI.RenamingCategory, x.a.UI.RenamingCategoryName)
	if x.a.UI.RenamingCategory != "" {
		x.a.UI.RenamingCategoryName = "生存2"
		x.tt.Frame()
		if err := x.clickText(tr.T(i18n.ActionSave)); err != nil {
			x.logf("click save rename: %v", err)
		}
		x.settle(800*time.Millisecond, func() bool { return x.a.UI.RenamingCategory == "" })
		x.logf("after rename category: cats=%v grp-a group=%q lastErr=%q", x.a.UI.InstanceCategories, findInstance(x).Group, x.a.UI.LastError)
	}

	// 右键 grp-a → 隐藏
	if err := x.rightClickPageText("grp-a"); err != nil {
		x.logf("right click grp-a(3): %v", err)
	}
	x.tt.Frame()
	if err := x.clickText(tr.T(i18n.InstancesHide)); err != nil {
		x.logf("click hide: %v", err)
	}
	x.settle(800*time.Millisecond, func() bool { return findInstance(x).Hidden })
	x.logf("after hide: grp-a hidden=%v rows=%v", findInstance(x).Hidden, x.pageRowButtons())
	x.snap("r2-grp-05-hidden")
	x.logf("lastErr=%q", x.a.UI.LastError)

	// 只看已隐藏 → grp-a 应出现在隐藏分组（直接改状态位，等价于点开开关）
	x.a.UI.InstanceShowHidden = true
	x.settle(200*time.Millisecond, func() bool { return false })
	x.logf("show hidden on: rows=%v", x.pageRowButtons())
	x.a.UI.InstanceShowHidden = false
	x.settle(200*time.Millisecond, func() bool { return false })

	// 搜索
	x.a.UI.InstanceSearch = "grp-b"
	x.settle(200*time.Millisecond, func() bool { return false })
	x.tt.Frame()
	x.logf("search grp-b: rows=%v", x.pageRowButtons())
	x.a.UI.InstanceSearch = ""
	x.settle(200*time.Millisecond, func() bool { return false })

	// 删除分组
	if err := x.clickText(tr.T(i18n.ActionDelete)); err != nil {
		x.logf("click delete category: %v", err)
	}
	x.settle(800*time.Millisecond, func() bool { return len(x.a.UI.InstanceCategories) == 0 })
	x.logf("after delete category: cats=%v grp-a group=%q lastErr=%q", x.a.UI.InstanceCategories, findInstance(x).Group, x.a.UI.LastError)
	x.snap("r2-grp-06-category-deleted")
	x.dumpLog()
}

// 启动准备：没有安装版本文件的实例点启动 → 错误是否回显；阶段是否可见。
func TestE2EProbeLaunchPreparation(t *testing.T) {
	x := newE2EAudit(t)
	tr := x.tr
	if err := x.a.cmdCreateInstance(context.Background(), "launch-probe", "1.20.4"); err != nil {
		t.Fatalf("cmdCreateInstance: %v", err)
	}
	x.settle(800*time.Millisecond, func() bool { return len(x.a.UI.Instances) > 0 })
	x.a.UI.Select(ui.PageLaunch)
	x.settle(300*time.Millisecond, func() bool { return false })
	x.logf("selected=%q accounts=%d", x.a.UI.SelectedInstance, len(x.a.UI.Accounts))
	x.snap("r2-launch-01-before")

	x.a.UI.LastError = ""
	if err := x.clickText(tr.T(i18n.ActionLaunch)); err != nil {
		x.logf("click launch: %v", err)
	}
	x.settle(1500*time.Millisecond, func() bool { return x.a.UI.LastError != "" })
	x.logf("after launch(no files): lastErr=%q sessions=%+v stages=%v", x.a.UI.LastError, x.a.UI.Sessions, x.a.UI.LaunchStages)
	x.logf("installs=%+v tasks=%+v", x.a.UI.Installs, x.a.UI.Tasks.Tasks)
	x.logf("stageLabel shown=%v wantText=%q", strings.Contains(x.textsJoined(), tr.T(i18n.HomeStagePreflight)), tr.T(i18n.HomeStagePreflight))
	x.snap("r2-launch-02-error")

	// 取消启动准备：看是否可取消、取消后状态是否清干净
	x.a.UI.LastError = ""
	x.tt.Frame()
	// 启动页的取消按钮 / 或切换页面看会话状态
	for _, a := range x.tt.AccessAll() {
		if a.Role == mygo.RoleButton && strings.Contains(a.Name, tr.T(i18n.HomeCancelLaunch)) {
			x.tt.ClickAt(a.Bounds.X+a.Bounds.W/2, a.Bounds.Y+a.Bounds.H/2)
			break
		}
	}
	x.settle(800*time.Millisecond, func() bool { return len(x.a.UI.Sessions) == 0 })
	x.logf("after cancel: sessions=%+v lastErr=%q stages=%v", x.a.UI.Sessions, x.a.UI.LastError, x.a.UI.LaunchStages)
	x.snap("r2-launch-03-canceled")

	// 设置 → 管理：维护卡「清理残留进程」可点
	x.a.UI.LastError = ""
	x.a.UI.Select(ui.PageSetupGameManage)
	x.settle(400*time.Millisecond, func() bool { return x.a.UI.Page == ui.PageSetupGameManage })
	x.scrollToLabel(tr.T(i18n.SettingsMaintenance))
	if err := x.clickAny(tr.T(i18n.ActionClean)); err != nil {
		x.logf("click 清理残留进程: %v", err)
	}
	x.settle(300*time.Millisecond, func() bool { return false })
	x.logf("clean processes: lastErr=%q", x.a.UI.LastError)
	x.snap("r2-launch-04-settings-maintenance")
	x.dumpLog()
}

// findInstance 返回测试实例 grp-a 的视图。
func findInstance(x *e2eAudit) ui.InstanceView {
	for _, in := range x.a.UI.Instances {
		if in.Name == "grp-a" {
			return in
		}
	}
	return ui.InstanceView{}
}

func countGroupTexts(x *e2eAudit) int {
	n := 0
	for _, t := range x.tt.Texts() {
		if strings.HasPrefix(t, x.tr.T(i18n.InstancesGroupFavorites)) ||
			strings.HasPrefix(t, x.tr.T(i18n.InstancesGroupModable)) ||
			strings.HasPrefix(t, x.tr.T(i18n.InstancesGroupRegular)) ||
			strings.Contains(t, "生存") {
			n++
		}
	}
	return n
}

// rightClickPageText 右键内容区里名称包含指定实例名的行按钮（避开概览卡片与侧栏同名文本）。
func (x *e2eAudit) rightClickPageText(name string) error {
	for _, a := range x.tt.AccessAll() {
		if a.Role == mygo.RoleButton && a.Bounds.X > 200 && a.Bounds.W > 300 && strings.Contains(a.Name, name) {
			x.tt.RightClickAt(a.Bounds.X+16, a.Bounds.Y+a.Bounds.H/2)
			return nil
		}
	}
	return errNotFound("instance row " + name)
}

// pageRowButtons 返回实例页内容区里的实例行按钮名（用于判断筛选/隐藏是否生效）。
func (x *e2eAudit) pageRowButtons() []string {
	var out []string
	for _, a := range x.tt.AccessAll() {
		if a.Role == mygo.RoleButton && a.Bounds.X > 200 && a.Bounds.W > 300 {
			out = append(out, a.Name)
		}
	}
	return out
}
