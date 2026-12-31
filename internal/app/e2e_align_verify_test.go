package app

// 临时的「内置密钥对齐」UI 深度 E2E 复验脚本（不提交）：
// 1) 设置 → 启动「正版验证方式」下拉默认设备代码流、可切授权代码流并落盘；杂项无密钥输入项；
// 2) 未内置 Client ID 时账号页 Microsoft 直接提示未内置、点登录本地报错；CurseForge 源无内置 key 提示；
// 3) 内置 Client ID（env 模拟开发注入）+ 本地假 OAuth 服务：点登录后账号页显示设备代码，轮询成功后账号出现、提示清除。

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/NoelOrin/kusa/internal/config"
	"github.com/NoelOrin/kusa/internal/mc/auth"
	"github.com/NoelOrin/kusa/internal/ui"
	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

func TestE2EAlignBuiltinSecretsSettings(t *testing.T) {
	t.Setenv("KUSA_MS_CLIENT_ID", "")
	t.Setenv("KUSA_CURSEFORGE_API_KEY", "")
	x := newE2EAudit(t)
	tr := x.tr

	if err := x.clickText(tr.T(i18n.TabSetup)); err != nil {
		t.Fatalf("click setup tab: %v", err)
	}
	x.settle(400*time.Millisecond, func() bool { return x.a.UI.Page == ui.PageSetupLaunch })
	x.scrollTop()
	visible := x.scrollToLabel(tr.T(i18n.SettingsMsAuthFlow))
	x.settle(100*time.Millisecond, func() bool { return false })
	x.logf("setup launch: 正版验证方式 visible=%v draft=%q ui=%q", visible, x.a.UI.SettingsDraft.MsAuthFlow, x.a.UI.Settings.MsAuthFlow)
	x.snap("align-01-setup-launch")

	sel, ok := x.popupBelow(tr.T(i18n.SettingsMsAuthFlow))
	x.logf("ms auth flow select ok=%v value=%q", ok, sel.Value)
	if ok {
		x.tt.ClickAt(sel.Bounds.X+sel.Bounds.W/2, sel.Bounds.Y+sel.Bounds.H/2)
		x.tt.Frame()
		x.tt.Advance(200 * time.Millisecond)
		x.tt.Frame()
		x.snap("align-02-msauth-options")
		if err := x.clickText(tr.T(i18n.MsAuthFlowAuthCode)); err != nil {
			x.logf("pick authcode: %v", err)
		}
		x.settle(300*time.Millisecond, func() bool { return x.a.UI.SettingsDraft.MsAuthFlow == config.MsAuthFlowAuthCode })
	}
	x.logf("after pick authcode: draft=%q", x.a.UI.SettingsDraft.MsAuthFlow)

	if err := x.clickAny(tr.T(i18n.ActionSave)); err != nil {
		x.logf("click save: %v", err)
	}
	saved := x.settle(2*time.Second, func() bool { return x.a.UI.Settings.MsAuthFlow == config.MsAuthFlowAuthCode })
	cfg, err := config.Load(x.a.DataDir)
	x.logf("save: ok=%v ui=%q cfg=%q err=%v lastErr=%q", saved, x.a.UI.Settings.MsAuthFlow, cfg.Launch.MsAuthFlow, err, x.a.UI.LastError)
	x.snap("align-03-setup-saved")

	// 杂项页不应再有密钥输入项
	x.a.UI.Select(ui.PageSetupMisc)
	x.settle(300*time.Millisecond, func() bool { return false })
	x.scrollTop()
	x.logf("misc page has CF key field=%v has MS clientID field=%v", x.tt.HasText("CurseForge API Key"), x.tt.HasText("Microsoft Client ID"))
	x.snap("align-04-misc")

	// CurseForge 源 + 未内置 key → 提示不可用
	x.a.UI.Select(ui.PageDownloadWorld)
	x.a.UI.CompSource = "curseforge"
	x.settle(300*time.Millisecond, func() bool { return false })
	x.logf("world/CF hint shown=%v", strings.Contains(x.textsJoined(), tr.T(i18n.CompCurseForgeUnavailable)))
	x.snap("align-05-cf-unavailable")
	x.dumpLog()
}

func TestE2EAlignMicrosoftUnconfigured(t *testing.T) {
	t.Setenv("KUSA_MS_CLIENT_ID", "")
	t.Setenv("KUSA_CURSEFORGE_API_KEY", "")
	x := newE2EAudit(t)
	tr := x.tr

	x.a.UI.Select(ui.PageAccounts)
	x.settle(300*time.Millisecond, func() bool { return x.a.UI.Page == ui.PageAccounts })
	sel, ok := x.popupBelow(tr.T(i18n.AccountMethod))
	x.logf("method select ok=%v value=%q", ok, sel.Value)
	if ok {
		x.tt.ClickAt(sel.Bounds.X+sel.Bounds.W/2, sel.Bounds.Y+sel.Bounds.H/2)
		x.tt.Frame()
		x.tt.Advance(200 * time.Millisecond)
		x.tt.Frame()
		if err := x.clickText(tr.T(i18n.AccountMethodMicrosoft)); err != nil {
			x.logf("pick microsoft: %v", err)
		}
	}
	x.settle(300*time.Millisecond, func() bool { return x.a.UI.AccountDraft.Method == "microsoft" })
	x.logf("method=%q hint shown=%v", x.a.UI.AccountDraft.Method, strings.Contains(x.textsJoined(), tr.T(i18n.AccountMicrosoftUnconfigured)))
	x.a.UI.LastError = ""
	if err := x.clickAny(tr.T(i18n.AccountLogin)); err != nil {
		x.logf("click login: %v", err)
	}
	x.settle(1*time.Second, func() bool { return x.a.UI.LastError != "" })
	x.logf("unconfigured login lastErr=%q", x.a.UI.LastError)
	x.snap("align-06-ms-unconfigured")
	x.dumpLog()
}

