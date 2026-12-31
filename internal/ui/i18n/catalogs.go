package i18n

// catalog 是一种语言的全部文案。
type catalog map[Key]string

// catalogs 是全部语言的文案唯一数据处。
//
// 新增 key 时必须同时补齐所有语言，i18n_test 会校验集合一致。
var catalogs = map[string]catalog{
	LangChinese: chineseCatalog,
	LangEnglish: englishCatalog,
}
