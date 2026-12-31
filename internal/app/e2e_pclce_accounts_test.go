package app

import (
	"testing"
	"time"

	mygo "github.com/egoist/mygo/ui"

	"github.com/NoelOrin/kusa/internal/ui"
	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

func (x *e2eAudit) textField(placeholder string) (mygo.AccessInfo, bool) {
	for _, a := range x.tt.AccessAll() {
		if a.Role == mygo.RoleTextField && (placeholder == "" || a.Placeholder == placeholder) {
			return a, true
		}
	}
	return mygo.AccessInfo{}, false
}

func (x *e2eAudit) typeInto(placeholder, text string) error {
	a, ok := x.textField(placeholder)
	if !ok {
		return errNotFound("textfield " + placeholder)
	}
	x.tt.ClickAt(a.Bounds.X+a.Bounds.W/2, a.Bounds.Y+a.Bounds.H/2)
	x.tt.Frame()
	x.tt.Type(text)
	x.tt.Frame()
	return nil
}

func (x *e2eAudit) clickText(text string) error {
	if err := x.tt.Click(text); err != nil {
		return err
	}
	x.tt.Frame()
	x.tt.Advance(120 * time.Millisecond)
	x.tt.Frame()
	return nil
}

// scrollBy 在内容区滚动（正数向下）。
func (x *e2eAudit) scrollBy(dy float32) {
	x.tt.Wheel(700, 420, 0, dy)
	x.tt.Frame()
	x.tt.Advance(250 * time.Millisecond)
	x.tt.Frame()
}

// clickAny 滚动查找并点击目标文本，模拟用户滚动页面找按钮。
func (x *e2eAudit) clickAny(text string) error {
	if err := x.clickText(text); err == nil {
		return nil
	}
	for i := 0; i < 10; i++ {
		x.scrollBy(-900)
	}
	var lastErr error
	for i := 0; i < 14; i++ {
		if err := x.clickText(text); err == nil {
			return nil
		} else {
			lastErr = err
		}
		x.scrollBy(260)
	}
	return lastErr
}

func (x *e2eAudit) textsJoined() string {
	return "|" + joinTexts(x.tt.Texts()) + "|"
}

func joinTexts(ts []string) string {
	out := ""
	for i, t := range ts {
		if i > 0 {
			out += "|"
		}
		out += t
	}
	return out
}

type errNotFound string

func (e errNotFound) Error() string { return "not found: " + string(e) }

func TestE2EAuditAccountFlow(t *testing.T) {
	x := newE2EAudit(t)
	tr := x.tr
	x.logf("== account flow ==")
	if err := x.clickText(tr.T(i18n.HomeAccountManage)); err != nil {
		t.Fatalf("click account manage: %v", err)
	}
	x.settle(500*time.Millisecond, func() bool { return x.a.UI.Page == ui.PageAccounts })
	x.logf("after click manage: page=%v", x.a.UI.Page)
	x.snap("acct-01-accounts")

	// 1) 空用户名登录
	if err := x.clickText(tr.T(i18n.AccountLogin)); err != nil {
		x.logf("click login (empty): %v", err)
	}
	x.settle(600*time.Millisecond, func() bool { return x.a.UI.LastError != "" })
	x.logf("empty username login -> accounts=%d lastErr=%q", len(x.a.UI.Accounts), x.a.UI.LastError)

	// 2) 单字符用户名登录：离线用户名要求 3-16 位，验证 kusa 是否校验
	if err := x.typeInto(tr.T(i18n.AccountUsernamePlaceholder), "a"); err != nil {
		x.logf("type username a: %v", err)
	} else {
		x.logf("draft username after type=%q", x.a.UI.AccountDraft.Username)
	}
	if err := x.clickText(tr.T(i18n.AccountLogin)); err != nil {
		x.logf("click login (1-char): %v", err)
	}
	ok := x.settle(3*time.Second, func() bool { return len(x.a.UI.Accounts) > 0 })
	x.logf("1-char login settle=%v accounts=%d lastErr=%q activeID=%q", ok, len(x.a.UI.Accounts), x.a.UI.LastError, x.a.UI.ActiveAccountID)
	if len(x.a.UI.Accounts) > 0 {
		x.logf("logged account: %+v", x.a.UI.Accounts[0])
	}
	x.snap("acct-02-after-login")

	// 3) 切回启动页看账号卡
	x.a.UI.Select(ui.PageLaunch)
	x.settle(500*time.Millisecond, func() bool { return x.tt.HasText("a") })
	x.logf("launch page has username: %v, has method label: %v", x.tt.HasText("a"), x.tt.HasText("离线登录"))
	x.snap("acct-03-launch-with-account")

	// 4) 从启动页「账号与皮肤」进入，再注销（确认弹窗）
	if err := x.clickText(tr.T(i18n.HomeAccountManage)); err != nil {
		t.Fatalf("click account manage 2: %v", err)
	}
	x.settle(500*time.Millisecond, func() bool { return x.a.UI.Page == ui.PageAccounts })
	if err := x.clickText(tr.T(i18n.AccountLogout)); err != nil {
		x.logf("click logout: %v", err)
	}
	x.tt.Frame()
	modal := x.textsJoined()
	x.logf("logout confirm modal visible=%v", contains(modal, tr.T(i18n.ModalLogoutTitle)))
	x.snap("acct-04-logout-confirm")
	if contains(modal, tr.T(i18n.ModalLogoutTitle)) {
		// 弹窗主按钮文案 = 注销
		if err := x.clickText(tr.T(i18n.AccountLogout)); err != nil {
			x.logf("click modal logout confirm: %v", err)
		}
		x.settle(2*time.Second, func() bool { return len(x.a.UI.Accounts) == 0 })
		x.logf("after logout accounts=%d activeID=%q lastErr=%q", len(x.a.UI.Accounts), x.a.UI.ActiveAccountID, x.a.UI.LastError)
	}
	x.snap("acct-05-after-logout")
	x.dumpLog()
}

func contains(s, sub string) bool { return len(sub) > 0 && len(s) >= len(sub) && indexOf(s, sub) >= 0 }

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
