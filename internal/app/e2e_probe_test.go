package app

import (
	"context"
	"testing"
	"time"

	mygo "github.com/egoist/mygo/ui"

	"github.com/NoelOrin/kusa/internal/ui"
)

// TestE2EProbeInstancesPage 打印实例设置页的 accessible 元素清单，帮助编写后续断言。
func TestE2EProbeInstanceSettingsPage(t *testing.T) {
	x := newE2EAudit(t)
	if err := x.a.cmdCreateInstance(context.Background(), "e2einst", "1.20.4"); err != nil {
		t.Fatal(err)
	}
	x.a.UI.Select(ui.PageInstanceSettings)
	x.a.UI.SelectedInstance = "e2einst"
	x.tt.Frame()
	x.tt.Advance(300 * time.Millisecond)
	x.tt.Frame()
	for i := 0; i < 6; i++ {
		x.scrollBy(700)
	}
	for _, a := range x.tt.AccessAll() {
		if a.Role == mygo.RoleText {
			continue
		}
		t.Logf("%v|name=%q|value=%q|ph=%q|bounds=%+v", a.Role, a.Name, a.Value, a.Placeholder, a.Bounds)
	}
}

func TestE2EProbeSetupUIPage(t *testing.T) {
	x := newE2EAudit(t)
	x.a.UI.Select(ui.PageSetupUI)
	x.settle(600*time.Millisecond, func() bool { return false })
	x.snap("probe-setupui")
	for _, a := range x.tt.AccessAll() {
		if a.Bounds.Y > 60 && a.Bounds.Y < 860 {
			t.Logf("%v|name=%q|val=%q|ph=%q|checked=%v|bounds=%+v", a.Role, a.Name, a.Value, a.Placeholder, a.Checked, a.Bounds)
		}
	}
	x.dumpLog()
}

func TestE2EProbeLanguageSwitch(t *testing.T) {
	x := newE2EAudit(t)
	x.a.UI.Select(ui.PageSetupLanguage)
	x.settle(500*time.Millisecond, func() bool { return false })
	t.Logf("before: draft.auto=%v settings.auto=%v lang=%q", x.a.UI.SettingsDraft.LanguageAuto, x.a.UI.Settings.LanguageAuto, x.a.UI.SettingsDraft.Language)
	for _, a := range x.tt.AccessAll() {
		if a.Role == mygo.RoleSwitch {
			t.Logf("switch: %+v checked=%v", a.Bounds, a.Checked)
			x.tt.ClickAt(a.Bounds.X+a.Bounds.W/2, a.Bounds.Y+a.Bounds.H/2)
			x.tt.Frame()
			t.Logf("after click frame: draft.auto=%v", x.a.UI.SettingsDraft.LanguageAuto)
			x.tt.Advance(150 * time.Millisecond)
			x.tt.Frame()
			t.Logf("after settle frame: draft.auto=%v settings.auto=%v", x.a.UI.SettingsDraft.LanguageAuto, x.a.UI.Settings.LanguageAuto)
		}
	}
	x.snap("probe-lang-after")
}

func TestE2EProbeMicrosoftLogin(t *testing.T) {
	x := newE2EAudit(t)
	x.a.UI.Select(ui.PageAccounts)
	x.settle(400*time.Millisecond, func() bool { return false })
	x.a.UI.AccountDraft.Method = "microsoft"
	x.tt.Frame()
	x.tt.Advance(150 * time.Millisecond)
	x.tt.Frame()
	if err := x.clickText("登录"); err != nil {
		t.Logf("click 登录: %v", err)
	}
	for i := 0; i < 12; i++ {
		x.tt.Frame()
		x.tt.Advance(60 * time.Millisecond)
		x.tt.Frame()
		t.Logf("frame %d: lastErr=%q busy... accounts=%d", i, x.a.UI.LastError, len(x.a.UI.Accounts))
		time.Sleep(10 * time.Millisecond)
	}
}