func newAlignFakeOAuth(t *testing.T) (*httptest.Server, *int) {
	t.Helper()
	polls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/devicecode":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"device_code":      "dev-code",
				"user_code":        "ABCD-1234",
				"verification_uri": "https://microsoft.com/devicelogin",
				"interval":         1,
				"expires_in":       60,
			})
		case "/token":
			_ = r.ParseForm()
			if r.Form.Get("grant_type") == "urn:ietf:params:oauth:grant-type:device_code" {
				polls++
				if polls == 1 {
					w.WriteHeader(http.StatusBadRequest)
					_ = json.NewEncoder(w).Encode(map[string]any{"error": "authorization_pending", "error_description": "pending"})
					return
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token":  "ms-oauth",
				"refresh_token": "ms-refresh",
				"expires_in":    3600,
			})
		case "/xbl":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"Token":         "xbl-token",
				"DisplayClaims": map[string]any{"xui": []map[string]string{{"uhs": "uhs-1"}}},
			})
		case "/xsts":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"Token":         "xsts-token",
				"DisplayClaims": map[string]any{"xui": []map[string]string{{"uhs": "uhs-1"}}},
			})
		case "/mc-auth":
			_ = json.NewEncoder(w).Encode(map[string]string{"access_token": "mc-access-1"})
		case "/profile":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":    "550e8400e29b41d4a716446655440000",
				"name":  "Steve",
				"skins": []map[string]string{{"url": "https://textures.example/skin.png", "variant": "slim"}},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &polls
}

func TestE2EAlignMicrosoftDeviceCodeFlow(t *testing.T) {
	t.Setenv("KUSA_MS_CLIENT_ID", "test-client")
	t.Setenv("KUSA_CURSEFORGE_API_KEY", "")
	x := newE2EAudit(t)
	tr := x.tr

	srv, polls := newAlignFakeOAuth(t)
	mp, ok := x.a.auth.Providers[auth.MethodMicrosoft].(*auth.MicrosoftProvider)
	if !ok {
		t.Fatal("Microsoft provider 未注册")
	}
	mp.Endpoints = auth.MicrosoftEndpoints{
		AuthorizeURL:     "https://login.example.com/authorize",
		TokenURL:         srv.URL + "/token",
		DeviceCodeURL:    srv.URL + "/devicecode",
		XboxLiveURL:      srv.URL + "/xbl",
		XSTSURL:          srv.URL + "/xsts",
		MinecraftAuthURL: srv.URL + "/mc-auth",
		ProfileURL:       srv.URL + "/profile",
		SkinURL:          srv.URL + "/skin",
	}

	x.a.UI.Select(ui.PageAccounts)
	x.settle(300*time.Millisecond, func() bool { return x.a.UI.Page == ui.PageAccounts })
	sel, ok := x.popupBelow(tr.T(i18n.AccountMethod))
	x.logf("method select ok=%v value=%q", ok, sel.Value)
	if ok {
		x.tt.ClickAt(sel.Bounds.X+sel.Bounds.W/2, sel.Bounds.Y+sel.Bounds.H/2)
		x.tt.Frame()
		x.tt.Advance(200 * time.Millisecond)
		x.tt.Frame()
		if err := x.clickText(tr.T(i18n.AccountMethodMicrosoft)); err != nil {
			x.logf("pick microsoft: %v", err)
		}
	}
	x.settle(300*time.Millisecond, func() bool { return x.a.UI.AccountDraft.Method == "microsoft" })
	x.logf("configured hint shown=%v", strings.Contains(x.textsJoined(), tr.T(i18n.AccountMicrosoftHint)))

	x.a.UI.LastError = ""
	if err := x.clickAny(tr.T(i18n.AccountLogin)); err != nil {
		t.Fatalf("click login: %v", err)
	}
	gotCode := x.settle(5*time.Second, func() bool { return x.a.UI.AccountDeviceCode != nil })
	x.logf("device code prompt shown=%v code=%+v textsHasUserCode=%v openURLs=%v clipboard=%q", gotCode, x.a.UI.AccountDeviceCode, strings.Contains(x.textsJoined(), "ABCD-1234"), x.os.openURLs, x.os.clipboard)
	x.snap("align-07-device-code")

	done := x.settle(15*time.Second, func() bool { return len(x.a.UI.Accounts) > 0 })
	x.logf("login done=%v accounts=%d codeCleared=%v polls=%d lastErr=%q",
		done, len(x.a.UI.Accounts), x.a.UI.AccountDeviceCode == nil, *polls, x.a.UI.LastError)
	for _, acc := range x.a.UI.Accounts {
		x.logf("account: name=%q method=%q", acc.Username, acc.Method)
	}
	x.snap("align-08-login-done")
	x.dumpLog()
	if !done || x.a.UI.AccountDeviceCode != nil {
		t.Fatalf("设备代码流 E2E 未完成: done=%v code=%+v err=%q", done, x.a.UI.AccountDeviceCode, x.a.UI.LastError)
	}
}
