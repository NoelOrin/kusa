package app

import (
	"strings"
	"testing"
	"time"

	mygo "github.com/egoist/mygo/ui"

	"github.com/NoelOrin/kusa/internal/event"
	"github.com/NoelOrin/kusa/internal/ui"
	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

// TestE2EAuditLogsAndCrashFlow 实测：日志级别过滤、最大行数、崩溃弹窗 → 崩溃分析页。
func TestE2EAuditLogsAndCrashFlow(t *testing.T) {
	x := newE2EAudit(t)
	tr := x.tr
	lines := []struct {
		seq   uint64
		level string
		line  string
	}{
		{1, "INFO", "[main/INFO] Starting minecraft server version 1.20.4"},
		{2, "WARN", "[Render thread/WARN] Sodium renderer fallback"},
		{3, "ERROR", "[Server thread/ERROR] java.lang.NullPointerException at net.minecraft.Level.tick"},
		{4, "DEBUG", "[Fabric/DEBUG] Loading mixins"},
		{5, "ERROR", "[Server thread/ERROR] Chunk load failed for region r.0.0.mca"},
		{6, "INFO", "[main/INFO] Done (1.234s)!"},
	}
	for _, l := range lines {
		x.a.Bus.Publish(event.TopicLaunchOutput, event.LaunchOutput{Instance: "e2einst", Seq: l.seq, Line: l.line, Level: l.level})
	}

	x.a.UI.Select(ui.PageLogs)
	x.settle(500*time.Millisecond, func() bool { return x.tt.HasText("Sodium renderer fallback") })
	x.snap("logs-01-default")
	txts := x.textsJoined()
	x.logf("logs visible: info=%v warn=%v err=%v", strings.Contains(txts, "Starting minecraft"), strings.Contains(txts, "Sodium renderer"), strings.Contains(txts, "NullPointerException"))

	// 级别过滤 ERROR
	if err := x.clickText("ERROR"); err != nil {
		x.logf("click ERROR chip: %v", err)
	}
	x.settle(300*time.Millisecond, func() bool { return false })
	txts = x.textsJoined()
	x.logf("after ERROR filter: hasError=%v hasInfo=%v levels=%v", strings.Contains(txts, "NullPointerException"), strings.Contains(txts, "Starting minecraft"), x.a.UI.LogLevels)
	x.snap("logs-02-error-filter")

	// 回到「全部」
	if err := x.clickText(tr.T(i18n.LogsLevelAll)); err != nil {
		x.logf("click all chip: %v", err)
	}
	x.settle(300*time.Millisecond, func() bool { return false })
	x.logf("after ALL: hasInfo=%v levels=%v", strings.Contains(x.textsJoined(), "Starting minecraft"), x.a.UI.LogLevels)

	// 最大行数：输入框清空改 50 → 应用
	fields := 0
	for _, a := range x.tt.AccessAll() {
		if a.Role == mygo.RoleTextField || a.Role == mygo.RoleStepper {
			fields++
			x.logf("log page field: role=%v name=%q value=%q ph=%q bounds=%+v", a.Role, a.Name, a.Value, a.Placeholder, a.Bounds)
		}
	}
	x.tt.ClickAt(256, 344) // 最大行数输入框（按 1280x860 布局）
	x.tt.Frame()
	x.tt.Key(mygo.Cmd, mygo.KeyA)
	x.tt.Type("50")
	x.tt.Frame()
	x.logf("LogMaxDraft after type=%v", x.a.UI.LogMaxDraft)
	if err := x.clickText(tr.T(i18n.ActionApply)); err != nil {
		x.logf("click apply: %v", err)
	}
	x.settle(2*time.Second, func() bool { return x.a.UI.Settings.MaxLogLines == 50 })
	x.logf("Settings.MaxLogLines=%d", x.a.UI.Settings.MaxLogLines)

	// 崩溃：发布 LaunchExit 错误事件 → 弹窗 → 查看崩溃分析
	x.a.Bus.Publish(event.TopicLaunchExit, event.LaunchExit{
		Instance: "e2einst", Code: 1, Err: "exit status 1", At: time.Now().Unix(),
		Cause: "mod_conflict", Evidence: []string{"java.lang.NullPointerException at net.minecraft.Level.tick"}, LogPath: "/tmp/e2e.log",
	})
	x.settle(1*time.Second, func() bool { return x.tt.HasText(tr.T(i18n.CrashDialogTitle)) })
	modal := x.textsJoined()
	x.logf("crash dialog visible=%v", strings.Contains(modal, tr.T(i18n.CrashDialogTitle)))
	x.snap("logs-03-crash-dialog")
	if strings.Contains(modal, tr.T(i18n.CrashDialogAction)) {
		if err := x.clickText(tr.T(i18n.CrashDialogAction)); err != nil {
			x.logf("click crash dialog action: %v", err)
		}
		x.settle(500*time.Millisecond, func() bool { return x.a.UI.Page == ui.PageCrash })
		x.logf("crash page=%v crashes=%d", x.a.UI.Page, len(x.a.UI.Crashes))
		if len(x.a.UI.Crashes) > 0 {
			x.logf("crash[0]=%+v", x.a.UI.Crashes[0])
		}
		x.snap("logs-04-crash-page")
	}
	x.dumpLog()
}
