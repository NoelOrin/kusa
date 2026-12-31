package ui

import (
	"context"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

func TestAddJavaChoosesFileAndRefreshesList(t *testing.T) {
	s := testState(PageSetupJava)
	var picked string
	s.Commands.SelectFile = func(ctx context.Context) (string, error) { return "/opt/jdk-21/bin/java", nil }
	s.Commands.AddJava = func(ctx context.Context, path string) (JavaView, error) {
		picked = path
		return JavaView{Path: path, Version: "21.0.1", Major: 21, Source: JavaSourceManual}, nil
	}
	s.Commands.ListJava = func(ctx context.Context) ([]JavaView, error) {
		return []JavaView{{Path: "/opt/jdk-21/bin/java", Version: "21.0.1", Major: 21, Source: JavaSourceManual}}, nil
	}
	s.addJava()
	waitUI(t, s, func() bool { return len(s.JavaRuntimes) == 1 })
	if picked != "/opt/jdk-21/bin/java" || s.JavaRuntimes[0].Source != JavaSourceManual || s.LastError != "" {
		t.Fatalf("addJava = %q / %+v / %q", picked, s.JavaRuntimes, s.LastError)
	}
}

func TestAddJavaCancelDoesNothing(t *testing.T) {
	s := testState(PageSetupJava)
	called := false
	s.Commands.SelectFile = func(ctx context.Context) (string, error) { return "", nil }
	s.Commands.AddJava = func(ctx context.Context, path string) (JavaView, error) {
		called = true
		return JavaView{}, nil
	}
	s.addJava()
	if called || s.LastError != "" {
		t.Fatalf("取消选择不应添加 Java: called=%v lastErr=%q", called, s.LastError)
	}
}

func TestSetDefaultJavaSavesSettings(t *testing.T) {
	s := testState(PageSetupJava)
	var saved SettingsView
	s.Commands.SaveSettings = func(ctx context.Context, v SettingsView) error {
		saved = v
		return nil
	}
	s.setDefaultJava("/opt/jdk-17/bin/java")
	if saved.JavaPath != "/opt/jdk-17/bin/java" || s.Settings.JavaPath != saved.JavaPath || s.LastError != "" {
		t.Fatalf("SaveSettings/默认 Java = %q/%q/%q", saved.JavaPath, s.Settings.JavaPath, s.LastError)
	}
}

func TestConfirmRemoveJavaBySource(t *testing.T) {
	s := testState(PageSetupJava)
	var removed string
	s.Commands.RemoveJava = func(ctx context.Context, path string) error {
		removed = path
		return nil
	}
	s.Commands.ListJava = func(ctx context.Context) ([]JavaView, error) { return nil, nil }

	managed := JavaView{Path: "/data/java/jdk-17/bin/java", Major: 17, Source: JavaSourceManaged}
	s.confirmRemoveJava(managed)
	if !s.confirmOpen || s.confirm == nil || s.confirm.Title != s.tr(i18n.JavaDeleteTitle) ||
		s.confirm.ConfirmLabel != s.tr(i18n.ActionDelete) || !strings.Contains(s.confirm.Body, managed.Path) {
		t.Fatalf("托管删除确认 = %+v", s.confirm)
	}
	if !s.confirmAccept() {
		t.Fatal("确认后应执行删除")
	}
	waitUI(t, s, func() bool { return removed == managed.Path })
	if s.confirmOpen {
		t.Fatal("确认后弹窗应关闭")
	}

	removed = ""
	manual := JavaView{Path: "/opt/jdk-21/bin/java", Major: 21, Source: JavaSourceManual}
	s.confirmRemoveJava(manual)
	if s.confirm == nil || s.confirm.Title != s.tr(i18n.JavaRemoveTitle) ||
		s.confirm.ConfirmLabel != s.tr(i18n.JavaRemove) {
		t.Fatalf("手动移除确认 = %+v", s.confirm)
	}
	s.confirmAccept()
	waitUI(t, s, func() bool { return removed == manual.Path })
}

func TestJavaDownloadTaskCompletionInvalidatesList(t *testing.T) {
	s := testState(PageSetupJava)
	s.javaLoaded = true
	s.Tasks = TaskSnapshotView{Tasks: []TaskView{{ID: 7, Kind: "java", Name: "下载 Java 17", Status: "running", Step: "下载", Done: 5, Total: 10, CanCancel: true}}}
	s.syncJavaTaskChanges()
	if s.javaRunningTasks != 1 || !s.javaLoaded {
		t.Fatalf("运行中任务不应使列表失效: running=%d loaded=%v", s.javaRunningTasks, s.javaLoaded)
	}
	if got := s.runningJavaTasks(); len(got) != 1 || got[0].ID != 7 {
		t.Fatalf("runningJavaTasks = %+v", got)
	}
	s.Tasks = TaskSnapshotView{Tasks: []TaskView{{ID: 7, Kind: "java", Status: "done"}}}
	s.syncJavaTaskChanges()
	if s.javaRunningTasks != 0 || s.javaLoaded {
		t.Fatalf("下载结束后列表应失效以便刷新: running=%d loaded=%v", s.javaRunningTasks, s.javaLoaded)
	}
}

func TestJavaManagementPageRenders(t *testing.T) {
	for _, lang := range []string{i18n.LangChinese, i18n.LangEnglish} {
		s := testState(PageSetupJava)
		s.Tr = i18n.New(lang)
		s.Settings.Language = lang
		s.Settings.JavaPath = "/opt/jdk-17/bin/java"
		s.SettingsDraft.JavaPath = s.Settings.JavaPath
		s.settingsSeen = s.Settings
		s.JavaRuntimes = []JavaView{
			{Path: "/opt/jdk-17/bin/java", Version: "17.0.9", Vendor: "temurin", Major: 17, Bits: 64, Source: JavaSourceManaged},
			{Path: "/opt/jdk-21/bin/java", Version: "21.0.1", Major: 21, Bits: 64, Source: JavaSourceManual},
			{Path: "/usr/bin/java", Version: "1.8.0_392", Major: 8, Source: JavaSourceSystem},
		}
		s.javaLoaded = true
		s.Tasks = TaskSnapshotView{Tasks: []TaskView{{ID: 1, Kind: "java", Name: "下载 Java 8", Status: "running", Step: "下载", Done: 1, Total: 2, CanCancel: true}}}
		tt := ui.NewTester(s.View, 850, 500)
		if img := tt.Image(); img == nil || img.Bounds().Dx() != 850 || img.Bounds().Dy() != 500 {
			t.Fatalf("Java 管理页 (%s) 渲染结果异常", lang)
		}
	}
}
