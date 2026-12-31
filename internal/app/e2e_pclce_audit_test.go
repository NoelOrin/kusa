package app

// 这是一份临时的 UI 深度 E2E 排查脚本（不提交）：用真实 App + 无头 mygo Tester 驱动
// 界面，逐页走查能力可达性并落盘截图与文本快照。

import (
	"bytes"
	"context"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	mygo "github.com/egoist/mygo/ui"

	"github.com/NoelOrin/kusa/internal/platform"
	"github.com/NoelOrin/kusa/internal/ui"
	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

const e2eAuditDir = "../../.tmp/e2e-audit"

// auditOS 在 fakeOS 之上补齐 e2e 会碰到的平台能力：全部可用且可记录，不弹窗不联网。
type auditOS struct {
	*fakeOS
	openURLs  []string
	clipboard string
	nextFile  string
	trashed   []string
	notified  []string
}

func (o *auditOS) GetText(context.Context) (string, error)   { return o.clipboard, nil }
func (o *auditOS) SetText(_ context.Context, s string) error { o.clipboard = s; return nil }
func (o *auditOS) OpenFile(context.Context, platform.FileDialogSpec) (string, error) {
	return o.nextFile, nil
}
func (o *auditOS) OpenDir(context.Context, platform.FileDialogSpec) (string, error) {
	return o.nextFile, nil
}
func (o *auditOS) SaveFile(context.Context, platform.FileDialogSpec) (string, error) {
	return o.nextFile, nil
}
func (o *auditOS) Notify(_ context.Context, title, body string) error {
	o.notified = append(o.notified, title+": "+body)
	return nil
}
func (o *auditOS) Hardware(context.Context) (platform.HardwareInfo, error) {
	return platform.HardwareInfo{Cores: 8, MemoryBytes: 16 << 30}, nil
}
func (o *auditOS) DiskFree(string) (uint64, error)                               { return 100 << 30, nil }
func (o *auditOS) Proxy() (platform.ProxyInfo, error)                            { return platform.ProxyInfo{}, nil }
func (o *auditOS) LaunchEnv(context.Context, platform.GPUPref) ([]string, error) { return nil, nil }
func (o *auditOS) Environment(context.Context, int) ([]string, error)            { return nil, nil }
func (o *auditOS) LaunchScript(context.Context, platform.ScriptSpec) (string, error) {
	return "#!/bin/sh\n", nil
}
func (o *auditOS) Cleanup(context.Context, string) error { return nil }
func (o *auditOS) StartDetachedProcess(context.Context, platform.ProcessSpec) (int, error) {
	return 4242, nil
}
func (o *auditOS) StopProcess(context.Context, int) error { return nil }
func (o *auditOS) Protect(plain []byte) ([]byte, error)   { return append([]byte(nil), plain...), nil }
func (o *auditOS) Unprotect(cipher []byte) ([]byte, error) {
	return append([]byte(nil), cipher...), nil
}
func (o *auditOS) CreateDesktop(context.Context, platform.ShortcutSpec) error { return nil }
func (o *auditOS) MoveToTrash(_ context.Context, path string) error {
	trashDir := filepath.Join(filepath.Dir(o.dir), "trash")
	_ = os.MkdirAll(trashDir, 0o755)
	dst := filepath.Join(trashDir, filepath.Base(path))
	if err := os.Rename(path, dst); err != nil {
		return err
	}
	o.trashed = append(o.trashed, path)
	return nil
}
func (o *auditOS) ReadJavaInstalls(context.Context) ([]string, error) { return nil, nil }
func (o *auditOS) NotifyToast(context.Context, string, string) error  { return nil }
func (o *auditOS) ContainerPaths(context.Context) ([]string, error)   { return nil, nil }
func (o *auditOS) SignatureInfo(context.Context, string) (platform.SignatureInfo, error) {
	return platform.SignatureInfo{}, nil
}
func (o *auditOS) OpenURL(_ context.Context, raw string) error {
	o.openURLs = append(o.openURLs, raw)
	return nil
}
func (o *auditOS) RevealInFileManager(context.Context, string) error { return nil }

type e2eAudit struct {
	t     *testing.T
	a     *App
	os    *auditOS
	tt    *mygo.Tester
	tr    i18n.Translator
	lines []string
}

func (x *e2eAudit) logf(format string, args ...any) {
	x.lines = append(x.lines, fmt.Sprintf(format, args...))
}

func (x *e2eAudit) dumpLog() {
	name := strings.ReplaceAll(x.t.Name(), "/", "_") + ".flow.txt"
	_ = os.WriteFile(filepath.Join(e2eAuditDir, name), []byte(strings.Join(x.lines, "\n")+"\n"), 0o644)
}

func newE2EAudit(t *testing.T) *e2eAudit {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "kusa")
	fo := &fakeOS{dir: dir}
	ao := &auditOS{fakeOS: fo}
	a, err := newApp(ao, &bytes.Buffer{}, "0.1.0")
	if err != nil {
		t.Fatalf("newApp: %v", err)
	}
	t.Cleanup(func() { _ = a.Close() })
	if err := a.Start(context.Background()); err != nil {
		t.Fatalf("start: %v", err)
	}
	if err := os.MkdirAll(e2eAuditDir, 0o755); err != nil {
		t.Fatal(err)
	}
	return &e2eAudit{t: t, a: a, os: ao, tt: mygo.NewTester(a.UI.View, 1280, 860), tr: i18n.New(i18n.LangChinese)}
}

