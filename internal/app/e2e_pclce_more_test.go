package app

// 临时 UI 深度 E2E 排查脚本（不提交）：继续走查个性化、拖放、右键、存档、工具、社区各类型等链路。

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	mygo "github.com/egoist/mygo/ui"

	"github.com/NoelOrin/kusa/internal/nbt"
	"github.com/NoelOrin/kusa/internal/ui"
	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

// scrollTop 滚回内容区顶部。
func (x *e2eAudit) scrollTop() {
	for i := 0; i < 16; i++ {
		x.scrollBy(-600)
	}
}

// scrollToLabel 滚动直到某标签文本落入视口内（可见区域）。
func (x *e2eAudit) scrollToLabel(text string) bool {
	for i := 0; i < 40; i++ {
		r, ok := x.tt.Find(text)
		if ok && r.Y > 120 && r.Y+r.H < 790 {
			return true
		}
		switch {
		case !ok || r.Y >= 790:
			x.scrollBy(220)
		default:
			x.scrollBy(-220)
		}
	}
	return false
}

// clickButtonInView 滚动查找并点击一个在视口内的按钮（RoleButton，按无障碍名）。
func (x *e2eAudit) clickButtonInView(name string) bool {
	for i := 0; i < 40; i++ {
		for _, a := range x.tt.AccessAll() {
			if a.Role == mygo.RoleButton && a.Name == name && a.Bounds.Y > 110 && a.Bounds.Y+a.Bounds.H < 830 {
				x.tt.ClickAt(a.Bounds.X+a.Bounds.W/2, a.Bounds.Y+a.Bounds.H/2)
				x.tt.Frame()
				x.tt.Advance(120 * time.Millisecond)
				x.tt.Frame()
				return true
			}
		}
		x.scrollBy(220)
	}
	return false
}

// clickButtonBelowLabel 滚动到标签可见后点击其右侧/下方的同名按钮（RoleButton）。
func (x *e2eAudit) clickButtonBelowLabel(label, button string) bool {
	for i := 0; i < 36; i++ {
		r, ok := x.tt.Find(label)
		if ok && r.Y > 120 && r.Y < 790 {
			for _, a := range x.tt.AccessAll() {
				if a.Role == mygo.RoleButton && a.Name == button &&
					a.Bounds.Y >= r.Y-30 && a.Bounds.Y <= r.Y+80 && a.Bounds.X >= r.X+120 {
					x.tt.ClickAt(a.Bounds.X+a.Bounds.W/2, a.Bounds.Y+a.Bounds.H/2)
					x.tt.Frame()
					x.tt.Advance(120 * time.Millisecond)
					x.tt.Frame()
					return true
				}
			}
		}
		switch {
		case !ok || r.Y >= 790:
			x.scrollBy(180)
		default:
			x.scrollBy(-180)
		}
	}
	return false
}

// popupBelow 返回位于某标签文本下方、纵向最近的 PopUpButton（field.Select）。
func (x *e2eAudit) popupBelow(label string) (mygo.AccessInfo, bool) {
	rect, ok := x.tt.Find(label)
	best := mygo.AccessInfo{}
	found := false
	for _, a := range x.tt.AccessAll() {
		if a.Role != mygo.RolePopUpButton {
			continue
		}
		if !ok || a.Bounds.Y < rect.Y {
			continue
		}
		if !found || a.Bounds.Y < best.Bounds.Y {
			best, found = a, true
		}
	}
	return best, found
}

