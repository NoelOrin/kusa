package ui

import (
	"testing"

	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

func TestNewStateDefaults(t *testing.T) {
	s := NewState(i18n.LangChinese)
	if s.Page != PageLaunch {
		t.Fatalf("默认页 = %v, want PageLaunch", s.Page)
	}
	if s.AccountName == "" {
		t.Fatal("账号名应初始化")
	}
	if s.events == nil {
		t.Fatal("事件通道应初始化")
	}
	if s.logs == nil {
		t.Fatal("日志环形缓冲应初始化")
	}
	if s.tabPages != [TabSetup + 1]Page{PageLaunch, PageDownloadInstall, PageMultiplayer, PageSetupLaunch} {
		t.Fatalf("tabPages = %v", s.tabPages)
	}
}

func TestTabsOrder(t *testing.T) {
	want := []Tab{TabLaunch, TabDownload, TabMultiplayer, TabSetup}
	got := Tabs()
	if len(got) != len(want) {
		t.Fatalf("Tabs() = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("Tabs()[%d] = %v, want %v", i, got[i], want[i])
		}
	}
}

func TestPagesCoverEveryTab(t *testing.T) {
	pages := Pages()
	seen := map[Page]bool{}
	for _, p := range pages {
		if seen[p] {
			t.Fatalf("重复页面 %v", p)
		}
		seen[p] = true
		if _, ok := TabOfPage(p); !ok {
			t.Fatalf("页面 %v 缺少所属主标签", p)
		}
	}
	for _, tab := range Tabs() {
		sub := TabPages(tab)
		if len(sub) == 0 {
			t.Fatalf("主标签 %v 没有子页", tab)
		}
	}
	if pages[0] != PageLaunch {
		t.Fatalf("首个主页面 = %v, want PageLaunch", pages[0])
	}
}

func TestAllPagesIncludesAuxiliaryPages(t *testing.T) {
	main := Pages()
	all := AllPages()
	if len(all) != len(main)+len(auxCatalog) {
		t.Fatalf("AllPages() 数量 = %d, want %d", len(all), len(main)+len(auxCatalog))
	}
	for _, p := range []Page{PageInstances, PageLogs, PageHelp, PageSaves, PageCrash, PageTasks} {
		found := false
		for _, got := range all {
			if got == p {
				found = true
			}
		}
		if !found {
			t.Fatalf("AllPages() 缺少辅助页 %v", p)
		}
	}
}

func TestCrashAndTasksAreAuxiliaryPages(t *testing.T) {
	for _, p := range []Page{PageCrash, PageTasks} {
		if _, ok := TabOfPage(p); ok {
			t.Fatalf("页面 %v 不应归属主标签", p)
		}
		s := NewState(i18n.LangChinese)
		if !s.Select(p) || s.Page != p {
			t.Fatalf("应能进入辅助页 %v", p)
		}
		if !s.Back() || s.Page != PageLaunch {
			t.Fatalf("辅助页 %v 应能返回来源页", p)
		}
	}
}

func TestSelectSwitchesEveryKnownPage(t *testing.T) {
	for _, p := range AllPages() {
		s := NewState(i18n.LangChinese)
		if p == PageLaunch {
			if !s.Select(PageHelp) {
				t.Fatal("切换到帮助页应报告变化")
			}
		}
		if !s.Select(p) {
			t.Fatalf("切换到页面 %v 应报告变化", p)
		}
		if s.Page != p {
			t.Fatalf("Page = %v, want %v", s.Page, p)
		}
	}
}

func TestSelectSamePageReportsNoChange(t *testing.T) {
	s := NewState(i18n.LangChinese)
	if s.Select(PageLaunch) {
		t.Fatal("选中当前页不应报告变化")
	}
}

func TestSelectIgnoresUnknownPage(t *testing.T) {
	s := NewState(i18n.LangChinese)
	if s.Select(Page(999)) {
		t.Fatal("未知页面不应被选中")
	}
	if s.Page != PageLaunch {
		t.Fatalf("未知页面后 Page = %v，应保持不变", s.Page)
	}
}

func TestSelectTabRestoresRememberedSubPage(t *testing.T) {
	s := NewState(i18n.LangChinese)
	if !s.Select(PageDownloadFabric) {
		t.Fatal("切换到 Fabric 子页应成功")
	}
	if !s.SelectTab(TabMultiplayer) {
		t.Fatal("切换到联机标签应成功")
	}
	if s.Page != PageMultiplayer {
		t.Fatalf("联机标签默认子页 = %v, want PageMultiplayer", s.Page)
	}
	if !s.SelectTab(TabDownload) {
		t.Fatal("切回下载标签应成功")
	}
	if s.Page != PageDownloadFabric {
		t.Fatalf("下载标签应恢复 Fabric 子页，得到 %v", s.Page)
	}
	if s.SelectTab(TabDownload) {
		t.Fatal("切回当前标签不应报告变化")
	}
}

func TestAuxPageUsesBackStack(t *testing.T) {
	s := NewState(i18n.LangChinese)
	s.Select(PageDownloadForge)
	if s.CanBack() {
		t.Fatal("主标签子页不应显示返回")
	}
	if !s.Select(PageInstances) {
		t.Fatal("打开实例选择应成功")
	}
	if !s.CanBack() {
		t.Fatal("辅助页应显示返回")
	}
	if !s.Select(PageLogs) {
		t.Fatal("打开日志应成功")
	}
	if !s.Back() {
		t.Fatal("第一次返回应成功")
	}
	if s.Page != PageInstances {
		t.Fatalf("第一次返回后 Page = %v, want PageInstances", s.Page)
	}
	if !s.Back() {
		t.Fatal("第二次返回应成功")
	}
	if s.Page != PageDownloadForge {
		t.Fatalf("第二次返回后 Page = %v, want PageDownloadForge", s.Page)
	}
	if s.Back() || s.CanBack() {
		t.Fatal("返回栈清空后不应继续返回")
	}
}

func TestLabelKeyCoversAllPages(t *testing.T) {
	for _, p := range AllPages() {
		if LabelKey(p) == "" {
			t.Fatalf("页面 %v 缺少文案 key", p)
		}
	}
	if LabelKey(Page(999)) != "" {
		t.Fatal("未知页面应返回空 key")
	}
}

func TestRailTabFollowsAuxPageOrigin(t *testing.T) {
	s := NewState(i18n.LangChinese)
	s.Select(PageDownloadFabric)
	if got := s.railTab(); got != TabDownload {
		t.Fatalf("railTab() = %v, want TabDownload", got)
	}
	s.Select(PageInstances)
	if got := s.railTab(); got != TabDownload {
		t.Fatalf("辅助页 railTab() = %v, want TabDownload", got)
	}
	s.SelectTab(TabSetup)
	if got := s.railTab(); got != TabSetup {
		t.Fatalf("切回主标签后 railTab() = %v, want TabSetup", got)
	}
	s.Page = PageHelp
	if got := s.railTab(); got != TabLaunch {
		t.Fatalf("无来源辅助页 railTab() = %v, want TabLaunch", got)
	}
}

func TestFirstRune(t *testing.T) {
	cases := map[string]string{"实例": "实", "Instances": "I", "": ""}
	for in, want := range cases {
		if got := firstRune(in); got != want {
			t.Fatalf("firstRune(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTranslatorWired(t *testing.T) {
	zh := NewState(i18n.LangChinese)
	en := NewState(i18n.LangEnglish)

	if zh.tr(LabelKey(PageLaunch)) == en.tr(LabelKey(PageLaunch)) {
		t.Fatal("中英文案不应相同")
	}
	if zh.tr(i18n.TabDownload) == en.tr(i18n.TabDownload) {
		t.Fatal("标签中英文案不应相同")
	}
}