// settle 反复驱动 UI 帧（并推进测试时钟，走完入场动画）直到 cond 为真或超时。
func (x *e2eAudit) settle(timeout time.Duration, cond func() bool) bool {
	deadline := time.Now().Add(timeout)
	for {
		x.tt.Frame()
		x.tt.Advance(80 * time.Millisecond)
		x.tt.Frame()
		if cond != nil && cond() {
			return true
		}
		if time.Now().After(deadline) {
			return cond != nil && cond()
		}
		time.Sleep(15 * time.Millisecond)
	}
}

func (x *e2eAudit) snap(name string) {
	x.tt.Frame()
	x.tt.Advance(400 * time.Millisecond)
	x.tt.Frame()
	img := x.tt.Image()
	f, err := os.Create(filepath.Join(e2eAuditDir, name+".png"))
	if err != nil {
		x.t.Fatal(err)
	}
	_ = png.Encode(f, img)
	_ = f.Close()
	texts := x.tt.Texts()
	_ = os.WriteFile(filepath.Join(e2eAuditDir, name+".txt"), []byte(strings.Join(texts, "\n")), 0o644)
}

func pageSlug(p ui.Page) string {
	return fmt.Sprintf("%02d-%s", int(p), strings.TrimPrefix(string(ui.LabelKey(p)), "nav."))
}

// TestE2EAuditPages 用真实 App 的默认配置渲染全部页面，落盘截图与文本快照。
func TestE2EAuditPages(t *testing.T) {
	x := newE2EAudit(t)
	x.snap("boot-launch")
	for _, p := range ui.AllPages() {
		x.a.UI.Select(p)
		// 每页给 300ms 让本页的异步加载命令把结果读回来。
		x.settle(300*time.Millisecond, func() bool { return false })
		x.snap("page-" + pageSlug(p))
	}
}

