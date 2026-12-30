package i18n

var interactionUiTexts = map[Key][2]string{
	ActionSelect:             {"选择", "Select"},
	DropImportTitle:          {"拖入文件", "Dropped files"},
	DropImportBody:           {"确定导入 %s 吗？", "Import %s?"},
	DropUnsupported:          {"当前页面不支持拖入该文件", "This file cannot be dropped on this page"},
	SettingsHiddenPagesTitle: {"隐藏页面", "Hidden pages"},
	SettingsHiddenPagesHint:  {"点击可隐藏/显示子页面；按 F12 可临时显示全部。", "Click to hide or show subpages; press F12 to reveal all temporarily."},
}

func init() {
	for k, v := range interactionUiTexts {
		catalogs[LangChinese][k] = v[0]
		catalogs[LangEnglish][k] = v[1]
	}
}
