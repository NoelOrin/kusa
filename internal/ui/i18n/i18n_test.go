package i18n

import "testing"

func TestReturnsTranslatedText(t *testing.T) {
	zh := New(LangChinese)
	en := New(LangEnglish)

	if zh.T(NavDownloadMod) != "模组" {
		t.Fatalf("中文 = %q", zh.T(NavDownloadMod))
	}
	if en.T(NavDownloadMod) != "Mods" {
		t.Fatalf("英文 = %q", en.T(NavDownloadMod))
	}
	if zh.T(TabLaunch) != "启动" || en.T(TabLaunch) != "Launch" {
		t.Fatalf("主标签文案 = %q/%q", zh.T(TabLaunch), en.T(TabLaunch))
	}
}

func TestFallsBackToDefaultLanguage(t *testing.T) {
	tr := New("xx-YY")
	if tr.Lang() != LangChinese {
		t.Fatalf("未知语言应回退到中文，得到 %q", tr.Lang())
	}
}

func TestMissingKeyReturnsKeyItself(t *testing.T) {
	tr := New(LangEnglish)
	got := tr.T(Key("no.such.key"))
	if got != "no.such.key" {
		t.Fatalf("缺失 key 应返回 key 本身，得到 %q", got)
	}
}

func TestAllCatalogsShareSameKeys(t *testing.T) {
	// 两种语言的 key 集合必须双向一致，否则切换语言会出现空白或回退。
	zh := catalogs[LangChinese]
	for lang, cat := range catalogs {
		for k, v := range zh {
			if _, ok := cat[k]; !ok {
				t.Fatalf("语言 %s 缺少 key %q", lang, k)
			}
			if v == "" {
				t.Fatalf("语言 %s 的 key %q 文案为空", LangChinese, k)
			}
		}
		for k, v := range cat {
			if _, ok := zh[k]; !ok {
				t.Fatalf("语言 %s 多出 key %q", lang, k)
			}
			if v == "" {
				t.Fatalf("语言 %s 的 key %q 文案为空", lang, k)
			}
		}
	}
}

func TestNavigationKeysTranslated(t *testing.T) {
	keys := []Key{
		TabMultiplayer, TabLaunch, TabDownload, TabSetup, TabTools,
		NavDownloadMinecraft, NavDownloadMod, NavDownloadModpack, NavDownloadDataPack,
		NavDownloadResourcePack, NavDownloadShader, NavDownloadWorld, NavDownloadFavorites,
		NavDownloadClient, NavDownloadOptiFine, NavDownloadForge, NavDownloadNeoForge,
		NavDownloadCleanroom, NavDownloadFabric, NavDownloadLegacyFabric, NavDownloadLabyMod,
		NavDownloadLiteLoader,
		GroupCommunity, GroupInstallation,
		NavSetupLaunch, NavSetupJava, NavSetupGameManage, NavSetupUI,
		NavSetupLanguage, NavSetupMisc, NavSetupAbout, NavSetupUpdate, NavSetupFeedback, NavSetupLog,
		GroupGame, GroupLauncher, GroupAbout,
		NavToolsLobby, NavToolsTest,
		NavInstances, NavLogs, NavCrash, NavHelp,
	}
	zh := New(LangChinese)
	en := New(LangEnglish)
	// 产品名与加载器名两种语言写法相同，只校验两侧都有文案。
	same := map[Key]bool{
		NavDownloadMinecraft: true, NavDownloadClient: true, NavDownloadOptiFine: true,
		NavDownloadForge: true, NavDownloadNeoForge: true, NavDownloadCleanroom: true,
		NavDownloadFabric: true, NavDownloadLegacyFabric: true, NavDownloadLabyMod: true,
		NavDownloadLiteLoader: true, NavSetupJava: true,
	}
	for _, k := range keys {
		if zh.T(k) == string(k) {
			t.Fatalf("中文缺少 %q", k)
		}
		if en.T(k) == string(k) {
			t.Fatalf("英文缺少 %q", k)
		}
		if !same[k] && zh.T(k) == en.T(k) {
			t.Fatalf("key %q 的中英文案不应相同: %q", k, zh.T(k))
		}
	}
}

func TestLanguageConstants(t *testing.T) {
	if LangChinese != "zh-CN" || LangEnglish != "en-US" {
		t.Fatalf("语言标识 = %q/%q", LangChinese, LangEnglish)
	}
}

func TestAutoJoinKeysTranslated(t *testing.T) {
	keys := []Key{
		SettingsAutoJoinServer, SettingsAutoJoinServerPlaceholder, SettingsAutoJoinServerHint,
		InstanceAutoJoinServer, InstanceAutoJoinServerPlaceholder,
	}
	zh := New(LangChinese)
	en := New(LangEnglish)
	for _, k := range keys {
		if zh.T(k) == string(k) || en.T(k) == string(k) {
			t.Fatalf("key %q 缺少翻译", k)
		}
		if zh.T(k) == en.T(k) {
			t.Fatalf("key %q 的中英文案不应相同: %q", k, zh.T(k))
		}
	}
}

func TestMemoryKeysTranslated(t *testing.T) {
	keys := []Key{
		SettingsMemoryMode, SettingsMemoryAuto, SettingsMemoryManual, SettingsMemoryManualMB,
		SettingsMemoryHint, SettingsMemorySystem, SettingsMemoryPreview, SettingsMemoryAutoDetail,
		SettingsMemoryFallback, InstanceMemoryMode, InstanceMemoryFollow, InstanceMemoryAuto,
		InstanceMemoryCustom, InstanceMemoryCustomMB, InstanceMemoryEffective,
	}
	zh := New(LangChinese)
	en := New(LangEnglish)
	for _, k := range keys {
		if zh.T(k) == string(k) || en.T(k) == string(k) {
			t.Fatalf("key %q 缺少翻译", k)
		}
		if zh.T(k) == en.T(k) {
			t.Fatalf("key %q 的中英文案不应相同: %q", k, zh.T(k))
		}
	}
}