// TestE2EAuditNavigation 实测：侧栏主标签、子页、返回与快捷键全部经 UI 点击可达。
func TestE2EAuditNavigation(t *testing.T) {
	x := newE2EAudit(t)
	tr := x.tr
	x.snap("nav-00-launch")
	x.logf("start page=%v title=%v", x.a.UI.Page, x.tt.HasText(tr.T(i18n.TabLaunch)))

	// 主标签（侧栏点击）
	for _, tc := range []struct {
		text string
		page ui.Page
	}{
		{tr.T(i18n.TabDownload), ui.PageDownloadInstall},
		{tr.T(i18n.TabMultiplayer), ui.PageMultiplayer},
		{tr.T(i18n.TabSetup), ui.PageSetupLaunch},
		{tr.T(i18n.TabLaunch), ui.PageLaunch},
	} {
		err := x.tt.Click(tc.text)
		x.tt.Frame()
		x.tt.Advance(120 * time.Millisecond)
		x.tt.Frame()
		if err != nil || x.a.UI.Page != tc.page {
			x.logf("TAB %q: err=%v page=%v want=%v", tc.text, err, x.a.UI.Page, tc.page)
		} else {
			x.logf("TAB %q -> page %v OK", tc.text, tc.page)
		}
	}

	// 下载子页：点击侧栏项目
	for _, p := range ui.AllPages() {
		tab, ok := ui.TabOfPage(p)
		if !ok || tab != ui.TabDownload || p == ui.PageDownloadInstall {
			continue
		}
		label := tr.T(ui.LabelKey(p))
		x.a.UI.Select(ui.PageDownloadInstall)
		x.tt.Frame()
		x.tt.Advance(100 * time.Millisecond)
		x.tt.Frame()
		err := x.tt.Click(label)
		x.tt.Frame()
		x.tt.Advance(100 * time.Millisecond)
		x.tt.Frame()
		if err != nil || x.a.UI.Page != p {
			x.logf("DOWNLOAD-SUB %q (%v): err=%v page=%v", label, p, err, x.a.UI.Page)
		} else {
			x.logf("DOWNLOAD-SUB %q -> page %v OK", label, p)
		}
	}

	// 设置子页
	for _, p := range ui.AllPages() {
		tab, ok := ui.TabOfPage(p)
		if !ok || tab != ui.TabSetup || p == ui.PageSetupLaunch {
			continue
		}
		label := tr.T(ui.LabelKey(p))
		x.a.UI.Select(ui.PageSetupLaunch)
		x.tt.Frame()
		x.tt.Advance(100 * time.Millisecond)
		x.tt.Frame()
		err := x.tt.Click(label)
		x.tt.Frame()
		x.tt.Advance(100 * time.Millisecond)
		x.tt.Frame()
		if err != nil || x.a.UI.Page != p {
			x.logf("SETUP-SUB %q (%v): err=%v page=%v", label, p, err, x.a.UI.Page)
		} else {
			x.logf("SETUP-SUB %q -> page %v OK", label, p)
		}
	}

	// 快捷键
	type keyCase struct {
		name string
		mods mygo.Modifiers
		key  mygo.Key
		want func() bool
	}
	keyCases := []keyCase{
		{"Cmd+2", mygo.Cmd, mygo.Key2, func() bool { tab, _ := ui.TabOfPage(x.a.UI.Page); return tab == ui.TabDownload }},
		{"Cmd+3", mygo.Cmd, mygo.Key3, func() bool { tab, _ := ui.TabOfPage(x.a.UI.Page); return tab == ui.TabMultiplayer }},
		{"Cmd+5", mygo.Cmd, mygo.Key5, func() bool { tab, _ := ui.TabOfPage(x.a.UI.Page); return tab == ui.TabSetup }},
		{"Cmd+1", mygo.Cmd, mygo.Key1, func() bool { return x.a.UI.Page == ui.PageLaunch }},
		{"Cmd+,", mygo.Cmd, mygo.KeyComma, func() bool { return x.a.UI.Page == ui.PageSetupLaunch }},
		{"Cmd+L", mygo.Cmd, mygo.KeyL, func() bool { return x.a.UI.Page == ui.PageLogs }},
	}
	for _, kc := range keyCases {
		x.tt.Key(kc.mods, kc.key)
		x.tt.Frame()
		x.tt.Advance(120 * time.Millisecond)
		x.tt.Frame()
		if kc.want() {
			x.logf("KEY %s OK -> %v", kc.name, x.a.UI.Page)
		} else {
			x.logf("KEY %s FAIL page=%v", kc.name, x.a.UI.Page)
		}
	}
	// Esc 返回
	x.tt.Key(0, mygo.KeyEscape)
	x.tt.Frame()
	x.tt.Advance(120 * time.Millisecond)
	x.tt.Frame()
	x.logf("KEY Esc -> page=%v (expect back to setup launch) ", x.a.UI.Page)

	// 隐藏页面 + F12 暂显
	x.a.UI.Settings.HiddenPages = []string{"download.mod"}
	x.a.UI.SettingsDraft.HiddenPages = "download.mod"
	x.a.UI.Select(ui.PageDownloadInstall)
	x.tt.Frame()
	x.tt.Advance(150 * time.Millisecond)
	x.tt.Frame()
	hiddenTexts := strings.Join(x.tt.Texts(), "|")
	x.logf("HIDDEN(after hide download.mod): hasModLabel=%v", strings.Contains(hiddenTexts, "|"+tr.T(i18n.NavDownloadMod)+"|"))
	x.tt.Key(0, mygo.KeyF12)
	x.tt.Frame()
	x.tt.Advance(150 * time.Millisecond)
	x.tt.Frame()
	revealed := strings.Join(x.tt.Texts(), "|")
	x.logf("F12(reveal): hasModLabel=%v", strings.Contains(revealed, "|"+tr.T(i18n.NavDownloadMod)+"|"))
	x.tt.Key(0, mygo.KeyF12)
	x.tt.Frame()

	x.dumpLog()
}
