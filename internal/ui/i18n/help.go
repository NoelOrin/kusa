package i18n

// HelpTopicTitleKey 返回帮助主题标题的文案 key。
func HelpTopicTitleKey(id string) Key { return Key("help.topic." + id + ".title") }

// HelpTopicBodyKey 返回帮助主题正文的文案 key。
func HelpTopicBodyKey(id string) Key { return Key("help.topic." + id + ".body") }

// helpTopicIDs 是有序的帮助主题列表。
var helpTopicIDs = []string{"quickstart", "download", "instances", "settings", "logs", "shortcuts"}

// HelpTopicIDs 返回有序的帮助主题标识。
func HelpTopicIDs() []string { return append([]string(nil), helpTopicIDs...) }
