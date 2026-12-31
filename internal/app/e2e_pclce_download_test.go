package app

import (
	"strings"
	"testing"
	"time"

	"github.com/NoelOrin/kusa/internal/ui"
	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

// TestE2EAuditDownloadFlow 实测：下载-安装向导（版本选择 → 配置 → 开始下载）全链路。
func TestE2EAuditDownloadFlow(t *testing.T) {
	x := newE2EAudit(t)
	tr := x.tr
	x.a.UI.Select(ui.PageDownloadInstall)
	ok := x.settle(25*time.Second, func() bool { return len(x.a.UI.MinecraftVersions) > 0 || x.a.UI.VersionsErr != "" })
	x.logf("versions loaded=%v count=%d err=%q", ok, len(x.a.UI.MinecraftVersions), x.a.UI.VersionsErr)
	x.snap("dl-01-version-select")

	// 选最新正式版（列表里 release 类型里发布时间最晚的）
	pick := ""
	var pickTime time.Time
	for _, v := range x.a.UI.MinecraftVersions {
		if v.Type != "release" {
			continue
		}
		ts, _ := time.Parse(time.RFC3339, v.ReleaseTime)
		if pick == "" || ts.After(pickTime) {
			pick, pickTime = v.ID, ts
		}
	}
	if pick == "" {
		t.Fatalf("no release version in list")
	}
	x.logf("pick version %s time=%v", pick, pickTime)
	if err := x.clickText(pick); err != nil {
		x.logf("click version %q: %v", pick, err)
	} else {
		x.logf("download draft: version=%q instance=%q configuring=%v", x.a.UI.Download.VersionID, x.a.UI.Download.InstanceName, x.a.UI.Download.VersionID == pick)
	}
	x.settle(1*time.Second, func() bool { return false })
	x.snap("dl-02-install-config")
	cfgTexts := x.textsJoined()
	x.logf("config has isolation=%v loader=%v addons=%v", strings.Contains(cfgTexts, "隔离"), strings.Contains(cfgTexts, "加载器"), strings.Contains(cfgTexts, "Fabric"))

	// 开始下载
	if err := x.clickAny(tr.T(i18n.DownloadStart)); err != nil {
		x.logf("click start download: %v", err)
	}
	settled := x.settle(20*time.Second, func() bool {
		// 出现任务或错误即认为有响应
		return len(x.a.UI.Tasks.Tasks) > 0 || x.a.UI.LastError != ""
	})
	x.logf("after start: settled=%v tasks=%d lastErr=%q", settled, len(x.a.UI.Tasks.Tasks), x.a.UI.LastError)
	for _, tk := range x.a.UI.Tasks.Tasks {
		x.logf("task: %+v", tk)
	}
	x.snap("dl-03-after-start")
	// 等任务进入终态（完成或失败）
	terminal := x.settle(40*time.Second, func() bool {
		for _, tk := range x.a.UI.Tasks.Tasks {
			if tk.Err != "" || (tk.Status != "running" && tk.Status != "queued" && tk.Status != "pending") {
				return true
			}
		}
		return false
	})
	for _, tk := range x.a.UI.Tasks.Tasks {
		x.logf("task-final: status=%s step=%s done=%d total=%d err=%q canRetry=%v", tk.Status, tk.Step, tk.Done, tk.Total, tk.Err, tk.CanRetry)
	}
	x.logf("terminal=%v lastErr=%q", terminal, x.a.UI.LastError)
	x.snap("dl-04-final")
	x.dumpLog()
}