// testE2EAuditCustomizationFlow 走查：个性化 → 自定义 Markdown 主页（选文件、保存、启动页渲染）；
// 隐藏页面（点选、保存、侧栏生效、F12 暂显）；语言切换（切英文、保存、界面变英文）。
func TestE2EAuditCustomizationFlow(t *testing.T) {
	x := newE2EAudit(t)
	tr := x.tr

	if err := x.clickText(tr.T(i18n.TabSetup)); err != nil {
		t.Fatalf("click setup tab: %v", err)
	}
	x.settle(300*time.Millisecond, func() bool { return x.a.UI.Page == ui.PageSetupLaunch })
	if err := x.clickText(tr.T(i18n.NavSetupUI)); err != nil {
		t.Fatalf("click 个性化: %v", err)
	}
	x.settle(500*time.Millisecond, func() bool { return x.a.UI.Page == ui.PageSetupUI })
	x.logf("enter 个性化: page=%v", x.a.UI.Page)

	// ---- 1) 自定义主页 ----
	x.scrollTop()
	found := x.scrollToLabel(tr.T(i18n.SettingsHomepagePreset))
	x.logf("scrollToLabel(主页预设)=%v", found)
	x.snap("cust-01-homepage-section")
	sel, ok := x.popupBelow(tr.T(i18n.SettingsHomepagePreset))
	x.logf("homepage preset select ok=%v value=%q bounds=%+v", ok, sel.Value, sel.Bounds)
	if ok {
		x.tt.ClickAt(sel.Bounds.X+sel.Bounds.W/2, sel.Bounds.Y+sel.Bounds.H/2)
		x.tt.Frame()
		x.tt.Advance(200 * time.Millisecond)
		x.tt.Frame()
		x.snap("cust-02-preset-options")
		// 选项文案
		var opts []string
		for _, a := range x.tt.AccessAll() {
			if a.Role == mygo.RoleButton || a.Role == mygo.RolePopUpButton || a.Role == mygo.RoleRadio {
				if a.Bounds.Y > 0 && strings.Contains(a.Name, "Markdown") {
					opts = append(opts, a.Name)
				}
			}
		}
		x.logf("preset options with Markdown: %v", opts)
		if err := x.clickText(tr.T(i18n.HomepagePresetCustom)); err != nil {
			x.logf("click 自定义 Markdown option: %v", err)
		}
		x.settle(300*time.Millisecond, func() bool { return x.a.UI.SettingsDraft.HomepagePreset == "custom" })
		x.logf("after pick custom: draft=%q", x.a.UI.SettingsDraft.HomepagePreset)
	}
	// 选择 md 文件
	mdPath := filepath.Join(t.TempDir(), "home.md")
	if err := os.WriteFile(mdPath, []byte("# 我的测试主页\n- 第一行内容\n- 第二行内容\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	x.os.nextFile = mdPath
	if x.clickButtonBelowLabel(tr.T(i18n.SettingsHomepageCustomPath), tr.T(i18n.ActionChooseFile)) {
		x.snap("cust-03-custom-path")
		x.settle(600*time.Millisecond, func() bool { return x.a.UI.SettingsDraft.HomepageCustomPath != "" })
	} else {
		x.logf("未找到自定义主页的「选择文件」按钮")
	}
	x.logf("draft homepage path=%q err=%q", x.a.UI.SettingsDraft.HomepageCustomPath, x.a.UI.LastError)

	// 保存
	if err := x.clickAny(tr.T(i18n.ActionSave)); err != nil {
		x.logf("click 保存设置: %v", err)
	}
	ok = x.settle(2*time.Second, func() bool {
		return x.a.UI.Settings.HomepagePreset == "custom" && x.a.UI.Settings.HomepageCustomPath == mdPath
	})
	x.logf("save custom homepage ok=%v preset=%q path=%q lastErr=%q", ok,
		x.a.UI.Settings.HomepagePreset, x.a.UI.Settings.HomepageCustomPath, x.a.UI.LastError)

	// 启动页渲染自定义主页
	x.tt.Key(mygo.Cmd, mygo.Key1)
	x.tt.Frame()
	x.tt.Advance(150 * time.Millisecond)
	x.tt.Frame()
	x.settle(1200*time.Millisecond, func() bool { return x.tt.HasText("我的测试主页") })
	x.logf("launch custom homepage: page=%v hasTitle=%v hasLine1=%v hasLine2=%v",
		x.a.UI.Page, x.tt.HasText("我的测试主页"), x.tt.HasText("第一行内容"), x.tt.HasText("第二行内容"))
	x.snap("cust-04-launch-custom")

	// ---- 2) 隐藏页面（经 UI 点选 + 保存） ----
	x.tt.Key(mygo.Cmd, mygo.Key5)
	x.tt.Frame()
	x.tt.Advance(150 * time.Millisecond)
	x.tt.Frame()
	if err := x.clickText(tr.T(i18n.NavSetupUI)); err != nil {
		x.logf("nav 个性化 again: %v", err)
	}
	x.settle(300*time.Millisecond, func() bool { return x.a.UI.Page == ui.PageSetupUI })
	x.scrollTop()
	found = x.scrollToLabel(tr.T(i18n.SettingsHiddenPagesTitle))
	x.logf("scrollToLabel(隐藏页面)=%v", found)
	x.snap("cust-05-hidden-pages")
	clickedChip := x.clickButtonInView(tr.T(i18n.NavDownloadMod))
	x.logf("click 隐藏 chip 模组=%v draftHidden=%q", clickedChip, x.a.UI.SettingsDraft.HiddenPages)
	if err := x.clickAny(tr.T(i18n.ActionSave)); err != nil {
		x.logf("save hidden: %v", err)
	}
	ok = x.settle(2*time.Second, func() bool {
		return strings.Contains(strings.Join(x.a.UI.Settings.HiddenPages, ","), "download.mod")
	})
	x.logf("saved hidden=%v pages=%v lastErr=%q", ok, x.a.UI.Settings.HiddenPages, x.a.UI.LastError)

	// 下载标签：模组子页应消失
	x.tt.Key(mygo.Cmd, mygo.Key2)
	x.tt.Frame()
	x.tt.Advance(200 * time.Millisecond)
	x.tt.Frame()
	x.logf("download tab after hide: hasModLabel=%v", strings.Contains(x.textsJoined(), "|"+tr.T(i18n.NavDownloadMod)+"|"))
	x.snap("cust-06-download-hidden")
	x.tt.Key(0, mygo.KeyF12)
	x.tt.Frame()
	x.tt.Advance(200 * time.Millisecond)
	x.tt.Frame()
	x.tt.Frame()
	x.logf("after F12: hasModLabel=%v", strings.Contains(x.textsJoined(), "|"+tr.T(i18n.NavDownloadMod)+"|"))
	x.tt.Key(0, mygo.KeyF12)
	x.tt.Frame()
	x.tt.Advance(200 * time.Millisecond)
	x.tt.Frame()
	x.tt.Frame()
	x.logf("after F12 again: hasModLabel=%v", strings.Contains(x.textsJoined(), "|"+tr.T(i18n.NavDownloadMod)+"|"))

	// ---- 3) 语言切换 ----
	x.tt.Key(mygo.Cmd, mygo.Key5)
	x.tt.Frame()
	x.tt.Advance(150 * time.Millisecond)
	x.tt.Frame()
	if err := x.clickText(tr.T(i18n.NavSetupLanguage)); err != nil {
		x.logf("nav 语言: %v", err)
	}
	x.settle(400*time.Millisecond, func() bool { return x.a.UI.Page == ui.PageSetupLanguage })
	x.snap("cust-07-language")
	// 界面语言选择（默认不跟随系统，直接有下拉）
	x.logf("language: auto=%v draft=%q", x.a.UI.SettingsDraft.LanguageAuto, x.a.UI.SettingsDraft.Language)
	sel, ok = x.popupBelow(tr.T(i18n.SettingsLanguageAuto))
	x.logf("language select ok=%v value=%q bounds=%+v", ok, sel.Value, sel.Bounds)
	if ok {
		x.tt.ClickAt(sel.Bounds.X+sel.Bounds.W/2, sel.Bounds.Y+sel.Bounds.H/2)
		x.tt.Frame()
		x.tt.Advance(200 * time.Millisecond)
		x.tt.Frame()
		x.snap("cust-07-language-options")
		if err := x.clickText(tr.T(i18n.LabelLanguageEn)); err != nil {
			x.logf("pick English: %v", err)
		}
		x.settle(200*time.Millisecond, func() bool { return x.a.UI.SettingsDraft.Language == i18n.LangEnglish })
		x.logf("after pick English: draft=%q", x.a.UI.SettingsDraft.Language)
	}
	if err := x.clickAny(tr.T(i18n.ActionSave)); err != nil {
		x.logf("save language: %v", err)
	}
	ok = x.settle(2*time.Second, func() bool { return x.a.UI.Settings.Language == i18n.LangEnglish })
	x.logf("save language ok=%v settings.Language=%q lastErr=%q", ok, x.a.UI.Settings.Language, x.a.UI.LastError)
	x.settle(500*time.Millisecond, func() bool { return x.tt.HasText("Settings") })
	x.logf("after language switch: hasEnglishTab=%v hasEnglishLanguageCard=%v", x.tt.HasText("Settings"), x.tt.HasText("Language"))
	x.snap("cust-08-english")

	x.dumpLog()
}

// TestE2EAuditDropMenuTools 走查：实例选择页右键菜单、拖放路由（txt 不支持 / zip 弹出导入确认 / md 设为自定义主页 / jar 在实例设置页导入 Mod）、
// 百宝箱（清理残留进程、崩溃分析、任务管理）。
func TestE2EAuditDropMenuTools(t *testing.T) {
	x := newE2EAudit(t)
	tr := x.tr
	if err := x.a.cmdCreateInstance(t.Context(), "e2edrop", "1.20.4"); err != nil {
		t.Fatal(err)
	}
	x.settle(300*time.Millisecond, func() bool { return len(x.a.UI.Instances) > 0 })
	x.snap("drop-00-launch")

	// 1) 侧栏「当前实例」→ 实例选择页
	if err := x.clickText(tr.T(i18n.SetupInstance)); err != nil {
		x.logf("click 当前实例: %v", err)
	}
	x.settle(500*time.Millisecond, func() bool { return x.a.UI.Page == ui.PageInstances })
	x.logf("enter instances: page=%v", x.a.UI.Page)
	x.snap("drop-01-instances")

	// 2) 右键实例行 → 上下文菜单
	if err := x.tt.RightClick("e2edrop"); err != nil {
		x.logf("right click instance: %v", err)
	}
	x.tt.Frame()
	x.settle(300*time.Millisecond, func() bool { return false })
	menuTexts := x.textsJoined()
	x.logf("context menu visible: select=%v settings=%v open=%v",
		strings.Contains(menuTexts, "|"+tr.T(i18n.ActionSelect)+"|"),
		strings.Contains(menuTexts, "|"+tr.T(i18n.ActionInstanceSettings)+"|"),
		strings.Contains(menuTexts, "|"+tr.T(i18n.ActionOpenFolder)+"|"))
	x.snap("drop-02-context-menu")
	if strings.Contains(menuTexts, tr.T(i18n.ActionInstanceSettings)) {
		if err := x.clickText(tr.T(i18n.ActionInstanceSettings)); err != nil {
			x.logf("click menu 实例设置: %v", err)
		}
		x.settle(500*time.Millisecond, func() bool { return x.a.UI.Page == ui.PageInstanceSettings })
		x.logf("after menu 实例设置: page=%v", x.a.UI.Page)
	}

	// 3) 拖入 .txt → 不支持提示
	txtPath := filepath.Join(t.TempDir(), "note.txt")
	_ = os.WriteFile(txtPath, []byte("hello"), 0o644)
	x.tt.DropFiles(700, 420, txtPath)
	x.tt.Frame()
	x.settle(200*time.Millisecond, func() bool { return x.a.UI.LastError != "" })
	x.logf("drop txt on instance settings: lastErr=%q", x.a.UI.LastError)

	// 4) 拖入 .jar → 弹出确认（导入 Mod）
	jarPath := filepath.Join(t.TempDir(), "demo-mod.jar")
	_ = os.WriteFile(jarPath, []byte("not a real jar"), 0o644)
	x.a.UI.LastError = ""
	taken := x.tt.DropFiles(700, 420, jarPath)
	x.tt.Frame()
	x.settle(300*time.Millisecond, func() bool { return false })
	dropModal := x.textsJoined()
	x.logf("drop jar taken=%v confirmTitle=%v bodyHasName=%v", taken,
		strings.Contains(dropModal, tr.T(i18n.DropImportTitle)), strings.Contains(dropModal, "demo-mod.jar"))
	x.snap("drop-03-jar-confirm")
	if strings.Contains(dropModal, tr.T(i18n.DropImportTitle)) {
		if err := x.clickText(tr.T(i18n.ActionImport)); err != nil {
			x.logf("click 导入 confirm: %v", err)
		}
		x.settle(1*time.Second, func() bool { return false })
		x.logf("after jar import: lastErr=%q", x.a.UI.LastError)
	}

	// 5) 拖入 .md → 设为自定义主页并保存
	mdPath := filepath.Join(t.TempDir(), "dropped.md")
	_ = os.WriteFile(mdPath, []byte("# 拖入的主页\n- 来自拖放\n"), 0o644)
	x.tt.DropFiles(700, 420, mdPath)
	x.tt.Frame()
	ok := x.settle(2*time.Second, func() bool {
		return x.a.UI.Settings.HomepagePreset == "custom" && x.a.UI.Settings.HomepageCustomPath == mdPath
	})
	x.logf("drop md -> custom homepage saved=%v preset=%q path=%q lastErr=%q", ok,
		x.a.UI.Settings.HomepagePreset, x.a.UI.Settings.HomepageCustomPath, x.a.UI.LastError)

	// 6) 回到实例选择页拖入 .zip → 导入确认
	x.a.UI.Select(ui.PageInstances)
	x.settle(300*time.Millisecond, func() bool { return x.a.UI.Page == ui.PageInstances })
	zipPath := filepath.Join(t.TempDir(), "pack.zip")
	_ = os.WriteFile(zipPath, []byte("PK"), 0o644)
	x.a.UI.LastError = ""
	x.tt.DropFiles(700, 420, zipPath)
	x.tt.Frame()
	x.settle(300*time.Millisecond, func() bool { return false })
	zipModal := x.textsJoined()
	x.logf("drop zip on instances: confirmTitle=%v bodyHasName=%v", strings.Contains(zipModal, tr.T(i18n.DropImportTitle)), strings.Contains(zipModal, "pack.zip"))
	if strings.Contains(zipModal, tr.T(i18n.DropImportTitle)) {
		// 取消（Esc 关弹窗）
		x.tt.Key(0, mygo.KeyEscape)
		x.tt.Frame()
		x.settle(200*time.Millisecond, func() bool { return x.a.UI.Page == ui.PageInstances })
		x.logf("after esc: page=%v modalGone=%v", x.a.UI.Page, !strings.Contains(x.textsJoined(), tr.T(i18n.DropImportTitle)))
	}

	// 7) 工具：清理 / 崩溃分析 / 任务列表
	x.tt.Key(mygo.Cmd, mygo.Key4)
	x.tt.Frame()
	x.tt.Advance(150 * time.Millisecond)
	x.tt.Frame()
	x.logf("tools tab: page=%v", x.a.UI.Page)
	x.snap("drop-04-tools")
	if err := x.clickText(tr.T(i18n.ActionClean)); err != nil {
		x.logf("click 清理残留进程: %v", err)
	}
	x.settle(1*time.Second, func() bool { return x.a.UI.LastError != "" })
	x.logf("after clean: lastErr=%q texts=%s", x.a.UI.LastError, x.textsJoined())
	if err := x.clickText(tr.T(i18n.NavCrash)); err != nil {
		x.logf("click 崩溃分析子菜单: %v", err)
	}
	x.settle(300*time.Millisecond, func() bool { return x.a.UI.Page == ui.PageCrash })
	x.logf("after click 崩溃分析: page=%v", x.a.UI.Page)
	if err := x.clickText(tr.T(i18n.NavTasks)); err != nil {
		x.logf("click 任务列表子菜单: %v", err)
	}
	x.settle(400*time.Millisecond, func() bool { return x.a.UI.Page == ui.PageTasks })
	x.logf("after click 任务列表: page=%v", x.a.UI.Page)
	x.snap("drop-05-tasks")
	x.logf("tasks page texts=%s", x.textsJoined())

	x.dumpLog()
}

// TestE2EAuditSavesFlow 走查存档管理页：列表展示（名称/版本/模式/时间/大小）、导出备份、删除（确认弹窗 → 回收站）、导入恢复。
func TestE2EAuditSavesFlow(t *testing.T) {
	x := newE2EAudit(t)
	tr := x.tr
	if err := x.a.cmdCreateInstance(t.Context(), "e2esave", "1.20.4"); err != nil {
		t.Fatal(err)
	}
	savesDir := filepath.Join(x.a.DataDir, "instances", "e2esave", "saves")
	worldDir := filepath.Join(savesDir, "MyWorld")
	if err := os.MkdirAll(filepath.Join(worldDir, "region"), 0o755); err != nil {
		t.Fatal(err)
	}
	root := map[string]any{
		"Data": map[string]any{
			"LevelName":   "我的主世界",
			"DataVersion": int32(3700),
			"Version":     map[string]any{"Name": "1.20.4", "Id": int32(3700)},
			"GameMode":    int32(1),
			"Difficulty":  int32(2),
			"Time":        int64(999),
			"DayTime":     int64(6000),
			"LastPlayed":  int64(1700000000000),
		},
	}
	if err := nbt.WriteGzip(filepath.Join(worldDir, "level.dat"), root); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(worldDir, "region", "r.0.0.mca"), make([]byte, 4096), 0o644)
	broken := filepath.Join(savesDir, "BrokenWorld")
	_ = os.MkdirAll(broken, 0o755)
	_ = os.WriteFile(filepath.Join(broken, "level.dat"), []byte("not gzip"), 0o644)

	x.settle(300*time.Millisecond, func() bool { return len(x.a.UI.Instances) > 0 })
	x.logf("after create: instances=%v selected=%q dataDir=%q", instNames(x.a.UI.Instances), x.a.UI.SelectedInstance, x.a.DataDir)
	if sv, err := x.a.cmdListSaves(t.Context(), "e2esave"); err != nil {
		x.logf("cmdListSaves(with broken world) err=%v", err)
	} else {
		for _, v := range sv {
			x.logf("cmdListSaves: %+v", v)
		}
	}
	x.snap("saves-00-launch")
	// 截图后先看有损坏存档时页面如何呈现
	x.a.UI.Select(ui.PageSaves)
	x.settle(1200*time.Millisecond, func() bool { return false })
	x.logf("saves page with broken world: saves=%d lastErr=%q texts=%s", len(x.a.UI.Saves), x.a.UI.LastError, x.textsJoined())
	x.snap("saves-01-broken-world")
	// 移除损坏存档后重新加载（页面每次渲染都会重试加载）
	_ = os.RemoveAll(broken)
	x.settle(1500*time.Millisecond, func() bool { return len(x.a.UI.Saves) > 0 })
	x.logf("saves page (broken removed)=%v saves=%d lastErr=%q", x.a.UI.Page, len(x.a.UI.Saves), x.a.UI.LastError)
	for _, sv := range x.a.UI.Saves {
		x.logf("save: %+v", sv)
	}
	x.snap("saves-02-list")

	// 导出备份
	exportPath := filepath.Join(t.TempDir(), "MyWorld-backup.zip")
	x.os.nextFile = exportPath
	if err := x.clickAny(tr.T(i18n.SaveExport)); err != nil {
		x.logf("click 导出备份: %v", err)
	}
	ok := x.settle(3*time.Second, func() bool { _, err := os.Stat(exportPath); return err == nil })
	if fi, err := os.Stat(exportPath); err == nil {
		x.logf("export ok=%v size=%d lastErr=%q", ok, fi.Size(), x.a.UI.LastError)
	} else {
		x.logf("export ok=%v stat err=%v lastErr=%q", ok, err, x.a.UI.LastError)
	}

	// 删除（确认弹窗 → 回收站）
	if err := x.clickAny(tr.T(i18n.SaveDelete)); err != nil {
		x.logf("click 删除存档: %v", err)
	}
	x.tt.Frame()
	modal := x.textsJoined()
	x.logf("delete confirm title=%v trashBtn=%v", strings.Contains(modal, tr.T(i18n.ModalDeleteTitle)), strings.Contains(modal, tr.T(i18n.ModalTrash)))
	x.snap("saves-03-delete-confirm")
	if strings.Contains(modal, tr.T(i18n.ModalTrash)) {
		if err := x.clickText(tr.T(i18n.ModalTrash)); err != nil {
			x.logf("click 移到回收站: %v", err)
		}
		x.settle(2*time.Second, func() bool { return len(x.a.UI.Saves) == 0 })
		x.logf("after delete: saves=%d trashed=%v lastErr=%q", len(x.a.UI.Saves), x.os.trashed, x.a.UI.LastError)
	}
	x.snap("saves-04-after-delete")

	// 导入恢复
	x.os.nextFile = exportPath
	if err := x.clickAny(tr.T(i18n.SaveImport)); err != nil {
		x.logf("click 导入存档: %v", err)
	}
	x.settle(3*time.Second, func() bool { return len(x.a.UI.Saves) > 0 })
	x.logf("after import: saves=%d lastErr=%q", len(x.a.UI.Saves), x.a.UI.LastError)
	for _, sv := range x.a.UI.Saves {
		x.logf("save(after import): %+v", sv)
	}
	x.snap("saves-05-after-import")

	x.dumpLog()
}

// TestE2EAuditSkinAndLoginMethods 走查账号页：离线账号查看皮肤（是否报错）、上传皮肤限制提示；
// 切换到 Microsoft 正版登录（默认未配 Client ID）点击登录的反馈；切换到 Yggdrasil 的字段与空提交反馈。
func TestE2EAuditSkinAndLoginMethods(t *testing.T) {
	x := newE2EAudit(t)
	tr := x.tr
	if err := x.clickText(tr.T(i18n.HomeAccountManage)); err != nil {
		t.Fatalf("click account manage: %v", err)
	}
	x.settle(500*time.Millisecond, func() bool { return x.a.UI.Page == ui.PageAccounts })
	x.logf("accounts page=%v", x.a.UI.Page)

	// 1) 登录一个离线账号
	if err := x.typeInto(tr.T(i18n.AccountUsernamePlaceholder), "e2eskin"); err != nil {
		x.logf("type username: %v", err)
	}
	if err := x.clickText(tr.T(i18n.AccountLogin)); err != nil {
		x.logf("click login: %v", err)
	}
	x.settle(3*time.Second, func() bool { return len(x.a.UI.Accounts) > 0 })
	x.logf("login: accounts=%d lastErr=%q", len(x.a.UI.Accounts), x.a.UI.LastError)
	x.snap("skin-01-accounts")

	// 2) 查看皮肤（离线账号）
	if err := x.clickAny(tr.T(i18n.AccountSkinView)); err != nil {
		x.logf("click 查看皮肤: %v", err)
	}
	x.settle(1*time.Second, func() bool { return x.a.UI.LastError != "" || x.a.UI.AccountSkin.PlayerName != "" })
	x.logf("after 查看皮肤: lastErr=%q skin=%+v", x.a.UI.LastError, x.a.UI.AccountSkin)
	x.snap("skin-02-after-view")
	afterView := x.textsJoined()
	x.logf("after 查看皮肤 texts has 账号皮肤=%v hasUploadUnsupported=%v", strings.Contains(afterView, tr.T(i18n.AccountSkinTitle)), strings.Contains(afterView, tr.T(i18n.AccountSkinUploadUnsupported)))

	// 3) 切到 Microsoft 正版登录
	methodSel := mygo.AccessInfo{}
	for _, a := range x.tt.AccessAll() {
		if a.Role == mygo.RolePopUpButton && a.Value == "offline" {
			methodSel = a
			break
		}
	}
	x.logf("method select value=%q bounds=%+v", methodSel.Value, methodSel.Bounds)
	if methodSel.Bounds.W > 0 {
		x.tt.ClickAt(methodSel.Bounds.X+methodSel.Bounds.W/2, methodSel.Bounds.Y+methodSel.Bounds.H/2)
		x.tt.Frame()
		x.tt.Advance(200 * time.Millisecond)
		x.tt.Frame()
		if err := x.clickText(tr.T(i18n.AccountMethodMicrosoft)); err != nil {
			x.logf("pick Microsoft: %v", err)
		}
		x.settle(300*time.Millisecond, func() bool { return x.a.UI.AccountDraft.Method == "microsoft" })
		x.logf("draft method=%q", x.a.UI.AccountDraft.Method)
		x.a.UI.LastError = ""
		if err := x.clickAny(tr.T(i18n.AccountLogin)); err != nil {
			x.logf("click login (microsoft): %v", err)
		}
		x.settle(1*time.Second, func() bool { return x.a.UI.LastError != "" })
		x.logf("microsoft login -> lastErr=%q", x.a.UI.LastError)
		x.snap("skin-03-microsoft-login")
	}

	// 4) 切到 Yggdrasil
	methodSel = mygo.AccessInfo{}
	for _, a := range x.tt.AccessAll() {
		if a.Role == mygo.RolePopUpButton && a.Value == "microsoft" {
			methodSel = a
			break
		}
	}
	x.logf("method select(microsoft) bounds=%+v", methodSel.Bounds)
	if methodSel.Bounds.W > 0 {
		x.tt.ClickAt(methodSel.Bounds.X+methodSel.Bounds.W/2, methodSel.Bounds.Y+methodSel.Bounds.H/2)
		x.tt.Frame()
		x.tt.Advance(200 * time.Millisecond)
		x.tt.Frame()
		if err := x.clickText(tr.T(i18n.AccountMethodYggdrasil)); err != nil {
			x.logf("pick Yggdrasil: %v", err)
		}
		x.settle(300*time.Millisecond, func() bool { return x.a.UI.AccountDraft.Method == "yggdrasil" })
		x.logf("draft method=%q", x.a.UI.AccountDraft.Method)
		x.snap("skin-04-yggdrasil-form")
		x.a.UI.LastError = ""
		if err := x.clickAny(tr.T(i18n.AccountLogin)); err != nil {
			x.logf("click login (yggdrasil): %v", err)
		}
		x.settle(1*time.Second, func() bool { return x.a.UI.LastError != "" })
		x.logf("yggdrasil login (empty) -> lastErr=%q", x.a.UI.LastError)
	}

	x.dumpLog()
}

// TestE2EAuditCommunityTypes 走查下载-社区资源各类型子页（资源包/光影/数据包/整合包/世界）的搜索链路。
func TestE2EAuditCommunityTypes(t *testing.T) {
	x := newE2EAudit(t)
	tr := x.tr
	cases := []struct {
		page  ui.Page
		query string
		slug  string
	}{
		{ui.PageDownloadResourcePack, "faithful", "resourcepack"},
		{ui.PageDownloadShader, "complementary", "shader"},
		{ui.PageDownloadDataPack, "terralith", "datapack"},
		{ui.PageDownloadModpack, "fabulously optimized", "modpack"},
		{ui.PageDownloadWorld, "world", "world"},
	}
	for _, tc := range cases {
		x.a.UI.Select(tc.page)
		x.a.UI.CompSearch = ""
		x.a.UI.CompTag = ""
		x.a.UI.CompVersion = ""
		x.a.UI.CompLoader = ""
		x.a.UI.CompSource = "modrinth"
		x.a.UI.CompResults = nil
		x.a.UI.CompResultsPage = 0
		x.a.UI.CompTotal = 0
		x.a.UI.LastError = ""
		x.settle(600*time.Millisecond, func() bool { return false })
		x.logf("== page %v (%s) source=%q query=%q results=%d", tc.page, tc.slug, x.a.UI.CompSource, x.a.UI.CompSearch, len(x.a.UI.CompResults))
		// 搜索框是否出现
		if _, ok := x.textField(tr.T(i18n.CompSearchPlaceholder)); !ok {
			x.logf("page %s: 无搜索输入框 texts=%s", tc.slug, x.textsJoined())
			x.snap("comp-types-" + tc.slug + "-nosearch")
			continue
		}
		if err := x.typeInto(tr.T(i18n.CompSearchPlaceholder), tc.query); err != nil {
			x.logf("page %s type query: %v", tc.slug, err)
		}
		if err := x.clickText(tr.T(i18n.CompSearchAction)); err != nil {
			x.logf("page %s click search: %v", tc.slug, err)
		}
		ok := x.settle(25*time.Second, func() bool {
			return x.a.UI.CompResultsPage == tc.page && !x.a.UI.CompSearching && (len(x.a.UI.CompResults) > 0 || x.a.UI.LastError != "")
		})
		x.logf("page %s: settle=%v results=%d total=%d searching=%v lastErr=%q", tc.slug, ok, len(x.a.UI.CompResults), x.a.UI.CompTotal, x.a.UI.CompSearching, x.a.UI.LastError)
		if len(x.a.UI.CompResults) > 0 {
			x.logf("page %s first: %+v", tc.slug, x.a.UI.CompResults[0])
		}
		x.snap("comp-types-" + tc.slug)
	}
	x.dumpLog()
}

// TestE2EAuditInstallerPages 走查下载-安装包各子页（游戏安装包 + 各加载器）：页面实际呈现什么，能否发起安装。
func TestE2EAuditInstallerPages(t *testing.T) {
	x := newE2EAudit(t)
	pages := []ui.Page{
		ui.PageDownloadClient, ui.PageDownloadOptiFine, ui.PageDownloadForge, ui.PageDownloadNeoForge,
		ui.PageDownloadFabric, ui.PageDownloadLegacyFabric,
		ui.PageDownloadLabyMod, ui.PageDownloadLiteLoader,
	}
	for _, p := range pages {
		x.a.UI.Select(p)
		x.settle(1*time.Second, func() bool { return false })
		if p == ui.PageDownloadFabric || p == ui.PageDownloadLegacyFabric {
			x.settle(15*time.Second, func() bool { return !x.tt.HasText("加载中……") })
		}
		x.logf("== installer page %v label=%q lastErr=%q texts=%s", p, x.tr.T(ui.LabelKey(p)), x.a.UI.LastError, x.textsJoined())
		x.snap("instpg-" + pageSlug(p))
	}
	x.dumpLog()
}

// TestE2EAuditInstanceIOAndJava 走查：实例导出 zip / 导出整合包 / 导入实例压缩包（含同名冲突反馈）、Java 设置页。
func TestE2EAuditInstanceIOAndJava(t *testing.T) {
	x := newE2EAudit(t)
	tr := x.tr
	if err := x.a.cmdCreateInstance(t.Context(), "e2eio", "1.20.4"); err != nil {
		t.Fatal(err)
	}
	// 放点内容进去：一个 mods 文件、一个 config
	instDir := filepath.Join(x.a.DataDir, "instances", "e2eio")
	_ = os.MkdirAll(filepath.Join(instDir, "mods"), 0o755)
	_ = os.MkdirAll(filepath.Join(instDir, "config"), 0o755)
	_ = os.WriteFile(filepath.Join(instDir, "mods", "demo.jar"), []byte("jar"), 0o644)
	_ = os.WriteFile(filepath.Join(instDir, "config", "demo.toml"), []byte("k=1"), 0o644)
	x.settle(300*time.Millisecond, func() bool { return len(x.a.UI.Instances) > 0 })
	x.logf("created: instances=%v selected=%q", instNames(x.a.UI.Instances), x.a.UI.SelectedInstance)

	// 进实例设置页（走 UI：点侧栏实例名 → 实例选择页 → 实例设置按钮）
	if err := x.clickText("e2eio"); err != nil {
		x.logf("click sidebar instance: %v", err)
	}
	x.settle(400*time.Millisecond, func() bool { return x.a.UI.Page == ui.PageInstances })
	x.logf("after click instance: page=%v", x.a.UI.Page)
	x.snap("io-01-instances")
	if err := x.clickText(tr.T(i18n.ActionInstanceSettings)); err != nil {
		x.logf("click 实例设置: %v", err)
	}
	x.settle(400*time.Millisecond, func() bool { return x.a.UI.Page == ui.PageInstanceSettings })
	x.logf("instance settings: page=%v", x.a.UI.Page)

	// 导出实例 zip
	instZip := filepath.Join(t.TempDir(), "e2eio-instance.zip")
	x.os.nextFile = instZip
	if err := x.clickAny(tr.T(i18n.InstanceExport)); err != nil {
		x.logf("click 导出实例: %v", err)
	}
	ok := x.settle(3*time.Second, func() bool { fi, err := os.Stat(instZip); return err == nil && fi.Size() > 0 })
	if fi, err := os.Stat(instZip); err == nil {
		x.logf("export instance ok=%v size=%d lastErr=%q", ok, fi.Size(), x.a.UI.LastError)
	} else {
		x.logf("export instance ok=%v err=%v lastErr=%q", ok, err, x.a.UI.LastError)
	}

	// 导出整合包
	packZip := filepath.Join(t.TempDir(), "e2eio-modpack.zip")
	x.os.nextFile = packZip
	if err := x.clickAny(tr.T(i18n.InstanceExportModpack)); err != nil {
		x.logf("click 导出整合包: %v", err)
	}
	ok = x.settle(3*time.Second, func() bool { fi, err := os.Stat(packZip); return err == nil && fi.Size() > 0 })
	if fi, err := os.Stat(packZip); err == nil {
		x.logf("export modpack ok=%v size=%d lastErr=%q", ok, fi.Size(), x.a.UI.LastError)
	} else {
		x.logf("export modpack ok=%v err=%v lastErr=%q", ok, err, x.a.UI.LastError)
	}

	// 回实例选择页导入这个 zip（同名冲突？）
	x.tt.Key(0, mygo.KeyEscape)
	x.tt.Frame()
	x.tt.Advance(150 * time.Millisecond)
	x.tt.Frame()
	x.logf("after esc: page=%v", x.a.UI.Page)
	if x.a.UI.Page != ui.PageInstances {
		x.a.UI.Select(ui.PageInstances)
		x.settle(300*time.Millisecond, func() bool { return x.a.UI.Page == ui.PageInstances })
	}
	x.os.nextFile = instZip
	x.a.UI.LastError = ""
	if err := x.clickAny(tr.T(i18n.InstancesImport)); err != nil {
		x.logf("click 导入实例压缩包: %v", err)
	}
	x.settle(3*time.Second, func() bool { return x.a.UI.LastError != "" })
	x.logf("import instance zip -> instances=%v lastErr=%q", instNames(x.a.UI.Instances), x.a.UI.LastError)
	x.snap("io-02-after-import")

	// Java 设置页
	x.tt.Key(mygo.Cmd, mygo.Key5)
	x.tt.Frame()
	x.tt.Advance(150 * time.Millisecond)
	x.tt.Frame()
	if err := x.clickText(tr.T(i18n.NavSetupJava)); err != nil {
		x.logf("click Java: %v", err)
	}
	x.settle(500*time.Millisecond, func() bool { return x.a.UI.Page == ui.PageSetupJava })
	x.logf("java page=%v texts=%s", x.a.UI.Page, x.textsJoined())
	if err := x.clickText(tr.T(i18n.ActionRefreshJava)); err != nil {
		x.logf("click 刷新 Java: %v", err)
	}
	x.settle(1*time.Second, func() bool { return false })
	x.logf("after refresh java: runtimes=%d lastErr=%q texts=%s", len(x.a.UI.JavaRuntimes), x.a.UI.LastError, x.textsJoined())
	x.snap("io-03-java")

	x.dumpLog()
}

// TestE2EAuditModsCard 走查实例设置页的 Mod 卡：列表（假 jar 是否显示/报错）、启用/禁用、检查更新、右键菜单。
func TestE2EAuditModsCard(t *testing.T) {
	x := newE2EAudit(t)
	tr := x.tr
	if err := x.a.cmdCreateInstance(t.Context(), "e2emod", "1.20.4"); err != nil {
		t.Fatal(err)
	}
	modsDir := filepath.Join(x.a.DataDir, "instances", "e2emod", "mods")
	_ = os.MkdirAll(modsDir, 0o755)
	_ = os.WriteFile(filepath.Join(modsDir, "sodium.jar"), []byte("not a zip"), 0o644)
	_ = os.WriteFile(filepath.Join(modsDir, "sodium.jar.disabled"), []byte("not a zip"), 0o644)
	x.settle(300*time.Millisecond, func() bool { return len(x.a.UI.Instances) > 0 })
	x.a.UI.Select(ui.PageInstanceSettings)
	x.settle(1200*time.Millisecond, func() bool { return len(x.a.UI.InstanceMods) > 0 || x.a.UI.LastError != "" })
	x.logf("mods page: page=%v mods=%d lastErr=%q draft.Name=%q", x.a.UI.Page, len(x.a.UI.InstanceMods), x.a.UI.LastError, x.a.UI.InstanceSettingsDraft.Name)
	for _, m := range x.a.UI.InstanceMods {
		x.logf("mod: %+v", m)
	}
	x.scrollTop()
	found := x.scrollToLabel(tr.T(i18n.InstanceMods))
	x.logf("scrollToLabel(mods)=%v", found)
	x.snap("mods-01-card")
	x.logf("mods card texts=%s", x.textsJoined())

	// 启用/禁用第一个 mod
	if len(x.a.UI.InstanceMods) > 0 {
		m0 := x.a.UI.InstanceMods[0]
		var toggle string
		if m0.Enabled {
			toggle = tr.T(i18n.InstanceModDisable)
		} else {
			toggle = tr.T(i18n.InstanceModEnable)
		}
		if err := x.clickAny(toggle); err != nil {
			x.logf("click toggle mod: %v", err)
		}
		x.settle(2*time.Second, func() bool {
			for _, m := range x.a.UI.InstanceMods {
				if m.FileName == m0.FileName {
					return m.Enabled != m0.Enabled
				}
			}
			return false
		})
		x.logf("after toggle: lastErr=%q mods=%d", x.a.UI.LastError, len(x.a.UI.InstanceMods))
		for _, m := range x.a.UI.InstanceMods {
			x.logf("mod(after toggle): %+v", m)
		}
		x.snap("mods-02-after-toggle")
	}

	// 检查 Mod 更新
	x.a.UI.LastError = ""
	if err := x.clickAny(tr.T(i18n.ModUpdateCheck)); err != nil {
		x.logf("click 检查更新: %v", err)
	}
	x.settle(10*time.Second, func() bool { return len(x.a.UI.ModUpdates) > 0 || x.a.UI.LastError != "" })
	x.logf("check updates: updates=%d lastErr=%q", len(x.a.UI.ModUpdates), x.a.UI.LastError)
	for _, u := range x.a.UI.ModUpdates {
		x.logf("update: %+v", u)
	}
	x.logf("check updates texts=%s", x.textsJoined())
	x.snap("mods-03-update-check")

	x.dumpLog()
}
