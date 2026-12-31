package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/NoelOrin/kusa/internal/ui"
	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

// TestE2EAuditSettingsFlows 实测：关于/更新/反馈/杂项导出导入/管理设置保存。
func TestE2EAuditSettingsFlows(t *testing.T) {
	x := newE2EAudit(t)
	tr := x.tr

	// --- 关于页 ---
	x.a.UI.Select(ui.PageSetupAbout)
	x.settle(300*time.Millisecond, func() bool { return false })
	x.logf("about: version visible=%v platform=%v", x.tt.HasText("v0.1.0"), x.tt.HasText("darwin/arm64"))
	x.snap("set-01-about")
	if err := x.clickAny(tr.T(i18n.ActionOpenLink)); err != nil {
		x.logf("click open link: %v", err)
	} else {
		x.logf("openURLs=%v", x.os.openURLs)
	}
	if err := x.clickAny(tr.T(i18n.ActionCopyLink)); err != nil {
		x.logf("click copy link: %v", err)
	} else {
		x.logf("clipboard=%q", x.os.clipboard)
	}

	// --- 更新页 ---
	x.a.UI.Select(ui.PageSetupUpdate)
	x.settle(300*time.Millisecond, func() bool { return false })
	x.snap("set-02-update")
	if err := x.clickAny("稳定版"); err == nil {
		x.logf("update channel draft=%q", x.a.UI.SettingsDraft.UpdateChannel)
	} else {
		x.logf("click channel: %v", err)
	}
	if err := x.clickText(tr.T(i18n.SetupUpdateCheck)); err != nil {
		x.logf("click check update: %v", err)
	}
	x.settle(3*time.Second, func() bool { return x.a.UI.LastError != "" || x.a.UI.Update.Available })
	x.logf("update check -> err=%q available=%v version=%q", x.a.UI.LastError, x.a.UI.Update.Available, x.a.UI.Update.Version)
	x.snap("set-03-update-checked")

	// --- 反馈页 ---
	x.a.UI.Select(ui.PageSetupFeedback)
	ok := x.settle(15*time.Second, func() bool {
		return !x.tt.HasText("正在获取反馈列表…")
	})
	x.logf("feedback loaded=%v texts=%q", ok, snippet(x.textsJoined(), 600))
	x.snap("set-04-feedback")

	// --- 管理页：改 GameRoot 并保存 ---
	x.a.UI.Select(ui.PageSetupGameManage)
	x.settle(300*time.Millisecond, func() bool { return false })
	x.snap("set-05-manage")
	cfgPath := filepath.Join(x.a.DataDir, "config.json")
	x.logf("config file=%q exists=%v", cfgPath, fileExists(cfgPath))
	gameRoot := filepath.Join(t.TempDir(), "e2egame")
	if err := x.typeInto(tr.T(i18n.SettingsGameRootPlaceholder), gameRoot); err != nil {
		x.logf("type game root: %v", err)
	}
	x.logf("draft GameRoot=%q", x.a.UI.SettingsDraft.GameRoot)
	if err := x.clickAny(tr.T(i18n.ActionSave)); err != nil {
		x.logf("click save: %v", err)
	}
	x.settle(2*time.Second, func() bool { return strings.Contains(x.a.UI.Settings.GameRoot, "e2egame") })
	x.logf("after save: Settings.GameRoot=%q lastErr=%q", x.a.UI.Settings.GameRoot, x.a.UI.LastError)
	if cfgPath != "" {
		if b, err := os.ReadFile(cfgPath); err == nil {
			x.logf("config on disk contains gameRoot: %v", strings.Contains(string(b), "e2egame"))
		}
	}

	// --- 杂项：导出 → 改值 → 导入恢复 ---
	x.a.UI.Select(ui.PageSetupMisc)
	x.settle(300*time.Millisecond, func() bool { return false })
	exportPath := filepath.Join(t.TempDir(), "kusa-settings.json")
	x.os.nextFile = exportPath
	if err := x.clickAny(tr.T(i18n.SettingsExportConfig)); err != nil {
		x.logf("click export: %v", err)
	}
	x.settle(2*time.Second, func() bool { _, err := os.Stat(exportPath); return err == nil })
	exported := ""
	if b, err := os.ReadFile(exportPath); err == nil {
		exported = string(b)
	}
	x.logf("export file exists=%v bytes=%d hasGameRoot=%v", exported != "", len(exported), strings.Contains(exported, "e2egame"))

	// 改一个可观察的设置：通过杂项/管理页把 GameRoot 改为 other
	x.a.UI.Select(ui.PageSetupGameManage)
	x.settle(300*time.Millisecond, func() bool { return false })
	if err := x.typeInto(tr.T(i18n.SettingsGameRootPlaceholder), "-other"); err != nil {
		x.logf("type game root 2: %v", err)
	}
	if err := x.clickAny(tr.T(i18n.ActionSave)); err != nil {
		x.logf("click save 2: %v", err)
	}
	x.settle(2*time.Second, func() bool { return strings.HasSuffix(x.a.UI.Settings.GameRoot, "-other") })
	x.logf("after second save: GameRoot=%q", x.a.UI.Settings.GameRoot)

	x.a.UI.Select(ui.PageSetupMisc)
	x.settle(300*time.Millisecond, func() bool { return false })
	x.os.nextFile = exportPath
	if err := x.clickAny(tr.T(i18n.SettingsImportConfig)); err != nil {
		x.logf("click import: %v", err)
	}
	x.settle(1*time.Second, func() bool { return x.tt.HasText(tr.T(i18n.SettingsImportConfigConfirmTitle)) })
	modal := x.textsJoined()
	x.logf("import confirm visible=%v", strings.Contains(modal, tr.T(i18n.SettingsImportConfigConfirmTitle)))
	x.snap("set-06-import-confirm")
	if strings.Contains(modal, tr.T(i18n.SettingsImportConfigConfirmTitle)) {
		// 弹窗内确认按钮：按坐标点是弹窗里的「导入设置」（页面下方同名按钮会被误点）
		for _, a := range x.tt.AccessAll() {
			if a.Role == 4 && a.Name == tr.T(i18n.SettingsImportConfig) {
				x.logf("import-confirm candidate button bounds=%+v", a.Bounds)
			}
		}
		clicked := false
		for _, a := range x.tt.AccessAll() {
			if a.Role == 4 && a.Name == tr.T(i18n.SettingsImportConfig) && a.Bounds.Y < 600 {
				x.tt.ClickAt(a.Bounds.X+a.Bounds.W/2, a.Bounds.Y+a.Bounds.H/2)
				x.tt.Frame()
				x.tt.Advance(150 * time.Millisecond)
				x.tt.Frame()
				clicked = true
				break
			}
		}
		if !clicked {
			x.logf("no modal confirm button found")
		}
		x.settle(3*time.Second, func() bool { return !strings.HasSuffix(x.a.UI.Settings.GameRoot, "-other") })
		x.logf("after import: UI Settings.GameRoot=%q appConfig.GameRoot=%q lastErr=%q modalStill=%v", x.a.UI.Settings.GameRoot, x.a.configSnapshot().Manage.GameRoot, x.a.UI.LastError, x.tt.HasText(tr.T(i18n.SettingsImportConfigConfirmTitle)))
		if x.tt.HasText(tr.T(i18n.SettingsImportConfigConfirmTitle)) {
			x.snap("set-06b-import-stuck")
		}
	}
	x.snap("set-07-after-import")
	x.dumpLog()
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }

func snippet(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
